package markdown

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown/parser"
)

func TestVirtualViewScrollsToUnmountedBlock(t *testing.T) {
	var source strings.Builder
	for i := range 3000 {
		fmt.Fprintf(&source, "## Section %04d\n\nParagraph %04d stays readable.\n\n", i, i)
	}

	var view *ViewElement
	tt := ui.NewTester(func() {
		ui.Box().Style(style.Width(style.Fill), style.Height(760)).Children(func() {
			view = View(source.String(), &Options{
				Extensions:      parser.Default,
				VirtualizeAfter: 1,
			})
			view.Style(style.Width(style.Fill), style.Height(style.Fill))
		})
	}, 1160, 760)
	t.Cleanup(tt.Close)
	tt.Frame()

	animation := ui.Animation{Duration: 350 * time.Millisecond, Ease: ui.EaseOut}
	if !view.st.scrollToAnchor("section-2999", animation) {
		t.Fatal("virtual view did not find the target heading")
	}
	tt.Advance(animation.Duration)

	heading, ok := tt.AccessByRole(ui.RoleHeading, "Section 2999")
	if !ok || heading.Offscreen {
		t.Fatalf("target heading is not visible: %+v, found=%v", heading.Bounds, ok)
	}
}
