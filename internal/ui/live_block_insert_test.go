package ui

import (
	"bytes"
	"image"
	"image/png"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/mdxeditor"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
)

func TestLiveBlockInsertKeepsPastedImageCloseToLeadingLine(t *testing.T) {
	a, tt := openLiveReader(t, "")
	st := a.ActiveTab().Editor
	var imageData bytes.Buffer
	if err := png.Encode(&imageData, image.NewRGBA(image.Rect(0, 0, 500, 280))); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeyEnter)
	tt.SetClipboardData(transfer.New(transfer.NewItem(transfer.Bytes(transfer.PNG, imageData.Bytes()))))
	tt.Key(ui.Cmd, ui.KeyV)
	source := st.Buffer.String()
	if !strings.HasPrefix(source, "\n<img ") {
		t.Fatalf("expected an image after the blank first line, got %q", source)
	}
	bounds := func() ui.Rect {
		t.Helper()
		picture, ok := tt.AccessByRole(ui.RoleImage, "图片")
		if !ok {
			t.Fatal("pasted image is missing")
		}
		return picture.Bounds
	}
	waitApp(t, tt, func() bool {
		_, ok := tt.AccessByRole(ui.RoleImage, "图片")
		return ok
	})
	initial := bounds()
	tt.ClickAt(initial.Center())
	version := st.Buffer.Version()
	tt.Key(0, ui.KeyLeft)
	tt.Frame()
	if st.Cursor() != 0 || st.CursorShape == editor.CursorNone || st.Buffer.Version() != version {
		t.Fatalf("Left did not put a visible caret in the existing blank: caret %d, source %q", st.Cursor(), st.Buffer.String())
	}
	tt.Key(0, ui.KeyRight)
	for _, key := range []ui.Key{ui.KeyLeft, ui.KeyRight, ui.KeyRight, ui.KeyLeft, ui.KeyLeft, ui.KeyRight} {
		tt.Key(0, key)
		tt.Frame()
		if got := bounds(); abs(got.Y-initial.Y) > 2 {
			t.Fatalf("%v moved the image from y %.1f to %.1f", key, initial.Y, got.Y)
		}
	}
	if got := st.Buffer.String(); got != source {
		t.Fatalf("arrow keys left extra lines: %q", got)
	}
	tt.Key(0, ui.KeyLeft)
	const prose = "图片上方的文字"
	tt.Type(prose)
	tt.Frame()
	if got := st.Buffer.String(); got != prose+"\n"+source {
		t.Fatalf("text did not reuse the first line: %q", got)
	}
	field, fieldOK := tt.AccessByRole(ui.RoleTextField, "")
	caret, caretOK := st.Rect(st.Cursor())
	if !fieldOK || !caretOK {
		t.Fatal("could not measure the paragraph")
	}
	if gap := bounds().Y - (field.Bounds.Y + caret.Y + caret.H); gap > 12 || gap < -1 {
		t.Fatalf("image starts %.1f DIPs after the preceding caret, want compact spacing", gap)
	}
	tt.Key(0, ui.KeyDown)
	if st.Cursor() != st.Buffer.Len() {
		t.Fatalf("Down did not select the adjacent image: caret at %d", st.Cursor())
	}
}

func TestLiveBlockInsertLeftOfTableUsesExistingBlankLine(t *testing.T) {
	const table = "| A | B |\n| --- | --- |\n| 1 | 2 |"
	for _, prefix := range []string{"\n", "\n\n", "正文\n\n"} {
		t.Run(prefix, func(t *testing.T) {
			source := prefix + table
			a, tt := openLiveReader(t, source)
			st := a.ActiveTab().Editor
			at := len(prefix) + strings.Index(table, "A")
			st.Select(at, at)
			tt.Frame()
			version := st.Buffer.Version()
			tt.Key(0, ui.KeyLeft)
			tt.Frame()
			if st.Cursor() != len(prefix)-1 || st.CursorShape == editor.CursorNone || st.Buffer.Version() != version {
				t.Fatalf("Left did not put a visible caret in the preceding blank: caret %d, source %q", st.Cursor(), st.Buffer.String())
			}
			tt.Compose("qian", 4)
			tt.Type("前")
			if got, want := st.Buffer.String(), strings.TrimSuffix(prefix, "\n")+"前\n\n"+table; got != want || len(liveTableCells(tt)) != 4 {
				t.Fatalf("typing in the blank gave %q, want %q with a rendered table", got, want)
			}
		})
	}
}

func TestLiveBlockInsertAboveTopImage(t *testing.T) {
	const image = "![图](missing.png)"
	const source = image + "\n\n后文\n"
	a, tt := openLiveReader(t, source)
	st := a.ActiveTab().Editor
	waitApp(t, tt, func() bool { return tt.HasText("图片加载失败 · 图") })
	placeholder, ok := tt.Find("图片加载失败 · 图")
	if !ok {
		t.Fatal("image placeholder is missing")
	}
	tt.ClickAt(placeholder.Center())
	if got := st.Cursor(); got != len(image) {
		t.Fatalf("image selection = %d, want %d", got, len(image))
	}
	before := placeholder
	tt.Key(0, ui.KeyLeft)
	waitApp(t, tt, func() bool { return tt.HasText("图片加载失败 · 图") })
	after, ok := tt.Find("图片加载失败 · 图")
	if !ok {
		t.Fatal("image placeholder disappeared after pressing Left")
	}
	if abs(after.Y-before.Y) > 3 {
		t.Fatalf("pressing Left moved the top image from y %.1f to %.1f", before.Y, after.Y)
	}
	tt.Type("前文")
	if got, want := st.Buffer.String(), "前文\n\n"+source; got != want {
		t.Fatalf("typing above image = %q, want %q", got, want)
	}
	if got := st.Cursor(); got != len("前文") {
		t.Fatalf("caret after typing above image = %d, want %d", got, len("前文"))
	}
	waitApp(t, tt, func() bool { return tt.HasText("图片加载失败 · 图") })
}

