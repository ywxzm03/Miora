package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"mdx/internal/app"
)

func TestPreviewMountsOnlyBlocksNearViewport(t *testing.T) {
	path := filepath.Join(t.TempDir(), "virtual.md")
	var source strings.Builder
	for i := range 5000 {
		fmt.Fprintf(&source, "## Section %04d\n\nParagraph %04d stays selectable.\n\n", i, i)
	}
	if err := os.WriteFile(path, []byte(source.String()), 0o644); err != nil {
		t.Fatal(err)
	}

	a := app.New(app.Config{OutlineDebounce: 5 * time.Millisecond})
	t.Cleanup(a.Shutdown)
	tt := ui.NewTester(NewView(a), 1160, 760)
	t.Cleanup(tt.Close)
	a.OpenFile(path)
	waitApp(t, tt, func() bool {
		tab := a.ActiveTab()
		return tab != nil && len(tab.Outline.Peek().Items) == 5000
	})
	a.ToggleViewMode()
	tt.Frame()

	if texts := len(tt.Texts()); texts >= 1000 {
		t.Fatalf("preview mounted %d text elements for 5000 sections", texts)
	}
}

func TestPreviewMountsOnlyNearbyBlocksInDenseSmallFile(t *testing.T) {
	a, tt := openDensePreviewFixture(t)
	a.ToggleViewMode()
	tt.Frame()
	if texts := len(tt.Texts()); texts >= 500 {
		t.Errorf("preview mounted %d text elements for 2000 short paragraphs", texts)
	}
	if _, ok := tt.Find("Paragraph 0000."); !ok {
		t.Fatal("first paragraph is missing")
	}
	tt.Scroll(ui.Point{X: 700, Y: 400}, 0, 900)
	if texts := len(tt.Texts()); texts >= 500 {
		t.Errorf("preview retained %d text elements after scrolling", texts)
	}
}

func BenchmarkDensePreviewScroll(b *testing.B) {
	a, tt := openDensePreviewFixture(b)
	a.ToggleViewMode()
	tt.Frame()
	point := ui.Point{X: 700, Y: 400}
	first, ok := tt.Find("Paragraph 0000.")
	if !ok {
		b.Fatal("first paragraph is missing")
	}
	tt.Scroll(point, 0, 3200)
	if item, ok := tt.Find("Paragraph 0000."); ok && item.Y >= first.Y {
		b.Fatal("preview did not scroll")
	}
	var samples [512]time.Duration
	var n int
	for b.Loop() {
		dy := float32(72)
		if n/10%2 != 0 {
			dy = -dy
		}
		start := time.Now()
		tt.Scroll(point, 0, dy)
		samples[n%len(samples)] = time.Since(start)
		n++
	}
	b.ReportMetric(historyP95(samples[:min(n, len(samples))]), "scroll-p95-ns")
}

func BenchmarkDensePreviewMount(b *testing.B) {
	a, tt := openDensePreviewFixture(b)
	for b.Loop() {
		a.ToggleViewMode()
		tt.Frame()
		b.StopTimer()
		a.ToggleViewMode()
		tt.Frame()
		b.StartTimer()
	}
}

