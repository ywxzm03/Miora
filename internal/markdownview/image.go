package markdown

import (
	"slices"
	"sync"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown/parser"
	"github.com/ywxzm03/Miora/internal/markdownview/internal/l10n"
)

// imageEntry is an image loading or loaded, and the views showing it,
// which follow it.
type imageEntry struct {
	mu    sync.Mutex
	src   ui.ImageSource
	next  int
	views map[int]func(ui.ImageSource)
}

// tell has the views showing e show src. Call it without e.mu held.
func (e *imageEntry) tell(src ui.ImageSource) {
	e.mu.Lock()
	views := make([]func(ui.ImageSource), 0, len(e.views))
	for _, v := range e.views {
		views = append(views, v)
	}
	e.mu.Unlock()
	for _, v := range views {
		v(src)
	}
}

// imageRef is an image of a paragraph of images.
type imageRef struct {
	dest, alt, title string
	pending          bool
}

// syncImages makes the images of a paragraph of images alone follow it.
func (st *viewState) syncImages(r *blockRow, j int) {
	in := st.doc.Inlines(j)
	var refs []imageRef
	for k := 0; k < len(in); k = in[k].Next {
		n := &in[k]
		if n.Kind == parser.Image {
			refs = append(refs, imageRef{dest: n.Dest, alt: parser.PlainText(in[k+1 : n.Next]), title: n.Title, pending: n.Pending})
		}
	}
	if r.imgs == nil {
		r.imgs = ui.NewSignalFunc(refs, slices.Equal)
		return
	}
	r.imgs.Set(refs)
}

// image returns a signal of the image at url, nil until it loaded,
// loading it the first time.
func (st *viewState) image(c *ui.Context, url string) ui.Reader[ui.ImageSource] {
	o := st.o
	if url == "" {
		return ui.NewSignal[ui.ImageSource](nil)
	}
	v, loaded := o.images.Load(url)
	if !loaded {
		if o.LoadImage == nil {
			return ui.NewSignal[ui.ImageSource](nil)
		}
		v, loaded = o.images.LoadOrStore(url, &imageEntry{})
	}
	e := v.(*imageEntry)
	e.mu.Lock()
	defer e.mu.Unlock()
	out := ui.NewSignal(e.src)
	alive := true
	if e.views == nil {
		e.views = map[int]func(ui.ImageSource){}
	}
	id := e.next
	e.next++
	e.views[id] = func(src ui.ImageSource) {
		c.Post(func() {
			if alive {
				out.Set(src)
			}
		})
	}
	ui.OnCleanup(func() {
		alive = false
		e.mu.Lock()
		delete(e.views, id)
		e.mu.Unlock()
	})
	if !loaded {
		load := o.LoadImage
		go func() {
			src, _ := load(url)
			e.mu.Lock()
			e.src = src
			e.mu.Unlock()
			e.tell(src)
		}()
	}
	return out
}

// images makes a paragraph of images alone: each as large as it is, at
// most as wide as the view, its description showing until it loads.
func (st *viewState) images(c *ui.Context, r *blockRow) {
	th := &st.th
	label := l10n.In(c.Locale()).Image()
	ui.Column().Style(style.Gap(th.em(0.5)), style.Align(style.Start)).Children(func() {
		ui.For(r.imgs, func(ref imageRef) imageRef { return ref }, func(ref imageRef) {
			var src ui.Reader[ui.ImageSource]
			if !ref.pending {
				src = st.image(c, ref.dest)
			}
			ui.Show(func() bool { return src != nil && src.Get() != nil }, func() {
				// It follows the image signal while the view is alive.
				shown := func() ui.ImageSource {
					if v := src.Get(); v != nil {
						return v
					}
					return src.Peek()
				}
				img := ui.Image(shown).Fit(ui.Contain)
				img.Style(style.MaxWidth(style.Percent(100)), style.Radius(th.em(0.3)), style.Dynamic(func() style.Attr {
					if w, h := imageSize(shown()); w > 0 && h > 0 {
						// Narrowed to the view, it keeps its shape: its
						// height follows its width, as CSS's height: auto.
						return style.Of(style.Height(style.Auto), style.AspectRatio(w/h))
					}
					return style.Of()
				})).Label(ref.alt)
				if ref.title != "" {
					img.Tooltip(ref.title)
				}
			}, func() {
				text := ref.alt
				if text == "" {
					text = label
				}
				ui.Row().Style(style.Padding(th.em(0.5), th.em(0.75)), style.Radius(th.em(0.3)), style.Background(th.CodeBackground)).
					Role(ui.RoleImage).Label(ref.alt).Children(func() {
					ui.Text(text).Style(style.TextColor(th.Muted), style.FontSize(th.em(0.875)))
				})
			})
		})
	})
}

// imageSize returns the size of an image's picture, 0 when not known.
func imageSize(src ui.ImageSource) (w, h float32) {
	switch s := src.(type) {
	case *ui.Bitmap:
		iw, ih := s.Size()
		return float32(iw), float32(ih)
	case *ui.SVG:
		return s.Size()
	}
	return 0, 0
}
