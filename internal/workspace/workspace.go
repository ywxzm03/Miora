package workspace

import (
	"path/filepath"
	"strings"

	"mdx/internal/fileio"
)

// fileNode 表示文件树中的目录或文件节点（懒加载树节点）。
type fileNode struct {
	path     string
	name     string
	isDir    bool
	loaded   bool
	children []*fileNode
}

// FileTreeRow 表示供文件树直接绘制的可见行（含祖先续线位图）。
type FileTreeRow struct {
	Path        string
	Name        string
	SearchDir   string // 搜索结果所在的工作区相对目录
	IsDir       bool
	HasChildren bool
	Expanded    bool
	Depth       int
	Guides      []bool
	IsLast      bool
}

// Index 表示工作区目录树与后台搜索索引的内存状态。
type Index struct {
	rootPath      string
	root          *fileNode
	expanded      map[string]bool
	filesOnly     bool
	flatFiles     []fileio.DirEntry
	mdParents     map[string]struct{} // 包含 Markdown 后代的目录
	scanReady     bool                // 扫描结果是否可用
	scanTruncated bool                // 扫描是否未覆盖全部目录
	scanGen       uint64
	options       fileio.ScanOptions
}

func NewIndex() *Index {
	return &Index{
		expanded: make(map[string]bool),
		options:  fileio.DefaultScanOptions(),
	}
}

// RootPath returns the canonical root directory path, or empty string when no workspace is open.
func (idx *Index) RootPath() string { return idx.rootPath }

// FilesOnly reports whether the workspace is showing only immediate sibling Markdown files.
func (idx *Index) FilesOnly() bool { return idx.filesOnly }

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
	root := &fileNode{
		path:  canon,
		name:  filepath.Base(canon),
		isDir: true,
	}
	if err := idx.syncChildren(root, filesOnly); err != nil {
		return err
	}
	idx.scanGen++
	idx.filesOnly = filesOnly
	idx.rootPath = canon
	idx.root = root
	idx.expanded = map[string]bool{canon: true}
	idx.flatFiles = nil
	idx.mdParents = nil
	idx.scanReady = false
	idx.scanTruncated = false
	return nil
}

// NextScan advances the scan generation and returns the parameters for a background scan.
func (idx *Index) NextScan() (gen uint64, rootPath string, opts fileio.ScanOptions) {
	idx.scanGen++
	return idx.scanGen, idx.rootPath, idx.options
}

// ApplyScan commits a completed background scan if its generation is still current.
func (idx *Index) ApplyScan(gen uint64, res fileio.ScanResult) bool {
	if gen != idx.scanGen || res.RootPath != idx.rootPath {
		return false
	}
	idx.flatFiles = res.Entries
	idx.mdParents = collectMarkdownParents(idx.rootPath, res.Entries)
	idx.scanReady = true
	idx.scanTruncated = res.Truncated
	return true
}

// ToggleDir expands or collapses a directory node, lazily reading disk on first expansion.
func (idx *Index) ToggleDir(dirPath string) error {
	if idx.root == nil {
		return nil
	}
	node := findNode(idx.root, dirPath)
	if node == nil || !node.isDir {
		return nil
	}
	if idx.expanded[node.path] {
		// 收起父目录时一并清除后代展开状态，下次展开从折叠层级重新开始
		prefix := node.path + string(filepath.Separator)
		for path := range idx.expanded {
			if path == node.path || strings.HasPrefix(path, prefix) {
				delete(idx.expanded, path)
			}
		}
		return nil
	}
	if !node.loaded {
		if err := idx.syncChildren(node, idx.filesOnly); err != nil {
			return err
		}
	}
	idx.expanded[node.path] = true
	return nil
}

// EnsureDirExpanded expands dirPath and its ancestors without collapsing an already expanded branch.
func (idx *Index) EnsureDirExpanded(dirPath string) error {
	if idx.root == nil {
		return nil
	}
	canon, err := fileio.CanonicalPath(dirPath)
	if err != nil {
		return err
	}
	rel, err := filepath.Rel(idx.rootPath, canon)
	if err != nil || !filepath.IsLocal(rel) {
		return nil
	}

	node := idx.root
	if !node.loaded {
		if err := idx.syncChildren(node, idx.filesOnly); err != nil {
			return err
		}
	}
	idx.expanded[node.path] = true
	if rel == "." {
		return nil
	}

	for _, part := range strings.Split(rel, string(filepath.Separator)) {
		if !node.loaded {
			if err := idx.syncChildren(node, idx.filesOnly); err != nil {
				return err
			}
		}
		var next *fileNode
		for _, child := range node.children {
			if child.name == part {
				next = child
				break
			}
		}
		if next == nil || !next.isDir {
			return nil
		}
		node = next
		idx.expanded[node.path] = true
	}
	return nil
}

func (idx *Index) Clear() {
	idx.scanGen++
	idx.rootPath = ""
	idx.root = nil
	idx.expanded = make(map[string]bool)
	idx.filesOnly = false
	idx.flatFiles = nil
	idx.mdParents = nil
	idx.scanReady = false
	idx.scanTruncated = false
}

// RenameExpanded remaps expanded directory entries when oldDir is renamed to newDir.
func (idx *Index) RenameExpanded(oldDir, newDir string) {
	if len(idx.expanded) == 0 {
		return
	}
	prefix := oldDir + string(filepath.Separator)
	next := make(map[string]bool, len(idx.expanded))
	for p, on := range idx.expanded {
		if !on {
			continue
		}
		switch {
		case p == oldDir:
			next[newDir] = true
		case strings.HasPrefix(p, prefix):
			next[newDir+p[len(oldDir):]] = true
		default:
			next[p] = true
		}
	}
	idx.expanded = next
}

