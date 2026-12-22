package model

import (
	"bytes"
	"fmt"
	"math/rand/v2"
	"slices"
	"testing"

	"zapfast/abi"
)

func TestOrderedSortKeepsIndex(t *testing.T) {
	var v Conversation
	v.reset([]byte("ordered@demo.invalid"))
	v.upsert(&abi.Message{ID: []byte("a"), Timestamp: 1})
	// A valid over-reserved table makes an unnecessary reindex observable.
	v.idx.reset(64)
	v.idx.add(v.At(0).ID(), 0)
	n := len(v.idx.slots)
	v.sort()
	if len(v.idx.slots) != n || v.Find([]byte("a")) != 0 {
		t.Fatal("already ordered rows rebuilt their index")
	}
}

func TestSortMatchesStableReference(t *testing.T) {
	rng := rand.New(rand.NewPCG(1, 2))
	var got, want Conversation
	got.reset([]byte("sort@demo.invalid"))
	want.reset(got.Chat())
	for step := 0; step < 1000; step++ {
		id := step
		ts := int64(step / 3) // include stable ties
		if step > 0 {
			switch rng.IntN(4) {
			case 0: // content edit, retaining the ordering keys
				row := rng.IntN(want.Len())
				if err := want.Decode(row, &want.edit); err != nil {
					t.Fatal(err)
				}
				m := want.edit
				m.Content.Text.Text = []byte(fmt.Sprint("edit ", step))
				got.upsert(&m)
				want.upsert(&m)
			case 1: // prepend
				ts = -int64(step)
			case 2: // timestamp / history-order change of an existing ID
				id = rng.IntN(step)
				ts = int64(rng.IntN(step))
			}
		}
		m := abi.Message{ID: []byte(fmt.Sprint(id)), Timestamp: ts,
			HasHistoryOrder: true, HistoryOrder: int64(rng.IntN(3))}
		m.Content.Tag = abi.ContentTagText
		m.Content.Text.Text = []byte(fmt.Sprint("body ", step))
		got.messages(&abi.EventMessages{Messages: []abi.Message{m}, Last: true})
		want.upsert(&m)
		// The former implementation, retained only as the reference.
		slices.SortStableFunc(want.recs, compareMsg)
		want.reindex()
		if got.Len() != want.Len() {
			t.Fatalf("step %d: lengths differ", step)
		}
		for i := range want.recs {
			a, b := got.At(i), want.At(i)
			if !bytes.Equal(a.ID(), b.ID()) || !bytes.Equal(a.Text(), b.Text()) || got.Find(b.ID()) != i {
				t.Fatalf("step %d row %d: got %q want %q, lookup %d", step, i, a.ID(), b.ID(), got.Find(b.ID()))
			}
		}
	}
}

// The same for whole pages, in every order a conversation gets them: older,
// newer and in between, with ties, repeats and moved rows, and removals.
func TestPagesMatchStableReference(t *testing.T) {
	rng := rand.New(rand.NewPCG(3, 4))
	var got, want Conversation
	got.reset([]byte("pages@demo.invalid"))
	want.reset(got.Chat())
	low, high := int64(0), int64(1)
	for step := range 400 {
		first := high
		switch rng.IntN(5) {
		case 0, 1, 2: // an older page, often ending in the second the next begins in
			low -= int64(20 + rng.IntN(20))
			first = low
		case 3: // new messages
			high += 40
		case 4: // a page among the others
			first = low + rng.Int64N(high-low)
		}
		page := abi.EventMessages{Last: true}
		for i := range rng.IntN(60) {
			id := fmt.Sprintf("%d/%d", step, i)
			if want.Len() > 0 && rng.IntN(100) == 0 {
				id = string(want.At(rng.IntN(want.Len())).ID()) // one there already
			}
			page.Messages = append(page.Messages, abi.Message{ID: []byte(id), Timestamp: first + int64(i/3)})
		}
		got.messages(&page)
		for i := range page.Messages {
			want.upsert(&page.Messages[i])
		}
		slices.SortStableFunc(want.recs, compareMsg)
		want.reindex()
		if want.Len() > 0 && rng.IntN(8) == 0 {
			n := rng.IntN(want.Len())
			for _, v := range []*Conversation{&got, &want} {
				v.removeWhere(func(r *msgRec) bool { return r == &v.recs[n] })
			}
		}
		if got.Len() != want.Len() {
			t.Fatalf("step %d: %d rows, want %d", step, got.Len(), want.Len())
		}
		for i := range want.recs {
			if id := want.At(i).ID(); !bytes.Equal(got.At(i).ID(), id) || got.Find(id) != i {
				t.Fatalf("step %d row %d: got %q want %q, lookup %d", step, i, got.At(i).ID(), id, got.Find(id))
			}
		}
	}
}

