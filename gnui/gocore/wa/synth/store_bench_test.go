package synth

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"zapfast/gocore/store"
	"zapfast/gocore/store/sqlite"
	"zapfast/internal/procinfo"
)

// The archive's costs on a synthetic account: a small one made for the run,
// or the one in $ZAP_SYNTHETIC (as cmd/zapfast's -synthetic made it), which
// is only read.
func openBench(b *testing.B) (*store.Archive, Shape) {
	b.Helper()
	if _, err := sqlite.Load(); err != nil {
		b.Skip(err)
	}
	dir := os.Getenv("ZAP_SYNTHETIC")
	if dir == "" {
		dir = filepath.Join(b.TempDir(), "account")
		if err := Generate(dir, Shape{Seed: 1, Chats: 60, Contacts: 40, Long: 1500, Messages: 1500, Avatars: 1}, b.Logf); err != nil {
			b.Fatal(err)
		}
	}
	s, err := Load(dir)
	if err != nil {
		b.Fatal(err)
	}
	key, _ := Keys{}.Get("")
	a, err := store.OpenArchive(filepath.Join(StateDir(dir), "accounts", "1", store.ArchiveFile), key)
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(func() { a.Close() })
	return a, s
}

func BenchmarkPage(b *testing.B) {
	a, _ := openBench(b)
	id := Chat(0).String()
	page := func(b *testing.B, before string) {
		b.ReportAllocs()
		for b.Loop() {
			if m, _, err := a.Messages(id, before, 60); err != nil || len(m) != 60 {
				b.Fatal(len(m), err)
			}
		}
	}
	b.Run("newest", func(b *testing.B) { page(b, "") })
	b.Run("oldest", func(b *testing.B) {
		// The page before the chat's last full one.
		var before, last string
		for more := true; more; {
			var m []store.Message
			var err error
			if m, more, err = a.Messages(id, last, 60); err != nil {
				b.Fatal(err)
			}
			if more {
				before, last = last, m[0].ID
			}
		}
		page(b, before)
	})
}

// BenchmarkNewest reads the newest message of each chat, as listing the
// chats does.
func BenchmarkNewest(b *testing.B) {
	a, s := openBench(b)
	b.ReportAllocs()
	i := 0
	for b.Loop() {
		if m, _, err := a.Messages(Chat(i%s.Chats).String(), "", 1); err != nil || len(m) != 1 {
			b.Fatal(len(m), err)
		}
		i++
	}
}

func BenchmarkSearch(b *testing.B) {
	a, _ := openBench(b)
	for _, q := range []string{"t", "tom", "tomorrow", "document dinner", "nothing"} {
		b.Run(q, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				if _, err := a.Search(q, "", 50); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func BenchmarkOfKind(b *testing.B) {
	a, _ := openBench(b)
	b.ReportAllocs()
	for b.Loop() {
		if _, err := a.OfKind("unsupported", 0); err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkSave files messages in batches of 128, as a history sync does.
func BenchmarkSave(b *testing.B) {
	if _, err := sqlite.Load(); err != nil {
		b.Skip(err)
	}
	key, _ := Keys{}.Get("")
	a, err := store.OpenArchive(filepath.Join(b.TempDir(), "a.db"), key)
	if err != nil {
		b.Fatal(err)
	}
	defer a.Close()
	n := 0
	b.ReportAllocs()
	u0, _ := procinfo.Read()
	for b.Loop() {
		batch := make([]store.Message, 128)
		for i := range batch {
			batch[i] = store.Message{ID: fmt.Sprintf("3A%030X", n*7919), ChatID: Chat(n / 640 % 16).String(), Sender: Chat(n / 640 % 16).String(), Timestamp: int64(1_700_000_000 + n), Order: int64(n + 1), Kind: "text", Text: Text(n), Raw: make([]byte, 160)}
			n++
		}
		if err := a.SaveMessages(batch); err != nil {
			b.Fatal(err)
		}
	}
	// The disk's fsyncs are most of the time; the work is steadier.
	u1, _ := procinfo.Read()
	b.ReportMetric(float64(u1.CPUNs-u0.CPUNs)/1000/float64(n), "cpu-µs/msg")
	b.ReportMetric(float64(u1.Instructions-u0.Instructions)/float64(n), "instr/msg")
}
