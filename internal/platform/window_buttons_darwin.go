//go:build darwin && !ios

package platform

import "github.com/ebitengine/purego/objc"

var (
	selStandardWindowButton = objc.RegisterName("standardWindowButton:")
	selSetHidden            = objc.RegisterName("setHidden:")
)

// SetWindowButtonsHidden 隐藏或恢复 macOS 窗口左上角的交通灯按钮
func SetWindowButtonsHidden(handle uintptr, hidden bool) {
	if handle == 0 {
		return
	}
	window := objc.ID(handle)
	for i := range 3 {
		button := objc.Send[objc.ID](window, selStandardWindowButton, uintptr(i))
		if button != 0 {
			button.Send(selSetHidden, hidden)
		}
	}
}
