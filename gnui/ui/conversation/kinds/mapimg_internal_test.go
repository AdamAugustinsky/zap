package kinds

import (
	"image"
	"testing"
	"time"

	"zapfast/internal/mapsnap"
)

// A live location's card keeps the map it shows while the next spot's
// draws, then shows the new one.
func TestALiveLocationKeepsItsMapWhileTheNextDraws(t *testing.T) {
	release := make(chan struct{})
	defer SetMapSnapshot(func(r mapsnap.Req) (*image.RGBA, error) {
		if r.Lat > 1 {
			<-release // the second spot takes its time
		}
		return image.NewRGBA(image.Rect(0, 0, 4, 4)), nil
	})()
	first := mapKey{lat: 100000, lon: 200000, span: mapSpanM, w: 4, h: 4, scale: 100}
	next := first
	next.lat = 150000
	woke := make(chan struct{}, 4)
	wake := func() { woke <- struct{}{} }

	if _, _, ok := mapPNG(first, []byte("live"), wake); ok {
		t.Fatal("a map before it is drawn")
	}
	<-woke
	if _, shown, ok := mapPNG(first, []byte("live"), wake); !ok || shown != first {
		t.Fatal("the first spot's map is not shown")
	}
	if _, shown, ok := mapPNG(next, []byte("live"), wake); !ok || shown != first {
		t.Errorf("while the next draws: shows %+v, ok %v", shown, ok)
	}
	close(release)
	select {
	case <-woke:
	case <-time.After(5 * time.Second):
		t.Fatal("the next map never came")
	}
	if _, shown, ok := mapPNG(next, []byte("live"), wake); !ok || shown != next {
		t.Errorf("after it drew: shows %+v", shown)
	}
}

// Maps beyond mapKeep go, the ones used last stay.
func TestMapsKeepTheOnesUsedLast(t *testing.T) {
	defer SetMapSnapshot(func(mapsnap.Req) (*image.RGBA, error) { return image.NewRGBA(image.Rect(0, 0, 1, 1)), nil })()
	woke := make(chan struct{}, mapKeep+8)
	wake := func() { woke <- struct{}{} }
	for i := range mapKeep + 5 {
		mapPNG(mapKey{lat: int64(i), span: 1, w: 1, h: 1, scale: 100}, []byte("m"), wake)
		<-woke
	}
	maps.mu.Lock()
	n := len(maps.m)
	_, newest := maps.m[mapKey{lat: int64(mapKeep + 4), span: 1, w: 1, h: 1, scale: 100}]
	maps.mu.Unlock()
	if n > mapKeep || !newest {
		t.Errorf("%d maps kept, the newest %v", n, newest)
	}
}