func TestLiveBlockInsertRepeatedEnterAboveTopBlockKeepsBlankRowsVisible(t *testing.T) {
	for _, block := range []struct {
		name, source string
		entry        int
	}{
		{name: "image", source: "![图](missing.png)", entry: len("![图](missing.png)")},
		{name: "table", source: "| A | B |\n| --- | --- |\n| 1 | 2 |", entry: len("| ")},
	} {
		t.Run(block.name, func(t *testing.T) {
			a, tt := openLiveReader(t, block.source)
			st := a.ActiveTab().Editor
			st.Select(block.entry, block.entry)
			tt.Frame()
			tt.Key(0, ui.KeyLeft)
			if st.CursorShape != editor.CursorNone {
				t.Fatal("Left did not enter the top boundary")
			}
			tt.Key(0, ui.KeyEnter)
			if got := st.Buffer.String(); got != "\n"+block.source || st.Cursor() != 0 || st.CursorShape == editor.CursorNone {
				t.Fatalf("Enter gave source %q and caret %d, want one blank line with a visible caret", got, st.Cursor())
			}
			if height := st.LineTop(1) - st.LineTop(0); height < float64(st.Font.Size) {
				t.Fatalf("the inserted blank line is still collapsed: height %.1f", height)
			}
			for count := 2; count <= 5; count++ {
				before := st.LineTop(count - 1)
				tt.Key(0, ui.KeyEnter)
				if got := st.Buffer.String(); got != strings.Repeat("\n", count)+block.source || st.Cursor() != count-1 {
					t.Fatalf("Enter %d gave source %q and caret %d", count, got, st.Cursor())
				}
				if step := st.LineTop(count) - before; step < float64(st.Font.Size) {
					t.Fatalf("Enter %d only moved the block by %.1f DIPs", count, step)
				}
			}
			for line := 3; line >= 0; line-- {
				tt.Key(0, ui.KeyUp)
				if got := st.CursorPos().Line; got != line {
					t.Fatalf("Up reached line %d, want %d", got, line)
				}
			}
			blockTop := st.LineTop(5)
			tt.Type("字")
			tt.Advance(120 * time.Millisecond)
			if after := st.LineTop(5); abs(float32(after-blockTop)) > 1 {
				t.Fatalf("typing in the first blank moved the block from %.1f to %.1f DIPs", blockTop, after)
			}
			for line := 1; line <= 5; line++ {
				tt.Key(0, ui.KeyDown)
				if got := st.CursorPos().Line; got != line {
					t.Fatalf("Down after typing reached line %d, want %d", got, line)
				}
				if line == 2 {
					tt.Type("再")
					tt.Advance(120 * time.Millisecond)
					if after := st.LineTop(5); abs(float32(after-blockTop)) > 1 {
						t.Fatalf("typing in the third blank moved the block from %.1f to %.1f DIPs", blockTop, after)
					}
				}
			}
			st.Run(editor.Undo)
			tt.Frame()
			st.Run(editor.Undo)
			tt.Frame()
			if got := st.Buffer.String(); got != strings.Repeat("\n", 5)+block.source {
				t.Fatalf("undo after typing restored %q, want five blank lines", got)
			}
			for count := 4; count >= 0; count-- {
				st.Run(editor.Undo)
				tt.Frame()
				if got, want := st.Buffer.String(), strings.Repeat("\n", count)+block.source; got != want {
					t.Fatalf("undo restored %q, want %q", got, want)
				}
			}
		})
	}
}

func TestLiveBlockInsertEnterAfterTypingAboveTopBlock(t *testing.T) {
	for _, block := range []struct {
		name, source string
		entry        int
	}{
		{name: "image", source: "![图](missing.png)", entry: len("![图](missing.png)")},
		{name: "table", source: "| A | B |\n| --- | --- |\n| 1 | 2 |", entry: len("| ")},
	} {
		t.Run(block.name, func(t *testing.T) {
			a, tt := openLiveReader(t, block.source)
			st := a.ActiveTab().Editor
			st.Select(block.entry, block.entry)
			tt.Frame()
			tt.Key(0, ui.KeyLeft)
			tt.Type("ni")
			tt.Advance(120 * time.Millisecond)
			if got := st.Buffer.String(); got != "ni\n\n"+block.source {
				t.Fatalf("typing directly in the top boundary gave %q", got)
			}
			blockTop := st.LineTop(2)
			tt.Key(0, ui.KeyEnter)
			tt.Advance(120 * time.Millisecond)
			if got := st.Buffer.String(); got != "ni\n\n\n"+block.source {
				t.Fatalf("Enter after typing gave %q", got)
			}
			if got := st.CursorPos().Line; got != 1 {
				t.Fatalf("caret moved to line %d, want 1", got)
			}
			if height := st.LineTop(2) - st.LineTop(1); height < float64(st.Font.Size) {
				t.Fatalf("the new blank line is collapsed: height %.1f", height)
			}
			if step := st.LineTop(3) - blockTop; step < float64(st.Font.Size) {
				t.Fatalf("Enter only moved the block by %.1f DIPs", step)
			}
			firstBlockTop := st.LineTop(3)
			tt.Key(0, ui.KeyEnter)
			tt.Advance(120 * time.Millisecond)
			if got := st.Buffer.String(); got != "ni\n\n\n\n"+block.source {
				t.Fatalf("second Enter after typing gave %q", got)
			}
			if got := st.CursorPos().Line; got != 2 {
				t.Fatalf("second Enter moved caret to line %d, want 2", got)
			}
			for line := 1; line <= 2; line++ {
				if height := st.LineTop(line+1) - st.LineTop(line); height < float64(st.Font.Size) {
					t.Fatalf("blank line %d is collapsed: height %.1f", line, height)
				}
			}
			if step := st.LineTop(4) - firstBlockTop; step < float64(st.Font.Size) {
				t.Fatalf("second Enter only moved the block by %.1f DIPs", step)
			}
			for count := 3; count <= 5; count++ {
				tt.Key(0, ui.KeyEnter)
				tt.Advance(120 * time.Millisecond)
				if got, want := st.Buffer.String(), "ni"+strings.Repeat("\n", count+2)+block.source; got != want {
					t.Fatalf("Enter %d gave %q, want %q", count, got, want)
				}
				if got := st.CursorPos().Line; got != count {
					t.Fatalf("Enter %d moved caret to line %d, want %d", count, got, count)
				}
			}
			for line := 1; line <= 5; line++ {
				if height := st.LineTop(line+1) - st.LineTop(line); height < float64(st.Font.Size) {
					t.Fatalf("blank line %d is collapsed after repeated Enter: height %.1f", line, height)
				}
			}
		})
	}
}

