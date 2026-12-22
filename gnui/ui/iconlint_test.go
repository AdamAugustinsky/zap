package ui_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"gonativeui/third_party/lucide"

	ztheme "zapfast/theme"
)

// TestOneIconFamily holds every icon to theme/icons.go, where they share one
// family and one set of sizes: outside the theme nothing makes an icon of its
// own, resizes one, or shows a menu item another symbol than the one the
// windows draw. A line that must says so with "icon:ok" and why.
func TestOneIconFamily(t *testing.T) {
	own := map[string]bool{
		"icon.Lucide": true, "icon.Spec": true, "icon.ClaudeCode": true, "icon.Codex": true,
		"rexui.ToolbarIcon": true, "rexui.ToolbarSymbol": true, "rexui.SidebarTileIcon": true,
		"rexui.SidebarTileSymbol": true, "rexui.SidebarIcons": true, "rexui.AddListGlyphs": true,
	}
	// the screens' helpers that take an icon's name first
	adders := map[string]bool{"add": true, "tool": true, "small": true, "folderIcon": true}
	files := 0
	err := filepath.WalkDir("..", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if n := d.Name(); n == "third_party" || path == filepath.Join("..", "theme") {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		files++
		set := token.NewFileSet()
		f, err := parser.ParseFile(set, path, nil, parser.ParseComments)
		if err != nil {
			return err
		}
		allowed := map[int]bool{}
		for _, g := range f.Comments {
			for _, c := range g.List {
				if strings.Contains(c.Text, "icon:ok") {
					allowed[set.Position(c.Pos()).Line] = true
				}
			}
		}
		bad := func(n ast.Node, why string) {
			if p := set.Position(n.Pos()); !allowed[p.Line] {
				t.Errorf("%s:%d: %s", path, p.Line, why)
			}
		}
		// A name on its way to the theme through a helper or a variable is
		// told by its look: Lucide's, and hyphenated, as no other string is.
		missing := func(e ast.Expr, guess bool) {
			s, ok := literal(e)
			if !ok || ztheme.Symbol(s) != "" {
				return
			}
			if _, known := lucide.Lookup(s); known && (!guess || strings.Contains(s, "-")) {
				bad(e, "no glyph for the icon "+s+": add it to theme/icons.go")
			}
		}
		ast.Inspect(f, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.CallExpr:
				name := qualified(n.Fun)
				if own[name] {
					bad(n, name+" makes an icon of its own: use a role of theme/icons.go (ToolIcon, RowIcon…)")
				}
				if sel, ok := n.Fun.(*ast.SelectorExpr); ok && (sel.Sel.Name == "Size" || sel.Sel.Name == "In") {
					if from, ok := sel.X.(*ast.CallExpr); ok && isRole(qualified(from.Fun)) {
						bad(n, "an icon resized: use the role of that size (theme/icons.go)")
					}
				}
				if (isRole(name) || adders[called(n.Fun)]) && len(n.Args) > 0 {
					missing(n.Args[0], false)
				}
			case *ast.BasicLit:
				missing(n, true)
			case *ast.CompositeLit:
				if name := qualified(n.Type); own[name] {
					bad(n, name+" makes an icon of its own: use a role of theme/icons.go (ToolIcon, RowIcon…)")
				}
				var symbol, drawn string
				for _, el := range n.Elts {
					kv, ok := el.(*ast.KeyValueExpr)
					if !ok {
						continue
					}
					if key, ok := kv.Key.(*ast.Ident); ok {
						switch s, _ := literal(kv.Value); key.Name {
						case "Symbol":
							symbol = s
						case "Icon":
							drawn = s
						}
					}
				}
				if symbol != "" && drawn != "" && ztheme.Symbol(drawn) != symbol {
					bad(n, "the menu shows "+symbol+" for "+drawn+", the windows "+strconv.Quote(ztheme.Symbol(drawn)))
				}
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if files < 100 {
		t.Fatalf("%d files read: the walk no longer finds the app", files)
	}
}

// isRole reports whether name is one of the theme's icon roles.
func isRole(name string) bool {
	return strings.HasPrefix(name, "ztheme.") && strings.HasSuffix(name, "Icon")
}

// qualified is "pkg.Name" of a selector, "" for anything else.
func qualified(e ast.Expr) string {
	if sel, ok := e.(*ast.SelectorExpr); ok {
		if pkg, ok := sel.X.(*ast.Ident); ok {
			return pkg.Name + "." + sel.Sel.Name
		}
	}
	return ""
}

// called is the last name of what a call calls.
func called(e ast.Expr) string {
	switch e := e.(type) {
	case *ast.Ident:
		return e.Name
	case *ast.SelectorExpr:
		return e.Sel.Name
	}
	return ""
}

func literal(e ast.Expr) (string, bool) {
	lit, ok := e.(*ast.BasicLit)
	if !ok || lit.Kind != token.STRING {
		return "", false
	}
	s, err := strconv.Unquote(lit.Value)
	return s, err == nil
}
