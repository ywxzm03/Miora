package l10n

import (
	"fmt"
	"strings"
	"sync/atomic"
)

// Lang identifies an effective UI display language.
type Lang uint8

const (
	Zh Lang = iota
	En
)

var (
	currentLang  atomic.Int32
	systemLocale atomic.Value // string
)

// Current returns the active UI display language.
func Current() Lang {
	return Lang(currentLang.Load())
}

// Set directly sets the active UI display language.
func Set(lang Lang) {
	currentLang.Store(int32(lang))
}

// SetSystemLocale records the OS system locale tag (e.g. "zh-Hans", "en-US") used for Follow System mode.
func SetSystemLocale(tag string) {
	systemLocale.Store(strings.TrimSpace(tag))
}

// SystemLocale returns the recorded OS system locale tag.
func SystemLocale() string {
	if v, ok := systemLocale.Load().(string); ok {
		return v
	}
	return ""
}

// MatchPreferredLocale picks Miora's best matching locale ("zh-Hans" or "en") from OS preferred languages.
func MatchPreferredLocale(preferred []string) string {
	hasValid := false
	for _, raw := range preferred {
		s := strings.ToLower(strings.TrimSpace(raw))
		if s == "" || s == "c" || s == "posix" || strings.HasPrefix(s, "c.") || strings.HasPrefix(s, "posix.") {
			continue
		}
		if i := strings.IndexAny(s, ".@"); i >= 0 {
			s = s[:i]
		}
		s = strings.ReplaceAll(s, "_", "-")
		hasValid = true
		base := s
		if i := strings.IndexByte(s, '-'); i >= 0 {
			base = s[:i]
		}
		switch base {
		case "zh":
			return "zh-Hans"
		case "en":
			return "en"
		}
	}
	if hasValid {
		return "en"
	}
	return ""
}

// Resolve computes the effective Lang for a saved preference ("", "zh-Hans", "en") and system locale.
func Resolve(pref, sysLocale string) Lang {
	switch strings.ToLower(strings.TrimSpace(pref)) {
	case "zh", "zh-cn", "zh-hans":
		return Zh
	case "en", "en-us", "en-gb":
		return En
	}
	s := strings.ToLower(strings.TrimSpace(sysLocale))
	if s == "" {
		return Zh
	}
	if strings.HasPrefix(s, "zh") {
		return Zh
	}
	return En
}

// ApplyPreference resolves pref against the recorded system locale and activates it.
func ApplyPreference(pref string) Lang {
	lang := Resolve(pref, SystemLocale())
	Set(lang)
	return lang
}

// T translates a Chinese source string into the active UI language.
func T(zh string) string {
	return TFor(Current(), zh)
}

// TFor translates a Chinese source string into lang.
func TFor(lang Lang, zh string) string {
	if lang == Zh {
		return zh
	}
	if en, ok := enCatalog[zh]; ok {
		return en
	}
	return zh
}

// F translates zhFmt and formats it with args.
func F(zhFmt string, args ...any) string {
	return fmt.Sprintf(T(zhFmt), args...)
}