func TestAppendAndBackfillInOneBatch(t *testing.T) {
	var v Conversation
	v.reset([]byte("append@demo.invalid"))
	v.upsert(&abi.Message{ID: []byte("a"), Timestamp: 1})
	n, gen := v.Len(), v.OrderGen()
	v.messages(&abi.EventMessages{Messages: []abi.Message{
		{ID: []byte("b"), Timestamp: 1},
		{ID: []byte("c"), Timestamp: 1},
	}, Last: true})
	if !v.AppendedSince(n, gen) || v.Find([]byte("b")) != 1 || v.Find([]byte("c")) != 2 {
		t.Fatal("equal sort keys should append in arrival order")
	}
	n, gen = v.Len(), v.OrderGen()
	v.messages(&abi.EventMessages{Messages: []abi.Message{
		{ID: []byte("first"), Timestamp: 1, HasHistoryOrder: true, HistoryOrder: 1},
		{ID: []byte("last"), Timestamp: 2},
	}, Last: true})
	if v.AppendedSince(n, gen) || v.Find([]byte("first")) != 0 || v.Find([]byte("last")) != 4 {
		t.Fatal("a trailing append masked the earlier history insertion")
	}
}

func TestOrderGenerationSlotReuse(t *testing.T) {
	var v Conversation
	v.reset([]byte("first@demo.invalid"))
	m := abi.Message{ID: []byte("a"), Timestamp: 1}
	v.upsert(&m)
	before := v.OrderGen()
	m.Timestamp++ // changed key, but no actual move
	v.upsert(&m)
	v.sort()
	if v.OrderGen() != before {
		t.Fatal("unchanged order advanced its generation")
	}
	v.reset([]byte("second@demo.invalid"))
	v.upsert(&m)
	if v.OrderGen() == before {
		t.Fatal("reused slot did not invalidate its order")
	}
	v.upsert(&abi.Message{ID: []byte("b"), Timestamp: 3})
	if v.AppendedSince(1, before) {
		t.Fatal("reused slot reported an append to the previous chat")
	}
}

// BenchmarkOlderPages scrolls a chat of 50,000 to its start: 833 pages of 60.
func BenchmarkOlderPages(b *testing.B) {
	const pages, size = 833, 60
	body := []byte("a message of the usual length, some sixty bytes of it in all")
	page := abi.EventMessages{Last: true, Messages: make([]abi.Message, size)}
	ids := make([][]byte, pages*size)
	for i := range ids {
		ids[i] = fmt.Appendf(nil, "3EB0%016X", i)
	}
	b.ReportAllocs()
	for b.Loop() {
		var v Conversation
		v.reset([]byte("bench@demo.invalid"))
		for p := pages - 1; p >= 0; p-- {
			for i := range page.Messages {
				m := &page.Messages[i]
				m.ID, m.Timestamp = ids[p*size+i], int64(p*size+i)
				m.Content.Tag, m.Content.Text.Text = abi.ContentTagText, body
			}
			v.messages(&page)
		}
	}
	b.ReportMetric(float64(b.Elapsed().Microseconds())/float64(b.N*pages), "µs/page")
}
