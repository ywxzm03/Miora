//go:build darwin && !ios

package main

import (
	"context"
	"runtime"
	"unsafe"

	"github.com/ebitengine/purego/objc"

	"mdx/internal/app"
)

type darwinDialogs struct {
	*mygoDialogs
}

func newDialogService() (app.DialogService, *mygoDialogs) {
	base := &mygoDialogs{}
	return &darwinDialogs{mygoDialogs: base}, base
}

const (
	nsModalResponseOK    = 1
	nsUTF8StringEncoding = 4
)

var (
	selOpenPanel                 = objc.RegisterName("openPanel")
	selSetCanChooseFiles         = objc.RegisterName("setCanChooseFiles:")
	selSetCanChooseDirectories   = objc.RegisterName("setCanChooseDirectories:")
	selSetAllowsMultiple         = objc.RegisterName("setAllowsMultipleSelection:")
	selSetTitle                  = objc.RegisterName("setTitle:")
	selSetAllowedContentTypes    = objc.RegisterName("setAllowedContentTypes:")
	selTypeWithFilenameExtension = objc.RegisterName("typeWithFilenameExtension:")
	selBeginSheetModal           = objc.RegisterName("beginSheetModalForWindow:completionHandler:")
	selRunModal                  = objc.RegisterName("runModal")
	selURLs                      = objc.RegisterName("URLs")
	selPath                      = objc.RegisterName("path")
	selCount                     = objc.RegisterName("count")
	selObjectAtIndex             = objc.RegisterName("objectAtIndex:")
	selAlloc                     = objc.RegisterName("alloc")
	selInitWithBytesLenEnc       = objc.RegisterName("initWithBytes:length:encoding:")
	selAutorelease               = objc.RegisterName("autorelease")
	selRetain                    = objc.RegisterName("retain")
	selRelease                   = objc.RegisterName("release")
	selUTF8String                = objc.RegisterName("UTF8String")
	selLengthOfBytesUsingEnc     = objc.RegisterName("lengthOfBytesUsingEncoding:")
	selArrayWithCapacity         = objc.RegisterName("arrayWithCapacity:")
	selAddObject                 = objc.RegisterName("addObject:")
	selSharedApplication         = objc.RegisterName("sharedApplication")
	selKeyWindow                 = objc.RegisterName("keyWindow")
	selMainWindow                = objc.RegisterName("mainWindow")
	selIsVisible                 = objc.RegisterName("isVisible")
	selActivateIgnoringOtherApps = objc.RegisterName("activateIgnoringOtherApps:")
)

func nsString(s string) objc.ID {
	b := unsafe.StringData(s)
	str := objc.ID(objc.GetClass("NSString")).Send(selAlloc).Send(
		selInitWithBytesLenEnc,
		unsafe.Pointer(b),
		uintptr(len(s)),
		uintptr(nsUTF8StringEncoding),
	)
	runtime.KeepAlive(s)
	return str.Send(selAutorelease)
}

func goString(str objc.ID) string {
	if str == 0 {
		return ""
	}
	p := objc.Send[uintptr](str, selUTF8String)
	if p == 0 {
		return ""
	}
	n := objc.Send[int](str, selLengthOfBytesUsingEnc, uintptr(nsUTF8StringEncoding))
	if n <= 0 {
		return ""
	}
	return string(unsafe.Slice(*(**byte)(unsafe.Pointer(&p)), n))
}

func readPanelPaths(panel objc.ID) []string {
	urls := panel.Send(selURLs)
	if urls == 0 {
		return nil
	}
	n := objc.Send[int](urls, selCount)
	paths := make([]string, 0, n)
	for i := range n {
		u := urls.Send(selObjectAtIndex, uintptr(i))
		if p := goString(u.Send(selPath)); p != "" {
			paths = append(paths, p)
		}
	}
	return paths
}

// OpenAny shows a native macOS NSOpenPanel that can select both Markdown files and folders.
func (d *darwinDialogs) OpenAny(ctx context.Context) ([]string, error) {
	win := d.window()
	if win == nil {
		return d.OpenFiles(ctx)
	}

	ch := make(chan []string, 1)
	win.Update(func() {
		panel := objc.ID(objc.GetClass("NSOpenPanel")).Send(selOpenPanel)
		panel.Send(selSetCanChooseFiles, true)
		panel.Send(selSetCanChooseDirectories, true)
		panel.Send(selSetAllowsMultiple, true)
		panel.Send(selSetTitle, nsString("打开文件或文件夹"))

		// Allow Markdown files alongside all directories (NSOpenPanel keeps directories selectable).
		if utClass := objc.GetClass("UTType"); utClass != 0 {
			arr := objc.ID(objc.GetClass("NSMutableArray")).Send(selArrayWithCapacity, uintptr(2))
			added := 0
			for _, ext := range []string{"md", "markdown"} {
				if t := objc.ID(utClass).Send(selTypeWithFilenameExtension, nsString(ext)); t != 0 {
					arr.Send(selAddObject, t)
					added++
				}
			}
			if added > 0 {
				panel.Send(selSetAllowedContentTypes, arr)
			}
		}

		nsApp := objc.ID(objc.GetClass("NSApplication")).Send(selSharedApplication)
		targetWin := nsApp.Send(selKeyWindow)
		if targetWin == 0 {
			targetWin = nsApp.Send(selMainWindow)
		}
		if targetWin != 0 && objc.Send[bool](targetWin, selIsVisible) {
			panel.Send(selRetain)
			blk := objc.NewBlock(func(_ objc.Block, resp int) {
				var paths []string
				if resp == nsModalResponseOK {
					paths = readPanelPaths(panel)
				}
				panel.Send(selRelease)
				ch <- paths
			})
			panel.Send(selBeginSheetModal, targetWin, blk)
			blk.Release()
			return
		}

		nsApp.Send(selActivateIgnoringOtherApps, true)
		var paths []string
		if objc.Send[int](panel, selRunModal) == nsModalResponseOK {
			paths = readPanelPaths(panel)
		}
		ch <- paths
	})

	select {
	case paths := <-ch:
		return paths, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}