func openDensePreviewFixture(t testing.TB) (*app.App, *ui.Tester) {
	t.Helper()
	var source strings.Builder
	for i := range 2000 {
		fmt.Fprintf(&source, "Paragraph %04d.\n\n", i)
	}
	path := filepath.Join(t.TempDir(), "dense.md")
	if err := os.WriteFile(path, []byte(source.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	a := app.New(app.Config{})
	t.Cleanup(a.Shutdown)
	tt := ui.NewTester(NewView(a), 1160, 760)
	t.Cleanup(tt.Close)
	a.OpenFile(path)
	for deadline := time.Now().Add(5 * time.Second); a.ActiveTab() == nil; {
		if time.Now().After(deadline) {
			t.Fatal("document did not open")
		}
		tt.Frame()
		time.Sleep(time.Millisecond)
	}
	return a, tt
}

func TestPreviewSelectAllCopiesWholeDocument(t *testing.T) {
	path := filepath.Join(t.TempDir(), "copy.md")
	var source strings.Builder
	for i := range 3000 {
		fmt.Fprintf(&source, "## Section %03d\n\nParagraph %03d stays selectable.\n\n", i, i)
	}
	source.WriteString("final marker 2999")
	if err := os.WriteFile(path, []byte(source.String()), 0o644); err != nil {
		t.Fatal(err)
	}

	a := app.New(app.Config{OutlineDebounce: 5 * time.Millisecond})
	t.Cleanup(a.Shutdown)
	tt := ui.NewTester(NewView(a), 1160, 760)
	t.Cleanup(tt.Close)
	a.OpenFile(path)
	waitApp(t, tt, func() bool {
		tab := a.ActiveTab()
		return tab != nil && len(tab.Outline.Peek().Items) == 3000
	})
	a.ToggleViewMode()
	waitApp(t, tt, func() bool {
		heading, ok := tt.AccessByRole(ui.RoleHeading, "Section 000")
		return ok && !heading.Offscreen
	})
	first, ok := tt.Find("Section 000")
	if !ok {
		t.Fatal("first heading is not visible")
	}
	tt.ClickAt(ui.Point{X: first.X + 8, Y: first.Y + first.H/2})

	if !tt.Command("selectAll") || !tt.Command("copy") {
		t.Fatal("preview did not take select all and copy")
	}
	if got := tt.Clipboard(); !strings.Contains(got, "Section 000") || !strings.Contains(got, "final marker 2999") {
		t.Fatalf("copied %d bytes without the whole document", len(got))
	}
}

func TestVirtualPreviewOutlineTracksAndJumps(t *testing.T) {
	for _, sections := range []int{1000, 3000} {
		t.Run(fmt.Sprint(sections), func(t *testing.T) {
			testVirtualPreviewOutlineTracksAndJumps(t, sections)
		})
	}
}

func testVirtualPreviewOutlineTracksAndJumps(t *testing.T, sections int) {
	t.Helper()
	last := fmt.Sprintf("Section %04d", sections-1)
	path := filepath.Join(t.TempDir(), "outline.md")
	var source strings.Builder
	for i := range sections {
		fmt.Fprintf(&source, "## Section %04d\n\nParagraph %04d stays readable.\n\n", i, i)
	}
	if err := os.WriteFile(path, []byte(source.String()), 0o644); err != nil {
		t.Fatal(err)
	}

	a := app.New(app.Config{OutlineDebounce: 5 * time.Millisecond})
	t.Cleanup(a.Shutdown)
	tt := ui.NewTester(NewView(a), 1160, 760)
	t.Cleanup(tt.Close)
	a.OpenFile(path)
	waitApp(t, tt, func() bool {
		tab := a.ActiveTab()
		return tab != nil && len(tab.Outline.Peek().Items) == sections
	})
	a.ToggleSidebarMode()
	tt.Frame()
	a.ToggleViewMode()
	waitApp(t, tt, func() bool {
		heading, ok := tt.AccessByRole(ui.RoleHeading, "Section 0000")
		return ok && !heading.Offscreen
	})

	a.SetSearchQuery(last)
	tt.Frame()
	if err := tt.Click(last); err != nil {
		t.Fatal(err)
	}
	for range 30 {
		tt.Advance(16 * time.Millisecond)
		tt.Frame()
		heading, found := tt.AccessByRole(ui.RoleHeading, last)
		if found && !heading.Offscreen && a.ActiveTab().ActiveHeading.Peek() == sections-1 {
			break
		}
	}
	heading, ok := tt.AccessByRole(ui.RoleHeading, last)
	if !ok || heading.Offscreen {
		var headings []string
		for _, info := range tt.AccessAll() {
			if info.Role == ui.RoleHeading {
				headings = append(headings, info.Name)
			}
		}
		t.Fatalf("last heading is not visible after outline jump: %+v, found=%v, scroll=%v/%v, headings=%v", heading.Bounds, ok, a.ActiveTab().PreviewScroll.Y(), a.ActiveTab().PreviewScroll.MaxY(), headings)
	}
	if got := a.ActiveTab().ActiveHeading.Peek(); got != sections-1 {
		t.Fatalf("active heading after jump = %d, want %d", got, sections-1)
	}

	tt.Scroll(ui.Point{X: 700, Y: 400}, 0, -1_000_000)
	for range 30 {
		tt.Advance(16 * time.Millisecond)
		tt.Frame()
		if a.ActiveTab().ActiveHeading.Peek() == 0 {
			break
		}
	}
	if got := a.ActiveTab().ActiveHeading.Peek(); got != 0 {
		tab := a.ActiveTab()
		t.Fatalf("active heading at top = %d, want 0 (scroll %v/%v, animated=%v)", got, tab.PreviewScroll.Y(), tab.PreviewScroll.MaxY(), tab.PreviewScroll.Scrolling())
	}
}

func TestVirtualPreviewBoundsSingleLongList(t *testing.T) {
	path := filepath.Join(t.TempDir(), "list.md")
	var source strings.Builder
	source.WriteString("# Long list\n\n")
	for i := range 5000 {
		fmt.Fprintf(&source, "- Item %04d has enough text to form a measured row.\n", i)
	}
	if err := os.WriteFile(path, []byte(source.String()), 0o644); err != nil {
		t.Fatal(err)
	}

	a := app.New(app.Config{})
	t.Cleanup(a.Shutdown)
	tt := ui.NewTester(NewView(a), 1160, 760)
	t.Cleanup(tt.Close)
	a.OpenFile(path)
	waitApp(t, tt, func() bool { return a.ActiveTab() != nil })
	a.ToggleViewMode()
	waitApp(t, tt, func() bool {
		item, ok := tt.Find("Item 0000 has enough text to form a measured row.")
		return ok && item.H > 0
	})

	if texts := len(tt.Texts()); texts >= 1000 {
		t.Fatalf("preview mounted %d text elements for one 5000-item list", texts)
	}

	for range 20 {
		tt.Scroll(ui.Point{X: 700, Y: 400}, 0, 100_000)
		tt.Advance(16 * time.Millisecond)
		tt.Frame()
		if item, ok := tt.Find("Item 4999 has enough text to form a measured row."); ok && !item.Empty() {
			return
		}
	}
	t.Fatal("last item did not become visible after scrolling the long list")
}

func TestVirtualPreviewKeepsFootnotesReachable(t *testing.T) {
	path := filepath.Join(t.TempDir(), "footnotes.md")
	source := "# Footnotes\n\nA long document with a note[^long].\n\n" +
		strings.Repeat("Body paragraph for scrolling.\n\n", 5000) +
		"[^long]: Footnote remains reachable.\n"
	if err := os.WriteFile(path, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}

	a := app.New(app.Config{})
	t.Cleanup(a.Shutdown)
	tt := ui.NewTester(NewView(a), 1160, 760)
	t.Cleanup(tt.Close)
	a.OpenFile(path)
	waitApp(t, tt, func() bool { return a.ActiveTab() != nil })
	a.ToggleViewMode()
	waitApp(t, tt, func() bool {
		heading, ok := tt.AccessByRole(ui.RoleHeading, "Footnotes")
		return ok && !heading.Offscreen
	})
	if note, ok := tt.Find("Footnote remains reachable."); ok && note.H > 0 && !note.Empty() {
		t.Fatalf("footnote is pinned above the document end: %+v", note)
	}

	for range 20 {
		tt.Scroll(ui.Point{X: 700, Y: 400}, 0, 100_000)
		tt.Advance(16 * time.Millisecond)
		tt.Frame()
		if note, ok := tt.Find("Footnote remains reachable."); ok && note.H > 0 {
			return
		}
	}
	t.Fatal("footnote did not become visible after scrolling to the end")
}

func TestVirtualPreviewDragSelectionCopiesAcrossBlocks(t *testing.T) {
	source := "# Drag selection\n\n" +
		"Alpha selection starts here.\n\n" +
		"Beta selection ends here.\n\n" +
		strings.Repeat("Body paragraph keeps the document above the virtualization threshold.\n\n", 3000)
	_, tt := openPreviewFixture(t, t.TempDir(), source, 1160, 760)
	waitApp(t, tt, func() bool {
		alpha, alphaOK := tt.Find("Alpha selection starts here.")
		beta, betaOK := tt.Find("Beta selection ends here.")
		return alphaOK && betaOK && alpha.H > 0 && beta.H > 0
	})
	alpha, _ := tt.Find("Alpha selection starts here.")
	beta, _ := tt.Find("Beta selection ends here.")
	tt.Drag(
		ui.Point{X: alpha.X + 2, Y: alpha.Y + alpha.H/2},
		ui.Point{X: beta.X + beta.W - 2, Y: beta.Y + beta.H/2},
	)
	if !tt.Command("copy") {
		t.Fatal("virtual preview did not copy the drag selection")
	}
	got := tt.Clipboard()
	if !strings.Contains(got, "Alpha selection starts here.") || !strings.Contains(got, "Beta selection ends here.") {
		t.Fatalf("drag selection copied %q", got)
	}
}

func TestVirtualPreviewDragSelectionScrollsPastMountedRows(t *testing.T) {
	var source strings.Builder
	source.WriteString("# Drag scroll\n\n")
	for i := range 2000 {
		fmt.Fprintf(&source, "Paragraph %04d remains selectable while the virtual list moves.\n\n", i)
	}
	a, tt := openPreviewFixture(t, t.TempDir(), source.String(), 1160, 760)
	waitApp(t, tt, func() bool {
		first, ok := tt.Find("Paragraph 0000 remains selectable while the virtual list moves.")
		return ok && first.H > 0
	})
	first, _ := tt.Find("Paragraph 0000 remains selectable while the virtual list moves.")
	tt.PressButton(ui.Point{X: first.X + 2, Y: first.Y + first.H/2}, 0, 1)
	tt.MoveTo(ui.Point{X: 700, Y: 740})
	tt.Advance(4 * time.Second)
	if y := a.ActiveTab().PreviewScroll.Y(); y <= 760 {
		t.Fatalf("drag selection scrolled %v DIPs, want more than one viewport", y)
	}
	tt.ReleaseButton(ui.Point{X: 700, Y: 740}, 0)
	if !tt.Command("copy") {
		t.Fatal("virtual preview did not copy the drag selection after scrolling")
	}
	got := tt.Clipboard()
	if !strings.Contains(got, "Paragraph 0000 remains selectable") ||
		!strings.Contains(got, "Paragraph 0042 remains selectable") {
		t.Fatalf("drag selection after scrolling copied %q", got)
	}
}

func TestVirtualPreviewModeSwitchRestoresOutlinePosition(t *testing.T) {
	path := filepath.Join(t.TempDir(), "mode-switch.md")
	var source strings.Builder
	for i := range 3000 {
		fmt.Fprintf(&source, "## Section %04d\n\nParagraph %04d stays readable.\n\n", i, i)
	}
	if err := os.WriteFile(path, []byte(source.String()), 0o644); err != nil {
		t.Fatal(err)
	}

	a := app.New(app.Config{OutlineDebounce: 5 * time.Millisecond})
	t.Cleanup(a.Shutdown)
	tt := ui.NewTester(NewView(a), 1160, 760)
	t.Cleanup(tt.Close)
	a.OpenFile(path)
	waitApp(t, tt, func() bool {
		tab := a.ActiveTab()
		return tab != nil && len(tab.Outline.Peek().Items) == 3000
	})
	tab := a.ActiveTab()
	a.ToggleSidebarMode()
	tt.Frame()
	a.ToggleViewMode()
	waitApp(t, tt, func() bool {
		heading, ok := tt.AccessByRole(ui.RoleHeading, "Section 0000")
		return ok && !heading.Offscreen
	})

	a.SetSearchQuery("Section 2999")
	tt.Frame()
	if err := tt.Click("Section 2999"); err != nil {
		t.Fatal(err)
	}
	for range 30 {
		tt.Advance(16 * time.Millisecond)
		tt.Frame()
		if tab.ActiveHeading.Peek() == 2999 {
			break
		}
	}
	if got := tab.ActiveHeading.Peek(); got != 2999 {
		t.Fatalf("active heading before mode switch = %d, want 2999", got)
	}

	a.ToggleViewMode()
	tt.Frame()
	wantLine := tab.Outline.Peek().Items[2999].SourceLine - 1
	if got := tab.Editor.CursorPos().Line; got != wantLine {
		t.Fatalf("editor line after mode switch = %d, want %d", got, wantLine)
	}
	a.ToggleViewMode()
	tt.Frame()
	a.ToggleViewMode()
	tt.Frame()
	for range 30 {
		tt.Advance(16 * time.Millisecond)
		tt.Frame()
		heading, ok := tt.AccessByRole(ui.RoleHeading, "Section 2999")
		if ok && !heading.Offscreen && tab.ActiveHeading.Peek() == 2999 {
			break
		}
	}
	heading, ok := tt.AccessByRole(ui.RoleHeading, "Section 2999")
	if !ok || heading.Offscreen {
		t.Fatalf("selected heading did not return after preview switch: %+v, found=%v, active=%d, epoch=%d, scroll=%v/%v",
			heading.Bounds, ok, tab.ActiveHeading.Peek(), tab.PreviewEpoch.Peek(), tab.PreviewScroll.Y(), tab.PreviewScroll.MaxY())
	}
	if got := tab.ActiveHeading.Peek(); got != 2999 {
		t.Fatalf("active heading after preview switch = %d, want 2999", got)
	}
}

func TestVirtualPreviewKeepsRichBlocks(t *testing.T) {
	dir := t.TempDir()
	svg := []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="180" height="60"><rect width="180" height="60" rx="8" fill="#3568b8"/></svg>`)
	if err := os.WriteFile(filepath.Join(dir, "virtual.svg"), svg, 0o644); err != nil {
		t.Fatal(err)
	}
	source := `---
title: virtual rich blocks
---

# Rich virtual preview

![Virtual local image](virtual.svg)

~~~mermaid
flowchart LR
  A[Virtual] --> B[Preview]
~~~

$$
\frac{1}{\sqrt{2\pi}} e^{-x^2/2}
$$

<details>
<summary>Virtual details</summary>

Hidden details body.

</details>

<table>
<tr><th>Virtual header</th><th>Value</th></tr>
<tr><td>Virtual cell</td><td>42</td></tr>
</table>

| GFM header | Value |
| --- | --- |
| GFM cell | 24 |

` + strings.Repeat("Virtualization padding paragraph.\n\n", 5000)

	_, tt := openPreviewFixture(t, dir, source, 1160, 1800)
	waitApp(t, tt, func() bool {
		image, imageOK := tt.AccessByRole(ui.RoleImage, "Virtual local image")
		mermaid, mermaidOK := tt.AccessByRole(ui.RoleImage, "Mermaid 图表")
		math, mathOK := tt.AccessByRole(ui.RoleImage, "数学公式")
		return imageOK && image.Bounds.W > 0 && mermaidOK && mermaid.Bounds.H > 0 && mathOK && math.Bounds.H > 0
	})
	if err := tt.Click("Virtual details"); err != nil {
		t.Fatal(err)
	}
	assertPreviewText(t, tt, []string{"Hidden details body.", "Virtual cell", "GFM cell"}, nil)
	assertNoReactiveIssues(t, tt)
}
