package ui

import (
	"image"
	"image/color"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/ywxzm03/Miora/internal/app"
	"github.com/ywxzm03/Miora/internal/settings"
)

func TestFindBarKeywordMatchingNavigationAndReplaceAll(t *testing.T) {
	const source = "Permission is hereby granted to use this Software and software.\n\nLiteral a.*b should not match axxxb.\n\nMore software copies.\n"
	a, tt := openLiveReader(t, source)
	st := a.ActiveTab().Editor

	// Before Cmd+F is opened, Cmd+R does not summon find/replace and Enter still edits text normally.
	st.Select(0, 0)
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyR)
	tt.Frame()
	if st.FindOpen() || st.FindReplacing() {
		t.Fatal("Cmd+R should only open replace after Cmd+F opens find")
	}

	// Open find bar via Cmd+F.
	tt.Key(ui.Cmd, ui.KeyF)
	tt.Advance(220 * time.Millisecond)

	if !st.FindOpen() || st.FindReplacing() {
		t.Fatalf("after Cmd+F open=%v replacing=%v, want (true, false)", st.FindOpen(), st.FindReplacing())
	}
	for _, removed := range []string{".*", "Aa", "ab", "[ ]"} {
		if tt.HasExactText(removed) {
			t.Fatalf("find bar should stay keyword-only without %q toggle", removed)
		}
	}

	// Literal keyword search: regex metacharacters match literally, not as regex.
	tt.Type("a.*b")
	tt.Frame()
	if count, _ := st.FindMatches(); count != 1 {
		t.Fatalf("literal query a.*b matched %d times, want 1", count)
	}

	// Re-focus query via Cmd+F inside find bar, then search case-insensitively from start of doc.
	st.Select(0, 0)
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyF)
	tt.Frame()
	tt.Type("software")
	tt.Frame()
	count, cur := st.FindMatches()
	if count != 3 || cur != 0 {
		t.Fatalf("software matches = (%d, %d), want (3, 0)", count, cur)
	}
	if !tt.HasText("1/3") {
		t.Fatalf("find status missing 1/3, texts=%q", tt.Texts())
	}

	// Step forward with Enter and backward with Shift+Enter (including wrap-around).
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if _, cur = st.FindMatches(); cur != 1 {
		t.Fatalf("after Enter current match = %d, want 1", cur)
	}
	if !tt.HasText("2/3") {
		t.Fatalf("find status missing 2/3, texts=%q", tt.Texts())
	}
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if _, cur = st.FindMatches(); cur != 2 {
		t.Fatalf("after second Enter current match = %d, want 2", cur)
	}
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if _, cur = st.FindMatches(); cur != 0 {
		t.Fatalf("Enter did not wrap to 0, got %d", cur)
	}
	tt.Key(ui.Shift, ui.KeyEnter)
	tt.Frame()
	if _, cur = st.FindMatches(); cur != 2 {
		t.Fatalf("Shift+Enter did not wrap to 2, got %d", cur)
	}

	// Stepping while find is open must not pop up the formatting selection toolbar.
	tt.Advance(200 * time.Millisecond)
	if _, shown := tt.Find("加粗"); shown {
		t.Fatal("selection formatting toolbar appeared while stepping through find matches")
	}

	// After Cmd+F, Cmd+R reveals the second row and moves the caret directly into the replace input.
	tt.Key(ui.Cmd, ui.KeyR)
	tt.Frame()
	tt.Frame()
	if !st.FindReplacing() {
		t.Fatal("Cmd+R after Cmd+F did not open the replace row")
	}
	// Type directly without clicking the replace input to verify focus jumped to row 2.
	tt.Type("Miora")
	tt.Frame()
	if got := st.FindQuery().Text; got != "software" {
		t.Fatalf("typing after Cmd+R modified query = %q, want software (focus did not jump to replace input)", got)
	}

	// Enter / Shift+Enter still navigate matches while focus is in row 2.
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if _, cur = st.FindMatches(); cur != 0 {
		t.Fatalf("Enter in replace row current match = %d, want 0", cur)
	}

	// Cmd+Shift+; replaces the current match only.
	tt.Key(ui.Cmd|ui.Shift, ui.KeySemicolon)
	tt.Frame()
	wantAfterOne := "Permission is hereby granted to use this Miora and software.\n\nLiteral a.*b should not match axxxb.\n\nMore software copies.\n"
	if got := st.Buffer.String(); got != wantAfterOne {
		t.Fatalf("after Cmd+Shift+; = %q, want %q", got, wantAfterOne)
	}
	if count, _ := st.FindMatches(); count != 2 {
		t.Fatalf("remaining matches after single replace = %d, want 2", count)
	}

	// Cmd+Shift+' replaces all remaining matches.
	tt.Key(ui.Cmd|ui.Shift, ui.KeyQuote)
	tt.Frame()
	wantAll := "Permission is hereby granted to use this Miora and Miora.\n\nLiteral a.*b should not match axxxb.\n\nMore Miora copies.\n"
	if got := st.Buffer.String(); got != wantAll {
		t.Fatalf("after Cmd+Shift+' = %q, want %q", got, wantAll)
	}
	if count, _ := st.FindMatches(); count != 0 {
		t.Fatalf("remaining matches after replace all = %d, want 0", count)
	}
	if !tt.HasText("0/0") {
		t.Fatalf("expected 0/0 status after replace all, texts=%q", tt.Texts())
	}

	// Close find bar with Escape; Enter in the editor works normally again, and undo restores text.
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if st.FindOpen() {
		t.Fatal("Escape did not close find bar")
	}
	tt.Key(ui.Cmd, ui.KeyZ)
	tt.Frame()
	if got := st.Buffer.String(); got != wantAfterOne {
		t.Fatalf("first undo = %q, want %q", got, wantAfterOne)
	}
	tt.Key(ui.Cmd, ui.KeyZ)
	tt.Frame()
	if got := st.Buffer.String(); got != source {
		t.Fatalf("second undo = %q, want original", got)
	}

	// Enter and Shift+Enter insert newlines normally once the find bar is closed.
	st.Select(0, 0)
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	tt.Key(ui.Shift, ui.KeyEnter)
	tt.Frame()
	if got := st.Buffer.String(); !strings.HasPrefix(got, "\n\n") {
		t.Fatalf("Enter after closing find = %q, want two leading newlines", got)
	}
}

