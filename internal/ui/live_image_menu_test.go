package ui

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/mdxeditor"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown/parser"

	"github.com/ywxzm03/Miora/internal/app"
	mdxmd "github.com/ywxzm03/Miora/internal/markdown"
	"github.com/ywxzm03/Miora/internal/media"
)

func TestLiveImageViewerOpensFromMenuAndDoubleClick(t *testing.T) {
	const source = "![测试图片](fixture.png)"
	live := &liveReader{
		st:  &editor.State{Buffer: editor.NewBuffer(source)},
		ctx: &previewRenderCtx{th: markdownTheme()},
	}
	pixels, err := png.Decode(bytes.NewReader(makeTestPNGBytes(t, 160, 80, liveImageFixtureColor)))
	if err != nil {
		t.Fatal(err)
	}
	bitmap := ui.NewBitmap(pixels)
	opened := 0
	tt := ui.NewTester(func() {
		live.liveImageItem(mdxmd.ImageItem{Src: "fixture.png", Alt: "测试图片", End: len(source)},
			liveRange{0, len(source)}, 640, imageLoadResult{status: imgReady, src: bitmap}, nil,
			func(title string, src ui.ImageSource) {
				if title != "测试图片" || src != bitmap {
					t.Errorf("viewer got the wrong image: %q, %v", title, src)
				}
				opened++
			}, liveImageStyles{}, editor.Block{}, 0, true, true)
	}, 640, 480)
	t.Cleanup(tt.Close)
	picture, ok := tt.Find("测试图片")
	if !ok {
		t.Fatal("rendered image is missing")
	}
	tt.ClickAt(picture.Center())
	if opened != 0 {
		t.Fatal("a single click opened the viewer")
	}
	tt.ClickCount(picture.Center(), 2)
	waitApp(t, tt, func() bool { return opened == 1 })
	if _, open := tt.AccessByRole(ui.RoleMenu, ""); open {
		t.Fatal("double click opened the image menu")
	}
	openLiveImageMenu(t, tt)
	if err := tt.Click("查看图片"); err != nil {
		t.Fatal(err)
	}
	waitApp(t, tt, func() bool { return opened == 2 })
}

func TestLiveImageViewerFitsImageWithMargin(t *testing.T) {
	for _, tc := range []struct {
		name          string
		width, height int
		initial       ui.Rect
		resized       ui.Rect
	}{
		{"wide", 160, 80, ui.Rect{X: 24, Y: 62, W: 352, H: 176}, ui.Rect{X: 18, Y: 144, W: 264, H: 132}},
		{"tall", 240, 480, ui.Rect{X: 134, Y: 18, W: 132, H: 264}, ui.Rect{X: 57.6, Y: 25.2, W: 184.8, H: 369.6}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			pixels := image.NewRGBA(image.Rect(0, 0, tc.width, tc.height))
			draw.Draw(pixels, pixels.Bounds(), image.NewUniform(liveImageFixtureColor), image.Point{}, draw.Src)
			bitmap := ui.NewBitmap(pixels)
			tt := ui.NewTester(func() { liveImageViewer("查看图片", bitmap) }, 400, 300)
			t.Cleanup(tt.Close)
			assertFit := func(want ui.Rect) {
				t.Helper()
				got, ok := tt.Find("查看图片")
				if !ok || abs(got.X-want.X) > 1 || abs(got.Y-want.Y) > 1 || abs(got.W-want.W) > 1 || abs(got.H-want.H) > 1 {
					t.Fatalf("image bounds = %+v, want %+v", got, want)
				}
				if pixel := tt.Image().RGBAAt(int(want.X)+3, int(want.Center().Y)); pixel != liveImageFixtureColor {
					t.Fatalf("image did not fill its fitted bounds: got pixel %v", pixel)
				}
			}
			tt.Frame()
			assertFit(tc.initial)
			tt.Resize(300, 420)
			tt.Frame()
			assertFit(tc.resized)
		})
	}
}

func TestLiveImageViewerZoomsWithPinchAndWheel(t *testing.T) {
	bitmap := ui.NewBitmap(image.NewRGBA(image.Rect(0, 0, 160, 80)))
	tt := ui.NewTester(func() { liveImageViewer("查看图片", bitmap) }, 400, 300)
	t.Cleanup(tt.Close)
	tt.Frame()
	picture, ok := tt.Find("查看图片")
	if !ok {
		t.Fatal("viewer has no image")
	}
	tt.Pinch(picture.Center(), 1.5)
	pinched, _ := tt.Find("查看图片")
	if abs(pinched.W-picture.W*1.5) > 1 || abs(pinched.H-picture.H*1.5) > 1 {
		t.Fatalf("pinch resized the image from %+v to %+v", picture, pinched)
	}
	tt.Scroll(pinched.Center(), 0, 40)
	scrolled, _ := tt.Find("查看图片")
	if scrolled.W >= pinched.W || scrolled.H >= pinched.H {
		t.Fatalf("scroll down did not zoom out: %+v to %+v", pinched, scrolled)
	}
	tt.Scroll(scrolled.Center(), 0, -40)
	zoomed, _ := tt.Find("查看图片")
	if abs(zoomed.W-pinched.W) > 1 || abs(zoomed.H-pinched.H) > 1 {
		t.Fatalf("opposite wheel steps did not restore zoom: %+v, want %+v", zoomed, pinched)
	}
}

func TestLiveImageMenuDeletesOnlyTheImage(t *testing.T) {
	a, tt, source := openLiveImageFixture(t, false)
	st := a.ActiveTab().Editor
	before := st.Buffer.String()
	openLiveImageMenu(t, tt)
	assertDrawnMenu(t, tt, []string{"复制图片", "查看图片", "缩放图片", "对齐方式", "查看源码", "删除图片"})
	if _, ok := tt.AccessByRole(ui.RoleSeparator, ""); !ok {
		t.Fatal("the deletion group has no separator")
	}
	if err := tt.Click("删除图片"); err != nil {
		t.Fatal(err)
	}
	if got, want := st.Buffer.String(), strings.Replace(before, source, "", 1); got != want {
		t.Fatalf("menu deletion = %q, want %q", got, want)
	}
	tt.Key(ui.Cmd, ui.KeyZ)
	if got := st.Buffer.String(); got != before {
		t.Fatalf("undo = %q, want %q", got, before)
	}
}

func TestLiveImageNavigationHasNoSideCarets(t *testing.T) {
	a, tt, source := openLiveImageFixture(t, false)
	st := a.ActiveTab().Editor
	text := st.Buffer.String()
	imageEnd := strings.Index(text, source) + len(source)
	before := strings.IndexByte(text, '\n') + 1
	after := strings.Index(text, "后续正文")
	picture, _ := tt.Find("测试图片")
	tt.ClickAt(picture.Center())
	for _, step := range []struct {
		key  ui.Key
		want int
	}{
		{ui.KeyLeft, before}, {ui.KeyRight, imageEnd},
		{ui.KeyRight, after}, {ui.KeyLeft, imageEnd},
	} {
		tt.Key(0, step.key)
		tt.Advance(250 * time.Millisecond)
		if got := st.Cursor(); got != step.want {
			t.Fatalf("%v placed caret at %d, want %d", step.key, got, step.want)
		}
	}
	tt.ClickAt(ui.Point{X: picture.X + picture.W + 20, Y: picture.Center().Y})
	if st.Cursor() != imageEnd {
		t.Fatalf("click beside the image placed caret at %d, want image selection %d", st.Cursor(), imageEnd)
	}
	if st.CursorShape != editor.CursorNone {
		t.Fatal("selected image leaves the editor caret visible")
	}
}

