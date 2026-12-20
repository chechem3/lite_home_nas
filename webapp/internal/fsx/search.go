package fsx

import (
	"io/fs"
	"os"
	"path/filepath"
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
		if hidden(d.Name()) {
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

// Walk 遍历 path（文件或文件夹）里的每一个文件，对每个文件调用 fn，参数是绝对路径和它的信息。
// 不进符号链接指向的文件夹，免得绕圈；藏起来的文件夹（系统文件夹这些）也不进，里面的文件不会被带走。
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
			if d.Type()&os.ModeSymlink != 0 || hidden(d.Name()) {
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
