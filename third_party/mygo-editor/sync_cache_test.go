package editor

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestSyncKeepsLineCacheWithBlocks(t *testing.T) {
	buf := NewBuffer("first\nsecond\n")
	text, version := buf.snapshot()
	v := &view{buf: buf, text: text, version: version}
	v.heights.setLines(text.LineCount())
	v.blocks = appBlocks{{
		Block: Block{Line: 1, Content: func(ui.Element, Block) {}},
		at:    text.LineStart(1),
		id:    1,
	}}
	line := &lineLayout{n: 1, start: text.LineStart(1), text: "second"}
	v.lines.m = map[int]*lineLayout{1: line}

	buf.Edit(Edit{Start: 0, End: 0, Text: "x"})
	v.sync(nil)

	if got := v.lines.m[1]; got != line {
		t.Fatal("editing another line discarded the cached line layout")
	}
}

func TestSyncMovesLineCacheWithBlock(t *testing.T) {
	buf := NewBuffer("first\nsecond\n")
	text, version := buf.snapshot()
	v := &view{buf: buf, text: text, version: version}
	v.heights.setLines(text.LineCount())
	v.blocks = appBlocks{{
		Block: Block{Line: 1, Content: func(ui.Element, Block) {}},
		at:    text.LineStart(1),
		id:    1,
	}}
	line := &lineLayout{n: 1, start: text.LineStart(1), text: "second"}
	v.lines.m = map[int]*lineLayout{1: line}

	buf.Edit(Edit{Start: 0, End: 0, Text: "x\n"})
	v.sync(nil)

	if got := v.blocks[0].Line; got != 2 {
		t.Fatalf("block line = %d, want 2", got)
	}
	if got := v.lines.m[2]; got != line {
		t.Fatal("moving the block discarded the cached line layout")
	}
	if got, want := line.start, v.text.LineStart(2); got != want {
		t.Fatalf("line start = %d, want %d", got, want)
	}
}
