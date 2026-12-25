package app

import (
	"errors"
	"io/fs"
	"strings"

	"github.com/ywxzm03/Miora/internal/fileio"
	"github.com/ywxzm03/Miora/internal/l10n"
)

type fileDraft struct {
	id        uint64
	dir, path string
	creating  bool
}

// beginFileDraft 展开目标目录并显示待命名文件
func (a *App) beginFileDraft(dir string) {
	a.draftSeq++
	draft := &fileDraft{id: a.draftSeq, dir: dir}
	a.fileDraft = draft
	go func() {
		path, err := fileio.SuggestUntitledFilePath(dir)
		a.post(func() {
			if a.fileDraft != draft {
				return
			}
			if !a.workspace.ContainsDir(dir) {
				a.fileDraft = nil
				return
			}
			if err == nil {
				err = a.workspace.EnsureDirExpanded(dir)
			}
			if err != nil {
				a.fileDraft = nil
				a.NotifyStatus(l10n.F("新建失败：%s", err.Error()))
				return
			}
			if strings.TrimSpace(a.SearchQuery.Peek()) != "" {
				a.SearchQuery.Set("")
				a.SearchOpen.Set(false)
			}
			draft.path = path
			a.RenamingPath.Set(path)
			a.RebuildFileRows()
			a.focusFileTree(path)
		})
	}()
}

func (a *App) CancelFileDraft(path string) {
	draft := a.fileDraft
	if draft == nil || draft.path != path || draft.creating {
		return
	}
	a.fileDraft = nil
	a.CancelRename(path)
	a.RebuildFileRows()
	a.focusFileTree(draft.dir)
}

// CommitFileDraft 确认后写入文件，失败时保留输入供用户修正
func (a *App) CommitFileDraft(path, name string) {
	draft := a.fileDraft
	if draft == nil || draft.path != path || draft.creating {
		return
	}
	draft.creating = true
	go func() {
		created, err := fileio.CreateWorkspaceFile(draft.dir, name)
		a.post(func() {
			draft.creating = false
			if a.fileDraft != draft {
				if err == nil {
					a.RefreshWorkspace()
				}
				return
			}
			switch {
			case errors.Is(err, fileio.ErrInvalidEntryName):
				a.notifyRenameError(l10n.T("请输入有效的名称"))
			case errors.Is(err, fs.ErrExist):
				a.notifyRenameError(l10n.T("当前文件夹已有同名项目"))
			case err != nil:
				a.notifyRenameError(l10n.F("新建失败：%s", err.Error()))
			default:
				a.fileDraft = nil
				a.CancelRename(path)
				a.RefreshWorkspace()
				a.focusFileTree(created)
				a.OpenFile(created)
			}
		})
	}()
}
