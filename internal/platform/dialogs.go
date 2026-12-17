package platform

import (
	"context"
	"strings"
	"sync/atomic"

	"github.com/egoist/mygo"

	"github.com/ywxzm03/Miora/internal/app"
	"github.com/ywxzm03/Miora/internal/l10n"
)

// Dialogs 将 MyGo 原生对话框适配为 app.DialogService。
type Dialogs struct {
	win atomic.Pointer[mygo.Window]
}

// NewDialogs creates a native dialog adapter. Call SetWindow once the main window is constructed.
func NewDialogs() *Dialogs {
	return &Dialogs{}
}

func (d *Dialogs) SetWindow(w *mygo.Window) {
	d.win.Store(w)
}

func (d *Dialogs) OpenFiles(ctx context.Context) ([]string, error) {
	return d.PickFiles(ctx, l10n.T("打开 Markdown 文件"))
}

func (d *Dialogs) PickFiles(_ context.Context, title string) ([]string, error) {
	return mygo.Dialog.Open(mygo.OpenDialogOptions{
		Parent:   d.win.Load(),
		Title:    title,
		Multiple: true,
		Filters: []mygo.FileFilter{
			{Name: "Markdown", Extensions: []string{"md", "markdown"}},
		},
	})
}

func (d *Dialogs) OpenFolder(ctx context.Context) (string, error) {
	return d.PickFolder(ctx, l10n.T("打开文件夹"))
}

func (d *Dialogs) PickFolder(_ context.Context, title string) (string, error) {
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
		Parent:            d.win.Load(),
		Title:             title,
		Directory:         true,
		CreateDirectories: true,
	})
	if err != nil || len(paths) == 0 {
		return "", err
	}
	return paths[0], nil
}

func (d *Dialogs) ConfirmUnsaved(_ context.Context, titles []string) (app.ConfirmChoice, error) {
	msg := l10n.F("是否保存对“%s”的更改？", titles[0])
	detail := l10n.T("如果不保存，未保存的更改将会丢失。")
	if len(titles) > 1 {
		msg = l10n.F("有 %d 个文档包含未保存的更改，是否在关闭前保存？", len(titles))
		detail = strings.Join(titles, "、")
		if l10n.Current() == l10n.En {
			detail = strings.Join(titles, ", ")
		}
	}
	res, err := mygo.Dialog.Message(mygo.MessageOptions{
		Parent:             d.win.Load(),
		Type:               mygo.MessageWarning,
		Title:              l10n.T("未保存的更改"),
		Message:            msg,
		Detail:             detail,
		Buttons:            []string{l10n.T("保存"), l10n.T("不保存"), l10n.T("取消")},
		DefaultButton:      0,
		CancelButton:       2,
		DestructiveButtons: []int{1},
	})
	if err != nil {
		return app.ChoiceCancel, err
	}
	switch res.Button {
	case 0:
		return app.ChoiceSave, nil
	case 1:
		return app.ChoiceDiscard, nil
	default:
		return app.ChoiceCancel, nil
	}
}

func (d *Dialogs) ConfirmOverwrite(_ context.Context, title string) (app.ConfirmChoice, error) {
	res, err := mygo.Dialog.Message(mygo.MessageOptions{
		Parent:             d.win.Load(),
		Type:               mygo.MessageWarning,
		Title:              l10n.T("文件已在磁盘变更"),
		Message:            l10n.F("“%s”已被其他程序修改，是否覆盖保存？", title),
		Detail:             l10n.T("覆盖保存将替换磁盘上的外部修改。"),
		Buttons:            []string{l10n.T("覆盖保存"), l10n.T("取消")},
		DefaultButton:      1,
		CancelButton:       1,
		DestructiveButtons: []int{0},
	})
	if err != nil {
		return app.ChoiceCancel, err
	}
	if res.Button == 0 {
		return app.ChoiceSave, nil
	}
	return app.ChoiceCancel, nil
}

func (d *Dialogs) SaveFile(_ context.Context, opts app.SaveDialogOptions) (string, error) {
	var filters []mygo.FileFilter
	if opts.Extension != "" {
		filters = []mygo.FileFilter{{Name: opts.FilterName, Extensions: []string{opts.Extension}}}
	}
	return mygo.Dialog.Save(mygo.SaveDialogOptions{
		Parent:            d.win.Load(),
		Title:             opts.Title,
		DefaultPath:       opts.DefaultPath,
		Filters:           filters,
		CreateDirectories: true,
	})
}
