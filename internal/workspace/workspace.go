package workspace

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/ywxzm03/Miora/internal/fileio"
)

// Section 区分侧栏常驻笔记区与临时打开区。
type Section uint8

const (
	SectionNotes Section = iota
	SectionTemp
)

// fileNode 表示文件树中的目录或文件节点（懒加载树节点）。
type fileNode struct {
	path     string
	name     string
	isDir    bool
	loaded   bool
	children []*fileNode
}

type mountedRoot struct {
	node          *fileNode
	section       Section
	missing       bool
	flatFiles     []fileio.DirEntry
	expandable    map[string]struct{}
	scanReady     bool
	scanTruncated bool
	scanGen       uint64
}

// ScanTask 描述单个顶层目录的后台搜索索引任务。
type ScanTask struct {
	RootPath string
	Gen      uint64
	Options  fileio.ScanOptions
}

// FileTreeRow 表示供文件树直接绘制的可见行（含祖先续线位图）。
type FileTreeRow struct {
	Path        string
	Name        string
	RootPath    string // 所属顶层挂载路径
	SearchDir   string // 搜索结果所在目录提示
	SearchHit   bool   // 是否处于搜索结果视图
	Section     Section
	IsRoot      bool
	Missing     bool
	IsDraft     bool // 仅用于展示的待命名文件
	DraftID     uint64
	IsDir       bool
	HasChildren bool
	Expanded    bool
	Depth       int
	Guides      []bool
	IsLast      bool
}

// Key 返回区分分区与视图的稳定行标识，避免迁移或搜索切换时发生键/焦点冲突。
func (r FileTreeRow) Key() string {
	if r.IsDraft {
		return fmt.Sprintf("draft:%d:%s", r.DraftID, sectionKey(r.Section, r.Path))
	}
	if r.SearchHit {
		return "s:" + r.Path
	}
	return sectionKey(r.Section, r.Path)
}

func sectionKey(section Section, path string) string {
	if section == SectionTemp {
		return "t:" + path
	}
	return "n:" + path
}

// Index 管理常驻笔记区与临时打开区的多根目录树和搜索索引。
type Index struct {
	notes    []*mountedRoot
	temps    []*mountedRoot
	expanded map[string]bool
	options  fileio.ScanOptions
}

func NewIndex() *Index {
	return &Index{
		expanded: make(map[string]bool),
		options:  fileio.DefaultScanOptions(),
	}
}

func (idx *Index) HasAnyRoots() bool {
	return len(idx.notes) > 0 || len(idx.temps) > 0
}

func (idx *Index) HasNotes() bool {
	return len(idx.notes) > 0
}

// NoteEntries 返回需要持久化的常驻笔记原位挂载列表。
func (idx *Index) NoteEntries() []fileio.MountedEntry {
	out := make([]fileio.MountedEntry, 0, len(idx.notes))
	for _, r := range idx.notes {
		out = append(out, fileio.MountedEntry{
			Path:  r.node.path,
			IsDir: r.node.isDir,
		})
	}
	return out
}

// RestoreNotes 在启动时恢复持久化的常驻笔记列表；磁盘上已失效的路径以置灰失效态保留。
func (idx *Index) RestoreNotes(entries []fileio.MountedEntry) {
	for _, entry := range entries {
		p := strings.TrimSpace(entry.Path)
		if p == "" {
			continue
		}
		if _, err := os.Stat(p); err != nil {
			clean := filepath.Clean(p)
			if idx.hasNoteExact(clean) {
				continue
			}
			idx.notes = append(idx.notes, &mountedRoot{
				section: SectionNotes,
				missing: true,
				node: &fileNode{
					path:   clean,
					name:   baseName(clean),
					isDir:  entry.IsDir,
					loaded: true,
				},
			})
			continue
		}
		_, _, _ = idx.AddNote(p, false)
	}
}

