//go:build !darwin || ios

package platform

// SetWindowButtonsHidden 在非 macOS 桌面平台没有对应的系统交通灯按钮
func SetWindowButtonsHidden(uintptr, bool) {}
