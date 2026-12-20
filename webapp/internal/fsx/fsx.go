// Package fsx 负责共享目录里的全部文件操作：路径安全检查、列目录、搜索、
// 新建、重命名、移动、复制、删除、回收站、上传。
//
// 对外的路径都是相对共享目录的斜杠分隔路径：空串表示根目录，"照片/2026" 表示子目录。
package fsx

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"syscall"
	"time"
)

// 错误码。接口层按它决定 HTTP 状态码。
const (
	CodeInvalid     = "invalid_path" // 路径或名字不合法
	CodeBadRequest  = "bad_request"  // 参数不合法
	CodeNotFound    = "not_found"    // 文件或文件夹不存在
	CodeExists      = "exists"       // 同名的已经存在
	CodeConflict    = "conflict"     // 状态对不上，比如续传的位置不对
	CodeNotDir      = "not_dir"      // 需要文件夹，却给了一个文件
	CodeIO          = "io"           // 磁盘等系统错误
	CodeUnsupported = "unsupported"  // 这种文件做不了这件事
)

// Error 是带错误码的错误。
type Error struct {
	Code    string
	Message string
}

func (e *Error) Error() string { return e.Message }

func errf(code, format string, args ...any) *Error {
	return &Error{Code: code, Message: fmt.Sprintf(format, args...)}
}

// wrapIO 把系统错误变成带错误码的 *Error；已经是 *Error 的原样返回。
func wrapIO(err error, what string) error {
	if err == nil {
		return nil
	}
	var e *Error
	if errors.As(err, &e) {
		return err
	}
	switch {
	case errors.Is(err, os.ErrNotExist):
		return errf(CodeNotFound, "%s：文件或文件夹不存在", what)
	case errors.Is(err, os.ErrExist):
		return errf(CodeExists, "%s：已经存在", what)
	case errors.Is(err, syscall.ENOTDIR):
		return errf(CodeNotDir, "%s：不是文件夹", what)
	}
	return errf(CodeIO, "%s：%v", what, err)
}

// fsRefuses 报告 err 是不是“文件系统不允许这样改”。NTFS 格式的硬盘（ntfs-3g）上文件没有各自的权限位，
// 权限由挂载参数统一决定，chmod 会被拒绝；不属于当前进程的文件也不让指定修改时间。
// 这种文件系统上该有的权限挂载参数已经保证了，设不上不算错
func fsRefuses(err error) bool {
	return errors.Is(err, syscall.EPERM) || errors.Is(err, syscall.ENOTSUP)
}

// Store 是一个共享目录和它配套的回收站。
type Store struct {
	root      string // 共享目录（绝对路径）
	realRoot  string // 解析符号链接以后的共享目录
	trash     string // 回收站目录（绝对路径）
	trashName string // 回收站放在共享目录里面时是它的名字（共享目录/.trash 就是 ".trash"）；放在外面时为空
	now       func() time.Time
}

// New 建一个 Store。回收站必须和共享目录在同一个分区（删除才不用搬数据）。
// 回收站可以放在共享目录外面，也可以直接放在共享目录下面一层（比如 共享目录/.trash），
// 这样回收站跟着数据走：换一块盘或换一个目录，不用另外指过去。放在里面时界面上不显示它，
// 也不能通过文件的接口访问它（见 path 和 isTrashDir）。
func New(root, trash string) (*Store, error) {
	root, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	info, err := os.Stat(root)
	if err != nil {
		return nil, fmt.Errorf("打不开共享目录：%w", err)
	}
	if !info.IsDir() {
		return nil, errors.New("共享目录不是一个文件夹")
	}
	realRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return nil, fmt.Errorf("解析共享目录：%w", err)
	}
	trash, err = filepath.Abs(trash)
	if err != nil {
		return nil, err
	}
	trashName := ""
	switch {
	case samePath(trash, root) || under(root, trash):
		return nil, fmt.Errorf("回收站 %s 不能和共享目录 %s 互相包含", trash, root)
	case under(trash, root):
		if !samePath(filepath.Dir(trash), root) {
			return nil, errors.New("回收站放在共享目录里面时，只能直接放在共享目录下面一层")
		}
		trashName = filepath.Base(trash)
	}
	if err := os.MkdirAll(trash, 0o775); err != nil {
		return nil, fmt.Errorf("建回收站目录：%w", err)
	}
	s := &Store{root: root, realRoot: realRoot, trash: trash, trashName: trashName, now: time.Now}
	s.sweepLeftovers()
	return s, nil
}

// Root 是共享目录的绝对路径。
func (s *Store) Root() string { return s.root }

// ---- 路径 ----

