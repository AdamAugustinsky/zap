//go:build darwin

package mapsnap

import (
	"fmt"
	"image"
	"runtime"
	"sync"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

// A map through MapKit: an MKMapSnapshotter over the region, in the light or
// dark appearance, started on a global dispatch queue so that its answer
// never waits for the main thread; its NSImage is drawn into an sRGB bitmap,
// as gocore/av's poster draws a video's frame. AppKit is opened before
// MapKit.

const (
	pathAppKit   = "/System/Library/Frameworks/AppKit.framework/AppKit"
	pathMapKit   = "/System/Library/Frameworks/MapKit.framework/MapKit"
	pathCG       = "/System/Library/Frameworks/CoreGraphics.framework/CoreGraphics"
	pathObjC     = "/usr/lib/libobjc.A.dylib"
	pathDispatch = "/usr/lib/system/libdispatch.dylib"

	// timeout is how long a map may take before it is given up.
	timeout = 20 * time.Second
	// qosUserInitiated is QOS_CLASS_USER_INITIATED: a map someone is looking at.
	qosUserInitiated = 0x19
)

// region is MKCoordinateRegion: a centre and a span, in degrees.
type region struct{ Lat, Lon, DLat, DLon float64 }

type cgSize struct{ W, H float64 }

type cgRect struct{ X, Y, W, H float64 }

var vt struct {
	once sync.Once
	err  error

	poolPush func() uintptr
	poolPop  func(uintptr)

	sendRegion func(id objc.ID, sel objc.SEL, r region)
	sendSize   func(id objc.ID, sel objc.SEL, s cgSize)
	sendStart  func(id objc.ID, sel objc.SEL, queue uintptr, block objc.Block)
	cgImageOf  func(id objc.ID, sel objc.SEL, rect, ctx, hints uintptr) uintptr
	globalQ    func(qos, flags uintptr) uintptr

	imgW, imgH   func(img uintptr) uintptr
	spaceCreate  func(name uintptr) uintptr
	spaceRelease func(space uintptr)
	bitmap       func(data unsafe.Pointer, w, h, bits, row, space uintptr, info uint32) uintptr
	draw         func(ctx uintptr, r cgRect, img uintptr)
	ctxRelease   func(ctx uintptr)
	srgb         uintptr

	dark, light objc.ID // NSAppearanceNameDarkAqua, NSAppearanceNameAqua

	clsOptions, clsSnapshotter, clsAppearance                       objc.ID
	alloc, init, initWith, setRegion, setSize, setAppearance, named objc.SEL
	start, image, cgImage, cancel, release                          objc.SEL
}

func load() error {
	vt.once.Do(func() {
		lib := func(path string) uintptr {
			h, err := purego.Dlopen(path, purego.RTLD_LAZY|purego.RTLD_GLOBAL)
			if err != nil && vt.err == nil {
				vt.err = err
			}
			return h
		}
		sym := func(h uintptr, name string) uintptr {
			if vt.err != nil {
				return 0
			}
			p, err := purego.Dlsym(h, name)
			if err != nil {
				vt.err = fmt.Errorf("%s: %w", name, err)
			}
			return p
		}
		fn := func(dst any, h uintptr, name string) {
			if p := sym(h, name); p != 0 {
				purego.RegisterFunc(dst, p)
			}
		}
		appKit := lib(pathAppKit)
		lib(pathMapKit)
		o, cg, d := lib(pathObjC), lib(pathCG), lib(pathDispatch)
		fn(&vt.poolPush, o, "objc_autoreleasePoolPush")
		fn(&vt.poolPop, o, "objc_autoreleasePoolPop")
		for _, dst := range []any{&vt.sendRegion, &vt.sendSize, &vt.sendStart, &vt.cgImageOf} {
			fn(dst, o, "objc_msgSend")
		}
		fn(&vt.globalQ, d, "dispatch_get_global_queue")
		fn(&vt.imgW, cg, "CGImageGetWidth")
		fn(&vt.imgH, cg, "CGImageGetHeight")
		fn(&vt.spaceCreate, cg, "CGColorSpaceCreateWithName")
		fn(&vt.spaceRelease, cg, "CGColorSpaceRelease")
		fn(&vt.bitmap, cg, "CGBitmapContextCreate")
		fn(&vt.draw, cg, "CGContextDrawImage")
		fn(&vt.ctxRelease, cg, "CGContextRelease")
		if p := sym(cg, "kCGColorSpaceSRGB"); p != 0 {
			vt.srgb = **(**uintptr)(unsafe.Pointer(&p))
		}
		if p := sym(appKit, "NSAppearanceNameDarkAqua"); p != 0 {
			vt.dark = **(**objc.ID)(unsafe.Pointer(&p))
		}
		if p := sym(appKit, "NSAppearanceNameAqua"); p != 0 {
			vt.light = **(**objc.ID)(unsafe.Pointer(&p))
		}
		if vt.err != nil {
			return
		}
		vt.clsOptions = objc.ID(objc.GetClass("MKMapSnapshotOptions"))
		vt.clsSnapshotter = objc.ID(objc.GetClass("MKMapSnapshotter"))
		vt.clsAppearance = objc.ID(objc.GetClass("NSAppearance"))
		if vt.clsOptions == 0 || vt.clsSnapshotter == 0 {
			vt.err = fmt.Errorf("MapKit's snapshotter is missing")
			return
		}
		r := objc.RegisterName
		vt.alloc, vt.init, vt.initWith = r("alloc"), r("init"), r("initWithOptions:")
		vt.setRegion, vt.setSize, vt.setAppearance = r("setRegion:"), r("setSize:"), r("setAppearance:")
		vt.named, vt.start, vt.image = r("appearanceNamed:"), r("startWithQueue:completionHandler:"), r("image")
		vt.cgImage, vt.cancel, vt.release = r("CGImageForProposedRect:context:hints:"), r("cancel"), r("release")
	})
	if vt.err != nil {
		return fmt.Errorf("%w: %v", ErrUnavailable, vt.err)
	}
	return nil
}

// Snapshot draws the map r asks for: opaque RGBA, W·Scale × H·Scale pixels.
// It blocks until Apple's tiles arrive (or timeout); call it off the UI
// thread.
func Snapshot(r Req) (*image.RGBA, error) {
	if !r.Valid() {
		return nil, fmt.Errorf("mapsnap: not a map to draw: %+v", r)
	}
	if err := load(); err != nil {
		return nil, err
	}
	type result struct {
		m   *image.RGBA
		err error
	}
	done := make(chan result, 1)
	pw, ph := int(float64(r.W)*r.Scale+0.5), int(float64(r.H)*r.Scale+0.5)

	runtime.LockOSThread()
	pool := vt.poolPush()
	opts := vt.clsOptions.Send(vt.alloc).Send(vt.init)
	dlat, dlon := r.span()
	vt.sendRegion(opts, vt.setRegion, region{r.Lat, r.Lon, dlat, dlon})
	vt.sendSize(opts, vt.setSize, cgSize{float64(r.W), float64(r.H)})
	name := vt.light
	if r.Dark {
		name = vt.dark
	}
	if vt.clsAppearance != 0 && name != 0 {
		if ap := vt.clsAppearance.Send(vt.named, name); ap != 0 {
			opts.Send(vt.setAppearance, ap)
		}
	}
	snapper := vt.clsSnapshotter.Send(vt.alloc).Send(vt.initWith, opts)
	block := objc.NewBlock(func(_ objc.Block, snap objc.ID, errObj objc.ID) {
		if snap == 0 {
			done <- result{err: fmt.Errorf("mapsnap: MapKit drew no map")}
			return
		}
		m, err := pixels(snap, pw, ph)
		done <- result{m, err}
	})
	vt.sendStart(snapper, vt.start, vt.globalQ(qosUserInitiated, 0), block)
	vt.poolPop(pool)
	runtime.UnlockOSThread()

	var res result
	select {
	case res = <-done:
	case <-time.After(timeout):
		snapper.Send(vt.cancel)
		res.err = fmt.Errorf("mapsnap: no map after %v", timeout)
	}
	snapper.Send(vt.release)
	opts.Send(vt.release)
	block.Release()
	return res.m, res.err
}

// pixels draws a snapshot's picture into a w×h sRGB bitmap.
func pixels(snap objc.ID, w, h int) (*image.RGBA, error) {
	pool := vt.poolPush()
	defer vt.poolPop(pool)
	ns := snap.Send(vt.image)
	if ns == 0 {
		return nil, fmt.Errorf("mapsnap: the snapshot has no picture")
	}
	img := vt.cgImageOf(ns, vt.cgImage, 0, 0, 0) // owned by the NSImage
	if img == 0 || vt.imgW(img) == 0 || vt.imgH(img) == 0 {
		return nil, fmt.Errorf("mapsnap: the snapshot's picture has no bitmap")
	}
	m := image.NewRGBA(image.Rect(0, 0, w, h))
	space := vt.spaceCreate(vt.srgb)
	defer vt.spaceRelease(space)
	// kCGImageAlphaPremultipliedLast, kCGBitmapByteOrder32Big: R, G, B, A.
	ctx := vt.bitmap(unsafe.Pointer(&m.Pix[0]), uintptr(w), uintptr(h), 8, uintptr(m.Stride), space, 1|4<<12)
	if ctx == 0 {
		return nil, fmt.Errorf("mapsnap: no bitmap for a %d×%d map", w, h)
	}
	vt.draw(ctx, cgRect{W: float64(w), H: float64(h)}, img)
	vt.ctxRelease(ctx)
	runtime.KeepAlive(m.Pix)
	return m, nil
}