func TestLiveBlockInsertAboveTopImageShowsBlueBoundaryLine(t *testing.T) {
	const image = "![图](missing.png)"
	a, tt := openLiveReader(t, image+"\n\n后文\n")
	st := a.ActiveTab().Editor
	waitApp(t, tt, func() bool { return tt.HasText("图片加载失败 · 图") })
	picture, ok := tt.AccessByRole(ui.RoleImage, "图片加载失败 · 图")
	if !ok {
		t.Fatal("image placeholder is missing")
	}
	tt.ClickAt(picture.Bounds.Center())
	if got := st.Cursor(); got != len(image) {
		t.Fatalf("image selection = %d, want %d", got, len(image))
	}
	tt.Key(0, ui.KeyLeft)
	tt.Advance(50 * time.Millisecond)
	waitApp(t, tt, func() bool { return tt.HasText("图片加载失败 · 图") })
	frame := tt.Image()
	blue := false
	for y := int(picture.Bounds.Y) - 4; y <= int(picture.Bounds.Y)+4 && !blue; y++ {
		for x := int(picture.Bounds.X + 10); x < int(picture.Bounds.X+picture.Bounds.W)-10; x++ {
			if x < 0 || y < 0 || x >= frame.Bounds().Max.X || y >= frame.Bounds().Max.Y {
				continue
			}
			pixel := frame.RGBAAt(x, y)
			if pixel.B > 190 && int(pixel.B)-int(pixel.R) > 130 {
				blue = true
				break
			}
		}
	}
	if !blue {
		t.Fatal("pressing Left above a top image did not draw a blue top boundary line")
	}
}

func TestLiveBlockInsertCompositionAboveTopImage(t *testing.T) {
	const image = "![图](missing.png)"
	a, tt := openLiveReader(t, image+"\n\n后文\n")
	st := a.ActiveTab().Editor
	waitApp(t, tt, func() bool { return tt.HasText("图片加载失败 · 图") })
	placeholder, ok := tt.Find("图片加载失败 · 图")
	if !ok {
		t.Fatal("image placeholder is missing")
	}
	tt.ClickAt(placeholder.Center())
	tt.Key(0, ui.KeyLeft)
	tt.Frame()
	tt.Compose("qian", 4)
	tt.Type("前")
	if got, want := st.Buffer.String(), "前\n\n"+image+"\n\n后文\n"; got != want {
		t.Fatalf("composing above image = %q, want %q", got, want)
	}
	waitApp(t, tt, func() bool { return tt.HasText("图片加载失败 · 图") })
	if !tt.HasText("图片加载失败 · 图") {
		t.Fatal("image disappeared after composing above it")
	}
}

func TestLiveBlockInsertCompositionAndPasteThenDeleteRestoreBlock(t *testing.T) {
	for _, block := range []struct {
		name, source string
		bounds       func(*ui.Tester) (ui.Rect, bool)
		enter        func(*ui.Tester)
	}{
		{
			name:   "image",
			source: "![图](missing.png)",
			bounds: func(tt *ui.Tester) (ui.Rect, bool) {
				return tt.Find("图片加载失败 · 图")
			},
			enter: func(tt *ui.Tester) {
				placeholder, ok := tt.Find("图片加载失败 · 图")
				if !ok {
					t.Fatal("image placeholder is missing")
				}
				tt.ClickAt(placeholder.Center())
				tt.Key(0, ui.KeyLeft)
			},
		},
		{
			name:   "table",
			source: "| A | B |\n| --- | --- |\n| 1 | 2 |",
			bounds: func(tt *ui.Tester) (ui.Rect, bool) {
				cells := liveTableCells(tt)
				if len(cells) != 4 {
					return ui.Rect{}, false
				}
				return cells[0].Bounds, true
			},
			enter: func(tt *ui.Tester) {
				cells := liveTableCells(tt)
				tt.ClickAt(ui.Point{X: cells[0].Bounds.X + 2, Y: cells[0].Bounds.Center().Y})
				tt.Key(0, ui.KeyLeft)
			},
		},
	} {
		for _, input := range []struct {
			name string
			run  func(*ui.Tester)
		}{
			{
				name: "composition",
				run: func(tt *ui.Tester) {
					tt.Compose("qian", 4)
					tt.Type("前")
				},
			},
			{
				name: "paste",
				run: func(tt *ui.Tester) {
					tt.SetClipboard("前")
					tt.Key(ui.Cmd, ui.KeyV)
				},
			},
		} {
			t.Run(block.name+"/"+input.name, func(t *testing.T) {
				a, tt := openLiveReader(t, block.source)
				st := a.ActiveTab().Editor
				waitApp(t, tt, func() bool { _, ok := block.bounds(tt); return ok })
				initial, _ := block.bounds(tt)
				block.enter(tt)
				if st.CursorShape != editor.CursorNone {
					t.Fatal("did not enter the top boundary")
				}
				input.run(tt)
				tt.Advance(120 * time.Millisecond)
				if got, want := st.Buffer.String(), "前\n\n"+block.source; got != want {
					t.Fatalf("source after %s = %q, want %q", input.name, got, want)
				}
				tt.Key(0, ui.KeyBackspace)
				tt.Advance(120 * time.Millisecond)
				if got := st.Buffer.String(); got != block.source {
					t.Fatalf("source after deleting = %q, want %q", got, block.source)
				}
				waitApp(t, tt, func() bool { _, ok := block.bounds(tt); return ok })
				if after, ok := block.bounds(tt); !ok || abs(after.Y-initial.Y) > 1 {
					t.Fatalf("deleting text moved the %s from y %.1f to %.1f", block.name, initial.Y, after.Y)
				}
			})
		}
	}
}

func TestLiveBlockInsertCancelsAboveTopImage(t *testing.T) {
	const image = "![图](missing.png)"
	const source = image + "\n\n后文\n"
	a, tt := openLiveReader(t, source)
	st := a.ActiveTab().Editor
	waitApp(t, tt, func() bool { return tt.HasText("图片加载失败 · 图") })
	placeholder, ok := tt.Find("图片加载失败 · 图")
	if !ok {
		t.Fatal("image placeholder is missing")
	}
	tt.ClickAt(placeholder.Center())
	tt.Key(0, ui.KeyLeft)
	tt.Frame()
	tt.Key(0, ui.KeyRight)
	if got := st.Buffer.String(); got != source {
		t.Fatalf("cancel above image = %q, want %q", got, source)
	}
	if got := st.Cursor(); got != len(image) {
		t.Fatalf("caret after cancel = %d, want %d", got, len(image))
	}
}

func TestLiveBlockInsertBelowBottomImage(t *testing.T) {
	for _, tc := range []struct {
		name, suffix, wantSuffix string
	}{
		{name: "no trailing newline", suffix: "", wantSuffix: "\n\n后文"},
		{name: "trailing newline", suffix: "\n", wantSuffix: "\n\n后文\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			const image = "![图](missing.png)"
			source := image + tc.suffix
			a, tt := openLiveReader(t, source)
			st := a.ActiveTab().Editor
			waitApp(t, tt, func() bool { return tt.HasText("图片加载失败 · 图") })
			placeholder, ok := tt.Find("图片加载失败 · 图")
			if !ok {
				t.Fatal("image placeholder is missing")
			}
			tt.ClickAt(placeholder.Center())
			tt.Key(0, ui.KeyRight)
			tt.Frame()
			tt.Type("后文")
			if got, want := st.Buffer.String(), image+tc.wantSuffix; got != want {
				t.Fatalf("typing below image = %q, want %q", got, want)
			}
			waitApp(t, tt, func() bool { return tt.HasText("图片加载失败 · 图") })
		})
	}
}

