package workspace

import (
	"path/filepath"
	"strings"

	"mdx/internal/fileio"
)

// FileNode 表示文件树中的目录或文件节点（懒加载树节点）。
type FileNode struct {
	Path     string
	Name     string
	IsDir    bool
	Loaded   bool
	Children []*FileNode
}

// FileTreeRow 表示供文件树直接绘制的可见行（含祖先续线位图）。
type FileTreeRow struct {
	Path        string
	Name        string
	IsDir       bool
	HasChildren bool
	Expanded    bool
	Depth       int
	Guides      []bool
	IsLast      bool
}

// Index 表示工作区目录树与后台搜索索引的内存状态。
type Index struct {
	RootPath  string
	Root      *FileNode
	Expanded  map[string]bool
	FilesOnly bool
	FlatFiles []fileio.DirEntry
	Truncated bool
	ScanGen   uint64
	Options   fileio.ScanOptions
}

// NewIndex creates an empty workspace index in single-file mode.
func NewIndex() *Index {
	return &Index{
		Expanded: make(map[string]bool),
		Options:  fileio.DefaultScanOptions(),
	}
}

// OpenRoot resets the workspace to rootDir, loads its first directory level, and expands the root.
func (idx *Index) OpenRoot(rootDir string) error {
	return idx.openRoot(rootDir, false)
}

// OpenFileParent opens dirPath as a shallow parent-directory view showing only sibling Markdown files.
func (idx *Index) OpenFileParent(dirPath string) error {
	return idx.openRoot(dirPath, true)
}

func (idx *Index) openRoot(rootDir string, filesOnly bool) error {
	canon, err := fileio.CanonicalPath(rootDir)
	if err != nil {
		return err
	}
	root := &FileNode{
		Path:  canon,
		Name:  filepath.Base(canon),
		IsDir: true,
	}
	idx.FilesOnly = filesOnly
	if err := idx.loadNode(root); err != nil {
		return err
	}
	idx.ScanGen++
	idx.RootPath = canon
	idx.Root = root
	idx.Expanded = map[string]bool{canon: true}
	idx.FlatFiles = nil
	idx.Truncated = false
	return nil
}

// ApplyScan commits a completed background scan if its generation is still current.
func (idx *Index) ApplyScan(gen uint64, res fileio.ScanResult) bool {
	if gen != idx.ScanGen || res.RootPath != idx.RootPath {
		return false
	}
	idx.FlatFiles = res.Entries
	idx.Truncated = res.Truncated
	return true
}

// ToggleDir expands or collapses a directory node, lazily reading disk on first expansion.
func (idx *Index) ToggleDir(dirPath string) error {
	if idx.Root == nil {
		return nil
	}
	node := findNode(idx.Root, dirPath)
	if node == nil || !node.IsDir {
		return nil
	}
	if idx.Expanded[node.Path] {
		delete(idx.Expanded, node.Path)
		return nil
	}
	if !node.Loaded {
		if err := idx.loadNode(node); err != nil {
			return err
		}
	}
	idx.Expanded[node.Path] = true
	return nil
}

// RefreshExpanded reloads every currently expanded directory in place.
func (idx *Index) RefreshExpanded() error {
	if idx.Root == nil {
		return nil
	}
	var refresh func(n *FileNode) error
	refresh = func(n *FileNode) error {
		if !n.IsDir || !idx.Expanded[n.Path] {
			return nil
		}
		prev := make(map[string]*FileNode, len(n.Children))
		for _, c := range n.Children {
			prev[c.Path] = c
		}
		entries, err := fileio.ReadDir(n.Path, idx.Options)
		if err != nil {
			if n == idx.Root {
				return err
			}
			delete(idx.Expanded, n.Path)
			return nil
		}
		children := make([]*FileNode, 0, len(entries))
		for _, e := range entries {
			if idx.FilesOnly && e.IsDir {
				continue
			}
			if existing, ok := prev[e.Path]; ok && existing.IsDir == e.IsDir {
				children = append(children, existing)
			} else {
				children = append(children, &FileNode{
					Path:   e.Path,
					Name:   e.Name,
					IsDir:  e.IsDir,
					Loaded: !e.IsDir,
				})
			}
		}
		n.Children = children
		n.Loaded = true
		for _, c := range n.Children {
			if c.IsDir && idx.Expanded[c.Path] {
				if err := refresh(c); err != nil {
					return err
				}
			}
		}
		return nil
	}
	return refresh(idx.Root)
}