func TestFindMatchHighlightsLightAndDarkThemes(t *testing.T) {
	const source = "Permission is granted for Software and software.\n\n| Col | Val |\n| --- | --- |\n| soft | ware |\n"

	for _, tc := range []struct {
		name          string
		theme         string
		matchFill     color.RGBA
		matchBorder   color.RGBA
		currentFill   color.RGBA
		currentBorder color.RGBA
	}{
		{
			name:          "light",
			theme:         settings.ThemeLight,
			matchFill:     color.RGBA{R: 0xFD, G: 0xD4, B: 0x7E, A: 0xFF},
			currentFill:   color.RGBA{R: 0xA6, G: 0xD2, B: 0xFF, A: 0xFF},
			currentBorder: color.RGBA{R: 0x08, G: 0x08, B: 0x08, A: 0xFF},
		},
		{
			name:          "dark",
			theme:         settings.ThemeDark,
			matchFill:     color.RGBA{R: 0x4A, G: 0x3F, B: 0x1A, A: 0xFF},
			matchBorder:   color.RGBA{R: 0x78, G: 0x64, B: 0x26, A: 0xFF},
			currentFill:   color.RGBA{R: 0x23, G: 0x49, B: 0x7D, A: 0xFF},
			currentBorder: color.RGBA{R: 0xD4, G: 0xD4, B: 0xD4, A: 0xFF},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "find.md")
			if err := os.WriteFile(path, []byte(source), 0o644); err != nil {
				t.Fatal(err)
			}
			a := app.New(app.Config{OutlineDebounce: 5 * time.Millisecond})
			t.Cleanup(a.Shutdown)
			a.UpdateGeneralConfig(func(c *settings.GeneralConfig) { c.Theme = tc.theme })
			tt := ui.NewTester(NewView(a), 1160, 760)
			t.Cleanup(tt.Close)
			a.OpenFile(path)
			waitApp(t, tt, func() bool { return a.ActiveTab() != nil })
			tt.Advance(220 * time.Millisecond)

			st := a.ActiveTab().Editor
			st.Select(0, 0)
			tt.Frame()
			tt.Key(ui.Cmd, ui.KeyF)
			tt.Advance(220 * time.Millisecond)
			tt.Type("soft")
			tt.Frame()

			if count, cur := st.FindMatches(); count != 3 || cur != 0 {
				t.Fatalf("soft matches = (%d, %d), want (3, 0)", count, cur)
			}

			field, ok := tt.AccessByRole(ui.RoleTextField, "")
			if !ok {
				t.Fatal("editor is missing")
			}
			img := tt.Image()
			firstIdx := strings.Index(source, "Software")
			secondIdx := strings.Index(source, "software")

			curBox := editorRangeRect(t, st, field.Bounds, firstIdx, firstIdx+len("soft"))
			otherBox := editorRangeRect(t, st, field.Bounds, secondIdx, secondIdx+len("soft"))

			if !rectHasColor(img, curBox, tc.currentFill) {
				t.Fatalf("%s current match rect %+v missing fill %v", tc.name, curBox, tc.currentFill)
			}
			if !rectHasColor(img, expandRect(curBox, 2), tc.currentBorder) {
				t.Fatalf("%s current match rect %+v missing border %v", tc.name, curBox, tc.currentBorder)
			}
			if !rectHasColor(img, otherBox, tc.matchFill) {
				t.Fatalf("%s other match rect %+v missing fill %v", tc.name, otherBox, tc.matchFill)
			}
			if tc.matchBorder.A > 0 && !rectHasColor(img, expandRect(otherBox, 2), tc.matchBorder) {
				t.Fatalf("%s other match rect %+v missing border %v", tc.name, otherBox, tc.matchBorder)
			}

			// Table cell match highlights tightly around the matched word instead of bleeding across the whole column.
			cellIdx := strings.Index(source, "| soft |") + len("| ")
			cellBox := editorRangeRect(t, st, field.Bounds, cellIdx, cellIdx+len("soft"))
			if !rectHasColor(img, cellBox, tc.matchFill) {
				t.Fatalf("%s table cell match rect %+v missing fill %v", tc.name, cellBox, tc.matchFill)
			}
			farRight := image.Rect(cellBox.Max.X+80, cellBox.Min.Y, cellBox.Max.X+120, cellBox.Max.Y)
			if rectHasColor(img, farRight, tc.matchFill) {
				t.Fatalf("%s table cell match highlight bled past word into %+v", tc.name, farRight)
			}
		})
	}
}

