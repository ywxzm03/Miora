package ui

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"mdx/internal/app"
	"mdx/internal/media"
)

func openPreviewFixture(t *testing.T, dir, source string, width, height float32) (*app.App, *ui.Tester) {
	t.Helper()
	path := filepath.Join(dir, "预览验收.md")
	if err := os.WriteFile(path, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	a := app.New(app.Config{})
	t.Cleanup(a.Shutdown)
	loader := media.NewLoader(media.Options{DisableDiskCache: true})
	tt := ui.NewTester(newViewWithMedia(a, loader), width, height)
	tt.SetDark(true)
	a.OpenFile(path)
	waitApp(t, tt, func() bool { return a.ActiveTab() != nil })
	a.ToggleSidebarOpen()
	a.ToggleViewMode()
	tt.Advance(workspaceMotion.Duration)
	return a, tt
}

func assertPreviewText(t *testing.T, tt *ui.Tester, present, absent []string) {
	t.Helper()
	text := strings.Join(tt.Texts(), "")
	for _, want := range present {
		if !strings.Contains(text, want) {
			t.Errorf("missing preview text %q", want)
		}
	}
	for _, unwanted := range absent {
		if strings.Contains(text, unwanted) {
			t.Errorf("unexpected preview text %q", unwanted)
		}
	}
}

func previewScreenshot(t *testing.T, tt *ui.Tester, name string) {
	t.Helper()
	assertNoReactiveIssues(t, tt)
	dir := os.Getenv("MDX_PREVIEW_SCREENSHOTS")
	if dir == "" {
		return
	}
	tt.Advance(3 * time.Second)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	var pngData bytes.Buffer
	if err := png.Encode(&pngData, tt.Image()); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name+".png"), pngData.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

func countPreviewRole(tt *ui.Tester, role ui.AccessRole, name string) int {
	count := 0
	for _, node := range tt.AccessAll() {
		if node.Role == role && (name == "" || node.Name == name) {
			count++
		}
	}
	return count
}

func TestPreviewAcceptanceCommonMark(t *testing.T) {
	source := strings.ReplaceAll(`# 一级标题

## 二级标题

### 三级标题

#### 四级标题

##### 五级标题

###### 六级标题

Setext 一级标题
===============

Setext 二级标题
---------------

普通段落包含 **加粗**、*斜体*、***加粗斜体***、~~删除线~~、§行内代码§、**§加粗代码§**。转义 \* 与实体 &amp;，以及中英混排 MDX 🧪。

软换行的第一行
软换行的第二行`+"  "+`
两个空格后的硬换行。\
反斜杠后的硬换行。

[普通链接](https://example.com/direct "提示") · [引用式链接][ref] · <https://example.com/auto> · https://example.com/bare

[ref]: https://example.com/reference

***

| 左对齐 | 居中 | 右对齐 |
| :--- | :---: | ---: |
| a\|b | **粗体**和§x§ | 42 |
`, "§", "`")
	_, tt := openPreviewFixture(t, t.TempDir(), source, 1100, 1000)
	for level, heading := range []string{"一级标题", "二级标题", "三级标题", "四级标题", "五级标题", "六级标题", "Setext 一级标题", "Setext 二级标题"} {
		got, ok := tt.AccessByRole(ui.RoleHeading, heading)
		want := level + 1
		if level >= 6 {
			want = level - 5
		}
		if !ok || got.Level != want {
			t.Errorf("%q heading level = %d, found=%v, want %d", heading, got.Level, ok, want)
		}
	}
	assertPreviewText(t, tt, []string{"加粗斜体", "删除线", "加粗代码", "转义 * 与实体 &", "反斜杠后的硬换行", "a|b"}, []string{"***加粗斜体***", "~~删除线~~", "[ref]:"})
	for _, name := range []string{"普通链接", "引用式链接", "https://example.com/auto", "https://example.com/bare"} {
		if _, ok := tt.AccessByRole(ui.RoleLink, name); !ok {
			t.Errorf("missing actionable link %q", name)
		}
	}
	tableNodes := tt.AccessAll()
	var headerH float32
	headers, cells := 0, 0
	for _, cell := range tableNodes {
		if cell.Role == ui.RoleColumnHeader {
			headers++
			headerH = cell.Bounds.H
		}
	}
	for _, cell := range tableNodes {
		if cell.Role == ui.RoleCell {
			cells++
			if cell.Bounds.H > headerH+4 {
				t.Errorf("short mixed-format table cell wrapped: header height=%f, cell=%+v", headerH, cell.Bounds)
			}
		}
	}
	if headers != 3 || cells != 3 {
		t.Errorf("table headers=%d cells=%d, want three of each", headers, cells)
	}
	previewScreenshot(t, tt, "01-commonmark")
}

func TestPreviewAcceptanceNestedBlocks(t *testing.T) {
	source := `# 引用、列表和代码

> 第一层引用
>
> > 第二层引用，含 **粗体** 和 [引用链接][ref]。
> >
> > 9. 九号项目
> > 10. 十号项目
> >
> >     - [x] 已完成
> >     - [ ] 未完成
> >       + 第二层圆点
> >         * 第三层圆点
> >
> >     ~~~~go
> >     var msg = "原样保留 ** 标记"
> >     ~~~~
>
> 引用结束

[ref]: https://example.com/nested

    缩进代码：<details> **保留**

- 实心圆点
  - 空心圆点
    - 方形圆点
`
	_, tt := openPreviewFixture(t, t.TempDir(), source, 1060, 880)
	assertPreviewText(t, tt, []string{"九号项目", "十号项目", "已完成", "未完成", "第二层圆点", "第三层圆点", "引用结束", "缩进代码：<details> **保留**", `var msg = "原样保留 ** 标记"`}, nil)
	if n := countPreviewRole(tt, ui.RoleCheckBox, ""); n != 2 {
		t.Errorf("task checkboxes = %d, want 2", n)
	}
	for _, label := range []string{"9.", "10.", "无序列表圆点", "无序列表空心圆点", "无序列表方块点"} {
		if _, ok := tt.Find(label); !ok {
			t.Errorf("missing nested marker %q", label)
		}
	}
	previewScreenshot(t, tt, "02-nested")
}

func TestPreviewAcceptanceAlertsAndFootnotes(t *testing.T) {
	source := `---
title: "扩展验收"
tags: [preview, GFM]
---

# 提示框和脚注

> [!NOTE]
> **提示**中包含数学 $a^2+b^2=c^2$ 和脚注[^alpha]。

> [!TIP]
> - [x] 提示框里的任务

> [!IMPORTANT]
> 使用 [引用链接][ref]。

> [!WARNING]
> 注意 ~~已废弃~~ 的选项。

> [!CAUTION]
> <!-- alert hidden -->
> 保留下一行正文。

正文也能重复引用[^alpha]，另有多段脚注[^beta]。未定义的引用[^unresolved] 保留原文。

[^alpha]: 第一条脚注。
[^beta]: 第二条脚注第一段。

    - 脚注内列表
    - 脚注内 **强调**

[ref]: https://example.com/reference
`
	_, tt := openPreviewFixture(t, t.TempDir(), source, 1100, 990)
	if err := tt.Click("YAML Front Matter"); err != nil {
		t.Fatal(err)
	}
	assertPreviewText(t, tt, []string{"tags: [preview, GFM]", "Note", "Tip", "Important", "Warning", "Caution", "提示框里的任务", "第一条脚注", "脚注内列表", "[^unresolved]"}, []string{"[!NOTE]", "[!CAUTION]", "alert hidden", "[^alpha]", "[^beta]"})
	previewScreenshot(t, tt, "03-alerts-footnotes")
}

func TestPreviewAcceptanceHTMLAndMath(t *testing.T) {
	source := strings.ReplaceAll(`+++
title = "HTML 与公式"
+++

# 折叠、表格和公式

<!-- 一整行注释不可见 -->
这段文字含<span style="color: #c02645">红色和 <span style="background-color: #fef08a">背景色</span></span>，<!-- 行内注释不可见 -->还有 <a href="https://example.com/html">HTML 行内链接</a>。

> <details open>
> <summary>引用里的折叠块</summary>
>
> 第一层正文有 $\sqrt{x^2 + y^2}$，引用外部脚注[^outer]。
>
> <details>
> <summary>嵌套折叠块</summary>
>
> 子折叠正文和字面标签 §</details>§。
>
> </details>
>
> </details>

<table>
<tr><th rowspan="2">组别</th><th colspan="2" align="center">合并列标题</th></tr>
<tr><th>值 A</th><th>值 B</th></tr>
<tr><td><strong>粗体单元格</strong></td><td style="text-align: right">123</td><td>第一行<br>第二行</td></tr>
</table>

$$
\frac{1}{\sqrt{2\pi}} e^{-x^2/2}
$$

另一个行内公式 \(\sum_{i=1}^{n} i\)，也保留价格 $5.20。

[^outer]: 折叠块外的脚注。
`, "§", "`")
	a, tt := openPreviewFixture(t, t.TempDir(), source, 1100, 960)
	assertPreviewText(t, tt, []string{"TOML Front Matter", "引用里的折叠块", "第一层正文", "嵌套折叠块", "合并列标题", "粗体单元格", "第二行", "$5.20", "折叠块外的脚注"}, []string{"一整行注释不可见", "行内注释不可见", "子折叠正文", "[^outer]", "<table>"})
	if _, ok := tt.AccessByRole(ui.RoleDisclosure, "引用里的折叠块"); !ok {
		t.Error("quoted details is not a disclosure")
	}
	if err := tt.Click("嵌套折叠块"); err != nil {
		t.Error(err)
	} else {
		assertPreviewText(t, tt, []string{"子折叠正文和字面标签", "</details>"}, nil)
	}
	if n := countPreviewRole(tt, ui.RoleImage, "数学公式"); n != 1 {
		t.Errorf("display math elements = %d, want 1", n)
	}
	if err := tt.Click("TOML Front Matter"); err != nil {
		t.Fatal(err)
	}
	assertPreviewText(t, tt, []string{`title = "HTML 与公式"`}, nil)
	previewScreenshot(t, tt, "04-html-math")

	tt.Resize(1100, 550)
	link, ok := tt.AccessByRole(ui.RoleLink, "[1]")
	if !ok {
		var names []string
		for _, entry := range tt.AccessAll() {
			if entry.Role == ui.RoleLink {
				names = append(names, entry.Name)
			}
		}
		t.Fatalf("missing external footnote link in the disclosure; links=%q; text=%q", names, tt.Texts())
	}
	tt.ClickAt(link.Bounds.Center())
	waitApp(t, tt, func() bool { return a.ActiveTab().PreviewScroll.Y() > 0 })
}

func TestPreviewAcceptanceMediaAndMermaid(t *testing.T) {
	dir := t.TempDir()
	svg := []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="240" height="64" viewBox="0 0 240 64"><rect width="240" height="64" rx="10" fill="#3d65b0"/><circle cx="218" cy="32" r="12" fill="#fcd34d"/></svg>`)
	if err := os.WriteFile(filepath.Join(dir, "本地图.svg"), svg, 0o644); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/svg+xml")
		_, _ = w.Write(svg)
	}))
	defer server.Close()
	source := fmt.Sprintf(`# 图片与 Mermaid

<p align="center"><img src="本地图.svg" alt="本地图片" width="180"></p>

[![远程图片](%s/image.svg)](https://example.com/image)

![找不到的图片](missing.png)

~~~mermaid
flowchart LR
  A[读取 Markdown] --> B{源文件有效?}
  B -->|是| C[原生预览]
  B -->|否| D[保持源码]
~~~

~~~MERMAID
sequenceDiagram
    participant R as 读者
    participant P as 预览
    R->>P: 打开文档
    P-->>R: 画出图表
~~~

~~~mermaid
unsupportedDiagram
~~~
`, server.URL)
	_, tt := openPreviewFixture(t, dir, source, 1060, 1020)
	waitApp(t, tt, func() bool {
		local, validLocal := tt.AccessByRole(ui.RoleImage, "本地图片")
		_, validRemote := tt.AccessByRole(ui.RoleImage, "远程图片")
		return validLocal && local.Bounds.W > 0 && validRemote && tt.HasText("图片加载失败 · 找不到的图片")
	})
	if n := countPreviewRole(tt, ui.RoleImage, "Mermaid 图表"); n != 2 {
		t.Errorf("rendered Mermaid images = %d, want 2", n)
	}
	assertPreviewText(t, tt, []string{"Mermaid 渲染失败", "unsupportedDiagram"}, nil)
	previewScreenshot(t, tt, "05-media-mermaid")
}

func TestPreviewAcceptanceNarrowAndLong(t *testing.T) {
	source := "# 窄窗口和长内容\n\n" +
		"~~~bash\ngcc -O1 -S -masm=intel " + strings.Repeat("very_long_argument_", 45) + ".c\n~~~\n\n" +
		"| 列 1 | 列 2 | 列 3 | 列 4 | 列 5 |\n| --- | --- | --- | --- | --- |\n| " +
		strings.Repeat("ABCDEFGHIJKLM | ", 5) + "\n\n" +
		"$$\n" + strings.Repeat("x_i+", 65) + "1\n$$\n\n" +
		strings.Repeat("中文、全角标点和 emoji 🧪 在窄窗口自动换行。", 15) + "\n\n" +
		"### 后续内容仍可阅读\n"
	_, tt := openPreviewFixture(t, t.TempDir(), source, 570, 850)
	assertPreviewText(t, tt, []string{"bash", "中文", "后续内容仍可阅读"}, nil)
	if h, ok := tt.Find("后续内容仍可阅读"); !ok || h.X < 0 || h.X+h.W > 571 {
		t.Errorf("wide blocks shifted the following heading out of the viewport: %+v", h)
	}
	previewScreenshot(t, tt, "06-narrow-long")

	code, gotCode := tt.Find("代码块 bash")
	table, gotTable := tt.AccessByRole(ui.RoleTable, "")
	formula, gotMath := tt.AccessByRole(ui.RoleImage, "数学公式")
	if !gotCode || !gotTable || !gotMath {
		t.Fatalf("missing wide block: code=%v table=%v math=%v", gotCode, gotTable, gotMath)
	}
	assertPreviewScrollChangesPixels(t, tt, "code", image.Rect(48, int(code.Y+code.H)-27, 520, int(code.Y+code.H)-6))
	assertPreviewScrollChangesPixels(t, tt, "table", image.Rect(48, int(table.Bounds.Y)+8, 520, int(table.Bounds.Y+table.Bounds.H)-8))
	assertPreviewScrollChangesPixels(t, tt, "formula", image.Rect(48, int(formula.Bounds.Y)+12, 520, int(formula.Bounds.Y+formula.Bounds.H)-12))
	previewScreenshot(t, tt, "08-narrow-scrolled")
}

func assertPreviewScrollChangesPixels(t *testing.T, tt *ui.Tester, name string, area image.Rectangle) {
	t.Helper()
	before := tt.Image().SubImage(area).(*image.RGBA)
	tt.Scroll(ui.Point{X: float32(area.Min.X + area.Dx()/2), Y: float32(area.Min.Y + area.Dy()/2)}, 360, 0)
	tt.Advance(200 * time.Millisecond)
	after := tt.Image().SubImage(area).(*image.RGBA)
	for y := area.Min.Y; y < area.Max.Y; y++ {
		i, j := before.PixOffset(area.Min.X, y), after.PixOffset(area.Min.X, y)
		if !bytes.Equal(before.Pix[i:i+area.Dx()*4], after.Pix[j:j+area.Dx()*4]) {
			return
		}
	}
	t.Errorf("horizontal scrolling did not reveal more of the %s", name)
}

func TestPreviewAcceptanceNestedFenceSourceLine(t *testing.T) {
	src := strings.ReplaceAll(`> - <details open>
>   <summary>列表中的折叠代码</summary>
>
>   <!-- 注释不可见 -->
>
>   ~~~~go metadata
>   var n = 1
>   ~~~~
>
>   </details>

后续正文。
`, "\n", "\r\n")
	dir := t.TempDir()
	a, tt := openPreviewFixture(t, dir, src, 1050, 650)
	before := a.ActiveTab().Editor.Buffer.Snapshot().String()
	assertPreviewText(t, tt, []string{"列表中的折叠代码", "var n = 1", "后续正文。"}, []string{"注释不可见", "<details"})
	if err := tt.Click("切换代码块语言"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("选择语言 rust"); err != nil {
		t.Fatal(err)
	}
	want := strings.Replace(before, "~~~~go metadata", "~~~~rust metadata", 1)
	if got := a.ActiveTab().Editor.Buffer.Snapshot().String(); got != want {
		t.Fatalf("language change modified the wrong source region: got %q, want %q", got, want)
	}
	a.SaveActiveTab()
	waitApp(t, tt, func() bool { return !a.ActiveTab().Dirty.Peek() })
	saved, err := os.ReadFile(filepath.Join(dir, "预览验收.md"))
	if err != nil {
		t.Fatal(err)
	}
	if want := strings.Replace(src, "~~~~go metadata", "~~~~rust metadata", 1); string(saved) != want {
		t.Fatalf("saving the language change altered CRLF or surrounding Markdown: %q", saved)
	}
	previewScreenshot(t, tt, "07-nested-fence")
}