func TestLiveBlockInsertTypingBelowHTMLImageKeepsImage(t *testing.T) {
	const image = `<img src="missing.png" alt="图">`
	for _, test := range []struct {
		name, ending string
		compose      bool
	}{
		{"typing", "\n", false},
		{"composition", "\n", true},
		{"existing separator", "\n\n", false},
	} {
		t.Run(test.name, func(t *testing.T) {
			source := image + test.ending
			a, tt := openLiveReader(t, source)
			st := a.ActiveTab().Editor
			waitApp(t, tt, func() bool { return tt.HasText("图片加载失败 · 图") })
			st.Select(len(source), len(source))
			tt.Frame()
			beforeY := float32(st.LineTop(st.CursorPos().Line))
			beforeCaret, beforeOK := st.Rect(st.Cursor())
			if test.compose {
				tt.Compose("ni", 2)
			}
			tt.Type("你")
			tt.Frame()
			if got, want := st.Buffer.String(), image+"\n\n你"; got != want {
				t.Errorf("typing below image = %q, want %q", got, want)
			}
			waitApp(t, tt, func() bool { return tt.HasText("图片加载失败 · 图") })
			if afterY := float32(st.LineTop(st.CursorPos().Line)); abs(afterY-beforeY) > 1 {
				t.Errorf("typing below the image moved the caret row from %.1f to %.1f", beforeY, afterY)
			}
			if after, ok := st.Rect(st.Cursor()); !beforeOK || !ok || abs(after.H-beforeCaret.H) > 1 {
				t.Errorf("typing changed the caret height from %.1f to %.1f", beforeCaret.H, after.H)
			}
			tt.Key(0, ui.KeyBackspace)
			tt.Frame()
			if got := st.Buffer.String(); got != source || st.Cursor() != len(source) {
				t.Fatalf("deleting text below image left %q with caret %d, want %q at %d", got, st.Cursor(), source, len(source))
			}
			waitApp(t, tt, func() bool { return tt.HasText("图片加载失败 · 图") })
			if after, ok := st.Rect(st.Cursor()); !ok || abs(after.Y-beforeCaret.Y) > 1 || abs(after.H-beforeCaret.H) > 1 {
				t.Errorf("deleting did not restore the original caret row and height: before %+v, after %+v", beforeCaret, after)
			}
		})
	}
}

func TestLiveBlockInsertTypingWithHTMLImageSelectedKeepsItsSource(t *testing.T) {
	const image = `<img src="missing.png" alt="图">`
	for _, ending := range []string{"", "\n", "\n\n后文"} {
		a, tt := openLiveReader(t, image+ending)
		st := a.ActiveTab().Editor
		waitApp(t, tt, func() bool { return tt.HasText("图片加载失败 · 图") })
		picture, _ := tt.Find("图片加载失败 · 图")
		tt.ClickAt(picture.Center())
		tt.Type("你")
		want := image + "\n\n你"
		if strings.HasSuffix(ending, "后文") {
			want += "\n后文"
		}
		if got := st.Buffer.String(); got != want || st.Cursor() != len(image+"\n\n你") {
			t.Fatalf("typing with the image selected gave %q at %d, want %q", got, st.Cursor(), want)
		}
	}
}

func TestLiveBlockInsertBelowBottomImageShowsBlueBoundaryLine(t *testing.T) {
	const image = "![图](missing.png)"
	a, tt := openLiveReader(t, image)
	st := a.ActiveTab().Editor
	waitApp(t, tt, func() bool { return tt.HasText("图片加载失败 · 图") })
	picture, ok := tt.AccessByRole(ui.RoleImage, "图片加载失败 · 图")
	if !ok {
		t.Fatal("image placeholder is missing")
	}
	tt.ClickAt(picture.Bounds.Center())
	if got := st.Cursor(); got != len(image) {
		t.Fatalf("image selection = %d, want %d", got, len(image))
	}
	tt.Key(0, ui.KeyRight)
	tt.Advance(50 * time.Millisecond)
	waitApp(t, tt, func() bool { return tt.HasText("图片加载失败 · 图") })
	after, ok := tt.AccessByRole(ui.RoleImage, "图片加载失败 · 图")
	if !ok {
		t.Fatal("image placeholder disappeared after pressing Right")
	}
	frame := tt.Image()
	blue := false
	for y := int(after.Bounds.Y+after.Bounds.H) - 4; y <= int(after.Bounds.Y+after.Bounds.H)+4 && !blue; y++ {
		for x := int(after.Bounds.X + 10); x < int(after.Bounds.X+after.Bounds.W)-10; x++ {
			if x < 0 || y < 0 || x >= frame.Bounds().Max.X || y >= frame.Bounds().Max.Y {
				continue
			}
			pixel := frame.RGBAAt(x, y)
			if pixel.B > 190 && int(pixel.B)-int(pixel.R) > 130 {
				blue = true
				break
			}
		}
	}
	if !blue {
		t.Fatalf("pressing Right below a bottom image did not draw a blue bottom boundary line near %+v", after.Bounds)
	}
}

func TestLiveBlockInsertCancelsBelowBottomImage(t *testing.T) {
	const image = "![图](missing.png)"
	const source = image + "\n"
	a, tt := openLiveReader(t, source)
	st := a.ActiveTab().Editor
	waitApp(t, tt, func() bool { return tt.HasText("图片加载失败 · 图") })
	placeholder, ok := tt.Find("图片加载失败 · 图")
	if !ok {
		t.Fatal("image placeholder is missing")
	}
	tt.ClickAt(placeholder.Center())
	tt.Key(0, ui.KeyRight)
	tt.Frame()
	tt.Key(0, ui.KeyLeft)
	if got := st.Buffer.String(); got != source {
		t.Fatalf("cancel below image = %q, want %q", got, source)
	}
	if got := st.Cursor(); got != len(image) {
		t.Fatalf("caret after cancel = %d, want %d", got, len(image))
	}
}

