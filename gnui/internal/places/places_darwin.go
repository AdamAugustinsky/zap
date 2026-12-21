//go:build darwin

package places

import (
	"fmt"
	"os"
	"strings"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"

	"zapfast/internal/testbin"
)

// An MKLocalSearch over a region around the map's centre: its completion
// handler runs on the main queue (between frames in the app), where the
// answer is read into Go values and handed to done.

const (
	pathAppKit = "/System/Library/Frameworks/AppKit.framework/AppKit"
	pathMapKit = "/System/Library/Frameworks/MapKit.framework/MapKit"
	pathObjC   = "/usr/lib/libobjc.A.dylib"
)

type region struct{ Lat, Lon, DLat, DLon float64 }

type coordinate struct{ Lat, Lon float64 }

var mk struct {
	once sync.Once
	err  error

	sendStr    func(id objc.ID, sel objc.SEL, s *byte) objc.ID
	sendRegion func(id objc.ID, sel objc.SEL, r region)
	sendBlock  func(id objc.ID, sel objc.SEL, b objc.Block)
	coord      func(id objc.ID, sel objc.SEL) coordinate
	count      func(id objc.ID, sel objc.SEL) uint64
	at         func(id objc.ID, sel objc.SEL, i uint64) objc.ID
	utf8       func(id objc.ID, sel objc.SEL) *byte

	clsString, clsRequest, clsSearch                                     objc.ID
	alloc, init, withUTF8, setQuery, setRegion, initWith, start, release objc.SEL
	mapItems, countSel, objectAt, name, placemark, coordinate, title     objc.SEL
	utf8Sel                                                              objc.SEL
	street, number, district, city, state                                objc.SEL
}

func load() error {
	mk.once.Do(func() {
		for _, p := range []string{pathAppKit, pathMapKit} {
			if _, err := purego.Dlopen(p, purego.RTLD_LAZY|purego.RTLD_GLOBAL); err != nil {
				mk.err = err
				return
			}
		}
		o, err := purego.Dlopen(pathObjC, purego.RTLD_LAZY|purego.RTLD_GLOBAL)
		if err != nil {
			mk.err = err
			return
		}
		send, err := purego.Dlsym(o, "objc_msgSend")
		if err != nil {
			mk.err = err
			return
		}
		for _, dst := range []any{&mk.sendStr, &mk.sendRegion, &mk.sendBlock, &mk.coord, &mk.count, &mk.at, &mk.utf8} {
			purego.RegisterFunc(dst, send)
		}
		mk.clsString = objc.ID(objc.GetClass("NSString"))
		mk.clsRequest = objc.ID(objc.GetClass("MKLocalSearchRequest"))
		mk.clsSearch = objc.ID(objc.GetClass("MKLocalSearch"))
		if mk.clsRequest == 0 || mk.clsSearch == 0 {
			mk.err = fmt.Errorf("MapKit's local search is missing")
			return
		}
		r := objc.RegisterName
		mk.alloc, mk.init, mk.withUTF8 = r("alloc"), r("init"), r("stringWithUTF8String:")
		mk.setQuery, mk.setRegion, mk.initWith = r("setNaturalLanguageQuery:"), r("setRegion:"), r("initWithRequest:")
		mk.start, mk.release, mk.mapItems = r("startWithCompletionHandler:"), r("release"), r("mapItems")
		mk.countSel, mk.objectAt, mk.name = r("count"), r("objectAtIndex:"), r("name")
		mk.placemark, mk.coordinate, mk.title, mk.utf8Sel = r("placemark"), r("coordinate"), r("title"), r("UTF8String")
		mk.street, mk.number, mk.district = r("thoroughfare"), r("subThoroughfare"), r("subLocality")
		mk.city, mk.state = r("locality"), r("administrativeArea")
	})
	if mk.err != nil {
		return fmt.Errorf("%w: %v", ErrUnavailable, mk.err)
	}
	return nil
}

// Search looks for query around lat, lon (spanM metres across) and calls
// done once with what it found, on the main thread. It returns at once.
func Search(query string, lat, lon, spanM float64, done func([]Place, error)) {
	if testbin.Is() && os.Getenv("ZAP_LIVE_MAPS") == "" {
		done(nil, ErrUnavailable) // a test asks Apple's servers only when told to
		return
	}
	if err := load(); err != nil {
		done(nil, err)
		return
	}
	q := append([]byte(query), 0)
	req := mk.clsRequest.Send(mk.alloc).Send(mk.init)
	if s := mk.sendStr(mk.clsString, mk.withUTF8, &q[0]); s != 0 { // the request copies it
		req.Send(mk.setQuery, s)
	}
	const metresPerDegree = 111_320
	d := spanM / metresPerDegree
	mk.sendRegion(req, mk.setRegion, region{lat, lon, d, d})
	search := mk.clsSearch.Send(mk.alloc).Send(mk.initWith, req)
	req.Send(mk.release)
	var block objc.Block
	block = objc.NewBlock(func(_ objc.Block, resp objc.ID, errObj objc.ID) {
		var out []Place
		var err error
		if resp == 0 {
			err = fmt.Errorf("places: no answer for %q", query)
		} else {
			out = read(resp)
		}
		search.Send(mk.release)
		done(out, err)
		b := block
		go b.Release() // not from inside its own call
	})
	mk.sendBlock(search, mk.start, block)
}

// read is an MKLocalSearchResponse's places, MaxResults at most.
func read(resp objc.ID) []Place {
	items := resp.Send(mk.mapItems)
	if items == 0 {
		return nil
	}
	n := min(mk.count(items, mk.countSel), MaxResults)
	out := make([]Place, 0, n)
	for i := range n {
		it := mk.at(items, mk.objectAt, i)
		pm := it.Send(mk.placemark)
		if pm == 0 {
			continue
		}
		c := mk.coord(pm, mk.coordinate)
		out = append(out, Place{Name: str(it.Send(mk.name)), Address: address(pm), Lat: c.Lat, Lon: c.Lon})
	}
	return out
}

// address is a placemark's address in a line, from its parts: "Rua X, 10,
// Centro, Campinas - SP" (its own title runs the street into the district).
func address(pm objc.ID) string {
	part := func(sel objc.SEL) string { return strings.TrimSpace(str(pm.Send(sel))) }
	street, number := part(mk.street), part(mk.number)
	if street != "" && number != "" {
		street += ", " + number
	}
	city, state := part(mk.city), part(mk.state)
	if city != "" && state != "" {
		city += " - " + state
	}
	var parts []string
	for _, p := range []string{street, part(mk.district), city} {
		if p != "" {
			parts = append(parts, p)
		}
	}
	if len(parts) == 0 {
		return strings.Join(strings.Fields(part(mk.title)), " ")
	}
	return strings.Join(parts, ", ")
}

// str is an NSString's text.
func str(s objc.ID) string {
	if s == 0 {
		return ""
	}
	p := mk.utf8(s, mk.utf8Sel)
	if p == nil {
		return ""
	}
	n := 0
	for *(*byte)(unsafe.Add(unsafe.Pointer(p), n)) != 0 {
		n++
	}
	return string(unsafe.Slice(p, n))
}
