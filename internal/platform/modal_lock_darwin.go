//go:build darwin && !ios

package platform

import "github.com/ebitengine/purego/objc"

var (
	selAddLocalMonitorForEvents = objc.RegisterName("addLocalMonitorForEventsMatchingMask:handler:")
	selRemoveMonitor            = objc.RegisterName("removeMonitor:")
	selEventWindow              = objc.RegisterName("window")
	selParentWindow             = objc.RegisterName("parentWindow")
	selAddChildWindow           = objc.RegisterName("addChildWindow:ordered:")
	selRetain                   = objc.RegisterName("retain")
	selRelease                  = objc.RegisterName("release")
	modalLockMonitor            objc.ID
)

// SetParentModalLock keeps the modal above its parent and drops parent input.
func SetParentModalLock(parentHandle, modalHandle uintptr) {
	events := objc.ID(objc.GetClass("NSEvent"))
	if modalLockMonitor != 0 {
		events.Send(selRemoveMonitor, modalLockMonitor)
		modalLockMonitor.Send(selRelease)
		modalLockMonitor = 0
	}
	if parentHandle == 0 || modalHandle == 0 {
		return
	}

	// AppKit attaches this fixed window so raising the parent cannot cover it.
	modal := objc.ID(modalHandle)
	if objc.Send[objc.ID](modal, selParentWindow) == 0 {
		objc.ID(parentHandle).Send(selAddChildWindow, modal, 1) // NSWindowAbove
	}

	// Mouse buttons, movement, drag, wheel, and keyboard events.
	const mask uintptr = 1<<1 | 1<<2 | 1<<3 | 1<<4 | 1<<5 | 1<<6 | 1<<7 | 1<<10 | 1<<11 | 1<<12 | 1<<22 | 1<<25 | 1<<26 | 1<<27
	handler := objc.NewBlock(func(_ objc.Block, event objc.ID) objc.ID {
		if uintptr(objc.Send[objc.ID](event, selEventWindow)) == parentHandle {
			return 0
		}
		return event
	})
	modalLockMonitor = objc.Send[objc.ID](events, selAddLocalMonitorForEvents, mask, uintptr(handler))
	modalLockMonitor.Send(selRetain)
	handler.Release()
}
