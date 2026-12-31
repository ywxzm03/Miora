<div align="center">
  <img src="resources/icon-rounded.png" width="96" alt="Miora" />

  <h1>Miora</h1>

  <p><strong>Natively Built, Focused on Local Writing</strong></p>

  <p align="center">
    Miora is a local Markdown editor built with mygo native UI, combining lightness and elegance<br />
    Clean interface, low-distraction interaction, crafted for immersive writing
  </p>

  <p>
    <img src="https://img.shields.io/badge/macOS-000000?logo=apple&logoColor=white" alt="macOS" />
    <img src="https://img.shields.io/badge/Windows-0078D6?logo=data:image/svg%2Bxml;base64,PHN2ZyB4bWxucz0iaHR0cDovL3d3dy53My5vcmcvMjAwMC9zdmciIHZpZXdCb3g9IjAgMCAyNCAyNCIgZmlsbD0id2hpdGUiPjxwYXRoIGQ9Ik0wIDMuNDVMOS43NSAyLjF2OS40NUgwVjMuNDV6bTEwLjk1LTEuNUwyNCAwdjExLjRIMTAuOTVWMS45NXpNMCAxMi42aDkuNzV2OS40NUwwIDIwLjdWMTIuNnptMTAuOTUgMEgyNFYyNGwtMTMuMDUtMS44VjEyLjZ6Ii8+PC9zdmc+" alt="Windows" />
    <img src="https://img.shields.io/badge/Linux-FCC624?logo=linux&logoColor=black" alt="Linux" />
    <img src="https://img.shields.io/badge/License-MIT-green" alt="License: MIT" />
  </p>

  <p><a href="README.md">简体中文</a> | English</p>
</div>


<p align="center">
  <a href="https://github.com/ywxzm03/Miora/releases/latest/download/miora-macos-arm64.dmg"><img src="assets/download-macos.svg" width="184" alt="Download Miora for macOS (Apple Silicon)" /></a>
  &nbsp;&nbsp;
  <a href="https://github.com/ywxzm03/Miora/releases/latest/download/miora-windows-amd64.exe"><img src="assets/download-windows.svg" width="184" alt="Download Miora for Windows (x64)" /></a>
  &nbsp;&nbsp;
  <a href="https://github.com/ywxzm03/Miora/releases/latest/download/miora-linux-amd64.tar.gz"><img src="assets/download-linux.svg" width="184" alt="Download Miora for Linux (x64)" /></a>
</p>

<p align="center"><sub>Need Intel macOS, ARM64 Windows, or Linux <code>.deb</code> / <code>.rpm</code>? Visit <a href="https://github.com/ywxzm03/Miora/releases/latest">GitHub Releases</a></sub></p>

### Install via Terminal

**macOS / Linux**

```sh
curl -fsSL https://raw.githubusercontent.com/ywxzm03/Miora/main/scripts/install.sh | sh
```

**Windows (PowerShell)**

```powershell
irm https://raw.githubusercontent.com/ywxzm03/Miora/main/scripts/install.ps1 | iex
```

## Features

- **Live Rendering**: Real-time WYSIWYG Markdown editing with inline formatting shortcuts, a floating formatting toolbar, and interactive block editing
- **Immersive Mode**: Hides the sidebar, tab bar, and extra window chrome, paired with a floating left-side outline rail to reduce visual distractions
- **Typewriter Mode**: Smoothly keeps the active line centered in the viewport while editing for steady focus during long-form writing
- **Rich Rendering Formats**: Supports CommonMark and GFM (tables, task lists, strikethrough, autolinks), inline and block LaTeX math (with CJK support), Mermaid diagrams, multi-language syntax highlighting, GitHub Alerts, footnotes, Frontmatter, SVG, HTML tables, and `<details>` collapsible blocks
- **Workspace Isolation**: Separates a persistent Notes area from a Temporary area—mount and manage note directories long-term or open individual Markdown files on the fly for viewing or editing, with real-time file tree watching and search
- **Multi-Tab**: Supports multi-document tab switching and drag-to-reorder, outline jumping, full-text find & replace, auto-save, and external change conflict alerts
- **Export**: Exports to standalone HTML and PDF documents (automatically pre-rendering math formulas, Mermaid diagrams, and embedding local images)
- **Personalization**: Light/dark/system themes, sidebar frosted-glass opacity, font/size/line-height/reading-width controls, customizable shortcuts, and Simplified Chinese/English UI

## License
[MIT](.LICENSE)
