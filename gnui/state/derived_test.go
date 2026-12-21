package state

import (
	"os"
	"path/filepath"
	"testing"

	"zapfast/format"
)

// Transcripts and the text in pictures are kept beside the account's media
// and read back; failures are not kept.
func TestDerivedTextIsKeptBesideTheMedia(t *testing.T) {
	dir := t.TempDir()
	open := func() *Account {
		s := New()
		a := s.AddAccount("1", nil, nil)
		a.Model.CacheDir = []byte(filepath.Join(dir, "media") + string(filepath.Separator))
		return a
	}
	a := open()
	a.BeginDerive(true, []byte("c1"), []byte("v1"))
	a.FinishDerive(true, []byte("v1"), "bom dia", nil, nil)
	a.FinishDerive(true, []byte("v2"), "", nil, os.ErrPermission)
	a.BeginDerive(false, []byte("c1"), []byte("p1"))
	a.FinishDerive(false, []byte("p1"), "NOTA FISCAL\nTotal R$ 42", []TextLine{{Text: "NOTA FISCAL", X: 0.1, Y: 0.2, W: 0.5, H: 0.05}, {Text: "Total R$ 42"}}, nil)
	a.saveDerived(true)

	b := open()
	if tx, st := b.Transcript([]byte("v1")); st != DeriveDone || tx != "bom dia" {
		t.Fatalf("transcript read back: %q %d", tx, st)
	}
	if _, st := b.Transcript([]byte("v2")); st != DeriveNone {
		t.Error("a failure was kept")
	}
	d, ok := b.ImageText([]byte("p1"))
	if !ok || len(d.Lines) != 2 || d.Lines[0].X != 0.1 || d.Chat != "c1" {
		t.Fatalf("picture read back: %+v", d)
	}
	hits := b.SearchImageText(nil, format.AppendFold(nil, "total"), 10)
	if len(hits) != 1 || hits[0].Msg != "p1" || hits[0].Line != "Total R$ 42" {
		t.Errorf("search: %+v", hits)
	}
	if hits := b.SearchImageText(nil, format.AppendFold(nil, "boleto"), 10); len(hits) != 0 {
		t.Errorf("search found %+v", hits)
	}
}
