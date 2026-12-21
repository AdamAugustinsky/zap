package store

import (
	"cmp"
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
)

// Every way a search may go finds what reading the whole archive finds, in
// the same order: the newest matches, none from a locked chat.
func TestSearchAgreesWithReadingEverything(t *testing.T) {
	s, _, _ := testStore(t)
	rnd := rand.New(rand.NewPCG(1, 2))
	words := []string{"tomorrow", "tomato", "to", "document", "dinner", "Döner", "zebra", "zero", "a", "at"}
	var all []Message
	for i := range 1200 {
		var text []string
		for w, word := range words {
			// From in every other message to in about four of the 1,200.
			if rnd.IntN(2+w*w*4) == 0 {
				text = append(text, word)
			}
		}
		all = append(all, Message{ID: fmt.Sprintf("id%04d", rnd.IntN(1<<30)), ChatID: fmt.Sprintf("chat%d", rnd.IntN(4)), Timestamp: int64(1000 + i/3), Order: int64(rnd.IntN(2)), Text: strings.Join(text, " ")})
	}
	if err := s.SaveMessages(all); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec("INSERT INTO chat_visibility(chat,locked) VALUES('chat3',1),('chat2',0)"); err != nil {
		t.Fatal(err)
	}
	slices.SortFunc(all, func(a, b Message) int {
		return -cmp.Or(cmp.Compare(a.Timestamp, b.Timestamp), cmp.Compare(a.Order, b.Order), cmp.Compare(a.ID, b.ID))
	})
	reading := func(query, chat string, start, end int64, limit int) (want []string, truncated bool) {
		for _, m := range all {
			if m.ChatID == "chat3" || chat != "" && m.ChatID != chat || start > 0 && m.Timestamp < start || end > 0 && m.Timestamp >= end {
				continue
			}
			has := tokenize(m.Text)
			if slices.ContainsFunc(tokenize(query), func(w string) bool {
				return !slices.ContainsFunc(has, func(h string) bool { return strings.HasPrefix(h, w) })
			}) {
				continue
			}
			want = append(want, m.ID)
		}
		return want[:min(len(want), limit)], len(want) > limit
	}
	defer func(r, c, w int) { searchRare, searchCommon, searchWindow = r, c, w }(searchRare, searchCommon, searchWindow)
	for _, plan := range []struct {
		name                 string
		rare, common, window int
	}{
		{"as shipped", searchRare, searchCommon, searchWindow},
		{"rows", 1 << 30, 1 << 30, 1},
		{"sets", 0, 1 << 30, 1},
		{"newest", 0, 1, 1 << 30},
		{"newest, then sets", 0, 1, 40},
	} {
		searchRare, searchCommon, searchWindow = plan.rare, plan.common, plan.window
		for _, query := range []string{"t", "to", "tomorrow", "tom doc", "d", "doner", "zebra", "ze to", "a", "at zero d", "nothing", ""} {
			for _, chat := range []string{"", "chat1", "chat3"} {
				for _, span := range [][2]int64{{0, 0}, {1100, 1300}, {0, 1050}} {
					if query == "" && span[1] == 0 {
						continue // no question: no answer
					}
					hits, truncated, err := s.SearchRange(query, chat, span[0], span[1], false, 20)
					if err != nil {
						t.Fatal(err)
					}
					var got []string
					for _, h := range hits {
						got = append(got, h.Message.ID)
					}
					if want, cut := reading(query, chat, span[0], span[1], 20); !slices.Equal(got, want) || truncated != cut {
						t.Fatalf("%s: %q in %q %v: %v %t, want %v %t", plan.name, query, chat, span, got, truncated, want, cut)
					}
				}
			}
		}
	}
}