func TestFindBarReplaceRowExpandsSmoothlyWithoutChangingWidth(t *testing.T) {
	a, tt := openLiveReader(t, "Permission is granted for software and software.\n")
	st := a.ActiveTab().Editor
	st.Select(0, 0)
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyF)
	tt.Advance(300 * time.Millisecond)
	tt.Type("soft")
	tt.Frame()

	bar, ok := tt.Find("Find")
	if !ok {
		t.Fatal("find bar is missing")
	}
	query, ok := tt.Find("查找")
	if !ok {
		t.Fatal("query input is missing")
	}

	tt.Key(ui.Cmd, ui.KeyR)
	tt.Frame()
	tt.Advance(60 * time.Millisecond)
	moving, ok := tt.Find("Find")
	if !ok {
		t.Fatal("find bar disappeared during replace expansion")
	}
	if moving.H <= bar.H+2 || moving.H >= bar.H+36 {
		t.Fatalf("replace row bar height = %g during expansion, want between %g and %g", moving.H, bar.H, bar.H+36)
	}
	if moving.X != bar.X || moving.W != bar.W {
		t.Fatalf("bar width changed during expansion: %+v -> %+v", bar, moving)
	}
	if after, ok := tt.Find("查找"); !ok || after.X != query.X || after.W != query.W {
		t.Fatalf("first row changed during expansion: %+v -> %+v", query, after)
	}

	tt.Advance(300 * time.Millisecond)
	expanded, ok := tt.Find("Find")
	if !ok {
		t.Fatal("find bar missing after expansion")
	}
	if expanded.H != bar.H+36 {
		t.Fatalf("expanded bar height = %g, want %g", expanded.H, bar.H+36)
	}
	if expanded.X != bar.X || expanded.W != bar.W {
		t.Fatalf("expanded bar width = %+v, want width %g at X %g", expanded, bar.W, bar.X)
	}

	tt.Key(ui.Cmd, ui.KeyR)
	tt.Advance(300 * time.Millisecond)
	if st.FindReplacing() || !st.FindOpen() {
		t.Fatal("second Cmd+R must close only the replace row")
	}
	tt.Type("no match")
	if st.FindQuery().Text != "no match" || !tt.HasExactText("0/0") {
		t.Fatal("collapsing the replace row did not return focus to the query")
	}
}

