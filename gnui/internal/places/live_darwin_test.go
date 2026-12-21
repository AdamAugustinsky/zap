//go:build darwin

package places

import (
	"os"
	"runtime"
	"testing"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
)

// With ZAP_LIVE_MAPS=1 the main thread runs its run loop, where MapKit
// answers, while the tests run: Apple's servers are asked for real.
func TestMain(m *testing.M) {
	if os.Getenv("ZAP_LIVE_MAPS") == "" {
		os.Exit(m.Run())
	}
	cf, err := purego.Dlopen("/System/Library/Frameworks/CoreFoundation.framework/CoreFoundation", purego.RTLD_LAZY)
	if err != nil {
		panic(err)
	}
	var runFor func(mode uintptr, seconds float64, once bool) int32
	purego.RegisterLibFunc(&runFor, cf, "CFRunLoopRunInMode")
	p, _ := purego.Dlsym(cf, "kCFRunLoopDefaultMode")
	mode := **(**uintptr)(unsafePointer(&p))
	code := make(chan int, 1)
	go func() { code <- m.Run() }()
	for {
		select {
		case c := <-code:
			os.Exit(c)
		default:
			runFor(mode, 0.05, false)
		}
	}
}

func init() { runtime.LockOSThread() } // the main goroutine keeps the main thread

func TestALiveSearch(t *testing.T) {
	if os.Getenv("ZAP_LIVE_MAPS") == "" {
		t.Skip("ZAP_LIVE_MAPS=1 searches for real, through Apple's servers")
	}
	got := make(chan []Place, 1)
	errs := make(chan error, 1)
	Search("Mercado Municipal", -22.9056, -47.0608, 5000, func(p []Place, err error) {
		if err != nil {
			errs <- err
			return
		}
		got <- p
	})
	select {
	case p := <-got:
		if len(p) == 0 || p[0].Name == "" || p[0].Lat == 0 {
			t.Fatalf("places %+v", p)
		}
		t.Logf("%d places, first %q at %.4f, %.4f: %q", len(p), p[0].Name, p[0].Lat, p[0].Lon, p[0].Address)
	case err := <-errs:
		t.Fatal(err)
	case <-time.After(20 * time.Second):
		t.Fatal("no answer")
	}
}

func unsafePointer(p *uintptr) unsafe.Pointer { return unsafe.Pointer(p) }
