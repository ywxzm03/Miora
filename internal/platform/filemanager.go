package platform

import (
	"runtime"

	"github.com/egoist/mygo"
)

func FileManagerActionLabel() string {
	switch runtime.GOOS {
	case "darwin":
		return "打开于访达"
	case "windows":
		return "在文件资源管理器中打开"
	default:
		return "在文件管理器中打开"
	}
}

func OpenInFileManager(path string, directory bool) error {
	if directory {
		return mygo.Shell.OpenPath(path)
	}
	mygo.Shell.ShowItemInFolder(path)
	return nil
}