var enCatalog = map[string]string{
	// Menu bar & common
	"文件":        "File",
	"视图":        "View",
	"打开文件…":     "Open File…",
	"打开文件夹…":    "Open Folder…",
	"保存":        "Save",
	"导出":        "Export",
	"导出为 PDF…":  "Export as PDF…",
	"导出为 HTML…": "Export as HTML…",
	"设置…":       "Settings…",
	"关闭标签页":     "Close Tab",
	"切换文件 / 大纲": "Toggle Files / Outline",
	"取消":        "Cancel",
	"删除":        "Delete",
	"重命名":       "Rename",
	"设置":        "Settings",
	"关闭":        "Close",
	"重试":        "Retry",
	"自定义":       "Custom",
	"确认删除":      "Delete",
	"不保存":       "Don't Save",
	"覆盖保存":      "Overwrite",
	"从磁盘重载":     "Reload from Disk",

	// Recent & Sidebar & File tree & Outline
	"打开文件":       "Open File",
	"打开文件夹":      "Open Folder",
	"最近打开":       "Recent",
	"暂无最近打开":     "No recent items",
	"从最近打开移除 %s": "Remove %s from recent",

	"导入与新建":              "Import & New",
	"导入文件夹…":             "Import Folder…",
	"导入文件…":              "Import File…",
	"导入文件夹":              "Import Folder",
	"导入 Markdown 文件":     "Import Markdown Files",
	"导入到笔记":              "Import to Notes",
	"导入到笔记 %s":           "Import %s to Notes",
	"从笔记移除":              "Remove from Notes",
	"从笔记移除 %s":           "Remove %s from Notes",
	"从列表移除":              "Remove from List",
	"从临时打开移除 %s":         "Remove %s from Temporary",
	"清空临时打开":             "Clear Temporary",
	"临时打开 · 重启后清空":       "Temporary · Cleared on restart",
	"原路径已失效":             "Original path unavailable",
	"文件操作":               "File Actions",
	"大纲":                 "Outline",
	"切换侧栏视图":             "Switch Sidebar View",
	"搜索":                 "Search",
	"搜索...":              "Search...",
	"侧栏搜索":               "Sidebar Search",
	"取消搜索":               "Cancel Search",
	"在 %s 中新建文件":         "New File in %s",
	"新建文件":               "New File",
	"新建文件夹":              "New Folder",
	"复制路径":               "Copy Path",
	"复制相对路径":             "Copy Relative Path",
	"打开于访达":              "Reveal in Finder",
	"在文件资源管理器中打开":        "Show in File Explorer",
	"在文件管理器中打开":          "Show in File Manager",
	"文件过多，仅索引前 20,000 项": "Too many files; only the first 20,000 items are indexed",
	"无匹配结果":              "No matching results",
	"暂无文件":               "No files",
	"暂无大纲":               "No outline",
	"收起 %s":              "Collapse %s",
	"展开 %s":              "Expand %s",
	"删除文件":                    "Delete File",
	"删除文件夹":                   "Delete Folder",
	"删除中…":                    "Deleting…",
	"此操作将永久删除磁盘上的文件，且无法撤销。":     "This will permanently delete the file from disk and cannot be undone.",
	"此操作将永久删除该文件夹及其全部内容，且无法撤销。": "This will permanently delete the folder and all its contents and cannot be undone.",
	"删除失败：%s":                 "Delete failed: %s",
	"打开位置失败：%s": "Failed to open location: %s",

	// Tabs & Header controls
	"切换侧边栏":   "Toggle Sidebar",
	"切换打字机模式": "Toggle Typewriter Mode",
	"切换沉浸模式":  "Toggle Immersive Mode",
	"标签 %s":   "Tab %s",
	"关闭 %s":   "Close %s",
	"设置窗口遮罩":  "Settings Backdrop",

	// Reader & Conflicts & Blocks
	"原文件已在磁盘被删除，保存将按原路径重新创建":     "The file was deleted on disk. Saving will recreate it at the original path.",
	"磁盘文件已被其他程序修改，当前内存保留你的未保存更改": "The file was modified externally on disk. Your unsaved changes are kept in memory.",
	"代码块":             "Code Block",
	"代码块 %s":          "Code Block %s",
	"切换代码块语言":         "Change Code Language",
	"纯文本":             "Plain Text",
	"代码块右上角":          "Code Block Actions",
	"复制代码":            "Copy Code",
	"已复制":             "Copied",
	"搜索语言…":           "Search languages…",
	"搜索代码语言":          "Search Code Language",
	"选择语言 %s":         "Select language %s",
	"无匹配语言":           "No matching languages",
	"图片":              "Image",
	"加载图片中…":          "Loading image…",
	"加载图片中 · %s":      "Loading image · %s",
	"图片加载失败":          "Failed to load image",
	"图片加载失败 · %s":     "Failed to load image · %s",
	"重试加载图片":          "Retry Loading Image",
	"无序列表圆点":          "Bullet",
	"无序列表空心圆点":        "Hollow bullet",
	"无序列表方块点":         "Square bullet",
	"无序列表空心方块点":       "Hollow square bullet",
	"拖动有序列表项 %s":      "Drag ordered list item %s",
	"拖动无序列表项":         "Drag unordered list item",
	"任务列表项":           "Task List Item",
	"任务":              "Task",
	"渲染内容":            "Rendered Content",
	"编辑表格单元格":         "Edit Table Cell",
	"数学公式":            "Math Formula",
	"公式源码":            "Math Source",
	"Mermaid 源码":      "Mermaid Source",
	"点击输入数学公式":        "Click to enter math formula",
	"SVG 图像":          "SVG Image",
	"Mermaid 图表":      "Mermaid Diagram",
	"Mermaid 渲染失败：%v": "Mermaid render failed: %v",
	"详细信息":            "Details",
	"目录":              "Table of Contents",

	// Image & Table & Insert & Format menus
	"复制图片":        "Copy Image",
	"查看图片":        "View Image",
	"缩放图片":        "Zoom Image",
	"对齐方式":        "Alignment",
	"左对齐":         "Align Left",
	"居中对齐":        "Align Center",
	"右对齐":         "Align Right",
	"查看源码":        "View Source",
	"删除图片":        "Delete Image",
	"图片源码":        "Image Source",
	"自定义缩放":       "Custom Zoom",
	"请输入 5%–400%": "Enter 5%–400%",
	"无法复制图片":      "Unable to copy image",
	"已复制图片":       "Image copied",
	"已粘贴图片":       "Image pasted",
	"无法保存粘贴的图片":   "Failed to save pasted image",
	"向上增加一行":      "Insert Row Above",
	"向下增加一行":      "Insert Row Below",
	"向左增加一列":      "Insert Column Left",
	"向右增加一列":      "Insert Column Right",
	"列对齐方式":       "Column Alignment",
	"复制表格":        "Copy Table",
	"已复制表格":       "Table copied",
	"删除当前行":       "Delete Row",
	"删除当前列":       "Delete Column",
	"删除表格":        "Delete Table",

	// Settings window
	"通用":     "General",
	"快捷键":    "Shortcuts",
	"关于":     "About",
	"恢复全部默认": "Reset All Defaults",
	"外观与语言":  "Appearance & Language",
	"主题":     "Theme",
	"左侧栏透明度": "Sidebar Transparency",
	"浅色":     "Light",
	"深色":     "Dark",
	"语言":     "Language",
	"跟随系统":   "Follow System",
	"阅读与排版":  "Reading & Typography",
	"字体风格":   "Font Family",
	"系统默认":   "System Default",
	"衬线字体":   "Serif",
	"字体大小":   "Font Size",
	"行高":     "Line Height",
	"阅读宽度":   "Reading Width",
	"编辑":     "Editing",
	"光标动效":   "Cursor Animation",
	"移动光标时使用平滑过渡动效": "Smoothly animate the caret when moving across text",
	"自动保存": "Auto Save",
	"编辑、切出窗口或关闭时自动写入磁盘": "Save while editing, switching away, or closing",
	"新建项常驻": "Persist New Items",
	"新建的文件和文件夹直接加入笔记区": "Add newly created files and folders directly to Notes",
	"排版预览":        "Typography Preview",
	"以微笑之名，天使的请柬": "In the name of a smile, an angel's invitation",
	"愿你能够驱散所有不愿":  "May you dispel every reluctance.",
	"缩小":          "Zoom Out",
	"放大":          "Zoom In",
	"重置缩放":        "Reset Zoom",
	"搜索字体…":       "Search fonts…",
	"搜索字体":        "Search Fonts",
	"清空字体搜索":      "Clear Font Search",
	"无匹配字体":       "No matching fonts",

	// About page
	"一款简约，轻量，且优雅的本地 Markdown 编辑器": "A simple, lightweight, and elegant local Markdown editor",
	"更新":                    "Updates",
	"自动检查更新":                "Automatically Check for Updates",
	"每天检查一次是否有新版本；尚未检查":     "Checks daily for new versions; never checked",
	"每天检查一次是否有新版本；上次检查：刚刚":  "Checks daily for new versions; last checked: Just now",
	"每天检查一次是否有新版本；上次检查：%d 分钟前": "Checks daily for new versions; last checked: %d min ago",
	"每天检查一次是否有新版本；上次检查：%d 小时前": "Checks daily for new versions; last checked: %d hr ago",
	"每天检查一次是否有新版本；上次检查：%d 天前":  "Checks daily for new versions; last checked: %d days ago",
	"自动下载并安装":               "Automatically Download and Install",
	"在后台下载新版本，下次打开时生效":      "Download updates in the background and apply on next launch",
	"当前版本 %s":               "Current Version %s",
	"检查更新":                  "Check for Updates",
	"检查中…":                  "Checking…",
	"正在检查更新…":               "Checking for updates…",
	"发现新版本 %s":              "Update available: %s",
	"前往下载":                  "Download",
	"下载并安装":                 "Download and Install",
	"下载中…":                  "Downloading…",
	"正在下载更新 %s…":            "Downloading %s…",
	"正在下载更新 %s (%d%%)…":     "Downloading %s (%d%%)…",
	"已下载 %s，重启应用即可完成更新":     "%s downloaded; restart to apply",
	"重启以更新":                 "Restart to Update",
	"检查更新失败：%s":             "Update check failed: %s",
	"下载更新失败：%s":             "Update download failed: %s",
	"当前构建未启用更新检查":           "Update checks are disabled in this build",
	"当前已是最新版本":              "You're up to date",
	"相关链接":                  "Links",
	"查看项目源码与版本发布":           "View source code and releases",

	// Shortcuts page & categories & actions
	"快速创建":       "Quick Create",
	"标题与段落":      "Headings & Paragraph",
	"行内格式":       "Inline Formatting",
	"块级元素":       "Blocks",
	"视图与阅读":      "View & Reading",
	"一级标题":       "Heading 1",
	"二级标题":       "Heading 2",
	"三级标题":       "Heading 3",
	"四级标题":       "Heading 4",
	"五级标题":       "Heading 5",
	"六级标题":       "Heading 6",
	"普通段落":       "Paragraph",
	"加粗":         "Bold",
	"斜体":         "Italic",
	"删除线":        "Strikethrough",
	"行内代码":       "Inline Code",
	"链接":         "Link",
	"行内公式":       "Inline Math",
	"脚注":         "Footnote",
	"无序列表":       "Bullet List",
	"有序列表":       "Numbered List",
	"任务列表":       "Task List",
	"引用块":        "Blockquote",
	"公式块":        "Math Block",
	"表格":         "Table",
	"水平分割线":      "Horizontal Rule",
	"提示框":        "Callout",
	"折叠块":        "Collapsible Section",
	"折叠 / 展开阅读页": "Toggle Reader Fold",
	"沉浸模式":       "Immersive Mode",
	"打字机模式":      "Typewriter Mode",
	"未设置":        "Not Set",
	"无快捷键":       "Clear",
	"按下快捷键…":     "Press shortcut…",
	"请配合修饰键或功能键": "Use a modifier or function key",
	"系统保留：%s":    "Reserved: %s",
	"恢复默认 %s":    "Reset %s",
	"清空快捷键 %s":   "Clear shortcut %s",
	"修改快捷键 %s":   "Edit shortcut %s",
	"新建":         "New",
	"撤销":         "Undo",
	"重做":         "Redo",
	"复制":         "Copy",
	"粘贴":         "Paste",
	"剪切":         "Cut",
	"全选":         "Select All",
	"查找":         "Find",
	"查找…":        "Find…",
	"替换为":        "Replace with",
	"替换为…":       "Replace with…",
	"替换":         "Replace",
	"全部替换":       "Replace All",
	"切换替换":       "Toggle Replace",
	"上一个匹配":      "Previous Match",
	"下一个匹配":      "Next Match",
	"关闭查找":       "Close Find",
	"退出":         "Quit",

	// Dialogs
	"打开 Markdown 文件":         "Open Markdown Files",
	"未保存文件":                  "Unsaved File",
	"未保存的文件":                 "Unsaved Files",
	"「%s」有尚未保存的更改，关闭前是否保存？":  "\"%s\" has unsaved changes. Save before closing?",
	"有 %d 个文件尚未保存，关闭前是否保存？":  "%d files have unsaved changes. Save before closing?",
	"全部保存":                   "Save All",
	"保存中…":                   "Saving…",
	"文件已在磁盘变更":               "File Changed on Disk",
	"“%s”已被其他程序修改，是否覆盖保存？":       "\"%s\" was modified by another app. Overwrite it?",
	"覆盖保存将替换磁盘上的外部修改。":           "Overwriting will replace the external changes on disk.",

	// App status & errors
	"打开失败：%s":            "Open failed: %s",
	"打开文件失败：%s":          "Failed to open file: %s",
	"打开文件夹失败：%s":         "Failed to open folder: %s",
	"无法打开：%s":            "Cannot open: %s",
	"无法打开文件：%s (%s)":     "Cannot open file: %s (%s)",
	"已退出沉浸模式":            "Exited Immersive Mode",
	"已进入沉浸状态":            "Entered Immersive Mode",
	"已关闭打字机模式":           "Typewriter Mode Off",
	"已开启打字机模式":           "Typewriter Mode On",
	"文件为只读，无法原地保存":       "File is read-only and cannot be saved in place",
	"保存失败：%s":            "Save failed: %s",
	"已保存":                "Saved",
	"重载失败：%s":            "Reload failed: %s",
	"已从磁盘重载 %s":          "Reloaded %s from disk",
	"文件已从磁盘重载":           "File reloaded from disk",
	"未知的快捷键项：%s":         "Unknown shortcut action: %s",
	"已被「%s」占用":           "Already used by \"%s\"",
	"无法恢复默认：%s":          "Unable to reset default: %s",
	"已恢复全部默认快捷键":         "All default shortcuts restored",
	"请先打开一个 Markdown 文档": "Please open a Markdown document first",
	"正在导出中，请稍候…":         "Export in progress, please wait…",
	"当前平台暂不支持保存对话框":      "Save dialog is not supported on this platform",
	"导出为 %s":             "Export as %s",
	"导出失败：%s":            "Export failed: %s",
	"正在导出为 %s…":          "Exporting as %s…",
	"读取文件失败：%s":          "Failed to read file: %s",
	"已导出：%s":             "Exported: %s",
	"无法打开文件夹：%s":         "Cannot open folder: %s",
	"导入失败：%s":            "Import failed: %s",
	"原路径已失效：%s":          "Original path is unavailable: %s",
	"读取目录失败：%s":          "Failed to read folder: %s",
	"新建失败：%s":            "Create failed: %s",
	"%s失败：%s":            "%s failed: %s",
	"重命名失败：%s":           "Rename failed: %s",
	"请输入有效的名称":           "Please enter a valid name",
	"当前文件夹已有同名项目":        "An item with that name already exists in this folder",
	"导出路径为空":             "Export path is empty",
	"创建导出目录失败：%w":        "Failed to create export directory: %w",
	"生成 HTML 失败：%w":      "Failed to generate HTML: %w",
	"当前环境未初始化 PDF 打印服务":  "PDF print service is not initialized",
	"导出 PDF 失败：%w":       "Failed to export PDF: %w",
	"不支持的导出格式：%s":        "Unsupported export format: %s",
	"无法创建 WebView 打印上下文": "Unable to create WebView print context",
	"加载导出页面失败：%s":        "Failed to load export page: %s",
	"加载导出页面失败":           "Failed to load export page",
	"导出页面加载超时":           "Export page load timed out",
}
