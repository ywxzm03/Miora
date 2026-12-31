package platform

import (
	"runtime"

	"github.com/egoist/mygo"

	"github.com/ywxzm03/Miora/internal/l10n"
)

// FileManager 将 MyGo 系统外壳能力适配为 app.FileManager
type FileManager struct{}

func (FileManager) ActionLabel() string {
	return FileManagerActionLabel()
}

func (FileManager) Open(path string, directory bool) error {
	return OpenInFileManager(path, directory)
}

func FileManagerActionLabel() string {
	switch runtime.GOOS {
	case "darwin":
		return l10n.T("打开于访达")
	case "windows":
		return l10n.T("在文件资源管理器中打开")
	default:
		return l10n.T("在文件管理器中打开")
	}
}

func OpenInFileManager(path string, directory bool) error {
	if directory {
		return mygo.Shell.OpenPath(path)
	}
	mygo.Shell.ShowItemInFolder(path)
	return nil
}