func TestLiveBlockInsertAboveTopTable(t *testing.T) {
	const source = "| A | B |\n| --- | --- |\n| 1 | 2 |\n"
	a, tt := openLiveReader(t, source)
	st := a.ActiveTab().Editor
	at := strings.Index(source, "A")
	st.Select(at, at)
	tt.Frame()
	tt.Key(0, ui.KeyLeft)
	tt.Frame()
	tt.Type("前文")
	if got, want := st.Buffer.String(), "前文\n\n"+source; got != want {
		t.Fatalf("typing above table = %q, want %q", got, want)
	}
	if got := len(liveTableCells(tt)); got != 4 {
		t.Fatalf("table has %d cells after inserting text above it, want 4", got)
	}
}

func TestLiveBlockInsertRapidBackspaceAboveTableKeepsTableRendered(t *testing.T) {
	const table = "| 左栏 | 右栏 |\n| --- | ---: |\n| **甲** | 乙 |"
	for _, prefix := range []string{"", "\n", "\n\n", "前文\n\n"} {
		t.Run(prefix, func(t *testing.T) {
			a, tt := openLiveReader(t, prefix+table)
			st := a.ActiveTab().Editor
			if prefix == "" {
				st.Select(len("| "), len("| "))
				tt.Frame()
				tt.Key(0, ui.KeyLeft)
			} else {
				st.Select(len(prefix)-1, len(prefix)-1)
				tt.Frame()
			}
			const typed = "abcdef"
			tt.Type(typed)
			layout := func() *editor.ReplacementText {
				t.Helper()
				for _, replacement := range st.Replacements() {
					if replacement.MatchLayout != nil {
						return replacement.MatchLayout
					}
				}
				t.Fatal("table cell layout is missing")
				return nil
			}
			read := func() ui.Rect {
				t.Helper()
				cells := liveTableCells(tt)
				if len(cells) != 4 {
					t.Fatalf("table disappeared at source %q, found %d cells", st.Buffer.String(), len(cells))
				}
				return cells[0].Bounds
			}
			before := read()
			initialLayout := layout()
			for left := len(typed) - 1; left >= 0; left-- {
				tt.KeyRepeat(0, ui.KeyBackspace)
				have := read()
				if left > 0 && abs(have.Y-before.Y) > 1 {
					t.Fatalf("table shifted from %.1f to %.1f with %d characters left", before.Y, have.Y, left)
				}
				if left > 0 && layout() != initialLayout {
					t.Fatalf("table rebuilt during Backspace with %d characters left", left)
				}
			}
			if got := st.Buffer.String(); got != prefix+table {
				t.Fatalf("rapid Backspace left %q, want %q", got, prefix+table)
			}
		})
	}
}

func TestLiveBlockInsertDeletingLastCharacterRestoresBlockPosition(t *testing.T) {
	for _, block := range []struct {
		name, source string
		bounds       func(*ui.Tester) (ui.Rect, bool)
	}{
		{name: "image", source: "![图](missing.png)", bounds: func(tt *ui.Tester) (ui.Rect, bool) {
			return tt.Find("图片加载失败 · 图")
		}},
		{name: "table", source: "| A | B |\n| --- | --- |\n| 1 | 2 |", bounds: func(tt *ui.Tester) (ui.Rect, bool) {
			cells := liveTableCells(tt)
			if len(cells) != 4 {
				return ui.Rect{}, false
			}
			return cells[0].Bounds, true
		}},
	} {
		t.Run(block.name, func(t *testing.T) {
			source := block.source + "\n\n后文\n"
			a, tt := openLiveReader(t, source)
			st := a.ActiveTab().Editor
			bounds := func() ui.Rect {
				t.Helper()
				waitApp(t, tt, func() bool { _, ok := block.bounds(tt); return ok })
				result, _ := block.bounds(tt)
				return result
			}
			initial := bounds()
			tt.ClickAt(ui.Point{X: initial.X + 2, Y: initial.Center().Y})
			tt.Key(0, ui.KeyLeft)
			if got := st.Buffer.String(); got != "\n\n"+source {
				t.Fatalf("source after entering the top insertion position = %q", got)
			}
			tt.Type("字")
			tt.Advance(120 * time.Millisecond)
			tt.Key(0, ui.KeyBackspace)
			for _, delay := range []time.Duration{0, 120 * time.Millisecond} {
				tt.Advance(delay)
				if after := bounds(); abs(after.Y-initial.Y) > 1 {
					t.Fatalf("deleting the last character moved the %s from y %.1f to %.1f", block.name, initial.Y, after.Y)
				}
			}
			if got := st.Buffer.String(); got != source {
				t.Fatalf("after deletion got source %q, want %q", got, source)
			}
		})
	}
}

func TestLiveBlockInsertTypingAboveTableKeepsPosition(t *testing.T) {
	const table = "| A | B |\n| --- | --- |\n| 1 | 2 |\n"
	a, tt := openLiveReader(t, table)
	st := a.ActiveTab().Editor
	cells := liveTableCells(tt)
	tt.ClickAt(ui.Point{X: cells[0].Bounds.X + 2, Y: cells[0].Bounds.Center().Y})
	tt.Key(0, ui.KeyLeft)
	tt.Key(0, ui.KeyEnter)
	tt.Advance(120 * time.Millisecond)
	afterEnter := liveTableCells(tt)[0].Bounds.Y
	tt.Type("字")
	tt.Advance(120 * time.Millisecond)
	afterType := liveTableCells(tt)[0].Bounds.Y
	tt.Key(0, ui.KeyBackspace)
	tt.Advance(120 * time.Millisecond)
	afterDelete := liveTableCells(tt)[0].Bounds.Y
	if abs(float32(afterType-afterEnter)) > 0.5 {
		t.Fatalf("typing moved the table from y %.1f to %.1f", afterEnter, afterType)
	}
	if abs(float32(afterDelete-afterEnter)) > 0.5 {
		t.Fatalf("deleting moved the table from y %.1f to %.1f", afterEnter, afterDelete)
	}
	if got := st.Buffer.String(); got != "\n"+table {
		t.Fatalf("source after deleting = %q, want %q", got, "\n"+table)
	}
}

func TestLiveBlockInsertBelowBottomTable(t *testing.T) {
	const source = "| A | B |\n| --- | --- |\n| 1 | 2 |\n"
	a, tt := openLiveReader(t, source)
	st := a.ActiveTab().Editor
	at := strings.Index(source, "2") + 1
	st.Select(at, at)
	tt.Frame()
	tt.Key(0, ui.KeyRight)
	tt.Frame()
	tt.Type("后文")
	if got, want := st.Buffer.String(), source+"\n后文\n"; got != want {
		t.Fatalf("typing below table = %q, want %q", got, want)
	}
	if got := len(liveTableCells(tt)); got != 4 {
		t.Fatalf("table has %d cells after inserting text below it, want 4", got)
	}
}