// VisibleRows returns the current visible file rows for either tree mode, search mode, or single-file mode.
func (idx *Index) VisibleRows(query string, openTabs []fileio.DirEntry) []FileTreeRow {
	q := strings.ToLower(strings.TrimSpace(query))

	// Single-file mode: list currently open tabs without scanning any parent directory.
	if idx.Root == nil {
		rows := make([]FileTreeRow, 0, len(openTabs))
		for i, tab := range openTabs {
			if q != "" && !strings.Contains(strings.ToLower(tab.Name), q) {
				continue
			}
			rows = append(rows, FileTreeRow{
				Path:   tab.Path,
				Name:   tab.Name,
				Depth:  0,
				IsLast: i == len(openTabs)-1,
			})
		}
		return rows
	}

	// Workspace search mode: flat matches against bounded FlatFiles (covers collapsed subdirectories).
	if q != "" {
		source := idx.FlatFiles
		if len(source) == 0 {
			source = collectLoadedFiles(idx.Root)
		}
		var rows []FileTreeRow
		for _, f := range source {
			if strings.Contains(strings.ToLower(f.Name), q) {
				rows = append(rows, FileTreeRow{
					Path:   f.Path,
					Name:   f.Name,
					Depth:  0,
					IsLast: true,
				})
			}
		}
		return rows
	}

	// Workspace tree mode: traverse expanded nodes and precompute ancestor guide rails.
	// At depth d, Guides has length max(d-1, 0): Guides[k] is true when ancestor rail k
	// (connecting depth k+1 siblings) continues past this row.
	var rows []FileTreeRow
	var walk func(list []*FileNode, depth int, guides []bool)
	walk = func(list []*FileNode, depth int, guides []bool) {
		for i, n := range list {
			isLast := i == len(list)-1
			expanded := n.IsDir && idx.Expanded[n.Path]
			hasChildren := n.IsDir && (!n.Loaded || len(n.Children) > 0)
			var rowGuides []bool
			if len(guides) > 0 {
				rowGuides = append([]bool(nil), guides...)
			}
			rows = append(rows, FileTreeRow{
				Path:        n.Path,
				Name:        n.Name,
				IsDir:       n.IsDir,
				HasChildren: hasChildren,
				Expanded:    expanded,
				Depth:       depth,
				Guides:      rowGuides,
				IsLast:      isLast,
			})
			if expanded && len(n.Children) > 0 {
				nextGuides := guides
				if depth > 0 {
					nextGuides = append(append([]bool(nil), guides...), !isLast)
				}
				walk(n.Children, depth+1, nextGuides)
			}
		}
	}
	walk([]*FileNode{idx.Root}, 0, nil)
	return rows
}

func (idx *Index) loadNode(n *FileNode) error {
	entries, err := fileio.ReadDir(n.Path, idx.Options)
	if err != nil {
		return err
	}
	children := make([]*FileNode, 0, len(entries))
	for _, e := range entries {
		if idx.FilesOnly && e.IsDir {
			continue
		}
		children = append(children, &FileNode{
			Path:   e.Path,
			Name:   e.Name,
			IsDir:  e.IsDir,
			Loaded: !e.IsDir,
		})
	}
	n.Children = children
	n.Loaded = true
	return nil
}

func findNode(n *FileNode, path string) *FileNode {
	if n.Path == path {
		return n
	}
	for _, c := range n.Children {
		if found := findNode(c, path); found != nil {
			return found
		}
	}
	return nil
}

func collectLoadedFiles(root *FileNode) []fileio.DirEntry {
	var out []fileio.DirEntry
	var walk func(n *FileNode)
	walk = func(n *FileNode) {
		if !n.IsDir {
			out = append(out, fileio.DirEntry{
				Path: n.Path,
				Name: n.Name,
			})
			return
		}
		for _, c := range n.Children {
			walk(c)
		}
	}
	walk(root)
	return out
}