func TestFindBarShowsTextCursorOnlyInInputs(t *testing.T) {
	_, tt := openLiveReader(t, "software\n")
	tt.Key(ui.Cmd, ui.KeyF)
	tt.Type("missing")
	tt.Key(ui.Cmd, ui.KeyR)
	tt.Advance(300 * time.Millisecond)
	bar, ok := tt.Find("Find")
	if !ok {
		t.Fatal("find bar is missing")
	}
	tt.MoveTo(ui.Point{X: bar.X + 3, Y: bar.Y + 3})
	if got := tt.Cursor(); got != s.CursorDefault {
		t.Errorf("find bar background cursor = %v, want arrow", got)
	}
	for _, target := range []struct {
		label string
		shape s.CursorShape
	}{
		{"查找", s.CursorText},
		{"替换为", s.CursorText},
		{"0/0", s.CursorDefault},
		{"关闭查找", s.CursorDefault},
		{"全部替换", s.CursorDefault},
	} {
		bounds, ok := tt.Find(target.label)
		if !ok {
			t.Errorf("%q is missing", target.label)
			continue
		}
		tt.MoveTo(bounds.Center())
		if got := tt.Cursor(); got != target.shape {
			t.Errorf("cursor over %q = %v, want %v", target.label, got, target.shape)
		}
	}
}

func editorRangeRect(t *testing.T, st interface {
	Rect(int) (ui.Rect, bool)
}, field ui.Rect, start, end int) image.Rectangle {
	t.Helper()
	a, okA := st.Rect(start)
	b, okB := st.Rect(end)
	if !okA || !okB {
		t.Fatalf("editor range [%d, %d) has no layout", start, end)
	}
	return image.Rect(
		int(field.X+a.X),
		int(field.Y+a.Y),
		int(field.X+b.X),
		int(field.Y+a.Y+a.H),
	)
}

func expandRect(r image.Rectangle, pad int) image.Rectangle {
	return image.Rect(r.Min.X-pad, r.Min.Y-pad, r.Max.X+pad, r.Max.Y+pad)
}

func rectHasColor(img *image.RGBA, r image.Rectangle, want color.RGBA) bool {
	b := r.Intersect(img.Bounds())
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			got := img.RGBAAt(x, y)
			if colorClose(got, want, 6) {
				return true
			}
		}
	}
	return false
}

func colorClose(a, b color.RGBA, tol int) bool {
	diff := func(x, y uint8) int {
		if x > y {
			return int(x - y)
		}
		return int(y - x)
	}
	return diff(a.R, b.R) <= tol && diff(a.G, b.G) <= tol && diff(a.B, b.B) <= tol
}
