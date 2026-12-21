//go:build darwin

package ocr

import (
	"fmt"
	"os"
	"runtime"
	"sort"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"

	"zapfast/internal/testbin"
)

// Vision through the Objective-C runtime: a VNImageRequestHandler over the
// file and an accurate VNRecognizeTextRequest that finds the languages
// itself, performed synchronously on the calling worker inside an
// autorelease pool.

const (
	pathVision = "/System/Library/Frameworks/Vision.framework/Vision"
	pathObjC   = "/usr/lib/libobjc.A.dylib"

	levelAccurate = 0 // VNRequestTextRecognitionLevelAccurate
)

type cgRect struct{ X, Y, W, H float64 }

var vn struct {
	once sync.Once
	err  error

	sendStr  func(id objc.ID, sel objc.SEL, s *byte) objc.ID
	setInt   func(id objc.ID, sel objc.SEL, v int64)
	setBool  func(id objc.ID, sel objc.SEL, v bool)
	responds func(id objc.ID, sel objc.SEL, s objc.SEL) bool
	perform  func(id objc.ID, sel objc.SEL, reqs objc.ID, errOut *objc.ID) bool
	initWith func(id objc.ID, sel objc.SEL, url objc.ID, opts objc.ID) objc.ID
	count    func(id objc.ID, sel objc.SEL) uint64
	at       func(id objc.ID, sel objc.SEL, i uint64) objc.ID
	top      func(id objc.ID, sel objc.SEL, n uint64) objc.ID
	box      func(id objc.ID, sel objc.SEL) cgRect
	utf8     func(id objc.ID, sel objc.SEL) *byte

	poolPush func() uintptr
	poolPop  func(uintptr)

	clsHandler, clsRequest, clsURL, clsString, clsArray, clsDict objc.ID

	alloc, init, release, withUTF8, fileURL, initWithURL, setLevel, setCorrection objc.SEL
	setAuto, arrayWith, dict, performSel, results, countSel, objectAt, topSel     objc.SEL
	firstObject, stringSel, boxSel, utf8Sel                                       objc.SEL
}

func load() error {
	vn.once.Do(func() {
		if _, err := purego.Dlopen(pathVision, purego.RTLD_LAZY|purego.RTLD_GLOBAL); err != nil {
			vn.err = err
			return
		}
		o, err := purego.Dlopen(pathObjC, purego.RTLD_LAZY|purego.RTLD_GLOBAL)
		if err != nil {
			vn.err = err
			return
		}
		send, err := purego.Dlsym(o, "objc_msgSend")
		if err != nil {
			vn.err = err
			return
		}
		for _, dst := range []any{&vn.sendStr, &vn.setInt, &vn.setBool, &vn.responds, &vn.perform, &vn.initWith, &vn.count, &vn.at, &vn.top, &vn.box, &vn.utf8} {
			purego.RegisterFunc(dst, send)
		}
		purego.RegisterLibFunc(&vn.poolPush, o, "objc_autoreleasePoolPush")
		purego.RegisterLibFunc(&vn.poolPop, o, "objc_autoreleasePoolPop")
		vn.clsHandler = objc.ID(objc.GetClass("VNImageRequestHandler"))
		vn.clsRequest = objc.ID(objc.GetClass("VNRecognizeTextRequest"))
		vn.clsURL = objc.ID(objc.GetClass("NSURL"))
		vn.clsString = objc.ID(objc.GetClass("NSString"))
		vn.clsArray = objc.ID(objc.GetClass("NSArray"))
		vn.clsDict = objc.ID(objc.GetClass("NSDictionary"))
		if vn.clsHandler == 0 || vn.clsRequest == 0 {
			vn.err = fmt.Errorf("Vision's text recognition is missing")
			return
		}
		r := objc.RegisterName
		vn.alloc, vn.init, vn.release = r("alloc"), r("init"), r("release")
		vn.withUTF8, vn.fileURL, vn.initWithURL = r("stringWithUTF8String:"), r("fileURLWithPath:"), r("initWithURL:options:")
		vn.setLevel, vn.setCorrection = r("setRecognitionLevel:"), r("setUsesLanguageCorrection:")
		vn.setAuto, vn.arrayWith, vn.dict = r("setAutomaticallyDetectsLanguage:"), r("arrayWithObject:"), r("dictionary")
		vn.performSel, vn.results, vn.countSel = r("performRequests:error:"), r("results"), r("count")
		vn.objectAt, vn.topSel, vn.firstObject = r("objectAtIndex:"), r("topCandidates:"), r("firstObject")
		vn.stringSel, vn.boxSel, vn.utf8Sel = r("string"), r("boundingBox"), r("UTF8String")
	})
	if vn.err != nil {
		return fmt.Errorf("%w: %v", ErrUnavailable, vn.err)
	}
	return nil
}

func recognize(path string) ([]Line, error) {
	if testbin.Is() && os.Getenv("ZAP_LIVE_OCR") == "" {
		return nil, ErrUnavailable // a test never asks the system unless told to
	}
	if err := load(); err != nil {
		return nil, err
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	pool := vn.poolPush()
	defer vn.poolPop(pool)

	p := append([]byte(path), 0)
	url := vn.clsURL.Send(vn.fileURL, vn.sendStr(vn.clsString, vn.withUTF8, &p[0]))
	if url == 0 {
		return nil, fmt.Errorf("ocr: no URL for the picture")
	}
	handler := vn.initWith(vn.clsHandler.Send(vn.alloc), vn.initWithURL, url, vn.clsDict.Send(vn.dict))
	if handler == 0 {
		return nil, fmt.Errorf("ocr: Vision cannot open the picture")
	}
	defer handler.Send(vn.release)
	req := vn.clsRequest.Send(vn.alloc).Send(vn.init)
	defer req.Send(vn.release)
	vn.setInt(req, vn.setLevel, levelAccurate)
	vn.setBool(req, vn.setCorrection, true)
	if vn.responds(req, objc.RegisterName("respondsToSelector:"), vn.setAuto) {
		vn.setBool(req, vn.setAuto, true)
	}
	var errObj objc.ID
	if !vn.perform(handler, vn.performSel, vn.clsArray.Send(vn.arrayWith, req), &errObj) {
		return nil, fmt.Errorf("ocr: Vision could not read the picture")
	}
	res := req.Send(vn.results)
	if res == 0 {
		return nil, nil
	}
	var out []Line
	for i := range vn.count(res, vn.countSel) {
		obs := vn.at(res, vn.objectAt, i)
		cands := vn.top(obs, vn.topSel, 1)
		if cands == 0 {
			continue
		}
		best := cands.Send(vn.firstObject)
		if best == 0 {
			continue
		}
		text := str(best.Send(vn.stringSel))
		if text == "" {
			continue
		}
		b := vn.box(obs, vn.boxSel) // normalized, origin at the bottom left
		out = append(out, Line{Text: text, X: float32(b.X), Y: float32(1 - b.Y - b.H), W: float32(b.W), H: float32(b.H)})
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Y < out[j].Y-out[j].H/2 })
	return out, nil
}

// str is an NSString's text.
func str(s objc.ID) string {
	if s == 0 {
		return ""
	}
	p := vn.utf8(s, vn.utf8Sel)
	if p == nil {
		return ""
	}
	n := 0
	for *(*byte)(unsafe.Add(unsafe.Pointer(p), n)) != 0 {
		n++
	}
	return string(unsafe.Slice(p, n))
}