// AddNote 将磁盘文件或文件夹以原位挂载加入常驻笔记区，自动去重、合并子项并从临时区迁出。
func (idx *Index) AddNote(path string, expand bool) (resolved string, changed bool, err error) {
	info, err := os.Stat(path)
	if err != nil {
		return "", false, err
	}
	canon, err := fileio.CanonicalPath(path)
	if err != nil {
		return "", false, err
	}
	isDir := info.IsDir()

	// 已被现有有效常驻笔记覆盖时，不重复添加，仅清理可能残留的临时项。
	for _, r := range idx.notes {
		if !r.missing && isSameOrUnder(r.node.path, canon, r.node.isDir) {
			removedTemp := idx.removeTempsCoveredBy(canon, isDir)
			return canon, removedTemp, nil
		}
	}

	// 若之前以失效态存在于笔记区，则原地恢复。
	for _, r := range idx.notes {
		if r.missing && r.node.path == canon {
			r.missing = false
			r.node.isDir = isDir
			r.node.name = baseName(canon)
			r.node.loaded = !isDir
			r.node.children = nil
			if isDir {
				idx.removeNoteChildrenUnder(canon)
				if expand {
					if err := idx.syncChildren(r.node); err != nil {
						return "", false, err
					}
					idx.expanded[sectionKey(SectionNotes, canon)] = true
				}
			}
			idx.removeTempsCoveredBy(canon, isDir)
			return canon, true, nil
		}
	}

	root := &mountedRoot{
		section: SectionNotes,
		node: &fileNode{
			path:   canon,
			name:   baseName(canon),
			isDir:  isDir,
			loaded: !isDir,
		},
	}
	if isDir && expand {
		if err := idx.syncChildren(root.node); err != nil {
			return "", false, err
		}
		idx.expanded[sectionKey(SectionNotes, canon)] = true
	}
	if isDir {
		idx.removeNoteChildrenUnder(canon)
	}
	idx.removeTempsCoveredBy(canon, isDir)
	idx.notes = append(idx.notes, root)
	return canon, true, nil
}

// AddTemp 将文件或文件夹追加挂载到临时打开区；若已属于常驻笔记则不重复加入临时区。
func (idx *Index) AddTemp(path string) (resolved string, inNotes bool, added bool, err error) {
	info, err := os.Stat(path)
	if err != nil {
		return "", false, false, err
	}
	canon, err := fileio.CanonicalPath(path)
	if err != nil {
		return "", false, false, err
	}
	isDir := info.IsDir()

	for _, r := range idx.notes {
		if !r.missing && isSameOrUnder(r.node.path, canon, r.node.isDir) {
			return canon, true, false, nil
		}
	}
	for _, r := range idx.temps {
		if isSameOrUnder(r.node.path, canon, r.node.isDir) {
			return canon, false, false, nil
		}
	}

	root := &mountedRoot{
		section: SectionTemp,
		node: &fileNode{
			path:   canon,
			name:   baseName(canon),
			isDir:  isDir,
			loaded: !isDir,
		},
	}
	if isDir {
		if err := idx.syncChildren(root.node); err != nil {
			return "", false, false, err
		}
		idx.removeTempChildrenUnder(canon)
		idx.expanded[sectionKey(SectionTemp, canon)] = true
	}
	idx.temps = append(idx.temps, root)
	return canon, false, true, nil
}

// RemoveNote 从常驻笔记区移出顶层挂载项（不删除磁盘文件）。
func (idx *Index) RemoveNote(path string) bool {
	for i, r := range idx.notes {
		if r.node.path == path {
			idx.notes = slices.Delete(idx.notes, i, i+1)
			idx.clearExpandedUnder(SectionNotes, path)
			return true
		}
	}
	return false
}

// RemoveTemp 从临时打开区移出顶层挂载项（不删除磁盘文件）。
func (idx *Index) RemoveTemp(path string) bool {
	for i, r := range idx.temps {
		if r.node.path == path {
			idx.temps = slices.Delete(idx.temps, i, i+1)
			idx.clearExpandedUnder(SectionTemp, path)
			return true
		}
	}
	return false
}

// ClearTemp 清空全部临时打开项。
func (idx *Index) ClearTemp() bool {
	if len(idx.temps) == 0 {
		return false
	}
	idx.temps = nil
	for k := range idx.expanded {
		if strings.HasPrefix(k, "t:") {
			delete(idx.expanded, k)
		}
	}
	return true
}

// RootFor 返回包含 targetPath 的顶层挂载项，优先匹配有效常驻笔记。
func (idx *Index) RootFor(targetPath string) (rootPath string, rootIsDir bool, section Section, ok bool) {
	for _, r := range idx.notes {
		if !r.missing && isSameOrUnder(r.node.path, targetPath, r.node.isDir) {
			return r.node.path, r.node.isDir, SectionNotes, true
		}
	}
	for _, r := range idx.temps {
		if isSameOrUnder(r.node.path, targetPath, r.node.isDir) {
			return r.node.path, r.node.isDir, SectionTemp, true
		}
	}
	return "", false, SectionNotes, false
}