func TestLiveBlockInsertBelowBottomBlockEnterAddsLine(t *testing.T) {
	for _, block := range []struct {
		name, source string
	}{
		{name: "image", source: "![图](missing.png)"},
		{name: "table", source: "| A | B |\n| --- | --- |\n| 1 | 2 |"},
	} {
		for _, suffix := range []string{"", "\n"} {
			t.Run(block.name+"/"+strings.ReplaceAll(suffix, "\n", "newline"), func(t *testing.T) {
				source := block.source + suffix
				a, tt := openLiveReader(t, source)
				st := a.ActiveTab().Editor
				if block.name == "image" {
					waitApp(t, tt, func() bool { return tt.HasText("图片加载失败 · 图") })
					picture, ok := tt.AccessByRole(ui.RoleImage, "图片加载失败 · 图")
					if !ok {
						t.Fatal("image placeholder is missing")
					}
					tt.ClickAt(picture.Bounds.Center())
				} else {
					at := strings.Index(source, "2") + 1
					st.Select(at, at)
					tt.Frame()
				}
				tt.Key(0, ui.KeyRight)
				tt.Frame()
				afterRight := block.source + "\n\n"
				if suffix == "\n" {
					afterRight += "\n"
				}
				if got := st.Buffer.String(); got != afterRight {
					t.Fatalf("Right gave %q, want %q", got, afterRight)
				}
				tt.Key(0, ui.KeyEnter)
				tt.Frame()
				if got, want := st.Buffer.String(), afterRight+"\n"; got != want {
					t.Fatalf("Enter gave %q, want %q", got, want)
				}
			})
		}
	}
}

func TestLiveBlockInsertBelowBottomBlockWithBlankLineMovesCaret(t *testing.T) {
	for _, block := range []struct {
		name, source string
	}{
		{name: "image", source: "![图](missing.png)"},
		{name: "table", source: "| A | B |\n| --- | --- |\n| 1 | 2 |"},
	} {
		t.Run(block.name, func(t *testing.T) {
			source := block.source + "\n\n"
			a, tt := openLiveReader(t, source)
			st := a.ActiveTab().Editor
			if block.name == "image" {
				waitApp(t, tt, func() bool { return tt.HasText("图片加载失败 · 图") })
				picture, ok := tt.AccessByRole(ui.RoleImage, "图片加载失败 · 图")
				if !ok {
					t.Fatal("image placeholder is missing")
				}
				tt.ClickAt(picture.Bounds.Center())
			} else {
				at := strings.Index(source, "2") + 1
				st.Select(at, at)
				tt.Frame()
			}
			tt.Key(0, ui.KeyRight)
			tt.Frame()
			if got := st.Buffer.String(); got != source {
				t.Fatalf("Right changed source with an existing blank line: %q, want %q", got, source)
			}
			if got := st.Cursor(); got != len(source) {
				t.Fatalf("caret = %d, want %d below the block", got, len(source))
			}
			tt.Type("后")
			if got, want := st.Buffer.String(), block.source+"\n\n后"; got != want {
				t.Fatalf("typing after Right gave %q, want %q", got, want)
			}
		})
	}
}

func TestLiveBlockInsertCancelsAtBottomTable(t *testing.T) {
	const source = "| A | B |\n| --- | --- |\n| 1 | 2 |\n"
	a, tt := openLiveReader(t, source)
	st := a.ActiveTab().Editor
	at := strings.Index(source, "2") + 1
	st.Select(at, at)
	tt.Frame()
	tt.Key(0, ui.KeyRight)
	tt.Frame()
	tt.Key(0, ui.KeyLeft)
	if got := st.Buffer.String(); got != source {
		t.Fatalf("cancel below table = %q, want %q", got, source)
	}
	if got := st.Cursor(); got != at {
		t.Fatalf("caret after cancel = %d, want %d", got, at)
	}
}

func TestLiveBlockInsertShowsBlueBoundaryLine(t *testing.T) {
	for _, tc := range []struct {
		name, source string
		at           int
		key          ui.Key
		top          bool
	}{
		{name: "top", source: "| A | B |\n| --- | --- |\n| 1 | 2 |\n", key: ui.KeyLeft, top: true},
		{name: "bottom", source: "| A | B |\n| --- | --- |\n| 1 | 2 |", key: ui.KeyRight},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, tt := openLiveReader(t, tc.source)
			st := a.ActiveTab().Editor
			if tc.top {
				tc.at = strings.Index(tc.source, "A")
			} else {
				tc.at = strings.Index(tc.source, "2") + 1
			}
			st.Select(tc.at, tc.at)
			tt.Frame()
			tt.Key(0, tc.key)
			tt.Advance(50 * time.Millisecond)
			cells := liveTableCells(tt)
			if len(cells) != 4 {
				t.Fatalf("table has %d cells, want 4", len(cells))
			}
			top := cells[0].Bounds
			bottom := cells[len(cells)-1].Bounds
			y := int(top.Y)
			if !tc.top {
				y = int(bottom.Y + bottom.H)
			}
			frame := tt.Image()
			blue := false
			for row := y - 4; row <= y+4 && !blue; row++ {
				for x := int(top.X + 10); x < int(top.X+top.W)-10; x++ {
					if x < 0 || row < 0 || x >= frame.Bounds().Max.X || row >= frame.Bounds().Max.Y {
						continue
					}
					pixel := frame.RGBAAt(x, row)
					if pixel.B > 190 && int(pixel.B)-int(pixel.R) > 130 {
						blue = true
						break
					}
				}
			}
			if !blue {
				t.Fatalf("pressing %v did not draw a blue boundary line", tc.key)
			}
		})
	}
}

func TestLiveBlockInsertOnlyAtOuterTableCells(t *testing.T) {
	const source = "| A | B |\n| --- | --- |\n| 1 | 2 |\n| 3 | 4 |\n"
	a, tt := openLiveReader(t, source)
	st := a.ActiveTab().Editor

	innerStart := strings.Index(source, "1")
	st.Select(innerStart, innerStart)
	tt.Frame()
	tt.Key(0, ui.KeyLeft)
	tt.Frame()
	if got := st.Buffer.String(); got != source {
		t.Fatalf("Left in an inner first-column cell = %q, want %q", got, source)
	}

	innerEnd := strings.Index(source, "2") + 1
	st.Select(innerEnd, innerEnd)
	tt.Frame()
	tt.Key(0, ui.KeyRight)
	tt.Frame()
	if got := st.Buffer.String(); got != source {
		t.Fatalf("Right in an inner last-column cell = %q, want %q", got, source)
	}
}

