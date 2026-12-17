package ui

import (
	"testing"

	"github.com/egoist/mygo/ui"
	markdown "github.com/ywxzm03/Miora/internal/markdownview"
)

func TestCodeBlockLanguagePickerWithoutSourceCallback(t *testing.T) {
	th := markdownTheme()
	tt := ui.NewTester(func() {
		markdown.View("```\n", &markdown.Options{
			Theme: th,
			CodeBlock: func(b *markdown.CodeBlockView) {
				codeBlockView(b, th, nil)
			},
		})
	}, 600, 400)
	defer tt.Close()
	tt.Frame()
	if err := tt.Click("切换代码块语言"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("选择语言 go"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if _, ok := tt.Find("go"); !ok {
		t.Fatal("language did not switch locally")
	}
}

func TestLiveCodeBlockLanguagePickerKeyboardNavigationAndSearchEnter(t *testing.T) {
	t.Run("arrow_up_down_and_enter", func(t *testing.T) {
		a, tt := openLiveReader(t, "```\nfmt.Println(1)\n```\n")
		st := a.ActiveTab().Editor

		if err := tt.Click("切换代码块语言"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()

		// Initial highlight starts on active language ("纯文本").
		optPlain, ok := tt.AccessByRole(ui.RoleListItem, "选择语言 纯文本")
		if !ok || !optPlain.Selected {
			t.Fatalf("initial highlighted option = %+v, ok=%v, want selected", optPlain, ok)
		}

		// Down -> go, Down -> java, Down -> rust, Up -> java, Enter -> confirms java.
		tt.Key(0, ui.KeyDown)
		tt.Key(0, ui.KeyDown)
		tt.Key(0, ui.KeyDown)
		tt.Key(0, ui.KeyUp)
		tt.Frame()
		optJava, ok := tt.AccessByRole(ui.RoleListItem, "选择语言 java")
		if !ok || !optJava.Selected {
			t.Fatalf("java option after Up/Down = %+v, ok=%v, want selected", optJava, ok)
		}
		tt.Key(0, ui.KeyEnter)
		tt.Frame()

		if got, want := st.Buffer.String(), "```java\nfmt.Println(1)\n```\n"; got != want {
			t.Fatalf("buffer after Enter = %q, want %q", got, want)
		}
		if _, open := tt.AccessByRole(ui.RoleTextField, "搜索代码语言"); open {
			t.Fatal("language picker stayed open after Enter")
		}
	})

	t.Run("search_partial_keyword_enter_picks_first_match", func(t *testing.T) {
		a, tt := openLiveReader(t, "```\nprint(1)\n```\n")
		st := a.ActiveTab().Editor

		if err := tt.Click("切换代码块语言"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()

		// Incomplete keyword "pyt" -> first match is "python", Enter confirms it directly.
		tt.Type("pyt")
		tt.Frame()
		optPy, ok := tt.AccessByRole(ui.RoleListItem, "选择语言 python")
		if !ok || !optPy.Selected {
			t.Fatalf("first match for 'pyt' = %+v, ok=%v, want selected", optPy, ok)
		}
		tt.Key(0, ui.KeyEnter)
		tt.Frame()

		if got, want := st.Buffer.String(), "```python\nprint(1)\n```\n"; got != want {
			t.Fatalf("buffer after partial search Enter = %q, want %q", got, want)
		}
	})

	t.Run("search_partial_keyword_then_down_picks_second_match", func(t *testing.T) {
		a, tt := openLiveReader(t, "```\nconsole.log(1)\n```\n")
		st := a.ActiveTab().Editor

		if err := tt.Click("切换代码块语言"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()

		// "jav" matches [java, javascript]; Down selects javascript, Enter confirms.
		tt.Type("jav")
		tt.Frame()
		tt.Key(0, ui.KeyDown)
		tt.Frame()
		optJS, ok := tt.AccessByRole(ui.RoleListItem, "选择语言 javascript")
		if !ok || !optJS.Selected {
			t.Fatalf("second match for 'jav' = %+v, ok=%v, want selected", optJS, ok)
		}
		tt.Key(0, ui.KeyEnter)
		tt.Frame()

		if got, want := st.Buffer.String(), "```javascript\nconsole.log(1)\n```\n"; got != want {
			t.Fatalf("buffer after search+Down+Enter = %q, want %q", got, want)
		}
	})

	t.Run("no_match_enter_keeps_popover_open_and_unchanged", func(t *testing.T) {
		const source = "```go\nfmt.Println(1)\n```\n"
		a, tt := openLiveReader(t, source)
		st := a.ActiveTab().Editor

		if err := tt.Click("切换代码块语言"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		tt.Type("zzzzz")
		tt.Frame()
		tt.Key(0, ui.KeyEnter)
		tt.Frame()

		if got := st.Buffer.String(); got != source {
			t.Fatalf("no-match Enter changed source to %q", got)
		}
		if _, open := tt.AccessByRole(ui.RoleTextField, "搜索代码语言"); !open {
			t.Fatal("no-match Enter closed the picker")
		}
	})

	t.Run("starts_from_current_language_and_scrolls_long_list", func(t *testing.T) {
		a, tt := openLiveReader(t, "```rust\nfn main() {}\n```\n")
		st := a.ActiveTab().Editor

		if err := tt.Click("切换代码块语言"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()

		optRust, ok := tt.AccessByRole(ui.RoleListItem, "选择语言 rust")
		if !ok || !optRust.Selected {
			t.Fatalf("initial highlight for rust code block = %+v, ok=%v", optRust, ok)
		}

		// Navigate 10 items down past the initial 220px scroll viewport (index 3 -> index 13 = json).
		for range 10 {
			tt.Key(0, ui.KeyDown)
		}
		tt.Frame()
		optJSON, ok := tt.AccessByRole(ui.RoleListItem, "选择语言 json")
		if !ok || !optJSON.Selected {
			t.Fatalf("option after 10x Down = %+v, ok=%v, want json selected", optJSON, ok)
		}
		tt.Key(0, ui.KeyEnter)
		tt.Frame()

		if got, want := st.Buffer.String(), "```json\nfn main() {}\n```\n"; got != want {
			t.Fatalf("buffer after scrolling Down + Enter = %q, want %q", got, want)
		}
	})
}
