package app

import (
	"context"
	"time"

	"github.com/egoist/mygo/mdxeditor"
	"github.com/egoist/mygo/ui"

	"mdx/internal/export"
	"mdx/internal/fileio"
	"mdx/internal/markdown"
	"mdx/internal/settings"
)

// SidebarMode 表示左侧栏当前展示的面板类型。
type SidebarMode uint8

const (
	SidebarFiles SidebarMode = iota
	SidebarOutline
)

// ConflictKind 表示已打开标签对应磁盘文件的外部异常状态。
type ConflictKind uint8

const (
	ConflictNone ConflictKind = iota
	ConflictChanged
	ConflictDeleted
)

// ConfirmChoice 表示关闭未保存标签或覆盖磁盘冲突时的用户选择。
type ConfirmChoice uint8

const (
	ChoiceCancel ConfirmChoice = iota
	ChoiceSave
	ChoiceDiscard
)

// WatchEvent 表示目录监听器发出的变更提示。
type WatchEvent struct {
	DirPath string
}

// DialogService 抽象系统原生文件与确认弹窗。
type DialogService interface {
	OpenFiles(ctx context.Context) ([]string, error)
	OpenFolder(ctx context.Context) (string, error)
	ConfirmUnsaved(ctx context.Context, titles []string) (ConfirmChoice, error)
	ConfirmOverwrite(ctx context.Context, title string) (ConfirmChoice, error)
}

// UnifiedOpenDialog 可选能力接口：在支持单弹窗混选文件与文件夹的平台（如 macOS）上实现。
type UnifiedOpenDialog interface {
	OpenAny(ctx context.Context) ([]string, error)
}

// SaveDialogOptions 描述原生保存对话框配置。
type SaveDialogOptions struct {
	Title       string
	DefaultPath string
	FilterName  string
	Extension   string
}

// SaveFileDialog 可选能力接口：用于导出文档时选择输出文件位置。
type SaveFileDialog interface {
	SaveFile(ctx context.Context, opts SaveDialogOptions) (string, error)
}

// WatchHandle 表示一个可释放的单目录监听句柄。
type WatchHandle interface {
	Close() error
}

// WatchService 抽象单目录非递归监听。
type WatchService interface {
	WatchDir(dirPath string, onEvent func(WatchEvent)) (WatchHandle, error)
}

// RecentStore 抽象最近打开文件夹路径的持久化读写。
type RecentStore interface {
	Load() ([]string, error)
	Save(dirs []string) error
}

// PostFunc 将后台任务结果派发回主线程执行。
type PostFunc func(fn func())

// Config configures a new App instance.
type Config struct {
	Dialogs                 DialogService
	Watcher                 WatchService
	Recent                  RecentStore
	Settings                settings.Store
	Exporter                export.Service
	Post                    PostFunc
	OutlineDebounce         time.Duration
	AutoSaveDebounce        time.Duration
	SetWindowButtonsHidden  func(bool)
	OnShortcutsChanged      func(st settings.Settings, paused bool)
	OnSettingsWindowChanged func(open bool)
	OnLanguageChanged       func(lang string)
	OnThemeChanged          func(theme string)
}

// Tab 表示一个已打开的 Markdown 文档标签，Editor.Buffer 为正文唯一事实源。
type Tab struct {
	ID            string
	Title         string
	Path          string
	Editor        *editor.State
	Dirty         *ui.Signal[bool]
	Conflict      *ui.Signal[ConflictKind]
	Outline       *ui.Signal[markdown.OutlineIndex]
	ActiveHeading *ui.Signal[int]

	readOnly      bool
	saved         savedDocument
	lastTextVer   uint64
	saving        bool
	pendingSave   bool
	outlineGen    uint64
	outlineTimer  *time.Timer
	autoSaveGen   uint64
	autoSaveTimer *time.Timer
	afterSave     []func(ok bool)
}

type savedDocument struct {
	bytes   []byte // 当前磁盘版本的原始字节，保存和监听只读共享
	textLen int    // 编辑器内部统一行尾后的字节数
	stamp   fileio.FileStamp
}