func TestLiveBlockInsertAtCodeEdges(t *testing.T) {
	const code = "```go\na\n\nb\n```"
	for _, edge := range []struct {
		name           string
		at             int
		enter, cancel  ui.Key
		pending, typed string
	}{
		{"above", len("```go\n"), ui.KeyLeft, ui.KeyRight, "\n\n" + code, "前文\n\n" + code},
		{"below", len("```go\na\n\nb"), ui.KeyRight, ui.KeyLeft, code + "\n\n", code + "\n\n前文"},
	} {
		t.Run(edge.name, func(t *testing.T) {
			a, tt := openLiveReader(t, code)
			st := a.ActiveTab().Editor
			st.Select(edge.at, edge.at)
			tt.Frame()
			tt.Key(0, edge.enter)
			if got := st.Buffer.String(); got != edge.pending || st.CursorShape != editor.CursorNone {
				t.Fatalf("entry left %q with cursor %v, want pending insertion %q", got, st.CursorShape, edge.pending)
			}
			tt.Key(0, edge.cancel)
			if got := st.Buffer.String(); got != code || st.Cursor() != edge.at {
				t.Fatalf("cancel left %q at %d, want original code at %d", got, st.Cursor(), edge.at)
			}
			tt.Key(0, edge.enter)
			tt.Type("前文")
			if got := st.Buffer.String(); got != edge.typed {
				t.Fatalf("typing left %q, want %q", got, edge.typed)
			}
			tt.Key(0, ui.KeyBackspace)
			tt.Key(0, ui.KeyBackspace)
			if got := st.Buffer.String(); got != code {
				t.Fatalf("deleting the inserted paragraph left %q, want original code", got)
			}
		})
	}
}

func TestLiveBlockInsertImageVerticalNavigationMovesOneBlock(t *testing.T) {
	const image = "![图](missing.png)"
	t.Run("top", func(t *testing.T) {
		a, tt := openLiveReader(t, image+"\n\n后文\n")
		st := a.ActiveTab().Editor
		waitApp(t, tt, func() bool { return tt.HasText("图片加载失败 · 图") })
		placeholder, ok := tt.Find("图片加载失败 · 图")
		if !ok {
			t.Fatal("image placeholder is missing")
		}
		tt.ClickAt(placeholder.Center())
		tt.Key(0, ui.KeyLeft)
		tt.Frame()
		tt.Type("前")
		buffer := st.Buffer.String()
		imageEnd := len("前\n\n" + image)
		after := strings.Index(buffer, "后文")
		for _, step := range []struct {
			key  ui.Key
			want int
		}{
			{ui.KeyDown, imageEnd},
			{ui.KeyDown, after},
			{ui.KeyUp, imageEnd},
			{ui.KeyUp, len("前")},
		} {
			tt.Key(0, step.key)
			tt.Frame()
			if got := st.Cursor(); got != step.want {
				t.Fatalf("after %v caret = %d, want %d", step.key, got, step.want)
			}
		}
	})

	t.Run("bottom", func(t *testing.T) {
		a, tt := openLiveReader(t, "前文\n\n"+image)
		st := a.ActiveTab().Editor
		waitApp(t, tt, func() bool { return tt.HasText("图片加载失败 · 图") })
		placeholder, ok := tt.Find("图片加载失败 · 图")
		if !ok {
			t.Fatal("image placeholder is missing")
		}
		tt.ClickAt(placeholder.Center())
		tt.Key(0, ui.KeyRight)
		tt.Frame()
		tt.Type("后")
		buffer := st.Buffer.String()
		imageEnd := len("前文\n\n" + image)
		for _, step := range []struct {
			key  ui.Key
			want int
		}{
			{ui.KeyUp, imageEnd},
			{ui.KeyUp, len("前文")},
			{ui.KeyDown, imageEnd},
			{ui.KeyDown, strings.Index(buffer, "后")},
		} {
			tt.Key(0, step.key)
			tt.Frame()
			if got := st.Cursor(); got != step.want {
				t.Fatalf("after %v caret = %d, want %d", step.key, got, step.want)
			}
		}
	})
}

func TestLiveBlockInsertTableVerticalNavigationUsesCurrentLayout(t *testing.T) {
	const table = "| A | B |\n| --- | --- |\n| 1 | 2 |\n| 3 | 4 |"
	long := strings.Repeat("前", 30)
	for _, top := range []bool{true, false} {
		name := "bottom"
		if top {
			name = "top"
		}
		t.Run(name, func(t *testing.T) {
			source := table + "\n\n后文\n"
			if !top {
				source = "前文\n\n" + table
			}
			a, tt := openLiveReader(t, source)
			st := a.ActiveTab().Editor
			if top {
				at := strings.Index(source, "A")
				st.Select(at, at)
				tt.Frame()
				tt.Key(0, ui.KeyLeft)
				tt.Frame()
				tt.Type(long)
			} else {
				at := strings.Index(source, "4") + 1
				st.Select(at, at)
				tt.Frame()
				tt.Key(0, ui.KeyRight)
				tt.Frame()
				tt.Type(long)
			}
			snap := st.Buffer.Snapshot()
			order := []string{"| A | B |", "| 1 | 2 |", "| 3 | 4 |", "后文"}
			key := ui.KeyDown
			if !top {
				order = []string{"| 3 | 4 |", "| 1 | 2 |", "| A | B |", "前文"}
				key = ui.KeyUp
			}
			for i, line := range order {
				tt.Key(0, key)
				tt.Frame()
				wantLine := snap.LineOf(strings.Index(st.Buffer.String(), line))
				pos := st.CursorPos()
				if pos.Line != wantLine {
					t.Fatalf("step %d with %v reached line %d, want %d", i, key, pos.Line, wantLine)
				}
				if i < len(order)-1 && pos.Col != 7 {
					t.Fatalf("step %d with %v reached column %d, want 7", i, key, pos.Col)
				}
			}
		})
	}
}

