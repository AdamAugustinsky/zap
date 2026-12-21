package kinds

import (
	"bytes"
	"image"
	"image/png"
	"math"
	"sync"
	"time"

	"gonativeui/img"

	"zapfast/internal/mapsnap"
	"zapfast/internal/testbin"
	"zapfast/ui/screen"
)

// The location cards' maps: drawn by the system's maps (internal/mapsnap)
// on workers, two at a time, for the cards on screen only (Apple's servers
// learn the spot: Settings.ShowMaps turns them off), and kept in memory by
// what they show. A live location's card keeps the map it has while the
// next spot's is drawn.

// mapSpanM is how many metres of the earth a card's map shows, top to
// bottom: a street and its corners.
const mapSpanM = 700

// mapKeep is how many maps stay in memory.
const mapKeep = 48

// mapKey is a map: a spot to about a metre, the span, the picture's size in
// points, its scale and its appearance.
type mapKey struct {
	lat, lon int64 // degrees × 1e5
	span     int32
	w, h     int32
	scale    int32 // pixels a point × 100
	dark     bool
}

func (k mapKey) req() mapsnap.Req {
	return mapsnap.Req{Lat: float64(k.lat) / 1e5, Lon: float64(k.lon) / 1e5, Span: float64(k.span),
		W: int(k.w), H: int(k.h), Scale: float64(k.scale) / 100, Dark: k.dark}
}

func (k mapKey) hash() uint64 {
	h := uint64(k.lat)*0x9e3779b97f4a7c15 ^ uint64(k.lon)*0xc2b2ae3d27d4eb4f ^ uint64(k.span)<<40 ^
		uint64(k.w)<<24 ^ uint64(k.h)<<8 ^ uint64(k.scale)<<52 ^ 0x6d6170
	if k.dark {
		h ^= 0xdead
	}
	return h
}

type mapEntry struct {
	png      []byte // nil until drawn
	busy     bool
	failed   time.Time // when it could not be drawn (offline): tried again after mapRetry
	lastUsed uint64
}

// mapRetry is how long a map that could not be drawn waits to be tried again.
const mapRetry = 30 * time.Second

// snapshot draws a map: mapsnap.Snapshot; in a test binary none unless the
// test sets a fake (SetMapSnapshot), so that no test goes out for tiles.
var snapshot = func(r mapsnap.Req) (*image.RGBA, error) {
	if testbin.Is() {
		return nil, mapsnap.ErrUnavailable
	}
	return mapsnap.Snapshot(r)
}

var maps = struct {
	mu   sync.Mutex
	m    map[mapKey]*mapEntry
	last map[string]mapKey // a message's newest drawn map, shown while the next draws
	view map[string]mapKey // the same for the map over the window (MapPicture)
	tick uint64
	sem  chan struct{}
}{m: map[mapKey]*mapEntry{}, last: map[string]mapKey{}, view: map[string]mapKey{}, sem: make(chan struct{}, 2)}

// mapPNG is the map k as a PNG, or the newest drawn for message msg while k
// draws; it starts drawing k once (again after mapRetry if it failed),
// calling wake when it is done. ok is false while there is nothing to show,
// failed when k could not be drawn.
func mapPNG(k mapKey, msg []byte, wake func()) (data []byte, shown mapKey, ok bool) {
	data, shown, ok, _ = mapState(k, msg, maps.last, wake)
	return data, shown, ok
}

// mapState is mapPNG with what failed, the newest maps kept in last. It
// allocates nothing on a frame that changes nothing (the cards' steady
// frames): the message's id is a map key only where it is looked up, and
// stored only when what it maps to changes.
func mapState(k mapKey, msg []byte, last map[string]mapKey, wake func()) (data []byte, shown mapKey, ok, failed bool) {
	maps.mu.Lock()
	defer maps.mu.Unlock()
	maps.tick++
	e := maps.m[k]
	if e == nil || (!e.busy && e.png == nil && !e.failed.IsZero() && time.Since(e.failed) > mapRetry) {
		e = &mapEntry{busy: true}
		maps.m[k] = e
		go drawMap(k, string(msg), last, wake)
	}
	failed = !e.busy && e.png == nil
	e.lastUsed = maps.tick
	if e.png != nil {
		if lk, has := last[string(msg)]; !has || lk != k {
			last[string(msg)] = k
		}
		return e.png, k, true, false
	}
	if lk, has := last[string(msg)]; has {
		if le := maps.m[lk]; le != nil && le.png != nil {
			le.lastUsed = maps.tick
			return le.png, lk, true, failed
		}
	}
	return nil, k, false, failed
}

