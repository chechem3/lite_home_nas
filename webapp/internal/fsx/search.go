package fsx

import (
	"container/heap"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

var errStop = errf(CodeIO, "停止遍历")

// Search 按文件名递归搜索（不分大小写，包含子目录）。
// base 是起始文件夹；最多返回 limit 条，最多花 maxTime 这么久，到限就返回已经找到的。
// complete 为 false 表示没搜完就到限了（时间到了，或者已经找到 limit 条），结果可能不全：
// 硬盘上文件很多时，几秒钟只能搜到目录顺序靠前的那一部分。
func (s *Store) Search(query, base string, limit int, maxTime time.Duration) ([]Entry, bool, error) {
	if strings.TrimSpace(query) == "" {
		return nil, false, errf(CodeBadRequest, "关键字不能是空")
	}
	start, err := s.dirPath(base)
	if err != nil {
		return nil, false, err
	}
	if limit <= 0 || limit > 1000 {
		limit = 500
	}
	q := strings.ToLower(query)
	deadline := s.now().Add(maxTime)
	found := []Entry{}
	complete := true
	_ = filepath.WalkDir(start, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil // 读不了的条目跳过
		}
		if p == start {
			return nil
		}
		if hidden(d.Name()) || s.isTrashDir(filepath.Dir(p), d.Name()) {
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if strings.Contains(strings.ToLower(d.Name()), q) {
			if info, err := os.Stat(p); err == nil { // 符号链接按它指向的目标算
				found = append(found, newEntry(s.root, p, info))
			}
			if len(found) >= limit {
				complete = false
				return errStop
			}
		}
		if !s.now().Before(deadline) {
			complete = false
			return errStop
		}
		return nil
	})
	return found, complete, nil
}

// pendingDir 是还没看的文件夹和它的修改时间。
type pendingDir struct {
	path  string
	mtime time.Time
}

// dirQueue 是按修改时间从新到旧排的文件夹队列：修改时间越新的越先看。
type dirQueue []pendingDir

func (q dirQueue) Len() int           { return len(q) }
func (q dirQueue) Less(i, j int) bool { return q[i].mtime.After(q[j].mtime) }
func (q dirQueue) Swap(i, j int)      { q[i], q[j] = q[j], q[i] }
func (q *dirQueue) Push(x any)        { *q = append(*q, x.(pendingDir)) }
func (q *dirQueue) Pop() any {
	old := *q
	x := old[len(old)-1]
	*q = old[:len(old)-1]
	return x
}

// Recent 返回最近修改过的文件（不含文件夹），从新到旧，最多 limit 个。
//
// 不是把整棵目录树都走一遍：硬盘上文件很多时，那样要走一两分钟（每个文件都得单独问一次盘）。
// 改为按文件夹的修改时间从新到旧逐个看，最多花 maxTime 这么久：新放进来的文件所在的文件夹，
// 修改时间也是新的，通常排在最前面。complete 为 false 表示时间到了还没看完，
// 结果只是最近改动过的那部分文件夹里的。
func (s *Store) Recent(limit int, maxTime time.Duration) ([]Entry, bool, error) {
	if limit <= 0 || limit > 1000 {
		limit = 100
	}
	deadline := s.now().Add(maxTime)
	dirs := &dirQueue{}
	heap.Push(dirs, pendingDir{path: s.root}) // 共享目录本身最先看
	files := []Entry{}
	complete := true
	for dirs.Len() > 0 && complete {
		dir := heap.Pop(dirs).(pendingDir).path
		dirents, err := os.ReadDir(dir)
		if err != nil {
			continue // 读不了的文件夹跳过
		}
		n := 0
	entries:
		for _, d := range dirents {
			// 每看 256 个条目看一次表，一个很大的文件夹才不至于把时间用光
			if n%256 == 0 && !s.now().Before(deadline) {
				complete = false
				break entries
			}
			n++
			if hidden(d.Name()) || s.isTrashDir(dir, d.Name()) {
				continue
			}
			p := filepath.Join(dir, d.Name())
			if d.IsDir() {
				if info, err := d.Info(); err == nil {
					heap.Push(dirs, pendingDir{path: p, mtime: info.ModTime()})
				}
				continue
			}
			// 符号链接按它指向的目标算；指向文件夹的不算文件，也不进去（免得绕圈）
			if info, err := os.Stat(p); err == nil && !info.IsDir() {
				files = append(files, newEntry(s.root, p, info))
			}
		}
	}
	sort.SliceStable(files, func(i, j int) bool { return files[i].MTime.After(files[j].MTime) })
	if len(files) > limit {
		files = files[:limit]
	}
	return files, complete, nil
}

// Walk 遍历 path（文件或文件夹）里的每一个文件，对每个文件调用 fn，参数是绝对路径和它的信息。
// 不进符号链接指向的文件夹，免得绕圈；藏起来的文件夹（回收站、系统文件夹）也不进，里面的文件不会被带走。
func (s *Store) Walk(path string, fn func(abs string, info os.FileInfo) error) error {
	top, info, err := s.Stat(path)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return fn(top, info)
	}
	return filepath.WalkDir(top, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if p == top {
				return nil
			}
			if d.Type()&os.ModeSymlink != 0 || hidden(d.Name()) || s.isTrashDir(filepath.Dir(p), d.Name()) {
				return fs.SkipDir
			}
			return nil
		}
		if hidden(d.Name()) {
			return nil
		}
		info, err := os.Stat(p)
		if err != nil {
			return err
		}
		if info.IsDir() {
			return nil
		}
		return fn(p, info)
	})
}