func TestLiveImageSelectionAndDelete(t *testing.T) {
	for _, tc := range []struct {
		name   string
		click  bool
		key    ui.Key
		remote bool
	}{
		{"clicked local image", true, ui.KeyBackspace, false},
		{"caret after remote image", false, ui.KeyDelete, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, tt, source := openLiveImageFixture(t, tc.remote)
			st := a.ActiveTab().Editor
			before := st.Buffer.String()
			end := strings.Index(before, source) + len(source)
			picture, _ := tt.Find("测试图片")
			rest := tt.Image()
			if tc.click {
				tt.ClickAt(picture.Center())
			} else {
				st.Select(end+1, end+1)
				tt.Frame()
				tt.Key(0, ui.KeyUp)
			}
			if got := st.Cursor(); got != end {
				t.Errorf("image caret = %d, want %d", got, end)
			}
			selected := tt.Image()
			x, y := int(picture.Center().X), int(picture.Y)
			blueBorder := false
			for row := y - 1; row <= y+2; row++ {
				pixel := selected.RGBAAt(x, row)
				if pixel != rest.RGBAAt(x, row) && pixel.B > 190 && int(pixel.B)-int(pixel.R) > 130 {
					blueBorder = true
				}
			}
			if !blueBorder {
				t.Error("selected image has no blue border")
			}
			tt.Key(0, tc.key)
			if got, want := st.Buffer.String(), strings.Replace(before, source, "", 1); got != want {
				t.Fatalf("delete = %q, want %q (caret before Delete should be at %d)", got, want, end)
			}
			tt.Key(ui.Cmd, ui.KeyZ)
			if got := st.Buffer.String(); got != before {
				t.Fatalf("undo = %q, want %q", got, before)
			}
		})
	}
}

func TestLiveBottomImageSelectionDeleteRemovesWholeSource(t *testing.T) {
	for _, tc := range []struct {
		name, trailing string
	}{
		{"without trailing newline", ""},
		{"with trailing newline", "\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, tt, source := openLiveImageFixture(t, false)
			st := a.ActiveTab().Editor
			const before = "上方正文\n\n"
			snap := st.Buffer.Snapshot()
			st.Buffer.Edit(editor.Edit{Start: 0, End: snap.Len(), Text: before + source + tc.trailing})
			waitApp(t, tt, func() bool {
				_, ok := tt.Find("测试图片")
				return ok
			})
			picture, _ := tt.Find("测试图片")
			tt.ClickAt(picture.Center())
			tt.Advance(250 * time.Millisecond)
			tt.Key(0, ui.KeyDelete)
			if got, want := st.Buffer.String(), before+tc.trailing; got != want {
				t.Fatalf("delete bottom image = %q, want %q", got, want)
			}
		})
	}
}

func TestLiveBottomImageDeleteSelectsThenDeletes(t *testing.T) {
	for _, key := range []struct {
		name string
		code ui.Key
	}{
		{"backspace", ui.KeyBackspace},
		{"delete", ui.KeyDelete},
	} {
		t.Run(key.name, func(t *testing.T) {
			a, tt, source := openLiveImageFixture(t, false)
			st := a.ActiveTab().Editor
			const before = "上方正文\n\n"
			snap := st.Buffer.Snapshot()
			st.Buffer.Edit(editor.Edit{Start: 0, End: snap.Len(), Text: before + source + "\n"})
			waitApp(t, tt, func() bool {
				_, ok := tt.Find("测试图片")
				return ok
			})
			picture, ok := tt.Find("测试图片")
			if !ok {
				t.Fatal("rendered image is missing")
			}
			rest := tt.Image()
			st.Select(st.Buffer.Len(), st.Buffer.Len())
			tt.Frame()
			tt.Key(0, key.code)
			if got, want := st.Buffer.String(), before+source+"\n"; got != want {
				t.Fatalf("first delete below image = %q, want %q", got, want)
			}
			end := strings.Index(before+source+"\n", source) + len(source)
			if got := st.Cursor(); got != end {
				t.Fatalf("first delete placed caret at %d, want image selection %d", got, end)
			}
			tt.Frame()
			selected := tt.Image()
			blueBorder := false
			x, y := int(picture.Center().X), int(picture.Y)
			for row := y - 1; row <= y+2; row++ {
				pixel := selected.RGBAAt(x, row)
				if pixel != rest.RGBAAt(x, row) && pixel.B > 190 && int(pixel.B)-int(pixel.R) > 130 {
					blueBorder = true
				}
			}
			if !blueBorder {
				t.Fatal("first delete did not select the image with a blue outline")
			}
			tt.Key(0, ui.KeyEnter)
			if got, want := st.Buffer.String(), before+source+"\n"; got != want || st.Cursor() != len(want) || st.CursorShape == editor.CursorNone {
				t.Fatalf("Enter left source %q and caret %d, want %q and a visible caret at %d", got, st.Cursor(), want, len(want))
			}
			tt.Key(0, key.code)
			tt.Advance(time.Second)
			tt.Key(0, key.code)
			if got, want := st.Buffer.String(), before+"\n"; got != want {
				t.Fatalf("second delete below image = %q, want %q", got, want)
			}
			tt.Advance(time.Second)
			if st.Cursor() != len(before) || st.CursorShape == editor.CursorNone {
				t.Fatalf("image deletion left caret at %d with shape %v, want visible caret at %d", st.Cursor(), st.CursorShape, len(before))
			}
		})
	}
}

func TestLiveImageKeepsRequiredSeparatorAfterHTMLImage(t *testing.T) {
	const image = `<img src="missing.png" alt="图">`
	const prose = "后文"
	for _, gap := range []string{"\n\n", "\n\n\n"} {
		a, tt := openLiveReader(t, image+gap+prose)
		st := a.ActiveTab().Editor
		st.Select(len(image+gap), len(image+gap))
		tt.Frame()
		tt.Key(0, ui.KeyBackspace)
		if got, want := st.Buffer.String(), image+"\n\n"+prose; got != want {
			t.Fatalf("deletion across %q gave %q, want %q", gap, got, want)
		}
		waitApp(t, tt, func() bool { return tt.HasText("图片加载失败 · 图") })
	}
}

func TestLiveImageKeepsRequiredSeparatorBeforeHTMLImage(t *testing.T) {
	const prose = "查找示例 software"
	const image = `<img src="missing.png" alt="图">`
	const wantSource = prose + "\n\n" + image + "\n"
	for _, test := range []struct {
		name, gap string
		key       ui.Key
		at, want  int
	}{
		{"backspace from blank", "\n\n", ui.KeyBackspace, len(prose) + 1, len(prose)},
		{"delete from blank", "\n\n", ui.KeyDelete, len(prose) + 1, len(wantSource) - 1},
		{"delete from prose end", "\n\n", ui.KeyDelete, len(prose), len(prose)},
		{"backspace from extra blank", "\n\n\n", ui.KeyBackspace, len(prose) + 2, len(prose) + 1},
	} {
		t.Run(test.name, func(t *testing.T) {
			a, tt := openLiveReader(t, prose+test.gap+image+"\n")
			st := a.ActiveTab().Editor
			waitApp(t, tt, func() bool { return tt.HasText("图片加载失败 · 图") })
			st.Select(test.at, test.at)
			tt.Frame()
			tt.Key(0, test.key)
			if got := st.Buffer.String(); got != wantSource {
				t.Fatalf("deletion produced %q, want %q", got, wantSource)
			}
			if got := st.Cursor(); got != test.want {
				t.Errorf("caret = %d, want %d", got, test.want)
			}
			waitApp(t, tt, func() bool { return tt.HasText("图片加载失败 · 图") })
		})
	}
}

