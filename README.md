<div align="center">
  <img src="resources/icon-rounded.png" width="96" alt="Miora" />

  <h1>Miora</h1>

  <p><strong>原生构建，专注本地写作</strong></p>

  <p align="center">
    Miora 是一款基于 mygo native UI 实现的本地 Markdown 编辑器，兼具轻量与优雅<br />
    界面简洁，交互低干扰，专为沉浸式写作而设计
  </p>

  <p>
    <img src="https://img.shields.io/badge/macOS-000000?logo=apple&logoColor=white" alt="macOS" />
    <img src="https://img.shields.io/badge/Windows-0078D6?logo=data:image/svg%2Bxml;base64,PHN2ZyB4bWxucz0iaHR0cDovL3d3dy53My5vcmcvMjAwMC9zdmciIHZpZXdCb3g9IjAgMCAyNCAyNCIgZmlsbD0id2hpdGUiPjxwYXRoIGQ9Ik0wIDMuNDVMOS43NSAyLjF2OS40NUgwVjMuNDV6bTEwLjk1LTEuNUwyNCAwdjExLjRIMTAuOTVWMS45NXpNMCAxMi42aDkuNzV2OS40NUwwIDIwLjdWMTIuNnptMTAuOTUgMEgyNFYyNGwtMTMuMDUtMS44VjEyLjZ6Ii8+PC9zdmc+" alt="Windows" />
    <img src="https://img.shields.io/badge/Linux-FCC624?logo=linux&logoColor=black" alt="Linux" />
    <img src="https://img.shields.io/badge/License-MIT-green" alt="License: MIT" />
  </p>

  <p>简体中文 | <a href="README.en.md">English</a></p>
</div>


<p align="center">
  <a href="https://github.com/ywxzm03/Miora/releases/latest/download/miora-macos-arm64.dmg"><img src="assets/download-macos.svg" width="184" alt="直接下载 macOS (Apple Silicon) 安装包" /></a>
  &nbsp;&nbsp;
  <a href="https://github.com/ywxzm03/Miora/releases/latest/download/miora-windows-amd64.exe"><img src="assets/download-windows.svg" width="184" alt="直接下载 Windows (x64) 安装包" /></a>
  &nbsp;&nbsp;
  <a href="https://github.com/ywxzm03/Miora/releases/latest/download/miora-linux-amd64.tar.gz"><img src="assets/download-linux.svg" width="184" alt="直接下载 Linux (x64) 压缩包" /></a>
</p>

<p align="center"><sub>需要 Intel macOS、ARM64 Windows 或 Linux <code>.deb</code> / <code>.rpm</code>？前往 <a href="https://github.com/ywxzm03/Miora/releases/latest">GitHub Releases</a></sub></p>

### 终端命令安装

**macOS / Linux**

```sh
curl -fsSL https://raw.githubusercontent.com/ywxzm03/Miora/main/scripts/install.sh | sh
```

**Windows (PowerShell)**

```powershell
irm https://raw.githubusercontent.com/ywxzm03/Miora/main/scripts/install.ps1 | iex
```

## 功能

- **即时渲染**：所见即所得的实时 Markdown 编辑体验，支持行内格式快捷键、浮动格式工具条与块级交互编辑
- **沉浸模式**：隐藏侧边栏、标签栏与窗口多余元素，搭配左侧悬浮刻度大纲，减少视觉干扰
- **打字机模式**：编辑时自动将当前输入行平滑保持在视口中央，长文写作视线更稳定
- **丰富的渲染格式**：支持 CommonMark 与 GFM (表格、任务列表、删除线、自动链接)、LaTeX 行内与块级数学公式 (支持中文)、Mermaid 图表、多语言代码块语法高亮、GitHub Alerts 提示块、脚注、Frontmatter、SVG、HTML 表格与 `<details>` 折叠块
- **分区隔离**：区分常驻笔记区与临时打开区，既可长期挂载管理笔记目录，也能随时临时打开单个 Markdown 文件浏览或编辑，支持实时文件树监听与搜索
- **多标签**：支持多文档标签页切换与拖拽排序、大纲目录跳转、全文查找替换、自动保存与外部变更冲突提示
- **导出**：支持导出为独立 HTML 与 PDF 文档 (自动预渲染公式、Mermaid 与内嵌本地图片)
- **个性化**：提供浅色/深色/跟随系统主题、侧边栏毛玻璃透明度、字体字号行高阅读宽度调节、自定义快捷键与简体中文/英文界面

## 许可证
[MIT](.LICENSE)