func TestLiveBlockInsertDeletingTextAboveBlockRestoresGap(t *testing.T) {
	for _, block := range []struct {
		name, source string
		bounds       func(*ui.Tester) (ui.Rect, bool)
	}{
		{
			name:   "image",
			source: "![图](missing.png)",
			bounds: func(tt *ui.Tester) (ui.Rect, bool) {
				return tt.Find("图片加载失败 · 图")
			},
		},
		{
			name:   "table",
			source: "| A | B |\n| --- | --- |\n| 1 | 2 |",
			bounds: func(tt *ui.Tester) (ui.Rect, bool) {
				cells := liveTableCells(tt)
				if len(cells) != 4 {
					return ui.Rect{}, false
				}
				return cells[0].Bounds, true
			},
		},
	} {
		for _, prefix := range []string{"\n", "\n\n"} {
			t.Run(block.name+"/"+strings.ReplaceAll(prefix, "\n", "newline"), func(t *testing.T) {
				source := prefix + block.source
				a, tt := openLiveReader(t, source)
				st := a.ActiveTab().Editor
				initial := func() ui.Rect {
					t.Helper()
					waitApp(t, tt, func() bool { _, ok := block.bounds(tt); return ok })
					result, _ := block.bounds(tt)
					return result
				}()
				at := len(prefix) - 1
				st.Select(at, at)
				tt.Frame()
				tt.Type("文")
				tt.Advance(120 * time.Millisecond)
				if got, want := st.Buffer.String(), strings.TrimSuffix(prefix, "\n")+"文\n\n"+block.source; got != want {
					t.Fatalf("typing above block gave %q, want %q", got, want)
				}
				tt.Type("字")
				tt.Advance(120 * time.Millisecond)
				tt.Key(0, ui.KeyBackspace)
				tt.Advance(120 * time.Millisecond)
				if got, want := st.Buffer.String(), strings.TrimSuffix(prefix, "\n")+"文\n\n"+block.source; got != want {
					t.Fatalf("deleting one character gave %q, want %q", got, want)
				}
				tt.Key(0, ui.KeyBackspace)
				tt.Advance(120 * time.Millisecond)
				if got := st.Buffer.String(); got != source {
					t.Fatalf("deleting the last character gave %q, want %q", got, source)
				}
				if after, ok := block.bounds(tt); !ok || abs(after.Y-initial.Y) > 1 {
					t.Fatalf("deleting text moved the %s from y %.1f to %.1f", block.name, initial.Y, after.Y)
				}
				st.Run(editor.Undo)
				tt.Frame()
				withText := strings.TrimSuffix(prefix, "\n") + "文\n\n" + block.source
				if got := st.Buffer.String(); got != withText {
					t.Fatalf("undo restored %q, want %q", got, withText)
				}
				tt.Key(0, ui.KeyBackspace)
				tt.Advance(120 * time.Millisecond)
				if got := st.Buffer.String(); got != source {
					t.Fatalf("deleting after undo gave %q, want %q", got, source)
				}
			})
		}
	}
}

func TestLiveBlockInsertDeleteKeepsUserBlankLineAboveBlock(t *testing.T) {
	for _, block := range []struct {
		name, source string
	}{
		{name: "image", source: "![图](missing.png)"},
		{name: "table", source: "| A | B |\n| --- | --- |\n| 1 | 2 |"},
	} {
		t.Run(block.name, func(t *testing.T) {
			const text = "前文"
			source := text + "\n\n" + block.source
			a, tt := openLiveReader(t, source)
			st := a.ActiveTab().Editor
			st.Select(0, len(text))
			tt.Frame()
			tt.Key(0, ui.KeyBackspace)
			if got, want := st.Buffer.String(), "\n\n"+block.source; got != want {
				t.Fatalf("deleting user text gave %q, want %q", got, want)
			}
		})
	}
}

func TestLiveBlockInsertDeletingTextAboveBlockAfterLineInsertionRestoresGap(t *testing.T) {
	for _, block := range []struct {
		name   string
		source string
	}{
		{name: "image", source: "![图](missing.png)"},
		{name: "table", source: "| A | B |\n| --- | --- |\n| 1 | 2 |"},
	} {
		for _, prefix := range []string{"", "\n"} {
			t.Run(block.name+"/"+strings.ReplaceAll(prefix, "\n", "newline"), func(t *testing.T) {
				a, tt := openLiveReader(t, prefix+block.source)
				st := a.ActiveTab().Editor
				if prefix == "" {
					if block.name == "image" {
						waitApp(t, tt, func() bool { return tt.HasText("图片加载失败 · 图") })
						picture, ok := tt.AccessByRole(ui.RoleImage, "图片加载失败 · 图")
						if !ok {
							t.Fatal("image placeholder is missing")
						}
						tt.ClickAt(picture.Bounds.Center())
					} else {
						at := strings.Index(block.source, "A")
						st.Select(at, at)
					}
					tt.Frame()
					tt.Key(0, ui.KeyLeft)
				} else {
					st.Select(0, 0)
				}
				tt.Frame()
				tt.Type("前")
				tt.Advance(120 * time.Millisecond)
				if got, want := st.Buffer.String(), "前\n\n"+block.source; got != want {
					t.Fatalf("typing above block gave %q, want %q", got, want)
				}
				st.Select(0, 0)
				tt.Frame()
				tt.Key(0, ui.KeyEnter)
				tt.Advance(120 * time.Millisecond)
				tt.Key(0, ui.KeyDelete)
				tt.Advance(120 * time.Millisecond)
				if got, want := st.Buffer.String(), prefix+"\n"+block.source; got != want {
					t.Fatalf("deleting text after inserting a line gave %q, want %q", got, want)
				}
			})
		}
	}
}

func TestLiveBlockInsertDeletingTextBelowBottomBlockRestoresOriginal(t *testing.T) {
	for _, block := range []struct {
		name, source string
		selectBlock  func(*ui.Tester, *editor.State)
	}{
		{
			name:   "image",
			source: "![图](missing.png)",
			selectBlock: func(tt *ui.Tester, _ *editor.State) {
				waitApp(t, tt, func() bool { return tt.HasText("图片加载失败 · 图") })
				picture, ok := tt.AccessByRole(ui.RoleImage, "图片加载失败 · 图")
				if !ok {
					t.Fatal("image placeholder is missing")
				}
				tt.ClickAt(picture.Bounds.Center())
			},
		},
		{
			name:   "table",
			source: "| A | B |\n| --- | --- |\n| 1 | 2 |",
			selectBlock: func(tt *ui.Tester, st *editor.State) {
				st.Select(st.Buffer.Len(), st.Buffer.Len())
				tt.Frame()
			},
		},
	} {
		t.Run(block.name, func(t *testing.T) {
			a, tt := openLiveReader(t, block.source)
			st := a.ActiveTab().Editor
			block.selectBlock(tt, st)
			tt.Key(0, ui.KeyRight)
			tt.Type("后")
			tt.Advance(120 * time.Millisecond)
			tt.Key(0, ui.KeyBackspace)
			tt.Advance(120 * time.Millisecond)
			if got := st.Buffer.String(); got != block.source {
				t.Fatalf("deleting text below block gave %q, want %q", got, block.source)
			}
			wantCaret := len(block.source)
			if block.name == "table" {
				wantCaret = len(block.source) - 2
			}
			if got := st.Cursor(); got != wantCaret {
				t.Fatalf("caret after deleting text below block = %d, want %d", got, wantCaret)
			}
		})
	}
}