func TestLiveImageDeleteAfterLeavingBlankLineAboveRemovesWholeSource(t *testing.T) {
	a, tt, source := openLiveImageFixture(t, false)
	st := a.ActiveTab().Editor
	const before = "上方正文\n\n"
	snap := st.Buffer.Snapshot()
	st.Buffer.Edit(editor.Edit{Start: 0, End: snap.Len(), Text: before + source + "\n"})
	waitApp(t, tt, func() bool {
		_, ok := tt.Find("测试图片")
		return ok
	})
	picture, _ := tt.Find("测试图片")
	tt.ClickAt(picture.Center())
	tt.Advance(250 * time.Millisecond)
	tt.Key(0, ui.KeyLeft)
	tt.Key(0, ui.KeyDelete)
	tt.Key(0, ui.KeyDelete)
	if got, want := st.Buffer.String(), "上方正文\n\n"; got != want {
		t.Fatalf("delete image after removing blank line = %q, want %q", got, want)
	}
}

func TestLiveImageInputDeletesFromSourceStart(t *testing.T) {
	const source = "![测试图片](fixture.png)"
	live := &liveReader{
		st:         &editor.State{Buffer: editor.NewBuffer(source)},
		projection: liveProjection{doc: parser.New(mdxmd.PreviewExtensions)},
		ctx:        &previewRenderCtx{th: markdownTheme()},
	}
	snap := live.st.Buffer.Snapshot()
	live.projection.read(snap)
	live.version, live.ready = snap.Version(), true
	live.st.Select(0, 0)
	if !live.imageInput(editor.InputEvent{Kind: editor.InputKeyDown, Key: ui.KeyDelete}) {
		t.Fatal("Delete at image source start was not handled")
	}
	if got := live.st.Buffer.String(); got != "" {
		t.Fatalf("buffer after Delete = %q, want empty", got)
	}
}

func TestLiveInlineImageDeleteRemovesWholeMarker(t *testing.T) {
	const before = "上方正文\n"
	const source = "![测试图片](fixture.png)"
	const after = "\n"
	live := &liveReader{
		st:         &editor.State{Buffer: editor.NewBuffer(before + source + after)},
		projection: liveProjection{doc: parser.New(mdxmd.PreviewExtensions)},
		ctx:        &previewRenderCtx{th: markdownTheme()},
	}
	snap := live.st.Buffer.Snapshot()
	live.projection.read(snap)
	start := strings.Index(before+source+after, source)
	live.st.Select(start, start)
	if !live.moveAcrossInlineMarker(editor.InputEvent{Kind: editor.InputKeyDown, Key: ui.KeyDelete}) {
		t.Fatal("Delete at inline image start was not handled")
	}
	if got, want := live.st.Buffer.String(), before+after; got != want {
		t.Fatalf("buffer after inline image Delete = %q, want %q", got, want)
	}
}

func TestLiveImageSelectionFramesDisplayedPixels(t *testing.T) {
	a, tt, source := openLiveImageFixtureSize(t, false, 1764, 374)
	st := a.ActiveTab().Editor
	tt.SetScale(2)
	tt.Advance(250 * time.Millisecond)
	picture, ok := tt.Find("测试图片")
	if !ok {
		t.Fatal("wide image is missing")
	}
	before := tt.Image()
	var content image.Rectangle
	for y := before.Bounds().Min.Y; y < before.Bounds().Max.Y; y++ {
		for x := before.Bounds().Min.X; x < before.Bounds().Max.X; x++ {
			if before.RGBAAt(x, y) == liveImageFixtureColor {
				content = content.Union(image.Rect(x, y, x+1, y+1))
			}
		}
	}
	if content.Empty() {
		t.Fatal("wide image has no displayed pixels")
	}
	center := content.Min.Add(content.Size().Div(2))
	tt.ClickAt(ui.Point{X: float32(center.X) / 2, Y: float32(center.Y) / 2})
	end := strings.Index(st.Buffer.String(), source) + len(source)
	if st.Cursor() != end {
		t.Fatalf("click placed caret at %d, want image end %d", st.Cursor(), end)
	}
	tt.Advance(250 * time.Millisecond)
	after := tt.Image()
	for _, probe := range []struct {
		name string
		at   image.Point
		step image.Point
	}{
		{"top", image.Pt(center.X, content.Min.Y), image.Pt(0, 1)},
		{"bottom", image.Pt(center.X, content.Max.Y-1), image.Pt(0, 1)},
		{"left", image.Pt(content.Min.X, center.Y), image.Pt(1, 0)},
		{"right", image.Pt(content.Max.X-1, center.Y), image.Pt(1, 0)},
	} {
		found := false
		for delta := -2; delta <= 2; delta++ {
			pos := probe.at.Add(probe.step.Mul(delta))
			if pixel := after.RGBAAt(pos.X, pos.Y); pixel != before.RGBAAt(pos.X, pos.Y) &&
				pixel.B > 190 && int(pixel.B)-int(pixel.R) > 130 {
				found = true
			}
		}
		if !found {
			t.Errorf("missing thin blue border on %s of displayed image at %v (image %v, element %+v)", probe.name, probe.at, content, picture)
		}
	}
}

func TestLiveImageMenuOpensAndClosesWithoutAnimation(t *testing.T) {
	_, tt, _ := openLiveImageFixture(t, false)
	rest := tt.Image()
	picture, _ := tt.Find("测试图片")
	tt.RightClickAt(picture.Center())
	row, ok := tt.Find("查看源码")
	if !ok {
		t.Fatal("source menu item is missing")
	}
	area := image.Rect(int(row.X+10), int(row.Y+4), int(row.X+75), int(row.Y+row.H-4))
	opened := tt.Image()
	tt.Advance(200 * time.Millisecond)
	if !sameRectPixels(opened, tt.Image(), area) {
		t.Error("the first menu frame differs from the settled frame")
	}
	tt.Key(0, ui.KeyEscape)
	if !sameRectPixels(rest, tt.Image(), area) {
		t.Error("menu pixels remain in the frame after closing")
	}
}

func sameRectPixels(a, b *image.RGBA, area image.Rectangle) bool {
	width := area.Dx() * 4
	for y := area.Min.Y; y < area.Max.Y; y++ {
		offA := a.PixOffset(area.Min.X, y)
		offB := b.PixOffset(area.Min.X, y)
		if !bytes.Equal(a.Pix[offA:offA+width], b.Pix[offB:offB+width]) {
			return false
		}
	}
	return true
}

func TestLiveImageMenuCopiesLocalAndRemoteImage(t *testing.T) {
	for _, kind := range []string{"local", "remote"} {
		t.Run(kind, func(t *testing.T) {
			_, tt, _ := openLiveImageFixture(t, kind == "remote")
			openLiveImageMenu(t, tt)
			assertDrawnMenu(t, tt, []string{"复制图片", "查看图片", "缩放图片", "对齐方式", "查看源码", "删除图片"})
			if _, ok := tt.Find("50%"); ok {
				t.Fatal("zoom presets should only appear in the zoom submenu")
			}
			if err := tt.Click("复制图片"); err != nil {
				t.Fatal(err)
			}
			waitApp(t, tt, func() bool {
				_, ok := tt.ClipboardData().Preferred(transfer.PNG)
				return ok
			})
			data, err := tt.ClipboardData().Read(transfer.PNG)
			if err != nil {
				t.Fatal(err)
			}
			picture, err := png.Decode(bytes.NewReader(data))
			if err != nil {
				t.Fatal(err)
			}
			if bounds := picture.Bounds(); bounds.Dx() != 160 || bounds.Dy() != 80 {
				t.Fatalf("copied image is %v, want the original 160×80 pixels", bounds)
			}
			if got := color.RGBAModel.Convert(picture.At(10, 10)); got != liveImageFixtureColor {
				t.Fatalf("copied image pixel = %v, want %v", got, liveImageFixtureColor)
			}
			if _, _, _, alpha := picture.At(0, 0).RGBA(); alpha != 0 {
				t.Fatalf("copied image lost transparency: alpha = %d", alpha)
			}
		})
	}
}

