package editor

import (
	"math"
	"slices"
	"time"

	"github.com/egoist/mygo/internal/text"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// defaultScrollMargin is how many lines the editor keeps above
// and below the caret as it reveals it, as Zed's vertical_scroll_margin.
const defaultScrollMargin = 3

// State is a code editor's state, kept by the app across
// frames: the buffer it edits, its options, and what the editor keeps of
// its own, as its selections, folds and scroll position. Set the options
// before building the editor; zero values are the defaults, those of Zed.
type State struct {
	// Buffer is the text the editor edits; one is made when nil.
	Buffer *Buffer
	// Font is the editor's font: the system's monospaced font of 13 DIPs
	// when zero.
	Font Font
	// LineHeight is the height of lines as a multiple of the font's size,
	// 1.5 when 0.
	LineHeight float32
	// TabSize is how many columns a tab and a level of indentation take:
	// the language's, else 4, when 0 — with IndentDetect, the step the
	// text's own lines take, when they take it with spaces.
	TabSize int
	// Indent says whether indenting inserts tabs or spaces: as the
	// language's files usually do (Go's tabs) by default, or as the text
	// itself is indented, with IndentDetect.
	Indent IndentStyle
	// SoftWrap wraps lines at the editor's width, or at WrapColumn
	// columns when narrower.
	SoftWrap   bool
	WrapColumn int
	// LineNumbers shows the numbers of lines in the gutter, absolute by
	// default.
	LineNumbers LineNumbers
	// GutterDigits is the minimum number of digits reserved for line
	// numbers, as Monaco's lineNumbersMinChars: 0 is the default of three,
	// and 1 or 2 make a narrower gutter. The gutter still grows when line
	// numbers need more digits.
	GutterDigits int
	// ReadOnly makes the text selectable and copyable, not editable.
	ReadOnly bool
	// Whitespace says where spaces and tabs show as dots and arrows:
	// within selections by default.
	Whitespace Whitespace
	// WrapGuides draws guides at these columns, as 80 and 100.
	WrapGuides []int
	// NoIndentGuides hides the lines that show indentation levels.
	NoIndentGuides bool
	// NoScrollPastEnd stops scrolling at the last line rather than
	// letting it scroll up to the top.
	NoScrollPastEnd bool
	// Typewriter keeps the caret's line at the vertical center of the view:
	// revealing it centers it, with room above the first line and below the
	// last, and typing or moving the caret scrolls it back to the center.
	Typewriter bool
	// ScrollMargin is how many lines to keep above and below the
	// caret when scrolling it into view. Zero uses the default of three
	// lines, a positive value sets that many lines, and a negative value
	// removes the margin. The margin shrinks to fit the viewport and
	// stops at the scroll limits.
	ScrollMargin int
	// NoAutoClose stops closing brackets and quotes as they are typed.
	NoAutoClose bool
	// NoExtendCommentsAtEnd makes Enter at the end of a line comment
	// insert a newline with just the indentation. Splitting a comment
	// before remaining text still keeps that text commented.
	NoExtendCommentsAtEnd bool
	// NoFolding hides the fold markers of the gutter and turns folding
	// off.
	NoFolding bool
	// NoActiveLine stops highlighting the lines with a caret.
	NoActiveLine bool
	// CursorShape is the shape of the carets: bars by default, blocks
	// over the character after them, as Vim's normal mode has,
	// underlines, as its pending operators do, or none to hide them.
	CursorShape CursorShape
	// CursorMotion eases the newest bar caret from its last position to a
	// new one over Duration, as VS Code's smooth caret animation. Nil or
	// a non-positive Duration moves it at once.
	CursorMotion *ui.Animation
	// CursorTextHeight makes carets and selections as high as the line's
	// glyph metrics, centered in the row, rather than filling the row.
	CursorTextHeight bool
	// FitContent makes the editor as high as its lines, to show in a
	// scroll view or a list, rather than scrolling them itself. The
	// containers around it scroll it: its find bar and go to line bring
	// their text into view through them, and the bars stick to the top of
	// the part of the text those containers show.
	FitContent bool
	// KeepScrollbars keeps the thumbs of the scroll bars, and the marks
	// of the carets on the vertical one, showing while the text has
	// anywhere to scroll, rather than only while the pointer is over the
	// editor or drags a thumb, as ui's KeepScrollbars does for a scroll
	// container; they look the same either way.
	// NoScrollbars takes the scroll bars away, with the marks of changes,
	// matches and diagnostics on them, and their room, which goes to the
	// text; the wheel, the keys and SetScrollY still scroll it.
	KeepScrollbars bool
	NoScrollbars   bool
	// Scrollbar styles the editor's scroll bars, as a theme's
	// ScrollbarStyle does: their track and thumb colors, the widths of
	// their bars and thumbs, their corners and shortest thumb. Its zero
	// fields follow the theme's; its TrackWidth, 0, is 10 DIPs unless the
	// theme's style sets one, as the editor's bar has always been.
	Scrollbar ScrollbarStyle
	// Placeholder shows while the buffer is empty.
	Placeholder string
	// Label names the editor for assistive technology.
	Label string
	// Theme colors the editor; DefaultTheme of the window's theme
	// when nil.
	Theme *Theme
	// Bindings add key bindings, or replace the default ones for their
	// keys (DefaultBindings).
	Bindings []Binding
	// MultiCursorModifier is the modifier whose click adds or takes away a
	// caret and, with Shift, whose drag selects columns: ui.Alt (the
	// default, when zero) or ui.Cmd (Ctrl off macOS), which moves
	// OnDefinition's click to Alt, as VS Code's and Zed's setting does.
	MultiCursorModifier ui.Modifiers
	// DiffBase, when set, is the text the buffer's changes are shown
	// against in the gutter, as the version of a file in Git: bars mark
	// lines added and changed, and a mark where lines were deleted.
	DiffBase *Buffer

	// OnCompletion asks the app for completions where the caret is, as
	// a word is typed or Ctrl+Space pressed: answer with ShowCompletions,
	// at once or later.
	OnCompletion func(CompletionRequest)
	// OnHover asks the app what to show for the text under the pointer
	// once it rests there: answer with ShowHover.
	OnHover func(HoverRequest)
	// HoverDelay is how long the pointer rests on the text before the
	// hover is asked for: a tooltip's, 600 ms, when zero or less.
	HoverDelay time.Duration
	// NoPointerHover shows no hover as the pointer rests, an app's nor a
	// diagnostic's, as VS Code's editor.hover.enabled off: ShowHover, as
	// Cmd+K Cmd+I, still asks for one at the caret.
	NoPointerHover bool
	// OnDefinition is called for Cmd+click (Ctrl+click elsewhere; Alt+click
	// when MultiCursorModifier is ui.Cmd) and F12 on a word, as to go to
	// its definition.
	OnDefinition func(offset int)
	// NoDefinitionClick leaves the definition click to the editor's other
	// clicks, with no link under it: F12 and the context menu still go to
	// the definition.
	NoDefinitionClick bool
	// NoDefinitionLink shows no link under the pointer when the definition
	// modifier is held, though clicking still goes to the definition.
	NoDefinitionLink bool
	// LinkRange returns the link range at offset that the definition
	// modifier shows as a link. When nil, the word under the pointer is used.
	LinkRange func(offset int) (start, end int, ok bool)
	// OnGutterClick is called for a click on a line's number, as to set a
	// breakpoint.
	OnGutterClick func(line int)
	// ContextMenu adds items to the editor's context menu, after its
	// own.
	ContextMenu func(m *ui.Menu)
	// OnContextMenu handles a secondary press at a window point. Returning
	// true leaves the menu to the caller for that press.
	OnContextMenu func(at ui.Point) bool
	// GutterMarks marks lines in the gutter, as breakpoints or
	// bookmarks: a dot of their color.
	GutterMarks []GutterMark
	// LineBackgrounds fill the rows of lines with colors, under the
	// text and the selections, as the statement a key runs: not the
	// gutter, nor the lines folds hide. They keep their line numbers as
	// the text is edited, unlike diagnostics and inlays, which move with
	// it: compute them again when the buffer's Version changes.
	LineBackgrounds []LineBackground
	// OnInput sees each input event before the editor, as keys for a
	// mode of the app's such as Vim's: returning true takes it, and the
	// editor leaves it. Text typed at the carets comes as InputText;
	// what an input method composes, commits or replaces, as the accents
	// of press and hold, goes to the editor alone. The key after the
	// first of a chord of Bindings, as Cmd+K Cmd+0, is the chord's.
	OnInput func(ev InputEvent) bool
	// OnScroll hears the editor's vertical offset whenever it changes, as
	// the app's fades and controls follow the text.
	OnScroll func(y float64)
	// CompositionRange can narrow the byte range an input method starts replacing.
	CompositionRange func(start, end int) (int, int)
	// InputPrefix adds text before a new insertion at a single caret.
	// The prefix is part of the same undo step as the input.
	InputPrefix func(at int) string
	// TransformTypedText rewrites a single-caret insertion or IME commit
	// in the same undo step, returning the edit and caret offset within its text.
	// It can be called again if a concurrent edit changes the buffer.
	TransformTypedText func(Edit) (Edit, int)
	// NoInputMethod turns the system's input methods off while the
	// editor has the keyboard (ui's InputMethod): keys type the
	// characters of the keyboard's layout, which come to OnInput as
	// InputText, and nothing is composed, as Vim's normal mode wants
	// with a Chinese input method on. Browsers cannot turn input methods
	// off: there they compose in the text still.
	NoInputMethod bool

	// RenderFindBar, RenderGoToLine, RenderCompletions and RenderHover
	// build the editor's find bar, go to line bar, completions and hovers
	// in place of its own (DefaultFindBar, DefaultGoToLine,
	// DefaultCompletions and DefaultHover, which they can call to wrap
	// them): each is given the element the editor places, as a toolbar
	// over its top right corner or a list below the caret, to style and
	// fill, and a handle to what the part shows and does.
	RenderFindBar     func(bar ui.Element, f *FindBar)
	RenderGoToLine    func(bar ui.Element, g *GoToLineBar)
	RenderCompletions func(panel ui.Element, m *CompletionMenu)
	RenderHover       func(panel ui.Element, h *HoverCard)

	ed editor
}

// IndentStyle is what indenting inserts.
type IndentStyle uint8

const (
	IndentAuto IndentStyle = iota
	IndentSpaces
	IndentTabs
	// IndentDetect indents as the text's own lines do, as DetectIndent
	// reads them, and as the language's files do when none of them is
	// indented, or when the language writes its files with tabs and the
	// text only leans to spaces. The text is read when the buffer is set,
	// not on every edit.
	IndentDetect
)

// LineNumbers is how the gutter numbers lines.
type LineNumbers uint8

const (
	LineNumbersOn LineNumbers = iota
	LineNumbersRelative
	LineNumbersOff
)

// Whitespace is where spaces and tabs show.
type Whitespace uint8

const (
	WhitespaceSelection Whitespace = iota
	WhitespaceNone
	WhitespaceAll
	WhitespaceTrailing
	// WhitespaceBoundary shows whitespace but single spaces between
	// words.
	WhitespaceBoundary
)

// CursorShape is the shape of an editor's carets, as Zed's CursorShape
// and the terminal's CursorStyle.
type CursorShape uint8

const (
	// CursorBar is a bar before the character at the caret.
	CursorBar CursorShape = iota
	// CursorBlock covers the character after the caret, a space's width
	// at the end of a line, translucent so that the character shows. An
	// editor without the keyboard focus outlines it, as Vim's and Zed's
	// do.
	CursorBlock
	// CursorUnderline underlines the character after the caret.
	CursorUnderline
	// CursorNone hides the carets without arming the blink timer, as
	// when the app draws its own carets over the editor.
	CursorNone
)

// GutterMark marks a line in the gutter.
type GutterMark struct {
	Line  int
	Color style.Color
}

// LineBackground fills lines First to Last, from 0, with Color. The lines
// are those of the text when it is set: an edit adding or removing lines
// above them doesn't move them.
type LineBackground struct {
	First, Last int
	Color       style.Color
}

// TextBackground fills bytes Start to End of the text with Color. Radius
// rounds the fill; when Radius or padding is set, the fill hugs the
// glyphs with PadX and PadY around them, centered in the row, rather than
// filling it. Ranges past the end of the text, as an edit leaves them
// until they are computed again, are cut to it; empty ones fill nothing.
// A range across lines fills the text of each, not past its end.
type TextBackground struct {
	Start, End int
	Color      style.Color
	Radius     float32
	PadX, PadY float32
}

func (st *State) options() options {
	scrollMargin := defaultScrollMargin
	if st.ScrollMargin > 0 {
		scrollMargin = st.ScrollMargin
	} else if st.ScrollMargin < 0 {
		scrollMargin = 0
	}
	return options{
		readOnly: st.ReadOnly, font: st.Font, lineHeight: st.LineHeight, tabSize: st.TabSize, indent: st.Indent,
		wrap: st.SoftWrap, wrapColumn: st.WrapColumn, lineNumbers: st.LineNumbers, whitespace: st.Whitespace,
		wrapGuides: st.WrapGuides, indentGuides: !st.NoIndentGuides,
		scrollPastEnd: !st.NoScrollPastEnd && !st.FitContent, scrollMargin: scrollMargin,
		typewriter:     st.Typewriter,
		keepScrollbars: st.KeepScrollbars, hideScrollbars: st.NoScrollbars, scrollbar: st.Scrollbar,
		autoClose: !st.NoAutoClose, noCommentAtEnd: st.NoExtendCommentsAtEnd,
		folding: !st.NoFolding, activeLine: !st.NoActiveLine, cursorShape: st.CursorShape, cursorMotion: st.CursorMotion,
		cursorTextHeight: st.CursorTextHeight, fitContent: st.FitContent,
		placeholder: st.Placeholder, label: st.Label, theme: st.Theme, bindings: st.Bindings, multiCursorModifier: st.MultiCursorModifier, gutterMarks: st.GutterMarks,
		backgrounds: st.LineBackgrounds, diffBase: st.DiffBase, onCompletion: st.OnCompletion, onHover: st.OnHover, onDefinition: st.OnDefinition,
		linkRange:  st.LinkRange,
		hoverDelay: st.HoverDelay, noPointerHover: st.NoPointerHover,
		noDefinitionClick: st.NoDefinitionClick, noDefinitionLink: st.NoDefinitionLink,
		onGutterClick: st.OnGutterClick, contextMenu: st.ContextMenu, onInput: st.OnInput, onScroll: st.OnScroll, noInputMethod: st.NoInputMethod, minDigits: gutterDigits(st.GutterDigits),
		compositionRange: st.CompositionRange, inputPrefix: st.InputPrefix, transformTypedText: st.TransformTypedText,
		renderFindBar: st.RenderFindBar, renderGoToLine: st.RenderGoToLine,
		renderCompletions: st.RenderCompletions, renderHover: st.RenderHover,
	}
}

// Selections returns the editor's selections, in order.
func (st *State) Selections() []Selection {
	st.ensure()
	st.ed.track()
	out := make([]Selection, len(st.ed.sels))
	for i, s := range st.ed.sels {
		out[i] = Selection{Anchor: s.anchor, Head: s.head}
	}
	return out
}

// Selection returns the newest selection, the one input methods and
// scrolling follow. Like Selections, CursorPos and SelectedText, a
// binding reading it follows the selections.
func (st *State) Selection() Selection {
	st.ensure()
	st.ed.track()
	p := st.ed.primary()
	return Selection{Anchor: p.anchor, Head: p.head}
}

// SetSelections sets the selections, the last the newest, and scrolls
// it into view.
func (st *State) SetSelections(sels ...Selection) {
	if len(sels) == 0 {
		return
	}
	st.syncState()
	n := st.ed.view.text.Len()
	out := make([]sel, len(sels))
	for i, s := range sels {
		out[i] = st.ed.newSel(max(0, min(s.Anchor, n)), max(0, min(s.Head, n)))
	}
	st.ed.setSels(out, revealFit)
	st.ed.update()
}

// Select selects the text from start to end, a caret alone at end when
// they are equal.
func (st *State) Select(start, end int) { st.SetSelections(Selection{Anchor: start, Head: end}) }

// Cursor returns the offset of the newest caret.
func (st *State) Cursor() int { return st.Selection().Head }

// GraphemeLeft returns the byte offset one grapheme cluster before off.
func (st *State) GraphemeLeft(off int) int {
	st.ensure()
	st.ed.sync()
	return graphemeLeft(st.ed.view.text, off)
}

// GraphemeRight returns the byte offset one grapheme cluster after off.
func (st *State) GraphemeRight(off int) int {
	st.ensure()
	st.ed.sync()
	return graphemeRight(st.ed.view.text, off)
}

// CursorPos returns the line and column of the newest caret.
func (st *State) CursorPos() Pos {
	st.ensure()
	st.ed.track()
	return posOf(st.ed.view.text, st.ed.primary().head)
}

// SelectedText returns the text of the selections, joined by newlines.
func (st *State) SelectedText() string {
	st.ensure()
	st.ed.track()
	return st.ed.selectedText()
}

// Insert replaces each selection with text, as typing or pasting it.
func (st *State) Insert(text string) {
	st.ensure()
	st.ed.retry(func() bool { st.ed.paste(text, false); return true })
}

// ApplyEdits applies structural edits as one undo step and places the
// resulting selection at anchor..head. Undo restores the pre-edit selection
// and redo restores anchor..head.
func (st *State) ApplyEdits(edits []Edit, anchor, head int) bool {
	if len(edits) == 0 {
		return false
	}
	st.syncState()
	ed := &st.ed
	changed := ed.apply(edits, editOther, func(func(int, bias) int) []sel {
		return []sel{ed.newSel(anchor, head)}
	})
	ed.update()
	return changed
}

// ReplaceRange applies a single structural edit with the caret at a byte
// offset in the result. Undo and redo restore the caret on their sides.
func (st *State) ReplaceRange(start, end int, text string, caret int) bool {
	return st.ApplyEdits([]Edit{{Start: start, End: end, Text: text}}, caret, caret)
}

// Run runs a command as its key would, and reports whether it did
// something.
func (st *State) Run(cmd Command) bool {
	st.ensure()
	return st.ed.retry(func() bool { return st.ed.run(cmd) })
}

// InputCommand reports the editor action for a key or system edit command.
func (st *State) InputCommand(ev InputEvent) Command {
	if ev.Kind == InputCommand {
		return editCommands[ev.Text]
	}
	if ev.Kind == InputKeyDown {
		km := keymap{app: st.Bindings, def: defaultCodeBindings()}
		if b, _ := km.lookup(nil, ev.Mods, ev.Key); b != nil {
			return b.Command
		}
	}
	return NoCommand
}

// DeletionRange returns the bytes a deletion command removes for one
// selection or caret, including the hidden replacements next to it.
func (st *State) DeletionRange(ev InputEvent) (start, end int, ok bool) {
	st.ensure()
	ed := &st.ed
	if len(ed.sels) != 1 {
		return 0, 0, false
	}
	cmd := st.InputCommand(ev)
	s := ed.sels[0]
	if !s.empty() {
		switch cmd {
		case Backspace, Delete, DeleteWordLeft, DeleteWordRight, DeleteSubwordLeft,
			DeleteSubwordRight, DeleteToLineStart, DeleteToLineEnd:
			return s.start(), s.end(), true
		}
		return 0, 0, false
	}
	r := &ed.view.text
	extra := ed.wordChars()
	var fn func(sel) int
	switch cmd {
	case Backspace:
		fn = func(s sel) int {
			if c, size := r.RuneBefore(s.head); text.IsCombiningMark(c) {
				return s.head - size
			}
			return graphemeLeft(*r, s.head)
		}
	case Delete:
		fn = func(s sel) int { return graphemeRight(*r, s.head) }
	case DeleteWordLeft:
		fn = func(s sel) int { return wordLeft(*r, s.head, extra, false) }
	case DeleteWordRight:
		fn = func(s sel) int { return wordRight(*r, s.head, extra, false) }
	case DeleteSubwordLeft:
		fn = func(s sel) int { return wordLeft(*r, s.head, extra, true) }
	case DeleteSubwordRight:
		fn = func(s sel) int { return wordRight(*r, s.head, extra, true) }
	case DeleteToLineStart:
		fn = func(s sel) int {
			if s.head == r.LineStart(r.LineOf(s.head)) {
				return graphemeLeft(*r, s.head)
			}
			return ed.smartHome(s.head)
		}
	case DeleteToLineEnd:
		fn = func(s sel) int {
			if s.head == r.LineEnd(r.LineOf(s.head)) {
				return graphemeRight(*r, s.head)
			}
			return r.LineEnd(r.LineOf(s.head))
		}
	default:
		return 0, 0, false
	}
	start, end = ed.deletion(s, fn)
	return start, end, true
}

// GoTo puts the caret at a line and column, from 0, and scrolls it to
// the middle of the editor: an editor as high as its lines has no scroll
// of its own, so the containers around it take the line into view.
func (st *State) GoTo(p Pos) {
	st.ensure()
	off := offsetOf(st.ed.view.text, p)
	st.ed.setSels([]sel{st.ed.newSel(off, off)}, revealCenter)
	st.ed.askRevealNow(off)
}

// ScrollTo scrolls a line to the top of the editor. The position asked
// for stands, as SetScrollY's does, though the editor is there already:
// it drops a pending reveal of the selections.
func (st *State) ScrollTo(line int) {
	st.ensure()
	st.ed.reveal, st.ed.keepScrollX = revealNone, false
	st.ed.setScroll(st.ed.view.heights.top(line))
}

// ScrollY returns how far the editor's lines are scrolled up, in DIPs, 0
// for an editor as high as its lines (FitContent); SetScrollY scrolls
// them, as far as they scroll, as editors side by side scroll together.
func (st *State) ScrollY() float64 { return st.ed.scrollY }

// ScrollRange returns the offsets the editor can scroll to, as the last
// frame laid it out. Typewriter mode lets the first and last lines sit at
// the center, so the range can reach past the text.
func (st *State) ScrollRange() (float64, float64) {
	st.syncState()
	return st.ed.scrollBounds()
}

func (st *State) SetScrollY(y float64) {
	st.ensure()
	st.ed.reveal, st.ed.keepScrollX = revealNone, false
	st.ed.setScroll(y)
}

// ScrollX returns how far the editor's lines are scrolled sideways, in
// DIPs, 0 when SoftWrap is on; SetScrollX scrolls them, clamped to how
// far they scroll once the visible lines are laid out. It overrides a
// pending horizontal reveal of the selections without cancelling vertical
// scrolling.
func (st *State) ScrollX() float32 { return st.ed.scrollX }

func (st *State) SetScrollX(x float32) {
	if math.IsNaN(float64(x)) {
		return
	}
	st.ensure()
	st.ed.unclampedX = 0
	if st.SoftWrap != st.ed.toggledWrap {
		st.ed.scrollX = 0
		return
	}
	if x < 0 {
		x = 0
	}
	st.ed.scrollX = x
	if st.ed.reveal != revealNone {
		st.ed.keepScrollX = true
	}
}

// ViewportHeight returns the height of the part of the text the editor
// shows, in DIPs, as the last frame laid it out: from ScrollY to ScrollY
// plus ViewportHeight, against LineTop, is what is in view, as a minimap
// beside the editor shows it. An editor as high as its lines
// (FitContent) is that high.
func (st *State) ViewportHeight() float64 { return float64(st.ed.viewH) }

// LineTop returns the top of a line, from 0, in DIPs below the top of the
// first, as the last frame laid the lines out: less ScrollY, it is where
// the line shows in the editor. The lines a fold hides take no room, and
// LineTop of the count of lines is the height of them all. With SoftWrap,
// the lines of a long text far from the view may take the rows they are
// estimated to for a few frames, until they are measured.
func (st *State) LineTop(line int) float64 {
	st.syncState()
	return st.ed.view.heights.top(line)
}

// TextX returns where the text starts in the editor's box, right of the
// gutter, in DIPs, as the last frame laid it out. Unlike a Rect, it stays
// as the text scrolls sideways: what belongs to a line rather than to a
// place in it, as a mark beside its number, is drawn left of TextX at the
// Y of the line's Rect.
func (st *State) TextX() float32 { return st.ed.textX }

// Rect returns where the caret at byte offset off shows, in DIPs from the
// top left of the editor's box, as the last frame laid it out, and whether
// its line shows: a line a fold hides doesn't. It is as high as a row; the
// row of off, with SoftWrap. A hosted frame around text draws its edges
// from the Rect of its first and last offsets, in an element's DrawOver.
// For a line far from the view with SoftWrap, Y may be an estimate for a
// few frames, as LineTop's is.
func (st *State) Rect(off int) (ui.Rect, bool) {
	st.syncState()
	off = max(0, min(off, st.ed.view.text.Len()))
	r, ok := st.ed.caretRect(off)
	if !ok {
		return ui.Rect{}, false
	}
	r.X += st.ed.textX - st.ed.scrollX
	r.Y -= float32(st.ed.scrollY)
	return r, true
}

// OffsetAt returns the offset of the text at p, in the coordinates of
// Rect and of OnInput's events, and whether p is over the text: Rect's
// inverse, for gestures of the app's own in OnInput.
func (st *State) OffsetAt(p ui.Point) (int, bool) {
	st.ensure()
	ed := &st.ed
	if !(ui.Rect{W: ed.r.W, H: ed.r.H}).Contains(p) || ed.regionAt(p.X, p.Y) != regionText {
		return 0, false
	}
	v := &ed.view
	n := v.text.LineCount()
	if n == 0 {
		return 0, false
	}
	cx, cy := ed.toContent(p.X, p.Y)
	scrollY := float32(ed.scrollY)
	standInHit := func(line int) (int, bool) {
		rep, ok := ed.standIn(line)
		if !ok {
			return 0, false
		}
		cr := ed.standInCaretRect(rep)
		r := ui.Rect{X: cr.X + ed.textX - ed.scrollX, Y: cr.Y - scrollY, W: cr.W, H: cr.H}
		if r.Contains(p) {
			return rep.Start, true
		}
		return 0, false
	}
	line := v.heights.lineAt(cy)
	g := v.heights.geometry(line)
	// Align line selection with Rect's float32 y-float32(scrollY) boundaries.
	if g.hidden || p.Y >= float32(g.below)-scrollY-1 {
		for next := line + 1; next < n; next++ {
			ng := v.heights.geometry(next)
			if ng.hidden {
				if off, ok := standInHit(next); ok {
					return off, true
				}
				continue
			}
			if p.Y >= float32(ng.rows)-scrollY {
				line, g = next, ng
			}
			break
		}
	}
	if !g.hidden && p.Y < float32(g.rows)-scrollY {
		for prev := line - 1; prev >= 0; prev-- {
			pg := v.heights.geometry(prev)
			if pg.hidden {
				if off, ok := standInHit(prev); ok {
					return off, true
				}
				continue
			}
			if p.Y < float32(pg.below)-scrollY {
				line, g = prev, pg
			}
			break
		}
	}
	if g.hidden {
		return standInHit(line)
	}
	l := v.line(line)
	if off, ok := ed.editableOffset(l, line, cx, cy); ok {
		return off, true
	}
	lh := l.rowHeight
	rowTop := func(i int) float32 { return float32(g.rows+float64(i)*float64(lh)) - scrollY }
	ri := max(0, min(int((cy-g.rows)/float64(lh)), len(l.rows)-1))
	if ri+1 < len(l.rows) && p.Y >= rowTop(ri+1) {
		ri++
	} else if ri > 0 && p.Y < rowTop(ri) {
		ri--
	}
	rowY := rowTop(ri)
	if p.Y < rowY || p.Y >= rowY+lh {
		return 0, false
	}
	row := &l.rows[ri]
	if cx > row.indent+row.width+v.charWidth/2 {
		return 0, false
	}
	d := v.dispAt(l, row, cx)
	off := l.start + l.fromDisp(d)
	if ri == len(l.rows)-1 && off == v.text.LineEnd(line) {
		if cr, ok := ed.caretRect(off); ok && cx > cr.X+v.charWidth/2 {
			return 0, false
		}
	}
	return off, true
}

// Find opens the find bar with query, and selects its first match after
// the caret.
func (st *State) Find(query string) {
	st.ensure()
	f := &st.ed.find
	f.open, f.query, f.stale = true, query, true
	f.step(&st.ed, 1)
}

// FindQuery returns the editor's current find query and options.
func (st *State) FindQuery() FindQuery { return st.ed.find.queryState() }

// SetFindQuery sets what FindNext and FindPrevious search for, without
// opening the find bar or moving the selection.
func (st *State) SetFindQuery(q FindQuery) { st.ed.find.setQuery(q) }

// FindMatches returns how many matches the find bar has, and which is
// chosen, from 0.
func (st *State) FindMatches() (count, current int) {
	st.ensure()
	f := &st.ed.find
	if !f.open {
		return 0, 0
	}
	f.search(&st.ed)
	return len(f.matches), f.current
}

// FindOpen reports whether the find bar is open.
func (st *State) FindOpen() bool { return st.ed.find.open }

// FindReplacing reports whether the find bar's replace row is open.
func (st *State) FindReplacing() bool {
	return st.ed.find.open && st.ed.find.replacing && !st.ed.o.readOnly
}

// OpenFind opens the find bar, optionally with replace expanded.
func (st *State) OpenFind(replace bool) {
	st.ensure()
	st.ed.find.show(&st.ed, replace)
	st.ed.update()
}

// OpenFindReplace expands the replace row and moves focus to its input.
func (st *State) OpenFindReplace() {
	st.ensure()
	st.ed.openFindReplace()
}

// ToggleFindReplace shows or hides the replacement row while the find bar is open.
func (st *State) ToggleFindReplace() {
	st.ensure()
	st.ed.toggleFindReplace()
}

// ReplaceOne replaces the current match and advances to the next.
func (st *State) ReplaceOne() {
	st.ensure()
	if !st.FindReplacing() {
		return
	}
	st.ed.find.replaceOne(&st.ed)
	st.ed.update()
}

// ReplaceAll replaces all matches in one undo step.
func (st *State) ReplaceAll() {
	st.ensure()
	if !st.FindReplacing() {
		return
	}
	st.ed.find.replaceAll(&st.ed)
	st.ed.update()
}

// Fold folds the lines indented under line, up to its closing bracket,
// or the run of imports it starts, as the gutter's marker does; Unfold
// unfolds them.
func (st *State) Fold(line int) {
	st.ensure()
	if !st.ed.isFolded(line) {
		st.ed.toggleFoldLine(line)
	}
}

func (st *State) Unfold(line int) {
	st.ensure()
	if st.ed.isFolded(line) {
		st.ed.toggleFoldLine(line)
	}
}

// FoldImports folds the first run of imports of the text, or the first
// import alone by its brackets, as editors can on opening a file
// (Language's Imports).
func (st *State) FoldImports() {
	st.ensure()
	ed := &st.ed
	l := ed.language()
	if l == nil || l.Imports == nil {
		return
	}
	r := &ed.view.text
	for line := range r.LineCount() {
		if !ed.isImport(l, line) {
			continue
		}
		if !ed.isFolded(line) {
			ed.toggleFoldLine(line)
		}
		return
	}
}

// Folded returns the lines folds start at.
func (st *State) Folded() []int {
	var out []int
	for _, f := range st.ed.folds {
		out = append(out, f.start)
	}
	slices.Sort(out)
	return out
}

// SetDiagnostics shows diagnostics of the text at version, the buffer's
// Version when they were made: those of an older version move with the
// edits since, as a language server's that arrive late.
func (st *State) SetDiagnostics(version uint64, ds []Diagnostic) {
	st.ensure()
	ed := &st.ed
	ed.sync()
	ds = slices.Clone(ds)
	if version != ed.view.version {
		// Moved through the edits since, up to the text the editor shows.
		entries, _, ok := st.Buffer.entriesSince(version)
		if !ok {
			return
		}
		for _, e := range entries {
			if e.version > ed.view.version {
				break
			}
			for i := range ds {
				d := &ds[i]
				d.Start, d.End = mapOffset(d.Start, e.changes, biasRight), mapOffset(d.End, e.changes, biasLeft)
				d.End = max(d.End, d.Start)
			}
		}
	}
	slices.SortStableFunc(ds, func(a, b Diagnostic) int { return a.Start - b.Start })
	ed.diags = ds
}

// Diagnostics returns the diagnostics shown, where the edits since moved
// them.
func (st *State) Diagnostics() []Diagnostic { return slices.Clone(st.ed.diags) }

// ShowCompletions shows completions of the word before the caret, which
// starts at offset start (the request's Offset less its Prefix), or -1
// for the word there now. Typing filters them; an empty list closes them.
func (st *State) ShowCompletions(start int, items []Completion) {
	st.ensure()
	st.ed.sync()
	st.ed.showCompletions(start, items)
}

// ShowHover shows what the text from start to end is: text in the
// editor's font, and what build adds, as a hover of a language server.
func (st *State) ShowHover(start, end int, text string, build func()) {
	st.ensure()
	h := &st.ed.hover
	h.shown, h.start, h.end, h.text, h.build = true, start, end, text, build
	if h.diags == nil {
		h.diags = st.ed.diagnosticsAt(start)
	}
}

// SetInlays shows inlay hints in the lines, as types and parameter
// names: they move with the edits until set again.
func (st *State) SetInlays(inlays []Inlay) {
	st.ensure()
	st.ed.setInlays(inlays)
}

// SetReplacements shows ranges of the text as something else, as text,
// as an element, or as nothing, as a Markdown editor hides the marks of
// emphasis and draws a check box in place of "[ ]": they move with the
// edits until set again, as inlays do. Set them again as the text or the
// selections change, as such an editor shows the marks of the lines with
// a caret. Empty ranges, and ranges overlapping one before them, are left
// out.
//
// A range may cover lines: the lines it covers from their start through
// their newline show no rows, as folded ones, but the one it starts on
// when it shows something there; the line it ends in shows what follows
// it.
func (st *State) SetReplacements(rs []Replacement) {
	st.syncState()
	st.ed.setReplacements(rs)
	st.ed.update()
}

// SetReplacementsIter streams replacements into the editor without requiring
// the caller to materialize a full []Replacement slice.
func (st *State) SetReplacementsIter(hint int, emit func(yield func(Replacement))) {
	st.syncState()
	st.ed.setReplacementsIter(hint, emit)
	st.ed.update()
}

// Replacements returns the replacements shown, where the edits since
// moved them.
func (st *State) Replacements() []Replacement {
	st.ensure()
	v := &st.ed.view
	if len(v.repls) == 0 {
		return nil
	}
	out := make([]Replacement, len(v.repls))
	for i := range v.repls {
		out[i] = v.replAt(i)
	}
	return out
}

// SetBlocks shows elements between the lines of the text, as an image
// under the line naming it: each as high as its element is laid out, and
// only those in view built. They move with the edits until set again, a
// block going with its line's text. Deleting that line attaches the block
// to the surviving line at that position, with Above unchanged.
// Set them again as the text changes: those at the place of one shown
// keep their elements and heights, so this is cheap in every frame.
// Blocks of lines that don't exist are left out.
//
// A block on a line a replacement hides shows in place of the lines the
// replacement covers, as a table drawn in place of its source; a fold
// hides the blocks of its lines.
func (st *State) SetBlocks(blocks []Block) {
	st.ensure()
	if st.ed.setBlocks(blocks) {
		st.ed.update()
	}
}

// Blocks returns the blocks shown, where the edits since moved them.
func (st *State) Blocks() []Block {
	st.ensure()
	out := make([]Block, len(st.ed.view.blocks))
	for i := range out {
		out[i] = st.ed.view.blocks[i].Block
	}
	return out
}

// SetLineStyles draws lines in other fonts, as a Markdown editor's
// headings in larger type: each line's rows are as high as its style
// makes them, and only the lines in view are laid out still. They move
// with the edits until set again, a style going with its line's text.
// Set them again as the text changes: setting the same styles costs
// nothing, and a change lays out again only the lines whose style
// changed. Styles of lines that don't exist are left out, and the last
// given for a line wins. A diff's sides take none.
//
// The gutter numbers styled lines in the editor's font, on the baseline
// of their first row, and a replacement's element without a Width is as
// wide as the line's rows are high.
func (st *State) SetLineStyles(styles []LineStyle) {
	st.ensure()
	st.ed.setLineStyles(styles)
}

// SetLineStylesIter streams line styles into the editor without materializing a full []LineStyle slice.
func (st *State) SetLineStylesIter(hint int, emit func(yield func(LineStyle))) {
	st.ensure()
	st.ed.setLineStylesIter(hint, emit)
}

// SetLineStylesWithOffsetsIter streams line styles along with precomputed line start offsets,
// skipping full-document offset indexing when callers already scanned the text.
func (st *State) SetLineStylesWithOffsetsIter(hint int, emit func(yield func(LineStyle, int))) {
	st.ensure()
	st.ed.setLineStylesWithOffsetsIter(hint, emit)
}

// PatchLineStyles updates line styles only within [firstLine, lastLine],
// preserving styles on lines outside that range.
func (st *State) PatchLineStyles(firstLine, lastLine int, styles []LineStyle) {
	st.ensure()
	st.ed.patchLineStyles(firstLine, lastLine, styles)
}

// LineStyles returns the styles shown, where the edits since moved them.
func (st *State) LineStyles() []LineStyle {
	return st.AppendLineStyles(nil)
}

// AppendLineStyles appends the current line styles to dst.
func (st *State) AppendLineStyles(dst []LineStyle) []LineStyle {
	st.ensure()
	v := &st.ed.view
	dst = slices.Grow(dst, len(v.lineStyles))
	for _, ref := range v.lineStyles {
		dst = append(dst, v.stylePalette[ref.style].forLine(int(ref.line)))
	}
	return dst
}

// LineStyleAt returns the current style of line without copying all styles.
func (st *State) LineStyleAt(line int) (LineStyle, bool) {
	st.ensure()
	return st.ed.view.lineStyle(line)
}

// ReleaseScratch drops temporary diff scratch slices while keeping current
// displayed styles, replacements, and layout caches intact.
func (st *State) ReleaseScratch() {
	if st.ed.view.buf == nil {
		return
	}
	v := &st.ed.view
	v.lineStarts = nil
	v.replScratch = nil
	v.styleScratch = nil
	v.patchScratch = nil
	v.winStartsScratch = nil
	v.textBgScratch = nil
	v.faceScratch2 = nil
	v.runeBytesScratch = nil
	st.ed.frame = frame{}
}

// ReleaseRenderCache drops rebuildable line layout, glyph shaping, height/wrap,
// and inactive search caches while preserving buffer text, selection, and scroll state.
func (st *State) ReleaseRenderCache() {
	if st.ed.view.buf == nil {
		return
	}
	v := &st.ed.view
	v.lines.m = nil
	v.linePool = nil
	v.shaped = shapeCache{}
	v.styleViews = nil
	v.lineStarts = nil
	v.replScratch = nil
	v.styleScratch = nil
	v.patchScratch = nil
	v.winStartsScratch = nil
	v.textBgScratch = nil
	v.faceScratch2 = nil
	v.runeBytesScratch = nil
	v.tokScratch = nil
	v.faceScratch = nil
	v.spanScratch = nil
	v.replHidden = nil
	v.replHiddenOK = false
	v.heights.wraps.extra = nil
	v.heights.wraps.tree = nil
	v.heights.wraps.known = 0
	v.heights.wraps.wrapped = 0
	v.heights.wraps.stale = true
	v.heights.entries = nil
	v.heights.prefix = nil
	v.heights.styles = nil
	v.heights.scratch = nil
	v.heights.dirty = true
	v.wrapWidth = 0
	v.stylesDirty = true
	v.widths.other = nil
	v.faceWidths = [4]charWidths{}
	v.measured.reset()
	if !st.ed.find.open {
		st.ed.find.releaseCache()
	}
}

// SetTextBackgrounds fills ranges of the text with colors, moving with edits
// until set again.
func (st *State) SetTextBackgrounds(bgs []TextBackground) {
	st.syncState()
	if st.ed.setTextBackgrounds(bgs) {
		st.ed.update()
	}
}

// TextBackgrounds returns the text backgrounds shown, where the edits since
// moved them.
func (st *State) TextBackgrounds() []TextBackground {
	st.syncState()
	return slices.Clone(st.ed.view.textBgs)
}

// TextWidth returns the effective width available to text.
func (st *State) TextWidth() float32 {
	st.syncState()
	return st.ed.textWidth()
}

// SetSuggestion shows text at offset, muted, as an edit prediction:
// Tab inserts it, and an edit or a move of the caret drops it. An empty
// text takes it away.
func (st *State) SetSuggestion(offset int, text string) {
	st.ensure()
	st.ed.setSuggestion(offset, text)
}

// Focused reports whether the editor had the keyboard focus in the last
// frame.
func (st *State) Focused() bool {
	st.ed.track()
	return st.ed.focused
}

// VisibleLines returns the first and the last line, from 0, that the
// last frame showed, those hidden by folds among them.
func (st *State) VisibleLines() (first, last int) { return st.ed.shown[0], st.ed.shown[1] }

// ensure readies the state for an operation and requests a layout.
func (st *State) ensure() {
	st.syncState()
	st.ed.update()
}

// syncState reads the current buffer and options without requesting a layout.
func (st *State) syncState() {
	if st.Buffer == nil {
		st.Buffer = NewBuffer("")
	}
	ed := &st.ed
	t := ed.uiTheme
	if t == nil {
		t = ui.LightTheme()
	}
	if ed.view.buf != st.Buffer || ed.sels == nil {
		if ed.unwatch != nil && ed.view.buf != st.Buffer {
			// Another buffer: the editor follows its edits now.
			ed.unwatch()
			ed.unwatch = st.Buffer.watch(ed.watchBuffer)
		}
		ed.init(st.Buffer, st.options(), t)
	} else if ed.opts != nil {
		ed.o = ed.opts()
	} else {
		ed.o = st.options()
	}
	ed.sync()
}

// gutterDigits is the gutter's digits for State.GutterDigits: three when it
// is not set.
func gutterDigits(n int) int {
	if n < 1 {
		return 3
	}
	return n
}

// Version returns the version of the buffer's text: a binding reading it
// follows the edits, as a status bar of the line count or a file's mark
// of unsaved changes (Buffer.Modified).
func (st *State) Version() uint64 {
	st.ensure()
	st.ed.track()
	return st.Buffer.Version()
}

// Refresh shows the State's options as they are now: an editor reads its
// fields as it is made, and as the State's methods are called, so a
// change of a field alone shows once Refresh is called, as the editor is
// retained, not built again every frame.
func (st *State) Refresh() { st.ensure() }
