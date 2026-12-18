package ui

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestLiveReaderTypingFormatShortcuts(t *testing.T) {
	for _, tc := range []struct {
		key    ui.Key
		marker string
	}{
		{ui.KeyB, "**"},
		{ui.KeyI, "*"},
		{ui.KeyU, "~~"},
		{ui.KeyE, "`"},
	} {
		t.Run(tc.marker, func(t *testing.T) {
			a, tt := openLiveReader(t, "before  after\n")
			st := a.ActiveTab().Editor
			at := len("before ")
			st.Select(at, at)
			tt.Frame()
			version := st.Buffer.Version()
			tt.Key(ui.Ctrl, tc.key)
			if st.Buffer.Version() != version || st.Cursor() != at || st.Buffer.CanUndo() {
				t.Fatal("enabling typing format changed the document, caret, or undo stack")
			}
			for _, text := range []string{"A", "B", " ", "字", " "} {
				tt.Type(text)
			}
			want := "before " + tc.marker + "AB 字" + tc.marker + "  after\n"
			if got := st.Buffer.String(); got != want {
				t.Fatalf("formatted input = %q, want %q", got, want)
			}
			for _, pos := range []int{at, at + len(tc.marker+"AB 字")} {
				if rep, ok := liveReplacementAt(st, pos); !ok || rep.Text != "" {
					t.Fatalf("format delimiter at %d is visible", pos)
				}
			}
			version = st.Buffer.Version()
			caret := st.Cursor()
			tt.Key(ui.Ctrl, tc.key)
			if st.Buffer.Version() != version || st.Cursor() != caret {
				t.Fatal("disabling typing format changed the document or caret")
			}
			tt.Type("plain")
			want = "before " + tc.marker + "AB 字" + tc.marker + " plain after\n"
			if got := st.Buffer.String(); got != want {
				t.Fatalf("input after disabling format = %q, want %q", got, want)
			}
		})
	}
}

func TestLiveReaderTypingFormatInsideExistingSpan(t *testing.T) {
	a, tt := openLiveReader(t, "**alpha**\n")
	st := a.ActiveTab().Editor
	st.Select(4, 4)
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyI)
	tt.Type("x")
	tt.Type("y")
	const want = "**al***xy***pha**\n"
	if got := st.Buffer.String(); got != want || st.Cursor() != len("**al***xy*") {
		t.Fatalf("italic inside bold = %q at %d, want %q with the caret after xy", got, st.Cursor(), want)
	}
	tt.Key(ui.Cmd, ui.KeyI)
	tt.Type("z")
	if got, want := st.Buffer.String(), "**al***xy*z**pha**\n"; got != want {
		t.Fatalf("plain input after italic = %q, want %q", got, want)
	}
}

func TestLiveReaderTypingFormatSwitchAndSelection(t *testing.T) {
	a, tt := openLiveReader(t, "\n")
	st := a.ActiveTab().Editor
	tt.Key(ui.Cmd, ui.KeyB)
	tt.Type("bold")
	tt.Key(ui.Cmd, ui.KeyI)
	tt.Type("italic")
	tt.Key(ui.Cmd, ui.KeyU)
	tt.Type("strike")
	tt.Key(ui.Cmd, ui.KeyE)
	tt.Type("code")
	tt.Key(ui.Cmd, ui.KeyE)
	tt.Type("plain")
	const want = "**bold***italic*~~strike~~`code`plain\n"
	if got := st.Buffer.String(); got != want {
		t.Fatalf("switching format = %q, want %q", got, want)
	}

	st.Select(2, len("**bold"))
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyU)
	const stacked = "**~~bold~~***italic*~~strike~~`code`plain\n"
	if got := st.Buffer.String(); got != stacked {
		t.Fatalf("formatting the selection = %q, want %q", got, stacked)
	}
}

func TestLiveReaderTypingFormatIMECommitAndUndo(t *testing.T) {
	a, tt := openLiveReader(t, "\n")
	st := a.ActiveTab().Editor
	tt.Key(ui.Cmd, ui.KeyB)
	tt.Type("前")
	client := tt.TextInputState().Client
	client.SetMarkedText(nil, "zhong", ui.TextInputRange{Start: 5, End: 5})
	tt.Frame()
	client.ReplaceText(nil, "中")
	tt.Frame()
	if got, want := st.Buffer.String(), "**前中**\n"; got != want || st.Cursor() != len(want)-1 {
		t.Fatalf("IME commit = %q at %d, want %q at %d", got, st.Cursor(), want, len(want)-1)
	}
	tt.Key(ui.Cmd, ui.KeyZ)
	if got, want := st.Buffer.String(), "**前**\n"; got != want || st.Cursor() != len(want)-1 {
		t.Fatalf("undo IME = %q at %d, want %q at %d", got, st.Cursor(), want, len(want)-1)
	}
	tt.Key(ui.Cmd|ui.Shift, ui.KeyZ)
	if got, want := st.Buffer.String(), "**前中**\n"; got != want || st.Cursor() != len(want)-1 {
		t.Fatalf("redo IME = %q at %d, want %q at %d", got, st.Cursor(), want, len(want)-1)
	}
	tt.Type("文")
	if got, want := st.Buffer.String(), "**前中文**\n"; got != want {
		t.Fatalf("typing after redo = %q, want %q", got, want)
	}
	client.SetMarkedText(nil, "本", ui.TextInputRange{Start: 1, End: 1})
	tt.Frame()
	client.UnmarkText()
	tt.Frame()
	if got, want := st.Buffer.String(), "**前中文本**\n"; got != want || st.Cursor() != len(want)-1 {
		t.Fatalf("unmarking committed text = %q at %d, want %q at %d", got, st.Cursor(), want, len(want)-1)
	}
}