// RefreshExpanded reloads every currently expanded directory in place.
func (idx *Index) RefreshExpanded() error {
	if idx.root == nil {
		return nil
	}
	if err := idx.syncChildren(idx.root, idx.filesOnly); err != nil {
		return err
	}
	if !idx.expanded[idx.root.path] {
		return nil
	}
	var refreshSubdirs func(n *fileNode)
	refreshSubdirs = func(n *fileNode) {
		for _, c := range n.children {
			if !c.isDir || !idx.expanded[c.path] {
				continue
			}
			if err := idx.syncChildren(c, idx.filesOnly); err != nil {
				delete(idx.expanded, c.path)
				continue
			}
			refreshSubdirs(c)
		}
	}
	refreshSubdirs(idx.root)
	return nil
}

// VisibleRows returns the current visible file rows for either tree mode or search mode.
func (idx *Index) VisibleRows(query string) []FileTreeRow {
	if idx.root == nil {
		return nil
	}
	if keywords := strings.Fields(strings.ToLower(query)); len(keywords) > 0 {
		return idx.searchRows(keywords)
	}

	// Workspace tree mode: traverse expanded nodes and precompute ancestor guide rails.
	// At depth d, Guides has length max(d-1, 0): Guides[k] is true when ancestor rail k
	// (connecting depth k+1 siblings) continues past this row.
	var rows []FileTreeRow
	var walk func(list []*fileNode, depth int, guides []bool)
	walk = func(list []*fileNode, depth int, guides []bool) {
		for i, n := range list {
			isLast := i == len(list)-1
			expanded := n.isDir && idx.expanded[n.path]
			hasChildren := idx.hasVisibleChildren(n)
			var rowGuides []bool
			if len(guides) > 0 {
				rowGuides = append([]bool(nil), guides...)
			}
			rows = append(rows, FileTreeRow{
				Path:        n.path,
				Name:        n.name,
				IsDir:       n.isDir,
				HasChildren: hasChildren,
				Expanded:    expanded,
				Depth:       depth,
				Guides:      rowGuides,
				IsLast:      isLast,
			})
			if expanded && len(n.children) > 0 {
				nextGuides := guides
				if depth > 0 {
					nextGuides = append(append([]bool(nil), guides...), !isLast)
				}
				walk(n.children, depth+1, nextGuides)
			}
		}
	}
	walk([]*fileNode{idx.root}, 0, nil)
	return rows
}

func (idx *Index) hasVisibleChildren(n *fileNode) bool {
	if !n.isDir {
		return false
	}
	if idx.scanReady && !idx.scanTruncated {
		_, ok := idx.mdParents[n.path]
		return ok
	}
	return !n.loaded || len(n.children) > 0
}

// searchRows 匹配文件名中的所有关键词，索引涵盖尚未展开的子目录
func (idx *Index) searchRows(keywords []string) []FileTreeRow {
	source := idx.flatFiles
	if len(source) == 0 {
		source = collectLoadedFiles(idx.root)
	}

	var rows []FileTreeRow
files:
	for _, f := range source {
		name := strings.ToLower(f.Name)
		for _, keyword := range keywords {
			if !strings.Contains(name, keyword) {
				continue files
			}
		}
		// 树和索引只包含工作区下的路径
		relative, _ := filepath.Rel(idx.rootPath, f.Path)
		dir := filepath.Dir(relative)
		if dir == "." {
			dir = ""
		}
		rows = append(rows, FileTreeRow{
			Path:      f.Path,
			Name:      f.Name,
			SearchDir: dir,
			IsLast:    true,
		})
	}
	return rows
}

func (idx *Index) syncChildren(n *fileNode, filesOnly bool) error {
	entries, err := fileio.ReadDir(n.path, idx.options)
	if err != nil {
		return err
	}
	prev := make(map[string]*fileNode, len(n.children))
	for _, c := range n.children {
		prev[c.path] = c
	}
	children := make([]*fileNode, 0, len(entries))
	for _, e := range entries {
		if filesOnly && e.IsDir {
			continue
		}
		if existing, ok := prev[e.Path]; ok && existing.isDir == e.IsDir {
			children = append(children, existing)
		} else {
			children = append(children, &fileNode{
				path:   e.Path,
				name:   e.Name,
				isDir:  e.IsDir,
				loaded: !e.IsDir,
			})
		}
	}
	n.children = children
	n.loaded = true
	return nil
}

func findNode(n *fileNode, path string) *fileNode {
	if n.path == path {
		return n
	}
	for _, c := range n.children {
		if found := findNode(c, path); found != nil {
			return found
		}
	}
	return nil
}

func collectLoadedFiles(root *fileNode) []fileio.DirEntry {
	var out []fileio.DirEntry
	var walk func(n *fileNode)
	walk = func(n *fileNode) {
		if !n.isDir {
			out = append(out, fileio.DirEntry{
				Path: n.path,
				Name: n.name,
			})
			return
		}
		for _, c := range n.children {
			walk(c)
		}
	}
	walk(root)
	return out
}

func collectMarkdownParents(root string, entries []fileio.DirEntry) map[string]struct{} {
	parents := make(map[string]struct{})
	for _, entry := range entries {
		for dir := filepath.Dir(entry.Path); dir != ""; dir = filepath.Dir(dir) {
			parents[dir] = struct{}{}
			if dir == root {
				break
			}
		}
	}
	return parents
}