// ContainsDir 判断 dirPath 是否等于或位于任意有效已挂载文件夹内。
func (idx *Index) ContainsDir(dirPath string) bool {
	for _, r := range idx.notes {
		if !r.missing && r.node.isDir && isSameOrUnder(r.node.path, dirPath, true) {
			return true
		}
	}
	for _, r := range idx.temps {
		if r.node.isDir && isSameOrUnder(r.node.path, dirPath, true) {
			return true
		}
	}
	return false
}

// IsNotePath 判断 targetPath 是否已位于有效常驻笔记区中。
func (idx *Index) IsNotePath(targetPath string) bool {
	for _, r := range idx.notes {
		if !r.missing && isSameOrUnder(r.node.path, targetPath, r.node.isDir) {
			return true
		}
	}
	return false
}

// NextScanFor 为指定顶层目录推进扫描代数并返回后台扫描任务。
func (idx *Index) NextScanFor(rootPath string) []ScanTask {
	var tasks []ScanTask
	seen := make(map[string]struct{})
	for _, r := range idx.allRoots() {
		if r.missing || !r.node.isDir || r.node.path != rootPath {
			continue
		}
		r.scanGen++
		if _, dup := seen[r.node.path]; !dup {
			seen[r.node.path] = struct{}{}
			tasks = append(tasks, ScanTask{RootPath: r.node.path, Gen: r.scanGen, Options: idx.options})
		}
	}
	return tasks
}

// NextAllScans 为全部有效顶层目录推进扫描代数并返回后台扫描任务。
func (idx *Index) NextAllScans() []ScanTask {
	var tasks []ScanTask
	for _, r := range idx.allRoots() {
		if r.missing || !r.node.isDir {
			continue
		}
		r.scanGen++
		tasks = append(tasks, ScanTask{RootPath: r.node.path, Gen: r.scanGen, Options: idx.options})
	}
	return tasks
}

// ApplyScan 提交后台扫描结果。
func (idx *Index) ApplyScan(rootPath string, gen uint64, res fileio.ScanResult) bool {
	applied := false
	for _, r := range idx.allRoots() {
		if r.missing || !r.node.isDir || r.node.path != rootPath || r.scanGen != gen || res.RootPath != rootPath {
			continue
		}
		r.flatFiles = res.Entries
		r.expandable = collectExpandableDirs(res)
		r.scanReady = true
		r.scanTruncated = res.Truncated
		applied = true
	}
	return applied
}

// ScanTruncated 报告是否存在任何已挂载目录触达扫描上限。
func (idx *Index) ScanTruncated() bool {
	for _, r := range idx.allRoots() {
		if !r.missing && r.scanTruncated {
			return true
		}
	}
	return false
}

// ToggleDir 展开或收起指定分区内的目录节点。
func (idx *Index) ToggleDir(section Section, dirPath string) error {
	roots := idx.rootsFor(section)
	var target *fileNode
	for _, r := range roots {
		if r.missing {
			continue
		}
		if found := findNode(r.node, dirPath); found != nil {
			target = found
			break
		}
	}
	if target == nil || !target.isDir {
		return nil
	}
	key := sectionKey(section, target.path)
	if idx.expanded[key] {
		idx.clearExpandedUnder(section, target.path)
		return nil
	}
	if !target.loaded {
		if err := idx.syncChildren(target); err != nil {
			return err
		}
	}
	idx.expanded[key] = true
	return nil
}

