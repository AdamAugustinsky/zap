package main

import (
	"strings"
	"testing"

	"gonativeui/ui"
	"gonativeui/widget/widgettest"

	"zapfast/state"
)

// ⌘K finds a picture by the text read in it on this Mac.
func TestCommandKFindsPicturesByTheirText(t *testing.T) {
	r, _ := keyRig(t)
	a := r.s.Accounts[0]
	ch := a.Model.Chats.At(a.Model.Chats.Order()[0])
	a.BeginDerive(false, ch.ID(), []byte("PIC1"))
	a.FinishDerive(false, []byte("PIC1"), "Boleto Banco do Brasil\nVencimento 10/12", []state.TextLine{{Text: "Boleto Banco do Brasil"}, {Text: "Vencimento 10/12"}}, nil)
	r.Play(widgettest.Key('K', prim), widgettest.Idle(2), widgettest.Type("vencimento"), widgettest.Idle(3))
	found := false
	tr := r.Tree()
	var names []string
	for _, n := range tr.Nodes {
		if n.Role == ui.RoleListItem {
			names = append(names, string(tr.Text(n.Name)))
			if strings.Contains(string(tr.Text(n.Name)), "Vencimento 10/12") {
				found = true
			}
		}
	}
	if !found {
		t.Fatalf("⌘K did not list the picture by its text: %q", names)
	}
}
