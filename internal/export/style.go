package export

const exportHTMLCSS = `
:root {
  color-scheme: light;
}
html, body {
  margin: 0;
  padding: 0;
  background: #ffffff;
  color: #2c2c31;
  font-family: -apple-system, BlinkMacSystemFont, "PingFang SC", "Hiragino Sans GB", "Microsoft YaHei", "Segoe UI", Roboto, "Helvetica Neue", Arial, sans-serif;
  font-size: 15.5px;
  line-height: 1.72;
  -webkit-font-smoothing: antialiased;
}
body {
  max-width: 780px;
  margin: 0 auto;
  padding: 40px 28px 64px;
}
@media print {
  body {
    max-width: none;
    padding: 0;
  }
}
h1, h2, h3, h4, h5, h6 {
  color: #1f1f24;
  font-weight: 650;
  line-height: 1.32;
  margin-top: 1.45em;
  margin-bottom: 0.55em;
  break-after: avoid;
  page-break-after: avoid;
}
h1 { font-size: 2.05em; margin-top: 0.35em; }
h2 { font-size: 1.55em; border-bottom: 1px solid #eaeaef; padding-bottom: 0.25em; }
h3 { font-size: 1.25em; }
h4 { font-size: 1.1em; }
p, ul, ol, blockquote, table, pre, .markdown-alert, .math.display, .mermaid-diagram, details {
  margin-top: 0;
  margin-bottom: 1em;
}
a {
  color: #2563eb;
  text-decoration: none;
}
a:hover {
  text-decoration: underline;
}
code {
  font-family: ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, "Liberation Mono", monospace;
  font-size: 0.88em;
  background: #f2f2f6;
  color: #2c2c31;
  padding: 0.14em 0.36em;
  border-radius: 5px;
}
pre {
  background: #f7f7f9;
  border: 1px solid #eaeaef;
  border-radius: 8px;
  padding: 14px 16px;
  overflow-x: auto;
  line-height: 1.55;
  break-inside: avoid;
  page-break-inside: avoid;
}
pre code {
  background: transparent;
  padding: 0;
  border-radius: 0;
  font-size: 0.86em;
  white-space: pre-wrap;
  word-break: break-word;
}
blockquote {
  margin-left: 0;
  padding: 2px 0 2px 16px;
  border-left: 3.5px solid #dcdce0;
  color: #64646c;
}
.markdown-alert {
  padding: 10px 14px;
  border-left: 3.5px solid #0969da;
  background: #f8f9fc;
  border-radius: 0 8px 8px 0;
  break-inside: avoid;
}
.markdown-alert-title {
  font-weight: 600;
  margin-bottom: 4px;
  color: #0969da;
}
.markdown-alert-tip { border-left-color: #1a7f37; background: #f6fbf7; }
.markdown-alert-tip .markdown-alert-title { color: #1a7f37; }
.markdown-alert-important { border-left-color: #8250df; background: #faf7fe; }
.markdown-alert-important .markdown-alert-title { color: #8250df; }
.markdown-alert-warning { border-left-color: #9a6700; background: #fefbf2; }
.markdown-alert-warning .markdown-alert-title { color: #9a6700; }
.markdown-alert-caution { border-left-color: #d1242f; background: #fef6f6; }
.markdown-alert-caution .markdown-alert-title { color: #d1242f; }
hr {
  border: none;
  border-top: 1px solid #eaeaef;
  margin: 1.8em 0;
}
table {
  width: 100%;
  border-collapse: collapse;
  font-size: 0.94em;
  break-inside: avoid;
  page-break-inside: avoid;
}
th, td {
  border: 1px solid #e5e5ea;
  padding: 8px 12px;
  text-align: left;
}
thead th {
  background: #f7f7f8;
  font-weight: 600;
}
img {
  max-width: 100%;
  height: auto;
  border-radius: 6px;
}
details {
  border: 1px solid #eaeaef;
  border-radius: 8px;
  padding: 10px 14px;
}
summary {
  font-weight: 600;
  cursor: pointer;
}
.math.display {
  display: flex;
  justify-content: center;
  overflow-x: auto;
  padding: 6px 0;
  break-inside: avoid;
}
.math.inline {
  display: inline-block;
  line-height: 0;
}
.math svg {
  max-width: 100%;
  height: auto;
}
.mermaid-diagram {
  display: flex;
  justify-content: center;
  padding: 8px 0;
  break-inside: avoid;
}
.mermaid-diagram svg {
  max-width: 100%;
  height: auto;
}
#TOC {
  background: #f8f8fa;
  border: 1px solid #eaeaef;
  border-radius: 10px;
  padding: 14px 18px;
  margin-bottom: 1.8em;
}
.toc-title {
  font-size: 0.92em;
  font-weight: 600;
  color: #55555b;
  margin-bottom: 8px;
}
#TOC ul {
  list-style: none;
  padding-left: 0;
  margin: 0;
}
#TOC li {
  margin: 3px 0;
}
.footnotes {
  margin-top: 2em;
  padding-top: 1em;
  border-top: 1px solid #eaeaef;
  font-size: 0.9em;
  color: #55555b;
}
`