// EnsureDirExpanded 展开包含 dirPath 的目录链路（优先常驻笔记区）。
func (idx *Index) EnsureDirExpanded(dirPath string) error {
	canon, err := fileio.CanonicalPath(dirPath)
	if err != nil {
		return err
	}
	var owner *mountedRoot
	for _, r := range idx.notes {
		if !r.missing && r.node.isDir && isSameOrUnder(r.node.path, canon, true) {
			owner = r
			break
		}
	}
	if owner == nil {
		for _, r := range idx.temps {
			if r.node.isDir && isSameOrUnder(r.node.path, canon, true) {
				owner = r
				break
			}
		}
	}
	if owner == nil {
		return nil
	}

	rel, err := filepath.Rel(owner.node.path, canon)
	if err != nil || !filepath.IsLocal(rel) {
		return nil
	}
	node := owner.node
	if !node.loaded {
		if err := idx.syncChildren(node); err != nil {
			return err
		}
	}
	idx.expanded[sectionKey(owner.section, node.path)] = true
	if rel == "." {
		return nil
	}
	for _, part := range strings.Split(rel, string(filepath.Separator)) {
		if !node.loaded {
			if err := idx.syncChildren(node); err != nil {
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
		if !node.loaded {
			if err := idx.syncChildren(node); err != nil {
				return err
			}
		}
		idx.expanded[sectionKey(owner.section, node.path)] = true
	}
	return nil
}

// EnsurePathVisible 展开 targetPath 所在祖先目录，使其在文件树中可见。
func (idx *Index) EnsurePathVisible(targetPath string) error {
	rootPath, rootIsDir, _, ok := idx.RootFor(targetPath)
	if !ok || !rootIsDir {
		return nil
	}
	if targetPath == rootPath {
		return nil
	}
	return idx.EnsureDirExpanded(filepath.Dir(targetPath))
}

// RenamePath 在重命名磁盘项后同步顶层挂载路径与展开记录，返回常驻笔记列表是否变化。
func (idx *Index) RenamePath(oldPath, newPath string, isDir bool) bool {
	notesChanged := false
	for _, r := range idx.notes {
		if r.node.path == oldPath {
			r.node.path = newPath
			r.node.name = baseName(newPath)
			notesChanged = true
		}
	}
	for _, r := range idx.temps {
		if r.node.path == oldPath {
			r.node.path = newPath
			r.node.name = baseName(newPath)
		}
	}
	if isDir && len(idx.expanded) > 0 {
		idx.remapExpanded(SectionNotes, oldPath, newPath)
		idx.remapExpanded(SectionTemp, oldPath, newPath)
	}
	return notesChanged
}

// HandleDeletedPath 在磁盘删除后清理失效的临时顶层挂载或标记常驻挂载失效，返回常驻笔记列表是否变化。
func (idx *Index) HandleDeletedPath(targetPath string, isDir bool) bool {
	notesChanged := false
	for _, r := range idx.notes {
		if isSameOrUnder(targetPath, r.node.path, isDir) {
			idx.RemoveNote(r.node.path)
			notesChanged = true
		}
	}
	for i := len(idx.temps) - 1; i >= 0; i-- {
		if isSameOrUnder(targetPath, idx.temps[i].node.path, isDir) {
			idx.RemoveTemp(idx.temps[i].node.path)
		}
	}
	return notesChanged
}

// RefreshExpanded 刷新全部已挂载节点：笔记区缺失项转失效态，临时区缺失项移出，已展开目录重载。
func (idx *Index) RefreshExpanded() {
	for _, r := range idx.notes {
		info, err := os.Stat(r.node.path)
		if err != nil {
			r.missing = true
			r.node.children = nil
			r.node.loaded = true
			r.flatFiles = nil
			r.expandable = nil
			r.scanReady = false
			r.scanTruncated = false
			idx.clearExpandedUnder(SectionNotes, r.node.path)
			continue
		}
		if r.missing {
			r.missing = false
			r.node.isDir = info.IsDir()
			r.node.loaded = !info.IsDir()
		}
		if r.node.isDir {
			idx.refreshRootTree(r)
		}
	}

	nextTemps := make([]*mountedRoot, 0, len(idx.temps))
	for _, r := range idx.temps {
		if _, err := os.Stat(r.node.path); err != nil {
			idx.clearExpandedUnder(SectionTemp, r.node.path)
			continue
		}
		if r.node.isDir {
			idx.refreshRootTree(r)
		}
		nextTemps = append(nextTemps, r)
	}
	idx.temps = nextTemps
}

func (idx *Index) refreshRootTree(r *mountedRoot) {
	rootKey := sectionKey(r.section, r.node.path)
	if !r.node.loaded && !idx.expanded[rootKey] {
		return
	}
	if err := idx.syncChildren(r.node); err != nil {
		return
	}
	if !idx.expanded[rootKey] {
		return
	}
	var refreshSubdirs func(n *fileNode)
	refreshSubdirs = func(n *fileNode) {
		for _, c := range n.children {
			ck := sectionKey(r.section, c.path)
			if !c.isDir || !idx.expanded[ck] {
				continue
			}
			if err := idx.syncChildren(c); err != nil {
				idx.clearExpandedUnder(r.section, c.path)
				continue
			}
			refreshSubdirs(c)
		}
	}
	refreshSubdirs(r.node)
}

type fileDraftRow struct {
	dir, root string
	node      fileNode
}

// VisibleSections 返回可见行，待命名文件只参与普通文件树排版
func (idx *Index) VisibleSections(query, draftPath string) (notes, temps, all []FileTreeRow) {
	if keywords := strings.Fields(strings.ToLower(query)); len(keywords) > 0 {
		hits := idx.searchRows(keywords)
		return nil, nil, hits
	}
	var draft *fileDraftRow
	if draftPath != "" {
		if root, isDir, _, ok := idx.RootFor(draftPath); ok && isDir {
			draft = &fileDraftRow{
				dir: filepath.Dir(draftPath), root: root,
				node: fileNode{path: draftPath, name: filepath.Base(draftPath)},
			}
		}
	}
	notes = idx.sectionRows(idx.notes, draft)
	temps = idx.sectionRows(idx.temps, draft)
	if len(notes)+len(temps) == 0 {
		return nil, nil, nil
	}
	all = make([]FileTreeRow, 0, len(notes)+len(temps))
	all = append(all, notes...)
	all = append(all, temps...)
	return notes, temps, all
}

func (idx *Index) sectionRows(roots []*mountedRoot, draft *fileDraftRow) []FileTreeRow {
	if len(roots) == 0 {
		return nil
	}
	var rows []FileTreeRow
	for i, r := range roots {
		rootIsLast := i == len(roots)-1
		idx.walkNode(r, r.node, 0, nil, rootIsLast, draft, &rows)
	}
	return rows
}

func (idx *Index) walkNode(r *mountedRoot, n *fileNode, depth int, guides []bool, isLast bool, draft *fileDraftRow, rows *[]FileTreeRow) {
	expanded := !r.missing && n.isDir && idx.expanded[sectionKey(r.section, n.path)]
	showDraft := expanded && draft != nil && n.path == draft.dir && r.node.path == draft.root
	hasChildren := showDraft || !r.missing && idx.hasVisibleChildren(r, n)
	if expanded {
		hasChildren = showDraft || len(n.children) > 0
	}
	var rowGuides []bool
	if len(guides) > 0 {
		rowGuides = append([]bool(nil), guides...)
	}
	*rows = append(*rows, FileTreeRow{
		Path:        n.path,
		Name:        n.name,
		RootPath:    r.node.path,
		Section:     r.section,
		IsRoot:      depth == 0,
		Missing:     depth == 0 && r.missing,
		IsDraft:     draft != nil && n == &draft.node,
		IsDir:       n.isDir,
		HasChildren: hasChildren,
		Expanded:    expanded,
		Depth:       depth,
		Guides:      rowGuides,
		IsLast:      isLast,
	})
	if expanded && hasChildren {
		children := n.children
		if showDraft {
			name := strings.ToLower(draft.node.name)
			i := len(children)
			for j, child := range children {
				if !child.isDir && strings.ToLower(child.name) >= name {
					i = j
					break
				}
			}
			children = slices.Insert(slices.Clone(children), i, &draft.node)
		}
		nextGuides := guides
		if depth > 0 {
			nextGuides = append(append([]bool(nil), guides...), !isLast)
		}
		for i, child := range children {
			idx.walkNode(r, child, depth+1, nextGuides, i == len(children)-1, draft, rows)
		}
	}
}

func (idx *Index) hasVisibleChildren(r *mountedRoot, n *fileNode) bool {
	if !n.isDir {
		return false
	}
	if r.scanReady && !r.scanTruncated {
		_, ok := r.expandable[n.path]
		return ok
	}
	return !n.loaded || len(n.children) > 0
}

func (idx *Index) searchRows(keywords []string) []FileTreeRow {
	multiRoot := len(idx.notes)+len(idx.temps) > 1
	seen := make(map[string]struct{})
	var rows []FileTreeRow

	for _, r := range idx.allRoots() {
		if r.missing {
			continue
		}
		var source []fileio.DirEntry
		if !r.node.isDir {
			source = []fileio.DirEntry{{Path: r.node.path, Name: r.node.name}}
		} else if len(r.flatFiles) > 0 {
			source = r.flatFiles
		} else {
			source = collectLoadedFiles(r.node)
		}

	files:
		for _, f := range source {
			if _, dup := seen[f.Path]; dup {
				continue
			}
			name := strings.ToLower(f.Name)
			for _, kw := range keywords {
				if !strings.Contains(name, kw) {
					continue files
				}
			}
			seen[f.Path] = struct{}{}
			rows = append(rows, FileTreeRow{
				Path:      f.Path,
				Name:      f.Name,
				RootPath:  r.node.path,
				SearchDir: searchDirHint(r, f.Path, multiRoot),
				SearchHit: true,
				Section:   r.section,
				IsRoot:    f.Path == r.node.path,
				IsLast:    true,
			})
		}
	}
	return rows
}

func searchDirHint(r *mountedRoot, filePath string, multiRoot bool) string {
	if !r.node.isDir {
		return ""
	}
	relative, err := filepath.Rel(r.node.path, filePath)
	if err != nil {
		return ""
	}
	dir := filepath.Dir(relative)
	if dir == "." {
		if multiRoot {
			return r.node.name
		}
		return ""
	}
	if multiRoot {
		return filepath.Join(r.node.name, dir)
	}
	return dir
}

func (idx *Index) syncChildren(n *fileNode) error {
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

func (idx *Index) allRoots() []*mountedRoot {
	all := make([]*mountedRoot, 0, len(idx.notes)+len(idx.temps))
	all = append(all, idx.notes...)
	all = append(all, idx.temps...)
	return all
}

func (idx *Index) rootsFor(section Section) []*mountedRoot {
	if section == SectionTemp {
		return idx.temps
	}
	return idx.notes
}

func (idx *Index) hasNoteExact(path string) bool {
	for _, r := range idx.notes {
		if r.node.path == path {
			return true
		}
	}
	return false
}

func (idx *Index) removeNoteChildrenUnder(dirPath string) {
	idx.notes = slices.DeleteFunc(idx.notes, func(r *mountedRoot) bool {
		if r.node.path != dirPath && isSameOrUnder(dirPath, r.node.path, true) {
			idx.clearExpandedUnder(SectionNotes, r.node.path)
			return true
		}
		return false
	})
}

func (idx *Index) removeTempChildrenUnder(dirPath string) {
	idx.temps = slices.DeleteFunc(idx.temps, func(r *mountedRoot) bool {
		if r.node.path != dirPath && isSameOrUnder(dirPath, r.node.path, true) {
			idx.clearExpandedUnder(SectionTemp, r.node.path)
			return true
		}
		return false
	})
}

func (idx *Index) removeTempsCoveredBy(path string, isDir bool) bool {
	before := len(idx.temps)
	idx.temps = slices.DeleteFunc(idx.temps, func(r *mountedRoot) bool {
		if isSameOrUnder(path, r.node.path, isDir) {
			idx.clearExpandedUnder(SectionTemp, r.node.path)
			return true
		}
		return false
	})
	return len(idx.temps) != before
}

func (idx *Index) clearExpandedUnder(section Section, dirPath string) {
	exact := sectionKey(section, dirPath)
	prefix := exact + string(filepath.Separator)
	for k := range idx.expanded {
		if k == exact || strings.HasPrefix(k, prefix) {
			delete(idx.expanded, k)
		}
	}
}

func (idx *Index) remapExpanded(section Section, oldDir, newDir string) {
	oldKey := sectionKey(section, oldDir)
	newKey := sectionKey(section, newDir)
	prefix := oldKey + string(filepath.Separator)
	var moved [][2]string
	for k := range idx.expanded {
		switch {
		case k == oldKey:
			moved = append(moved, [2]string{k, newKey})
		case strings.HasPrefix(k, prefix):
			moved = append(moved, [2]string{k, newKey + k[len(oldKey):]})
		}
	}
	for _, pair := range moved {
		delete(idx.expanded, pair[0])
		idx.expanded[pair[1]] = true
	}
}

func isSameOrUnder(rootPath, targetPath string, rootIsDir bool) bool {
	if targetPath == rootPath {
		return true
	}
	if !rootIsDir {
		return false
	}
	rel, err := filepath.Rel(rootPath, targetPath)
	return err == nil && filepath.IsLocal(rel)
}

func baseName(p string) string {
	name := filepath.Base(p)
	if name == "." || name == string(filepath.Separator) {
		return p
	}
	return name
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

func collectExpandableDirs(res fileio.ScanResult) map[string]struct{} {
	dirs := make(map[string]struct{})
	for _, file := range res.Entries {
		dirs[filepath.Dir(file.Path)] = struct{}{}
	}
	for _, dir := range res.Directories {
		dirs[filepath.Dir(dir.Path)] = struct{}{}
	}
	return dirs
}
