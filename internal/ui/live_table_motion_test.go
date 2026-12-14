package ui

import (
	"image"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestLiveReaderTableRowMotion(t *testing.T) {
	const source = "| A | B |\n| --- | --- |\n| C | D |\n| E | F |\n\nFollowing text"
	for _, test := range []struct {
		item    string
		grow    bool
		reduced bool
	}{
		{item: "向下增加一行", grow: true},
		{item: "删除当前行"},
		{item: "删除表格"},
		{item: "向下增加一行", grow: true, reduced: true},
	} {
		t.Run(test.item, func(t *testing.T) {
			a, tt := openLiveReader(t, source)
			tt.SetReduceMotion(test.reduced)
			st := a.ActiveTab().Editor
			textY := func() float32 {
				at := strings.Index(st.Buffer.String(), "Following text")
				rect, ok := st.Rect(at)
				if at < 0 || !ok {
					t.Fatal("text following the table has no layout")
				}
				return rect.Y
			}
			before := textY()
			openLiveTableMotionMenu(t, tt, 3)
			if err := tt.Click(test.item); err != nil {
				t.Fatal(err)
			}
			start := textY()
			tt.Advance(55 * time.Millisecond)
			middle := textY()
			previous, largestStep := middle, max(abs(start-before), abs(middle-start))
			for frame := 0; frame < 12; frame++ {
				tt.Advance(16 * time.Millisecond)
				current := textY()
				largestStep = max(largestStep, abs(current-previous))
				previous = current
			}
			tt.Advance(400 * time.Millisecond)
			end := textY()
			if test.grow && end <= before+20 || !test.grow && end >= before-20 {
				t.Fatalf("row operation did not change table size: before %.1f, end %.1f", before, end)
			}
			if test.reduced {
				if start != end || middle != end {
					t.Fatalf("reduced motion moved through %.1f, %.1f, %.1f", start, middle, end)
				}
			} else {
				assertLiveTableIntermediate(t, before, start, middle, end)
				if max(largestStep, abs(end-previous)) >= abs(end-before)*0.7 {
					t.Fatalf("text below the table jumped %.1f px during a %.1f px transition", max(largestStep, abs(end-previous)), abs(end-before))
				}
			}
		})
	}
}

func TestLiveReaderTableMotionClosesMenuWithoutBlankPanel(t *testing.T) {
	const source = "Before\n\n| A | B |\n| --- | --- |\n| C | D |"
	_, tt := openLiveReader(t, source)
	before := tt.Image()
	openLiveTableMotionMenu(t, tt, 3)
	menu, ok := tt.AccessByRole(ui.RoleMenu, "")
	if !ok {
		t.Fatal("table menu is missing")
	}
	x, y := int(menu.Bounds.Center().X), int(menu.Bounds.Y+menu.Bounds.H)
	if err := tt.Click("向下增加一行"); err != nil {
		t.Fatal(err)
	}
	if got, want := tt.Image().RGBAAt(x, y), before.RGBAAt(x, y); got != want {
		t.Fatalf("closed menu still paints over the editor: got %v, want %v", got, want)
	}
}

func TestLiveReaderTableMotionAllowsImmediateTyping(t *testing.T) {
	const source = "Before\n\n| A | B |\n| --- | --- |\n| C | D |"
	a, tt := openLiveReader(t, source)
	st := a.ActiveTab().Editor
	openLiveTableMotionMenu(t, tt, 3)
	if err := tt.Click("向下增加一行"); err != nil {
		t.Fatal(err)
	}
	tt.Type("Text")
	tt.Advance(400 * time.Millisecond)
	if got, want := st.Buffer.String(), source+"\n| |Text |"; got != want {
		t.Fatalf("typing during row motion produced %q, want %q", got, want)
	}
}

func TestLiveReaderTableColumnAndAlignmentMotion(t *testing.T) {
	const source = "Before\n\n| A | B | C |\n| --- | ---: | --- |\n| x | TEXT | y |\n| d | f | g |"
	for _, item := range []string{"向左增加一列", "删除当前列", "居中对齐"} {
		t.Run(item, func(t *testing.T) {
			_, tt := openLiveReader(t, source)
			cells := liveTableCells(tt)
			if len(cells) < 5 {
				t.Fatal("table cells are missing")
			}
			row := cells[4].Bounds
			measure := func(frame *image.RGBA) float32 {
				if item == "居中对齐" {
					return liveMotionInkX(frame, row)
				}
				return liveMotionFirstBorderX(frame, int(cells[3].Bounds.X)+4, int(row.Y+row.H)-5)
			}
			before := measure(tt.Image())
			openLiveTableMotionMenu(t, tt, 4)
			if item == "居中对齐" {
				if err := tt.Hover("列对齐方式"); err != nil {
					t.Fatal(err)
				}
				tt.Advance(500 * time.Millisecond)
			}
			if err := tt.Click(item); err != nil {
				t.Fatal(err)
			}
			start := measure(tt.Image())
			tt.Advance(55 * time.Millisecond)
			middle := measure(tt.Image())
			tt.Advance(400 * time.Millisecond)
			end := measure(tt.Image())
			assertLiveTableIntermediate(t, before, start, middle, end)
		})
	}
}

func openLiveTableMotionMenu(t *testing.T, tt *ui.Tester, index int) {
	t.Helper()
	cells := liveTableCells(tt)
	if index >= len(cells) {
		t.Fatal("table cell is missing")
	}
	tt.RightClickAt(cells[index].Bounds.Center())
	tt.Advance(250 * time.Millisecond)
}

func assertLiveTableIntermediate(t *testing.T, before, start, middle, end float32) {
	t.Helper()
	if abs(start-before) > max(3, abs(end-before)*0.2) || middle <= min(before, end)+2 || middle >= max(before, end)-2 {
		t.Fatalf("expected a visible intermediate frame: before %.1f, first %.1f, middle %.1f, end %.1f", before, start, middle, end)
	}
}

func liveMotionInkX(img *image.RGBA, box ui.Rect) float32 {
	var sum, count int
	for y := int(box.Y) + 3; y < int(box.Y+box.H)-3; y++ {
		for x := int(box.X) + 3; x < int(box.X+box.W)-3; x++ {
			if pixel := img.RGBAAt(x, y); pixel.A == 255 && pixel.R < 125 && pixel.G < 125 && pixel.B < 125 {
				sum += x
				count++
			}
		}
	}
	return float32(sum) / float32(max(1, count))
}

func liveMotionFirstBorderX(img *image.RGBA, start, y int) float32 {
	for x := start; x < img.Bounds().Dx(); x++ {
		if pixel := img.RGBAAt(x, y); pixel.A == 255 && pixel.R > 195 && pixel.R < 240 {
			return float32(x)
		}
	}
	return -1
}
