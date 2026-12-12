package app

import (
	"context"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"mdx/internal/fileio"
	"mdx/internal/markdown"
)

// SidebarMode 表示左侧栏当前展示的面板类型。
type SidebarMode uint8

const (
	SidebarFiles SidebarMode = iota
	SidebarOutline
)

// ViewMode 表示右侧阅读区的编辑/预览状态（默认编辑模式）。
type ViewMode uint8

const (
	ModeEdit ViewMode = iota
	ModePreview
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
	Dialogs                DialogService
	Watcher                WatchService
	Recent                 RecentStore
	Post                   PostFunc
	OutlineDebounce        time.Duration
	SetWindowButtonsHidden func(bool)
}

// Tab 表示一个已打开的 Markdown 文档标签，Editor.Buffer 为正文唯一事实源。
type Tab struct {
	ID            string
	Title         string
	Path          string
	Editor        *editor.State
	PreviewScroll *ui.ScrollState
	PreviewText   *ui.Signal[string]
	PreviewEpoch  *ui.Signal[uint64]
	Dirty         *ui.Signal[bool]
	Conflict      *ui.Signal[ConflictKind]
	Outline       *ui.Signal[markdown.OutlineIndex]
	ActiveHeading *ui.Signal[int]

	readOnly     bool
	saved        savedDocument
	lastTextVer  uint64
	saving       bool
	pendingSave  bool
	outlineGen   uint64
	outlineTimer *time.Timer
	afterSave    []func(ok bool)
}

type savedDocument struct {
	bytes   []byte // 当前磁盘版本的原始字节，保存和监听只读共享
	textLen int    // 编辑器内部统一行尾后的字节数
	stamp   fileio.FileStamp
}
