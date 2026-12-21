//go:build darwin

package geoloc

import (
	"fmt"
	"sync"
	"time"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"

	"zapfast/internal/testbin"
)

// CoreLocation through a CLLocationManager made on the main thread, whose
// run loop delivers its delegate's calls (ZapLocationDelegate, registered
// once): asked for when-in-use authorization the first time, then for one
// spot (requestLocation). The app's Info.plist explains why
// (NSLocationUsageDescription, gnui.json), and its signature carries
// com.apple.security.personal-information.location under the hardened
// runtime.

const (
	pathCL   = "/System/Library/Frameworks/CoreLocation.framework/CoreLocation"
	pathObjC = "/usr/lib/libobjc.A.dylib"

	// CLAuthorizationStatus
	authNotDetermined = 0
	authRestricted    = 1
	authDenied        = 2
	// kCLErrorDenied
	errDenied = 1
)

type coordinate struct{ Lat, Lon float64 }

var cl struct {
	once sync.Once
	err  error

	auth    func(id objc.ID, sel objc.SEL) int32
	coord   func(id objc.ID, sel objc.SEL) coordinate
	double  func(id objc.ID, sel objc.SEL) float64
	setD    func(id objc.ID, sel objc.SEL, v float64)
	integer func(id objc.ID, sel objc.SEL) int64

	mgr objc.ID // made once, on the main thread

	clsManager                                                    objc.ID
	alloc, init, setDelegate, setAccuracy, authStatus, askInUse   objc.SEL
	requestLocation, lastObject, coordinateSel, accuracySel, code objc.SEL
	delegate                                                      objc.Class
}

func load() error {
	cl.once.Do(func() {
		if _, err := purego.Dlopen(pathCL, purego.RTLD_LAZY|purego.RTLD_GLOBAL); err != nil {
			cl.err = err
			return
		}
		o, err := purego.Dlopen(pathObjC, purego.RTLD_LAZY|purego.RTLD_GLOBAL)
		if err != nil {
			cl.err = err
			return
		}
		send, err := purego.Dlsym(o, "objc_msgSend")
		if err != nil {
			cl.err = err
			return
		}
		for _, dst := range []any{&cl.auth, &cl.coord, &cl.double, &cl.setD, &cl.integer} {
			purego.RegisterFunc(dst, send)
		}
		cl.clsManager = objc.ID(objc.GetClass("CLLocationManager"))
		if cl.clsManager == 0 {
			cl.err = fmt.Errorf("CoreLocation's location manager is missing")
			return
		}
		r := objc.RegisterName
		cl.alloc, cl.init, cl.setDelegate = r("alloc"), r("init"), r("setDelegate:")
		cl.setAccuracy, cl.authStatus, cl.askInUse = r("setDesiredAccuracy:"), r("authorizationStatus"), r("requestWhenInUseAuthorization")
		cl.requestLocation, cl.lastObject = r("requestLocation"), r("lastObject")
		cl.coordinateSel, cl.accuracySel, cl.code = r("coordinate"), r("horizontalAccuracy"), r("code")
		var protocols []*objc.Protocol
		if p := objc.GetProtocol("CLLocationManagerDelegate"); p != nil {
			protocols = append(protocols, p)
		}
		cl.delegate, cl.err = objc.RegisterClass("ZapLocationDelegate", objc.GetClass("NSObject"), protocols, nil, []objc.MethodDef{
			{Cmd: r("locationManagerDidChangeAuthorization:"), Fn: didChangeAuthorization},
			{Cmd: r("locationManager:didUpdateLocations:"), Fn: didUpdateLocations},
			{Cmd: r("locationManager:didFailWithError:"), Fn: didFail},
		})
	})
	return cl.err
}

// Request asks for where the computer is, calling wake once there is an
// answer (Current). The first time the system asks the person. Call it on
// the main thread (a frame), whose run loop answers.
func Request(wake func()) {
	if testbin.Is() {
		set(Unavailable, nil) // a test never asks for the computer's spot
		return
	}
	if load() != nil {
		set(Unavailable, nil)
		return
	}
	state.mu.Lock()
	if wake != nil {
		state.wake = append(state.wake, wake)
	}
	busy := state.status == Asking
	state.status = Asking
	state.mu.Unlock()
	if busy {
		return
	}
	if cl.mgr == 0 {
		cl.mgr = cl.clsManager.Send(cl.alloc).Send(cl.init)
		d := objc.ID(cl.delegate).Send(cl.alloc).Send(cl.init)
		cl.mgr.Send(cl.setDelegate, d) // the manager keeps it weakly: it lives as long
		cl.setD(cl.mgr, cl.setAccuracy, 10)
	}
	switch cl.auth(cl.mgr, cl.authStatus) {
	case authNotDetermined:
		cl.mgr.Send(cl.askInUse) // didChangeAuthorization goes on
	case authRestricted, authDenied:
		set(Denied, nil)
	default:
		cl.mgr.Send(cl.requestLocation)
	}
}

func didChangeAuthorization(_ objc.ID, _ objc.SEL, mgr objc.ID) {
	state.mu.Lock()
	asking := state.status == Asking
	state.mu.Unlock()
	switch cl.auth(mgr, cl.authStatus) {
	case authNotDetermined:
	case authRestricted, authDenied:
		if asking {
			set(Denied, nil)
		}
	default:
		if asking {
			mgr.Send(cl.requestLocation)
		}
	}
}

func didUpdateLocations(_ objc.ID, _ objc.SEL, _ objc.ID, locations objc.ID) {
	loc := locations.Send(cl.lastObject)
	if loc == 0 {
		set(Failed, nil)
		return
	}
	c := cl.coord(loc, cl.coordinateSel)
	set(Ready, &Fix{Lat: c.Lat, Lon: c.Lon, Accuracy: cl.double(loc, cl.accuracySel), At: time.Now()})
}

func didFail(_ objc.ID, _ objc.SEL, _ objc.ID, err objc.ID) {
	if err != 0 && cl.integer(err, cl.code) == errDenied {
		set(Denied, nil)
		return
	}
	set(Failed, nil)
}