func TestLiveImageAlignMenuRewritesMarkdownSource(t *testing.T) {
	a, tt, source := openLiveImageFixture(t, false)
	st := a.ActiveTab().Editor
	picture, ok := tt.Find("测试图片")
	if !ok {
		t.Fatal("rendered image is missing")
	}
	leftX := picture.X
	openAlign := func() {
		t.Helper()
		openLiveImageMenu(t, tt)
		if err := tt.Hover("对齐方式"); err != nil {
			t.Fatal(err)
		}
		tt.Advance(500 * time.Millisecond)
	}
	openAlign()
	for _, label := range []string{"左对齐", "居中对齐", "右对齐"} {
		if _, ok := tt.AccessByRole(ui.RoleMenuItemRadio, label); !ok {
			t.Errorf("align submenu is missing %q", label)
		}
	}
	if !tt.Checked("左对齐") {
		t.Fatal("default image alignment is not marked as left")
	}
	if err := tt.Click("居中对齐"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(250 * time.Millisecond)
	if got, want := st.Buffer.String(), "# 图片验收\n\n"+source+"{align=center}\n\n后续正文\n"; got != want {
		t.Fatalf("centered source = %q, want %q", got, want)
	}
	if tt.HasText("{align=center}") {
		t.Fatal("center alignment syntax is visible in live rendering")
	}
	centered, ok := tt.Find("测试图片")
	if !ok {
		t.Fatal("centered image is missing")
	}
	if want := leftX + (st.TextWidth()-centered.W)/2; abs(centered.X-want) > 1 {
		t.Fatalf("centered image X = %g, want %g", centered.X, want)
	}
	openAlign()
	if !tt.Checked("居中对齐") {
		t.Fatal("centered alignment is not marked in the menu")
	}
	if err := tt.Click("右对齐"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(250 * time.Millisecond)
	if got, want := st.Buffer.String(), "# 图片验收\n\n"+source+"{align=right}\n\n后续正文\n"; got != want {
		t.Fatalf("right-aligned source = %q, want %q", got, want)
	}
	if tt.HasText("{align=right}") {
		t.Fatal("right alignment syntax is visible in live rendering")
	}
	right, ok := tt.Find("测试图片")
	if !ok {
		t.Fatal("right-aligned image is missing")
	}
	if want := leftX + st.TextWidth() - right.W; abs(right.X-want) > 1 {
		t.Fatalf("right-aligned image X = %g, want %g", right.X, want)
	}
	openAlign()
	if err := tt.Click("左对齐"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(250 * time.Millisecond)
	if got, want := st.Buffer.String(), "# 图片验收\n\n"+source+"\n\n后续正文\n"; got != want {
		t.Fatalf("left-aligned source = %q, want %q", got, want)
	}
	left, ok := tt.Find("测试图片")
	if !ok {
		t.Fatal("left-aligned image is missing")
	}
	if abs(left.X-leftX) > 1 {
		t.Fatalf("left-aligned image X = %g, want %g", left.X, leftX)
	}
}

func TestLiveImageAlignTransitionMovesSmoothly(t *testing.T) {
	a, tt, _ := openLiveImageFixture(t, false)
	st := a.ActiveTab().Editor
	picture, ok := tt.Find("测试图片")
	if !ok {
		t.Fatal("rendered image is missing")
	}
	startX := picture.X
	openLiveImageMenu(t, tt)
	if err := tt.Hover("对齐方式"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(500 * time.Millisecond)
	if err := tt.Click("右对齐"); err != nil {
		t.Fatal(err)
	}
	targetX := startX + st.TextWidth() - picture.W
	tt.Advance(60 * time.Millisecond)
	moving, ok := tt.Find("测试图片")
	if !ok {
		t.Fatal("image disappeared during alignment transition")
	}
	if moving.X <= startX+1 || moving.X >= targetX-1 {
		t.Fatalf("image X = %g during transition, want between %g and %g", moving.X, startX, targetX)
	}
	tt.Advance(workspaceMotion.Duration)
	settled, ok := tt.Find("测试图片")
	if !ok {
		t.Fatal("image disappeared after alignment transition")
	}
	if abs(settled.X-targetX) > 1 {
		t.Fatalf("settled image X = %g, want %g", settled.X, targetX)
	}
}

func TestLiveImageAlignMenuRewritesHTMLAndCSS(t *testing.T) {
	const img = `<img src="fixture.png" alt="测试图片">`
	for _, tc := range []struct {
		name, markup, item, want string
	}{
		{
			name:   "align attribute",
			markup: `<p align="center">` + img + `</p>`,
			item:   "右对齐",
			want:   `<p align="right">` + img + `</p>`,
		},
		{
			name:   "css text-align",
			markup: `<p style="text-align: center">` + img + `</p>`,
			item:   "右对齐",
			want:   `<p style="text-align: right">` + img + `</p>`,
		},
		{
			name:   "bare image wraps",
			markup: img,
			item:   "居中对齐",
			want:   `<p align="center">` + img + `</p>`,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, tt, _ := openLiveImageFixture(t, false)
			st := a.ActiveTab().Editor
			const before = "# 图片验收\n\n"
			const after = "\n\n后续正文\n"
			snap := st.Buffer.Snapshot()
			st.Buffer.Edit(editor.Edit{Start: snap.LineStart(2), End: snap.LineEnd(2), Text: tc.markup})
			tt.Advance(250 * time.Millisecond)
			if _, ok := tt.Find("测试图片"); !ok {
				t.Fatal("HTML image is missing")
			}
			openLiveImageMenu(t, tt)
			if err := tt.Hover("对齐方式"); err != nil {
				t.Fatal(err)
			}
			tt.Advance(500 * time.Millisecond)
			if err := tt.Click(tc.item); err != nil {
				t.Fatal(err)
			}
			tt.Advance(250 * time.Millisecond)
			if got, want := st.Buffer.String(), before+tc.want+after; got != want {
				t.Fatalf("aligned source = %q, want %q", got, want)
			}
			if _, ok := tt.Find("测试图片"); !ok {
				t.Fatal("image disappeared after changing its alignment")
			}
		})
	}
}

func TestLiveImageDeleteRemovesAlignmentSyntax(t *testing.T) {
	a, tt, source := openLiveImageFixture(t, false)
	st := a.ActiveTab().Editor
	const before = "# 图片验收\n\n"
	const after = "\n\n后续正文\n"
	openAlign := func() {
		t.Helper()
		openLiveImageMenu(t, tt)
		if err := tt.Hover("对齐方式"); err != nil {
			t.Fatal(err)
		}
		tt.Advance(500 * time.Millisecond)
	}
	openAlign()
	if err := tt.Click("居中对齐"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(250 * time.Millisecond)
	aligned := source + "{align=center}"
	if got, want := st.Buffer.String(), before+aligned+after; got != want {
		t.Fatalf("aligned source = %q, want %q", got, want)
	}
	openLiveImageMenu(t, tt)
	if err := tt.Click("删除图片"); err != nil {
		t.Fatal(err)
	}
	if got, want := st.Buffer.String(), before+after; got != want {
		t.Fatalf("source after deleting aligned image = %q, want %q", got, want)
	}
	tt.Key(ui.Cmd, ui.KeyZ)
	if got, want := st.Buffer.String(), before+aligned+after; got != want {
		t.Fatalf("undo restored %q, want %q", got, want)
	}
}

func TestLiveImageDeleteRemovesHTMLAlignmentWrapper(t *testing.T) {
	const img = `<img src="fixture.png" alt="测试图片">`
	const markup = `<p align="center">` + img + `</p>`
	a, tt, _ := openLiveImageFixture(t, false)
	st := a.ActiveTab().Editor
	const before = "# 图片验收\n\n"
	const after = "\n\n后续正文\n"
	snap := st.Buffer.Snapshot()
	st.Buffer.Edit(editor.Edit{Start: snap.LineStart(2), End: snap.LineEnd(2), Text: markup})
	tt.Advance(250 * time.Millisecond)
	openLiveImageMenu(t, tt)
	if err := tt.Click("删除图片"); err != nil {
		t.Fatal(err)
	}
	if got, want := st.Buffer.String(), before+after; got != want {
		t.Fatalf("source after deleting wrapped HTML image = %q, want %q", got, want)
	}
}

func TestLiveImageZoomUsesSubmenuAndCustomInput(t *testing.T) {
	a, tt, _ := openLiveImageFixture(t, false)
	openZoom := func() {
		openLiveImageMenu(t, tt)
		if err := tt.Hover("缩放图片"); err != nil {
			t.Fatal(err)
		}
		tt.Advance(500 * time.Millisecond)
	}
	openZoom()
	for _, label := range []string{"25%", "33%", "50%", "67%", "100%", "150%", "200%", "自定义"} {
		role := ui.RoleMenuItemRadio
		if label == "自定义" {
			role = ui.RoleMenuItem
		}
		if _, ok := tt.AccessByRole(role, label); !ok {
			t.Errorf("zoom submenu is missing %q", label)
		}
	}
	if err := tt.Click("50%"); err != nil {
		t.Fatal(err)
	}
	assertLiveImageWidth(t, tt, 80)
	const zoomed = `<img src="fixture.png" alt="测试图片" style="zoom: 50%;">`
	if got, want := a.ActiveTab().Editor.Buffer.String(), "# 图片验收\n\n"+zoomed+"\n\n后续正文\n"; got != want {
		t.Fatalf("zoom source = %q, want %q", got, want)
	}
	openLiveImageMenu(t, tt)
	if err := tt.Click("查看源码"); err != nil {
		t.Fatal(err)
	}
	if field, ok := tt.AccessByRole(ui.RoleTextField, "图片源码"); !ok || field.Value != zoomed {
		t.Fatalf("image source after zoom = %+v, want %q", field, zoomed)
	}
	tt.Key(0, ui.KeyEscape)
	tt.Advance(250 * time.Millisecond)
	openZoom()
	if err := tt.Click("自定义"); err != nil {
		t.Fatal(err)
	}
	if _, ok := tt.AccessByRole(ui.RoleTextField, "自定义缩放"); !ok {
		t.Fatal("custom zoom input is missing")
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("75")
	tt.Key(0, ui.KeyEnter)
	assertLiveImageWidth(t, tt, 120)
	if got := a.ActiveTab().Editor.Buffer.String(); !strings.Contains(got, `style="zoom: 75%;"`) {
		t.Fatalf("custom zoom source = %q, want zoom: 75%%", got)
	}
}

func TestLiveImageZoomTransitionResizesSmoothly(t *testing.T) {
	for _, test := range []struct {
		name, markup, preset string
		scale                float32
		reduced              bool
	}{
		{name: "Markdown shrink", preset: "50%", scale: 0.5},
		{
			name: "CSS grow", preset: "150%", scale: 1.5,
			markup: `<img src="fixture.png" alt="测试图片" style="width: 40%; height: 80px;">`,
		},
		{name: "reduced motion", preset: "50%", scale: 0.5, reduced: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			a, tt, _ := openLiveImageFixture(t, false)
			tt.SetReduceMotion(test.reduced)
			st := a.ActiveTab().Editor
			if test.markup != "" {
				snap := st.Buffer.Snapshot()
				st.Buffer.Edit(editor.Edit{Start: snap.LineStart(2), End: snap.LineEnd(2), Text: test.markup})
				tt.Frame()
			}
			picture, ok := tt.Find("测试图片")
			if !ok {
				t.Fatal("rendered image is missing")
			}
			textY := func() float32 {
				at := strings.Index(st.Buffer.String(), "后续正文")
				rect, ok := st.Rect(at)
				if at < 0 || !ok {
					t.Fatal("text following the image has no layout")
				}
				return rect.Y
			}
			beforeY := textY()
			openLiveImageMenu(t, tt)
			if err := tt.Hover("缩放图片"); err != nil {
				t.Fatal(err)
			}
			tt.Advance(500 * time.Millisecond)
			if err := tt.Click(test.preset); err != nil {
				t.Fatal(err)
			}
			startY := textY()
			start, ok := tt.Find("测试图片")
			if !ok {
				t.Fatal("image disappeared in the first frame")
			}
			tt.Advance(55 * time.Millisecond)
			moving, ok := tt.Find("测试图片")
			if !ok {
				t.Fatal("image disappeared during zoom transition")
			}
			middleY := textY()
			blockHeight := float32(st.LineTop(3) - st.LineTop(2))
			tt.Advance(workspaceMotion.Duration)
			settled, ok := tt.Find("测试图片")
			if !ok {
				t.Fatal("image disappeared after zoom transition")
			}
			endY := textY()
			wantW, wantH := picture.W*test.scale, picture.H*test.scale
			if abs(settled.W-wantW) > 1 || abs(settled.H-wantH) > 1 {
				t.Fatalf("settled image = %gx%g, want %gx%g", settled.W, settled.H, wantW, wantH)
			}
			if test.reduced {
				if start != settled || moving != settled || startY != endY || middleY != endY {
					t.Fatalf("reduced motion changed geometry after the first frame: %+v, %+v, %+v", start, moving, settled)
				}
				return
			}
			for _, frame := range []struct {
				name                       string
				before, start, middle, end float32
			}{
				{"image width", picture.W, start.W, moving.W, settled.W},
				{"image height", picture.H, start.H, moving.H, settled.H},
				{"following text Y", beforeY, startY, middleY, endY},
			} {
				if abs(frame.start-frame.before) > 2 || frame.middle <= min(frame.before, frame.end)+2 ||
					frame.middle >= max(frame.before, frame.end)-2 {
					t.Errorf("%s did not change smoothly: before %.1f, first %.1f, middle %.1f, end %.1f",
						frame.name, frame.before, frame.start, frame.middle, frame.end)
				}
			}
			if abs(blockHeight-moving.H) > 2 {
				t.Fatalf("image block reserves %g high during transition, image renders %g high", blockHeight, moving.H)
			}
		})
	}
}

func TestLiveImageZoomRewritesSource(t *testing.T) {
	for _, tc := range []struct {
		name, markup, want string
		width              float32
		textDiv            float32
	}{
		{
			name:   "HTML width",
			markup: `<img src="fixture.png" alt="测试图片" width="300">`,
			want:   `<img src="fixture.png" alt="测试图片" width="300" style="zoom: 50%;">`,
			width:  150,
		},
		{
			name:    "CSS keeps width and height",
			markup:  `<img src="fixture.png" alt="测试图片" style="width: 50%; height: auto;">`,
			want:    `<img src="fixture.png" alt="测试图片" style="width: 50%; height: auto; zoom: 50%;">`,
			textDiv: 4,
		},
		{
			name:    "CSS replaces existing zoom",
			markup:  `<img src="fixture.png" alt="测试图片" style="width: 50%; zoom: 25%; height: auto;">`,
			want:    `<img src="fixture.png" alt="测试图片" style="width: 50%; zoom: 50%; height: auto;">`,
			textDiv: 4,
		},
		{
			name:   "Markdown image",
			markup: `![测试图片](fixture.png)`,
			want:   `<img src="fixture.png" alt="测试图片" style="zoom: 50%;">`,
			width:  80,
		},
		{
			name:   "centered Markdown image",
			markup: `![测试图片](fixture.png){align=center}`,
			want:   `<p align="center"><img src="fixture.png" alt="测试图片" style="zoom: 50%;"></p>`,
			width:  80,
		},
		{
			name:   "linked Markdown image",
			markup: `[![测试图片](fixture.png)](https://example.org)`,
			want:   `<a href="https://example.org"><img src="fixture.png" alt="测试图片" style="zoom: 50%;"></a>`,
			width:  80,
		},
		{
			name:   "right-aligned linked Markdown image",
			markup: `[![测试图片](fixture.png)](https://example.org){align=right}`,
			want:   `<p align="right"><a href="https://example.org"><img src="fixture.png" alt="测试图片" style="zoom: 50%;"></a></p>`,
			width:  80,
		},
		{
			name:   "Markdown badge row",
			markup: `[![测试图片](fixture.png)](https://example.org) [![第二张](fixture.png)](https://example.org)`,
			want:   `<a href="https://example.org"><img src="fixture.png" alt="测试图片" style="zoom: 50%;"></a> <a href="https://example.org"><img src="fixture.png" alt="第二张"></a>`,
			width:  80,
		},
		{
			name:   "centered Markdown badge row",
			markup: `[![测试图片](fixture.png)](https://example.org) [![第二张](fixture.png)](https://example.org){align=center}`,
			want:   `<p align="center"><a href="https://example.org"><img src="fixture.png" alt="测试图片" style="zoom: 50%;"></a> <a href="https://example.org"><img src="fixture.png" alt="第二张"></a></p>`,
			width:  80,
		},
		{
			name:   "HTML alignment wrapper",
			markup: `<p align="right"><img src="fixture.png" alt="测试图片"></p>`,
			want:   `<p align="right"><img src="fixture.png" alt="测试图片" style="zoom: 50%;"></p>`,
			width:  80,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, tt, _ := openLiveImageFixture(t, false)
			st := a.ActiveTab().Editor
			const before = "# 图片验收\n\n"
			const after = "\n\n后续正文\n"
			st.Buffer.Edit(editor.Edit{Start: len(before), End: st.Buffer.Snapshot().LineEnd(2), Text: tc.markup})
			tt.Advance(250 * time.Millisecond)
			openLiveImageMenu(t, tt)
			if err := tt.Hover("缩放图片"); err != nil {
				t.Fatal(err)
			}
			tt.Advance(500 * time.Millisecond)
			if err := tt.Click("50%"); err != nil {
				t.Fatal(err)
			}
			tt.Advance(250 * time.Millisecond)
			if got, want := st.Buffer.String(), before+tc.want+after; got != want {
				t.Fatalf("zoomed source = %q, want %q", got, want)
			}
			wantWidth := tc.width
			if tc.textDiv > 0 {
				wantWidth = st.TextWidth() / tc.textDiv
			}
			assertLiveImageWidth(t, tt, wantWidth)
		})
	}
}

func TestLiveImageZoomSurvivesEditsBeforeImage(t *testing.T) {
	a, tt, _ := openLiveImageFixture(t, false)
	openZoom := func() {
		openLiveImageMenu(t, tt)
		if err := tt.Hover("缩放图片"); err != nil {
			t.Fatal(err)
		}
		tt.Advance(500 * time.Millisecond)
	}
	openZoom()
	if err := tt.Click("50%"); err != nil {
		t.Fatal(err)
	}
	assertLiveImageWidth(t, tt, 80)

	a.ActiveTab().Editor.Buffer.Edit(editor.Edit{Start: 0, End: 0, Text: "# 上方新增\n\n"})
	assertLiveImageWidth(t, tt, 80)
}

func TestLiveImageZoomPreservesSelection(t *testing.T) {
	a, tt, _ := openLiveImageFixture(t, false)
	st := a.ActiveTab().Editor
	picture, ok := tt.Find("测试图片")
	if !ok {
		t.Fatal("rendered image is missing")
	}
	tt.ClickAt(picture.Center())
	tt.Advance(250 * time.Millisecond)
	openLiveImageMenu(t, tt)
	if err := tt.Hover("缩放图片"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(500 * time.Millisecond)
	if err := tt.Click("50%"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(250 * time.Millisecond)
	if got := st.Buffer.String(); !strings.Contains(got, `style="zoom: 50%;"`) {
		t.Fatalf("zoomed source = %q", got)
	}
	tt.Key(0, ui.KeyDelete)
	if got := st.Buffer.String(); strings.Contains(got, "<img") {
		t.Fatalf("selected zoomed image was not deleted: %q", got)
	}
}

func TestLiveImagesRenderMarkdownHTMLAndCSS(t *testing.T) {
	a, tt, _ := openLiveImageFixture(t, false)
	st := a.ActiveTab().Editor
	const label = `alt="测试图片"`
	for _, tc := range []struct {
		name, markup string
		width, ratio float32
	}{
		{"Markdown", `![测试图片](fixture.png)`, 160, 2},
		{"HTML width", `<img src="fixture.png" ` + label + ` width="300">`, 300, 2},
		{"CSS percent", `<img src="fixture.png" ` + label + ` style="width: 50%; height: auto;">`, 0, 2},
		{"CSS overrides HTML", `<img src="fixture.png" ` + label + ` width="300" height="100" style="width: 50%; height: auto;">`, 0, 2},
		{"CSS restores natural size", `<img src="fixture.png" ` + label + ` width="300" height="100" style="width: auto; height: auto;">`, 160, 2},
		{"CSS zoom and HTML width", `<img src="fixture.png" ` + label + ` width="300" style="zoom: 50%;">`, 150, 2},
		{"CSS zoom and percent width", `<img src="fixture.png" ` + label + ` style="width: 50%; zoom: 50%;">`, -1, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			snap := st.Buffer.Snapshot()
			st.Buffer.Edit(editor.Edit{Start: snap.LineStart(2), End: snap.LineEnd(2), Text: tc.markup})
			tt.Advance(250 * time.Millisecond)
			picture, ok := tt.Find("测试图片")
			if !ok {
				t.Fatalf("image did not render from %q", tc.markup)
			}
			want := tc.width
			if want == 0 {
				want = st.TextWidth() / 2
			} else if want < 0 {
				want = st.TextWidth() / 4
			}
			if abs(picture.W-want) > 1 || abs(picture.H-want/tc.ratio) > 1 {
				t.Fatalf("image = %gx%g, want %gx%g", picture.W, picture.H, want, want/tc.ratio)
			}
		})
	}
}

func TestLiveImagePercentWidthReservesItsHeightAfterResize(t *testing.T) {
	a, tt, _ := openLiveImageFixture(t, false)
	st := a.ActiveTab().Editor
	const source = `<img src="fixture.png" alt="百分比图片" style="width: 50%; height: auto;">` +
		"\n\n![后续图片](fixture.png)\n"
	st.Buffer.Edit(editor.Edit{Start: 0, End: st.Buffer.Snapshot().Len(), Text: source})
	for _, width := range []float32{1080, 920} {
		tt.Resize(width, 700)
		tt.Advance(250 * time.Millisecond)
		picture, ok := tt.Find("百分比图片")
		following, next := tt.Find("后续图片")
		if !ok || !next || abs(picture.W-st.TextWidth()/2) > 1 || following.Y < picture.Y+picture.H {
			t.Fatalf("at window width %g: image %+v and next image %+v, editor text width %g", width, picture, following, st.TextWidth())
		}
	}
}

func TestLiveImageBlockHeightMatchesScaledImage(t *testing.T) {
	a, tt, _ := openLiveImageFixtureSize(t, false, 1768, 374)
	st := a.ActiveTab().Editor
	for _, width := range []float32{1080, 920} {
		tt.Resize(width, 700)
		tt.Advance(250 * time.Millisecond)
		picture, ok := tt.Find("测试图片")
		if !ok {
			t.Fatal("rendered image is missing")
		}
		got := float32(st.LineTop(3) - st.LineTop(2))
		if abs(got-picture.H) > 1 {
			t.Fatalf("at width %g, image block reserves %g high, image renders %g high", width, got, picture.H)
		}
	}
}

func TestLiveHTMLAndCSSImagesUseImageContextMenu(t *testing.T) {
	for _, markup := range []string{
		`<img src="fixture.png" width="300">`,
		`<img src="fixture.png" style="width: 50%; height: auto;">`,
	} {
		t.Run(markup, func(t *testing.T) {
			a, tt, _ := openLiveImageFixture(t, false)
			st := a.ActiveTab().Editor
			const before = "# 图片验收\n\n"
			const after = "\n\n后续正文\n"
			st.Buffer.Edit(editor.Edit{Start: len(before), End: st.Buffer.Snapshot().LineEnd(2), Text: markup})
			waitApp(t, tt, func() bool {
				_, ok := tt.AccessByRole(ui.RoleImage, "图片")
				return ok
			})
			openMenu := func() {
				t.Helper()
				picture, ok := tt.AccessByRole(ui.RoleImage, "图片")
				if !ok {
					t.Fatal("HTML image is missing")
				}
				tt.RightClickAt(picture.Bounds.Center())
				assertDrawnMenu(t, tt, []string{"复制图片", "查看图片", "缩放图片", "对齐方式", "查看源码", "删除图片"})
			}
			openMenu()
			if err := tt.Click("查看源码"); err != nil {
				t.Fatal(err)
			}
			field, ok := tt.AccessByRole(ui.RoleTextField, "图片源码")
			if !ok || field.ReadOnly || field.Value != markup {
				t.Fatalf("image source field = %+v, want editable %q", field, markup)
			}
			tt.Key(0, ui.KeyEscape)
			tt.Advance(250 * time.Millisecond)
			openMenu()
			if err := tt.Click("删除图片"); err != nil {
				t.Fatal(err)
			}
			if got := st.Buffer.String(); got != before+after {
				t.Fatalf("delete affected other content: %q", got)
			}
			tt.Key(ui.Cmd, ui.KeyZ)
			if got := st.Buffer.String(); got != before+markup+after {
				t.Fatalf("undo restored %q", got)
			}
		})
	}
}

func TestLivePastedImageUsesImageContextMenu(t *testing.T) {
	a, tt := openLiveReader(t, "# 图片验收\n\n后续正文\n")
	st := a.ActiveTab().Editor
	before := strings.TrimSpace(st.Buffer.String())
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, image.NewRGBA(image.Rect(0, 0, 160, 80))); err != nil {
		t.Fatal(err)
	}
	tt.SetClipboardData(transfer.New(transfer.NewItem(transfer.Bytes(transfer.PNG, encoded.Bytes()))))
	end := st.Buffer.Snapshot().Len()
	st.Select(end, end)
	tt.Key(ui.Cmd, ui.KeyV)
	waitApp(t, tt, func() bool {
		_, ok := tt.AccessByRole(ui.RoleImage, "图片")
		return ok
	})
	picture, ok := tt.AccessByRole(ui.RoleImage, "图片")
	if !ok {
		t.Fatal("pasted image is missing")
	}
	tt.RightClickAt(picture.Bounds.Center())
	assertDrawnMenu(t, tt, []string{"复制图片", "查看图片", "缩放图片", "对齐方式", "查看源码", "删除图片"})
	if err := tt.Click("删除图片"); err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(st.Buffer.String()); got != before {
		t.Fatalf("deleting pasted image left %q, want %q", got, before)
	}
}

func TestLiveImageMarkdownSourceIsEditableInPopover(t *testing.T) {
	a, tt, source := openLiveImageFixture(t, true)
	openLiveImageMenu(t, tt)
	if err := tt.Click("查看源码"); err != nil {
		t.Fatal(err)
	}
	field, ok := tt.AccessByRole(ui.RoleTextField, "图片源码")
	if !ok || field.ReadOnly || field.Value != source {
		t.Fatalf("source popover field = %+v, want editable %q", field, source)
	}
	if field.Focused || a.ActiveTab().Editor.Focused() {
		t.Errorf("opening image source should not blink a caret: fieldFocused=%v editorFocused=%v", field.Focused, a.ActiveTab().Editor.Focused())
	}
	for _, label := range []string{"确认", "取消"} {
		if _, ok := tt.AccessByRole(ui.RoleButton, label); ok {
			t.Errorf("source popover has a %q button", label)
		}
	}
	updated := strings.Replace(source, "测试图片", "更新图片", 1)
	tt.ClickAt(field.Bounds.Center())
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type(updated)
	tt.ClickAt(ui.Point{X: 1040, Y: 620})
	if got, want := a.ActiveTab().Editor.Buffer.String(), "# 图片验收\n\n"+updated+"\n\n后续正文\n"; got != want {
		t.Fatalf("source after editing the image = %q, want %q", got, want)
	}
}

func TestLiveImageSourceEnterSavesAndShiftEnterBreaksLine(t *testing.T) {
	a, tt, source := openLiveImageFixture(t, false)
	openLiveImageMenu(t, tt)
	if err := tt.Click("查看源码"); err != nil {
		t.Fatal(err)
	}
	field, ok := tt.AccessByRole(ui.RoleTextField, "图片源码")
	if !ok {
		t.Fatal("image source field is missing")
	}
	if field.Focused {
		t.Error("opening image source should not focus the text area before clicking")
	}
	updated := strings.Replace(source, "测试图片", "更新图片", 1)
	tt.ClickAt(field.Bounds.Center())
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type(updated)
	tt.Key(ui.Shift, ui.KeyEnter)
	tt.Type("第二行")
	field, ok = tt.AccessByRole(ui.RoleTextField, "图片源码")
	if !ok || !strings.Contains(field.Value, "\n第二行") {
		t.Fatalf("Shift+Enter did not insert a newline: %+v", field)
	}
	tt.Key(0, ui.KeyEnter)
	want := "# 图片验收\n\n" + updated + "\n第二行\n\n后续正文\n"
	waitApp(t, tt, func() bool { return a.ActiveTab().Editor.Buffer.String() == want })
	if _, ok := tt.AccessByRole(ui.RoleTextField, "图片源码"); ok {
		t.Fatal("Enter did not close the source popover")
	}
}

func TestLiveImageSourceShowsFullLinkedMarkup(t *testing.T) {
	source := `[![测试图片](fixture.png "图片标题")](https://example.org/` + strings.Repeat("long-path/", 30) + ` "链接标题")`
	a, tt, _ := openLiveImageFixture(t, false)
	st := a.ActiveTab().Editor
	const before = "# 图片验收\n\n"
	const after = "\n\n后续正文\n"
	st.Buffer.Edit(editor.Edit{Start: len(before), End: st.Buffer.Snapshot().LineEnd(2), Text: source})
	tt.Advance(250 * time.Millisecond)
	openLiveImageMenu(t, tt)
	if err := tt.Click("查看源码"); err != nil {
		t.Fatal(err)
	}
	field, ok := tt.AccessByRole(ui.RoleTextField, "图片源码")
	if !ok || field.Value != source {
		t.Fatalf("displayed source = %q, want %q", field.Value, source)
	}
	if field.Bounds.H < 100 {
		t.Errorf("long source field too short: %+v", field.Bounds)
	}
	updated := strings.Replace(source, "链接标题", "更新链接", 1)
	tt.ClickAt(field.Bounds.Center())
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type(updated)
	tt.Key(0, ui.KeyEscape)
	if got := st.Buffer.String(); got != before+updated+after {
		t.Fatalf("editing the whole source produced %q", got)
	}
}

var liveImageFixtureColor = color.RGBA{R: 25, G: 120, B: 185, A: 255}

func openLiveImageFixture(t *testing.T, remote bool) (*app.App, *ui.Tester, string) {
	t.Helper()
	return openLiveImageFixtureSize(t, remote, 160, 80)
}

func openLiveImageFixtureSize(t *testing.T, remote bool, width, height int) (*app.App, *ui.Tester, string) {
	t.Helper()
	dir := t.TempDir()
	picture := image.NewRGBA(image.Rect(0, 0, width, height))
	draw.Draw(picture, picture.Bounds(), image.NewUniform(liveImageFixtureColor), image.Point{}, draw.Src)
	picture.SetRGBA(0, 0, color.RGBA{})
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, picture); err != nil {
		t.Fatal(err)
	}
	fixture := encoded.Bytes()
	src := "fixture.png"
	if remote {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(fixture)
		}))
		t.Cleanup(server.Close)
		src = server.URL + "/fixture.png"
	} else if err := os.WriteFile(filepath.Join(dir, src), fixture, 0o644); err != nil {
		t.Fatal(err)
	}
	imageSource := "![测试图片](" + src + ")"
	file := filepath.Join(dir, "images.md")
	if err := os.WriteFile(file, []byte("# 图片验收\n\n"+imageSource+"\n\n后续正文\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	a := app.New(app.Config{})
	t.Cleanup(a.Shutdown)
	tt := ui.NewTester(newViewWithMedia(a, media.NewLoader(media.Options{DisableDiskCache: true})), 1080, 700)
	t.Cleanup(tt.Close)
	a.OpenFile(file)
	waitApp(t, tt, func() bool {
		_, ok := tt.Find("测试图片")
		return ok
	})
	return a, tt, imageSource
}

func openLiveImageMenu(t *testing.T, tt *ui.Tester) {
	t.Helper()
	picture, ok := tt.Find("测试图片")
	if !ok {
		t.Fatal("rendered image is missing")
	}
	tt.RightClickAt(picture.Center())
	tt.Advance(250 * time.Millisecond)
}

func assertLiveImageWidth(t *testing.T, tt *ui.Tester, want float32) {
	t.Helper()
	waitApp(t, tt, func() bool {
		picture, ok := tt.Find("测试图片")
		return ok && abs(picture.W-want) <= 1
	})
}

func TestLiveImageDeleteAnimatesSmoothly(t *testing.T) {
	a, tt, _ := openLiveImageFixtureSize(t, false, 320, 180)
	st := a.ActiveTab().Editor
	afterY := func() float32 {
		t.Helper()
		off := strings.Index(st.Buffer.String(), "后续正文")
		if off < 0 {
			t.Fatal("following paragraph is missing")
		}
		r, ok := st.Rect(off)
		if !ok {
			t.Fatal("following paragraph has no layout")
		}
		return r.Y
	}
	beforeY := afterY()
	openLiveImageMenu(t, tt)
	if err := tt.Click("删除图片"); err != nil {
		t.Fatal(err)
	}
	// Right after click (1 frame = ~16ms), motion has only eased a small fraction from beforeY.
	firstFrameY := afterY()
	if firstFrameY > beforeY+1 || beforeY-firstFrameY > 15 {
		t.Errorf("following text jumped on initial delete frame: before=%.1f firstFrame=%.1f", beforeY, firstFrameY)
	}
	if st.CursorShape != editor.CursorNone {
		t.Errorf("caret should stay hidden during image delete animation, got %v", st.CursorShape)
	}

	tt.Advance(70 * time.Millisecond)
	midY := afterY()
	tt.Advance(500 * time.Millisecond)
	finalY := afterY()
	if !(firstFrameY > midY && midY > finalY) {
		t.Errorf("image delete did not collapse smoothly: before=%.1f firstFrame=%.1f mid=%.1f final=%.1f", beforeY, firstFrameY, midY, finalY)
	}
	if st.CursorShape == editor.CursorNone {
		t.Error("caret was not restored after image delete animation finished")
	}
}

func TestLiveImageDeleteCaretAtFormerTopLeft(t *testing.T) {
	a, tt, _ := openLiveImageFixture(t, false)
	st := a.ActiveTab().Editor
	const before = "前文\n\n\n"
	const src = "<img src=\"fixture.png\" alt=\"测试图片\">"
	st.Buffer.Edit(editor.Edit{Start: 0, End: st.Buffer.Len(), Text: before + src})
	tt.Frame()
	picture, ok := tt.Find("测试图片")
	if !ok {
		t.Fatal("rendered HTML image is missing")
	}
	tt.ClickAt(picture.Center())
	tt.Key(0, ui.KeyDelete)
	tt.Advance(500 * time.Millisecond)

	r, ok := st.Rect(st.Cursor())
	field, fieldOK := tt.AccessByRole(ui.RoleTextField, "")
	if !ok || !fieldOK || !st.Focused() || st.CursorShape == editor.CursorNone || st.Buffer.String() != before {
		t.Fatalf("delete did not leave an editable line in place: %q at %d", st.Buffer.String(), st.Cursor())
	}
	x := field.Bounds.X + r.X
	y := field.Bounds.Y + float32(st.LineTop(st.CursorPos().Line)-st.ScrollY())
	if abs(x-picture.X) > 1 || abs(y-picture.Y) > 1 {
		t.Fatalf("editable line after delete begins at (%v, %v), picture began at (%v, %v)", x, y, picture.X, picture.Y)
	}

	tt.Key(0, ui.KeyBackspace)
	tt.Frame()
	previous, ok := st.Rect(st.Cursor())
	if !ok || previous.Y >= r.Y || st.Cursor() != len("前文") || st.Buffer.String() != "前文" {
		t.Fatalf("Backspace after image deletion = %q at %d, Y=%.1f from %.1f", st.Buffer.String(), st.Cursor(), previous.Y, r.Y)
	}
}

func TestLiveImageDeleteThenBackspaceKeepsFollowingTable(t *testing.T) {
	a, tt, src := openLiveImageFixture(t, false)
	st := a.ActiveTab().Editor
	const prose = "前文"
	const table = "| 甲 | 乙 |\n| --- | --- |\n| 1 | 2 |"
	st.Buffer.Edit(editor.Edit{Start: 0, End: st.Buffer.Len(), Text: prose + "\n\n\n" + src + "\n" + table})
	tt.Frame()
	picture, ok := tt.Find("测试图片")
	if !ok {
		t.Fatal("rendered image is missing")
	}
	tt.ClickAt(picture.Center())
	tt.Key(0, ui.KeyBackspace)
	tt.Key(0, ui.KeyBackspace)
	if got, want := st.Buffer.String(), prose+"\n\n"+table; got != want || st.Cursor() != len(prose) {
		t.Fatalf("Backspace after deleting image left %q at %d, want %q at %d", got, st.Cursor(), want, len(prose))
	}
	if cells := liveTableCells(tt); len(cells) != 4 {
		t.Fatalf("following table has %d cells, want 4", len(cells))
	}
}
