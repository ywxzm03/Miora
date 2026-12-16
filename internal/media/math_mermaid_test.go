package media

import (
	"bytes"
	"testing"
)

func TestMathRendererInlineAndDisplay(t *testing.T) {
	r := NewMathRenderer()

	inlineBox, err := r.Render(`E = mc^2`, false, 16)
	if err != nil {
		t.Fatalf("inline render failed: %v", err)
	}
	if inlineBox.Width <= 0 || inlineBox.Ascent <= 0 || len(inlineBox.Items) == 0 {
		t.Fatalf("unexpected inline math box: w=%v ascent=%v items=%d", inlineBox.Width, inlineBox.Ascent, len(inlineBox.Items))
	}

	displayBox, err := r.Render(`\frac{-b \pm \sqrt{b^2 - 4ac}}{2a}`, true, 18)
	if err != nil {
		t.Fatalf("display render failed: %v", err)
	}
	if displayBox.Width <= 0 || displayBox.Ascent+displayBox.Descent <= 0 || len(displayBox.Items) == 0 {
		t.Fatalf("unexpected display math box: w=%v h=%v items=%d", displayBox.Width, displayBox.Ascent+displayBox.Descent, len(displayBox.Items))
	}

	// Verify CJK text inside \text{} renders without error.
	cjkBox, err := r.Render(`\text{速度} = \frac{\text{距离}}{\text{时间}}`, true, 18)
	if err != nil || cjkBox.Width <= 0 {
		t.Fatalf("cjk math render failed: err=%v box=%+v", err, cjkBox)
	}

	// Verify multi-column aligned equations don't collapse columns on top of each other.
	multiAligned := `\left\{
\begin{aligned}
\frac{\partial u}{\partial t} + u \frac{\partial u}{\partial x} &= \nu \frac{\partial^2 u}{\partial x^2}, && \text{(Burgers 方程)} \\
\det(A - \lambda I) &= \begin{vmatrix} a_{11}-\lambda & a_{12} \\ a_{21} & a_{22}-\lambda \end{vmatrix} = 0, && \text{(特征多项式)}
\end{aligned}
\right.`
	alignedBox, err := r.Render(multiAligned, true, 18)
	if err != nil {
		t.Fatalf("multi-column aligned render failed: %v", err)
	}
	baseEq, err := r.Render(`\frac{\partial u}{\partial t} + u \frac{\partial u}{\partial x} = \nu \frac{\partial^2 u}{\partial x^2},`, true, 18)
	if err != nil {
		t.Fatalf("base equation render failed: %v", err)
	}
	if alignedBox.Width <= baseEq.Width+40 {
		t.Fatalf("multi-column aligned width = %v, expected clearly wider than base equation %v", alignedBox.Width, baseEq.Width)
	}
}

func TestMermaidRendererDiagramsAndCache(t *testing.T) {
	r := NewMermaidRenderer()

	src := "graph TD\n  A[开始] --> B{检查}\n  B -->|通过| C([完成])"
	svg1, err := r.RenderSVG(src)
	if err != nil {
		t.Fatalf("mermaid render failed: %v", err)
	}
	w, h := svg1.Size()
	if w <= 0 || h <= 0 {
		t.Fatalf("expected positive svg size, got %vx%v", w, h)
	}

	svg2, err := r.RenderSVG(src)
	if err != nil || svg2 != svg1 {
		t.Fatalf("expected cached *ui.SVG pointer reuse, err=%v same=%v", err, svg2 == svg1)
	}

	darkSVG, err := r.RenderSVGForTheme(src, true)
	if err != nil {
		t.Fatalf("dark mermaid render failed: %v", err)
	}
	if darkSVG == svg1 {
		t.Fatal("dark mermaid SVG must not share cache entry with light SVG")
	}
	darkRaw, err := r.RenderRawSVGForTheme(src, true)
	if err != nil || !bytes.Contains(darkRaw, []byte(mermaidDarkBg)) || !bytes.Contains(darkRaw, []byte(mermaidDarkPalette.Text)) {
		t.Fatalf("dark raw SVG missing dark palette colors: err=%v", err)
	}

	if _, err := r.RenderSVG("notAValidDiagramType\n  foo"); err == nil {
		t.Fatalf("expected unsupported/invalid mermaid diagram to return error")
	}

	for name, source := range map[string]string{
		"sequence": "sequenceDiagram\n  Alice->>Bob: Hello\n  Bob-->>Alice: Hi",
		"state":    "stateDiagram-v2\n  [*] --> Ready\n  Ready --> Done\n  Done --> [*]",
	} {
		t.Run(name, func(t *testing.T) {
			svg, err := r.RenderSVG(source)
			if err != nil {
				t.Fatal(err)
			}
			if w, h := svg.Size(); w <= 0 || h <= 0 {
				t.Fatalf("expected positive SVG size, got %vx%v", w, h)
			}
		})
	}
}
