//go:build !darwin || ios

package platform

// SetParentModalLock is only needed on macOS, where a native modal would be a sheet.
func SetParentModalLock(uintptr, uintptr) {}
