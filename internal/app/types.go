package app

import (
	"context"
	"time"

	"github.com/egoist/mygo/mdxeditor"
	"github.com/egoist/mygo/ui"

	"github.com/ywxzm03/Miora/internal/export"
	"github.com/ywxzm03/Miora/internal/fileio"
	"github.com/ywxzm03/Miora/internal/markdown"
	"github.com/ywxzm03/Miora/internal/settings"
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

// UnsavedPromptKind 区分关闭单个标签页还是关闭应用时的未保存提醒。
type UnsavedPromptKind uint8

const (
	UnsavedCloseTab UnsavedPromptKind = iota + 1
	UnsavedCloseApp
)

// UnsavedPrompt 描述当前待确认的未保存文件提醒。
type UnsavedPrompt struct {
	Kind   UnsavedPromptKind
	Titles []string
	Saving *ui.Signal[bool]

	tabID      string
	dirtyTabs  []*Tab
	allowClose func()
}

// WatchEvent 表示目录监听器发出的变更提示。
type WatchEvent struct {
	DirPath string
}

// DialogService 抽象系统原生文件与确认弹窗。
type DialogService interface {
	OpenFiles(ctx context.Context) ([]string, error)
	OpenFolder(ctx context.Context) (string, error)
	ConfirmOverwrite(ctx context.Context, title string) (ConfirmChoice, error)
}

// TitledOpenDialog 可选能力接口：支持自定义标题的文件与文件夹选择弹窗。
type TitledOpenDialog interface {
	PickFiles(ctx context.Context, title string) ([]string, error)
	PickFolder(ctx context.Context, title string) (string, error)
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

// WatchService 抽象单目录非递归监听
type WatchService interface {
	WatchDir(dirPath string, onEvent func(WatchEvent)) (WatchHandle, error)
}

// FileManager 抽象在系统文件管理器中定位路径的能力
type FileManager interface {
	ActionLabel() string
	Open(path string, directory bool) error
}

// UpdatePhase 表示应用更新当前的检查与安装阶段
type UpdatePhase uint8

const (
	UpdateIdle UpdatePhase = iota
	UpdateChecking
	UpdateAvailable
	UpdateDownloading
	UpdateReadyToRestart
	UpdateUpToDate
	UpdateError
)

// UpdateRelease 表示检查到的可用新版本信息
type UpdateRelease struct {
	Version      string
	ReleaseURL   string
	CanSelfApply bool // 是否支持通过签名更新器自动下载并就地安装
}

// UpdateState 表示当前更新状态，供关于页响应式展示
type UpdateState struct {
	Phase         UpdatePhase
	LatestVersion string
	ReleaseURL    string
	CanSelfApply  bool
	Downloaded    int64
	Total         int64
	ErrorMessage  string
}

// UpdateService 抽象版本检查、下载安装与重启生效能力
type UpdateService interface {
	Check(ctx context.Context, currentVersion string) (*UpdateRelease, error)
	Install(ctx context.Context, release *UpdateRelease, onProgress func(downloaded, total int64)) error
	Relaunch()
}

// RecentItem 表示最近打开列表中的单个文件或文件夹。
type RecentItem struct {
	Path  string
	IsDir bool
}

// RecentStore 抽象最近打开路径的持久化读写。
type RecentStore interface {
	Load() ([]string, error)
	Save(paths []string) error
}

// NotesStore 抽象常驻笔记区原位挂载列表的持久化读写。
type NotesStore interface {
	Load() ([]fileio.MountedEntry, error)
	Save(items []fileio.MountedEntry) error
}

// PostFunc 将后台任务结果派发回主线程执行。
type PostFunc func(fn func())

// Config configures a new App instance.
type Config struct {
	AppVersion              string
	Dialogs                 DialogService
	Watcher                 WatchService
	FileManager             FileManager
	Recent                  RecentStore
	Notes                   NotesStore
	Settings                settings.Store
	Exporter                export.Service
	Updater                 UpdateService
	Post                    PostFunc
	OutlineDebounce         time.Duration
	AutoSaveDebounce        time.Duration
	AutoSaveMaxWait         time.Duration
	SetWindowButtonsHidden  func(bool)
	OnShortcutsChanged      func(st settings.Settings, paused bool)
	OnSettingsWindowChanged func(open bool)
	OnLanguageChanged       func(lang string)
	OnThemeChanged          func(theme string)
	OnRevealWindow          func()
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

	readOnly         bool
	saved            savedDocument
	lastTextVer      uint64
	saving           bool
	savingVer        uint64 // 当前正在落盘的正文版本号
	savingForce      bool
	savingSilent     bool
	pendingSave      bool
	pendingForce     bool
	pendingSilent    bool
	closing          bool // 正在等待自动保存落盘后关闭该标签
	outlineGen       uint64
	outlineTimer     *time.Timer
	outlineSource    editor.Snapshot // 与当前大纲行号对应的正文快照
	autoSaveGen      uint64
	autoSaveTimer    *time.Timer
	autoSaveMaxGen   uint64
	autoSaveMaxTimer *time.Timer
	afterSave        []func(ok bool)
}

type savedDocument struct {
	hash    [32]byte // 当前磁盘版本的 SHA-256 摘要，避免为每个标签常驻整份原始字节
	diskLen int      // 磁盘原始字节数（含原始行尾）
	textLen int      // 编辑器内部统一行尾后的字节数
	stamp   fileio.FileStamp
}
