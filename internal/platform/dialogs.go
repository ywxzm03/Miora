package platform

import (
	"context"
	"fmt"
	"strings"
	"sync/atomic"

	"github.com/egoist/mygo"

	"mdx/internal/app"
)

// Dialogs adapts MyGo native file and message dialogs to app.DialogService.
// On macOS (darwin && !ios), dialogs_darwin.go also adds OpenAny to satisfy app.UnifiedOpenDialog.
type Dialogs struct {
	win atomic.Pointer[mygo.Window]
}

// NewDialogs creates a native dialog adapter. Call SetWindow once the main window is constructed.
func NewDialogs() *Dialogs {
	return &Dialogs{}
}

// SetWindow binds the parent window for modal sheets/dialogs.
func (d *Dialogs) SetWindow(w *mygo.Window) {
	d.win.Store(w)
}

func (d *Dialogs) OpenFiles(_ context.Context) ([]string, error) {
	return mygo.Dialog.Open(mygo.OpenDialogOptions{
		Parent:   d.win.Load(),
		Title:    "打开 Markdown 文件",
		Multiple: true,
		Filters: []mygo.FileFilter{
			{Name: "Markdown", Extensions: []string{"md", "markdown"}},
		},
	})
}

func (d *Dialogs) OpenFolder(_ context.Context) (string, error) {
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
		Parent:    d.win.Load(),
		Title:     "打开文件夹",
		Directory: true,
	})
	if err != nil || len(paths) == 0 {
		return "", err
	}
	return paths[0], nil
}

func (d *Dialogs) ConfirmUnsaved(_ context.Context, titles []string) (app.ConfirmChoice, error) {
	msg := fmt.Sprintf("是否保存对“%s”的更改？", titles[0])
	detail := "如果不保存，未保存的更改将会丢失。"
	if len(titles) > 1 {
		msg = fmt.Sprintf("有 %d 个文档包含未保存的更改，是否在关闭前保存？", len(titles))
		detail = strings.Join(titles, "、")
	}
	res, err := mygo.Dialog.Message(mygo.MessageOptions{
		Parent:             d.win.Load(),
		Type:               mygo.MessageWarning,
		Title:              "未保存的更改",
		Message:            msg,
		Detail:             detail,
		Buttons:            []string{"保存", "不保存", "取消"},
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
		Title:              "文件已在磁盘变更",
		Message:            fmt.Sprintf("“%s”已被其他程序修改，是否覆盖保存？", title),
		Detail:             "覆盖保存将替换磁盘上的外部修改。",
		Buttons:            []string{"覆盖保存", "取消"},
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
