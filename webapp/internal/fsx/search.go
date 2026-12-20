package fsx

import (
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
func (s *Store) Search(query, base string, limit int, maxTime time.Duration) ([]Entry, error) {
	if strings.TrimSpace(query) == "" {
		return nil, errf(CodeBadRequest, "关键字不能是空")
	}
	start, err := s.dirPath(base)
	if err != nil {
		return nil, err
	}
	if limit <= 0 || limit > 1000 {
		limit = 500
	}
	q := strings.ToLower(query)
	deadline := s.now().Add(maxTime)
	found := []Entry{}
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
			if len(found) >= limit || !s.now().Before(deadline) {
				return errStop
			}
		}
		if !s.now().Before(deadline) {
			return errStop
		}
		return nil
	})
	return found, nil
}

// Recent 返回最近修改过的文件（不含文件夹），从新到旧，最多 limit 个。
func (s *Store) Recent(limit int) ([]Entry, error) {
	if limit <= 0 || limit > 1000 {
		limit = 100
	}
	files := []Entry{}
	_ = filepath.WalkDir(s.root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || p == s.root {
			return nil
		}
		// 藏起来的文件夹整个跳过：回收站里的文件不算“最近修改过的文件”
		if hidden(d.Name()) || s.isTrashDir(filepath.Dir(p), d.Name()) {
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			return nil
		}
		if info, err := os.Stat(p); err == nil && !info.IsDir() {
			files = append(files, newEntry(s.root, p, info))
		}
		return nil
	})
	sort.SliceStable(files, func(i, j int) bool { return files[i].MTime.After(files[j].MTime) })
	if len(files) > limit {
		files = files[:limit]
	}
	return files, nil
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