// CleanRel 规范化接口传来的相对路径：用 / 分隔，不允许空的一段、"."、".."、反斜杠和空字节。
// 空串表示根目录。
func CleanRel(p string) (string, error) {
	if p == "" {
		return "", nil
	}
	if strings.ContainsRune(p, 0) {
		return "", errf(CodeInvalid, "路径里有不允许的字符")
	}
	if strings.Contains(p, `\`) {
		return "", errf(CodeInvalid, "路径里不能有反斜杠，层级用 / 分隔")
	}
	if strings.HasPrefix(p, "/") || strings.HasSuffix(p, "/") || strings.Contains(p, "//") {
		return "", errf(CodeInvalid, "路径不能以 / 开头或结尾，也不能有空的一段")
	}
	for _, seg := range strings.Split(p, "/") {
		if seg == "." || seg == ".." {
			return "", errf(CodeInvalid, "路径里不能有 . 或 ..")
		}
	}
	return p, nil
}

// CleanName 规范化一个名字（文件名或文件夹名）：不能带路径分隔符，不能是 "."、".." 或空白。
func CleanName(name string) (string, error) {
	if strings.TrimSpace(name) == "" {
		return "", errf(CodeInvalid, "名字不能是空白")
	}
	if strings.ContainsAny(name, `/\`) {
		return "", errf(CodeInvalid, "名字里不能有 / 或反斜杠")
	}
	if strings.ContainsRune(name, 0) {
		return "", errf(CodeInvalid, "名字里有不允许的字符")
	}
	if name == "." || name == ".." {
		return "", errf(CodeInvalid, "名字不能是 . 或 ..")
	}
	return name, nil
}

// path 把相对路径变成共享目录里的绝对路径，并确认它（解析符号链接以后）仍在共享目录之内。
func (s *Store) path(rel string) (string, error) {
	clean, err := CleanRel(rel)
	if err != nil {
		return "", err
	}
	p := filepath.Join(s.root, filepath.FromSlash(clean))
	if err := s.checkInside(p); err != nil {
		return "", err
	}
	return p, nil
}

// isTrashDir 报告 dir 里的 name 是不是回收站文件夹（回收站放在共享目录里面时，它就是共享目录下那一个）。
// 列目录、搜索、遍历时用它把回收站整个跳过去。
func (s *Store) isTrashDir(dir, name string) bool {
	return s.trashName != "" && strings.EqualFold(name, s.trashName) && samePath(dir, s.root)
}

// dirPath 和 path 一样，另外要求它是一个已经存在的文件夹。
func (s *Store) dirPath(rel string) (string, error) {
	p, err := s.path(rel)
	if err != nil {
		return "", err
	}
	info, err := os.Stat(p)
	if err != nil {
		return "", wrapIO(err, "打开文件夹")
	}
	if !info.IsDir() {
		return "", errf(CodeNotDir, "%s 不是文件夹", rel)
	}
	return p, nil
}

// checkInside 把 p 里已经存在的那一级解析符号链接，结果必须仍是共享目录本身或它的下级。
// 这样，共享目录里指向外面的符号链接就碰不到外面的文件。
// 回收站放在共享目录里面时，回收站本身和它里面的东西也不算共享目录里的文件，在这里一并拦下：
// 读、写、改名、移动、上传都要先过这一关，用符号链接绕进去也一样。
func (s *Store) checkInside(p string) error {
	existing, rest := p, ""
	for {
		if _, err := os.Lstat(existing); err == nil {
			break
		}
		parent := filepath.Dir(existing)
		if parent == existing {
			return errf(CodeIO, "找不到 %s 已经存在的上级目录", p)
		}
		rest = filepath.Join(filepath.Base(existing), rest)
		existing = parent
	}
	resolved, err := filepath.EvalSymlinks(existing)
	if err != nil {
		return errf(CodeIO, "解析路径失败：%v", err)
	}
	full := filepath.Join(resolved, rest)
	if full != s.realRoot && !strings.HasPrefix(full, s.realRoot+string(filepath.Separator)) {
		return errf(CodeInvalid, "路径超出了共享目录")
	}
	if s.trashName != "" {
		if trash := filepath.Join(s.realRoot, s.trashName); samePath(full, trash) || under(full, trash) {
			return errf(CodeInvalid, "回收站里的东西不能当普通文件访问，请到回收站里操作")
		}
	}
	return nil
}

// under 报告 child 是否在 parent 之内（不含 parent 本身）。
func under(child, parent string) bool {
	rel, err := filepath.Rel(parent, child)
	if err != nil {
		return false
	}
	return rel != "." && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// hidden 报告这个条目要不要在界面上藏起来：各系统产生的杂项文件、上传中的临时文件、
// 回收站文件夹，以及 NTFS 盘（Windows 格式的移动硬盘）上的系统文件夹。
func hidden(name string) bool {
	switch name {
	case ".DS_Store", "Thumbs.db", "desktop.ini", ".trash", "$RECYCLE.BIN", "System Volume Information":
		return true
	}
	if strings.HasPrefix(name, "._") {
		return true
	}
	return strings.HasPrefix(name, ".") && strings.HasSuffix(name, ".part")
}

func exists(p string) bool {
	_, err := os.Lstat(p)
	return err == nil
}

// uniqueName 在 dir 里给 name 找一个还没被占用的名字：已占用时依次试 "名字 (1).扩展名"、"名字 (2).扩展名"。
func uniqueName(dir, name string) string {
	if !exists(filepath.Join(dir, name)) {
		return filepath.Join(dir, name)
	}
	ext := filepath.Ext(name)
	base := strings.TrimSuffix(name, ext)
	for i := 1; i < 10000; i++ {
		candidate := fmt.Sprintf("%s (%d)%s", base, i, ext)
		if !exists(filepath.Join(dir, candidate)) {
			return filepath.Join(dir, candidate)
		}
	}
	return filepath.Join(dir, fmt.Sprintf("%s (%d)%s", base, time.Now().UnixNano(), ext))
}

// ---- 条目 ----

// Entry 是列表里的一个条目（文件或文件夹）。
type Entry struct {
	Name  string    `json:"name"`  // 文件名或文件夹名
	Path  string    `json:"path"`  // 相对共享目录的路径；根目录是空串
	Type  string    `json:"type"`  // "dir" 或 "file"
	Size  int64     `json:"size"`  // 文件大小（字节）；文件夹是 0
	MTime time.Time `json:"mtime"` // 最后修改时间
}

func newEntry(root, abs string, info os.FileInfo) Entry {
	path := ""
	if rel, err := filepath.Rel(root, abs); err == nil && rel != "." {
		path = filepath.ToSlash(rel)
	}
	e := Entry{Name: info.Name(), Path: path, Size: info.Size(), MTime: info.ModTime()}
	if info.IsDir() {
		e.Type, e.Size = "dir", 0
	} else {
		e.Type = "file"
	}
	return e
}

// SortEntries 给条目排序：文件夹永远排在文件前面；组内按名称（不分大小写）、修改时间或大小排。
// key 是 name、mtime 或 size；order 是 asc 或 desc。
func SortEntries(entries []Entry, key, order string) {
	asc := order != "desc"
	less := func(a, b Entry) int {
		switch key {
		case "mtime":
			if c := a.MTime.Compare(b.MTime); c != 0 {
				return c
			}
		case "size":
			if a.Size != b.Size {
				if a.Size < b.Size {
					return -1
				}
				return 1
			}
		}
		an, bn := strings.ToLower(a.Name), strings.ToLower(b.Name)
		switch {
		case an < bn:
			return -1
		case an > bn:
			return 1
		}
		return strings.Compare(a.Name, b.Name)
	}
	sort.SliceStable(entries, func(i, j int) bool {
		a, b := entries[i], entries[j]
		if (a.Type == "dir") != (b.Type == "dir") {
			return a.Type == "dir"
		}
		c := less(a, b)
		if asc {
			return c < 0
		}
		return c > 0
	})
}

// List 列出一个文件夹里的条目（藏起来的那些不算），排好序。
func (s *Store) List(path, key, order string) ([]Entry, error) {
	dir, err := s.dirPath(path)
	if err != nil {
		return nil, err
	}
	dirents, err := os.ReadDir(dir)
	if err != nil {
		return nil, wrapIO(err, "读取文件夹")
	}
	entries := make([]Entry, 0, len(dirents))
	for _, d := range dirents {
		if hidden(d.Name()) || s.isTrashDir(dir, d.Name()) {
			continue
		}
		// 符号链接按它指向的目标算
		info, err := os.Stat(filepath.Join(dir, d.Name()))
		if err != nil {
			continue // 列到一半被删掉了
		}
		entries = append(entries, newEntry(s.root, filepath.Join(dir, d.Name()), info))
	}
	SortEntries(entries, key, order)
	return entries, nil
}

// Stat 返回条目的绝对路径和信息；符号链接按它指向的目标算。
func (s *Store) Stat(rel string) (string, os.FileInfo, error) {
	p, err := s.path(rel)
	if err != nil {
		return "", nil, err
	}
	info, err := os.Stat(p)
	if err != nil {
		return "", nil, wrapIO(err, "读取信息")
	}
	return p, info, nil
}

// EntryAt 把共享目录里一个绝对路径变成接口返回的条目。
func (s *Store) EntryAt(abs string, info os.FileInfo) Entry {
	return newEntry(s.root, abs, info)
}

// Open 打开一个文件用来读。
func (s *Store) Open(rel string) (*os.File, error) {
	p, err := s.path(rel)
	if err != nil {
		return nil, err
	}
	f, err := os.Open(p)
	if err != nil {
		return nil, wrapIO(err, "打开文件")
	}
	return f, nil
}

// samePath 判断两个绝对路径是不是同一个地方；Windows 不分大小写，所以也不分。
func samePath(a, b string) bool {
	if a == b {
		return true
	}
	return runtime.GOOS == "windows" && strings.EqualFold(filepath.Clean(a), filepath.Clean(b))
}