// drawMap draws k on a worker and keeps it.
func drawMap(k mapKey, msg string, last map[string]mapKey, wake func()) {
	maps.sem <- struct{}{}
	defer func() { <-maps.sem }()
	var data []byte
	m, err := snapshot(k.req())
	if err == nil {
		var buf bytes.Buffer
		enc := png.Encoder{CompressionLevel: png.BestSpeed}
		if err = enc.Encode(&buf, m); err == nil {
			data = buf.Bytes()
		}
	}
	maps.mu.Lock()
	if e := maps.m[k]; e != nil {
		e.busy, e.png = false, data
		if data == nil {
			e.failed = time.Now()
		}
		if data != nil {
			last[msg] = k
		}
	}
	evictMaps()
	maps.mu.Unlock()
	if wake != nil {
		wake()
	}
}

// evictMaps keeps the mapKeep maps used last (maps.mu held).
func evictMaps() {
	for len(maps.m) > mapKeep {
		var oldest mapKey
		least := uint64(math.MaxUint64)
		for k, e := range maps.m {
			if !e.busy && e.lastUsed < least {
				oldest, least = k, e.lastUsed
			}
		}
		if least == math.MaxUint64 {
			return
		}
		delete(maps.m, oldest)
		for _, last := range [...]map[string]mapKey{maps.last, maps.view} {
			for msg, k := range last {
				if k == oldest {
					delete(last, msg)
				}
			}
		}
	}
}

// MapPicture is the map of a spot, w×h pixels, span metres tall, as a
// handle of e's image cache, the newest drawn for message msg while it
// draws (ui/mapview's map over the window); false while none is drawn, and
// failed when it could not be (offline, or no system maps).
func MapPicture(e *screen.Env, lat, lon float64, span, w, h float32, msg []byte) (hd img.Handle, ok, failed bool) {
	if !e.S.Settings.ShowMaps || (lat == 0 && lon == 0) {
		return 0, false, true
	}
	sc := min(max(e.Pt(1), 1), 3)
	k := mapKey{
		lat: int64(math.Round(lat * 1e5)), lon: int64(math.Round(lon * 1e5)), span: int32(span),
		w: int32(math.Round(float64(w / sc))), h: int32(math.Round(float64(h / sc))), scale: int32(math.Round(float64(sc) * 100)),
		dark: e.K.Theme().Dark(),
	}
	if !k.req().Valid() {
		return 0, false, true
	}
	data, shown, ok, failed := mapState(k, msg, maps.view, e.S.Wake)
	if !ok {
		return 0, false, failed
	}
	hd, st := e.K.Images().Request(img.Key{Hash: shown.hash(), W: int32(w), H: int32(h)}, img.Bytes(data))
	return hd, st != img.Failed, failed
}

// MapURL is the link that opens a spot in Maps (mapURL).
func MapURL(lat, lon float64, name []byte) string { return mapURL(lat, lon, name) }

// mapOf is the key of a card's map: the spot, w×h pixels at the block's
// scale, in the theme's appearance.
func (b *blk) mapOf(lat, lon float64, w, h float32) mapKey {
	sc := min(max(b.sc, 1), 3)
	return mapKey{
		lat: int64(math.Round(lat * 1e5)), lon: int64(math.Round(lon * 1e5)), span: mapSpanM,
		w: int32(math.Round(float64(w / sc))), h: int32(math.Round(float64(h / sc))), scale: int32(math.Round(float64(sc) * 100)),
		dark: b.r != nil && b.r.Dark(),
	}
}

// mapImage is the card's map, w×h pixels, as a handle of the window's image
// cache; false while none is drawn, or with maps off.
func (b *blk) mapImage(lat, lon float64, w, h float32) (img.Handle, bool) {
	if !b.e.S.Settings.ShowMaps || (lat == 0 && lon == 0) {
		return 0, false
	}
	k := b.mapOf(lat, lon, w, h)
	if !k.req().Valid() {
		return 0, false
	}
	data, shown, ok := mapPNG(k, b.m.ID(), b.e.S.Wake)
	if !ok {
		return 0, false
	}
	hd, st := b.images().Request(img.Key{Hash: shown.hash(), W: int32(w), H: int32(h)}, img.Bytes(data))
	return hd, st != img.Failed
}
