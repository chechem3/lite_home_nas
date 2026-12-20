package fsx

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"sync"
	"syscall"
)

// Mkdir 在 dir 里新建文件夹；name 可以是多级的（"a/b"），缺的上级会一并建出来。
func (s *Store) Mkdir(dir, name string) (Entry, error) {
	base, err := s.dirPath(dir)
	if err != nil {
		return Entry{}, err
	}
	rel, err := CleanRel(name)
	if err != nil {
		return Entry{}, err
	}
	target := filepath.Join(base, filepath.FromSlash(rel))
	if err := s.checkInside(target); err != nil {
		return Entry{}, err
	}
	if exists(target) {
		return Entry{}, errf(CodeExists, "已经有叫 %s 的文件或文件夹", rel)
	}
	if err := os.MkdirAll(target, 0o775); err != nil {
		return Entry{}, wrapIO(err, "新建文件夹")
	}
	info, err := os.Stat(target)
	if err != nil {
		return Entry{}, wrapIO(err, "新建文件夹")
	}
	return newEntry(s.root, target, info), nil
}

// Rename 给条目改名字；只能改最后一级的名字。
func (s *Store) Rename(path, name string) (Entry, error) {
	src, info, err := s.Stat(path)
	if err != nil {
		return Entry{}, err
	}
	if path == "" {
		return Entry{}, errf(CodeInvalid, "不能给共享目录本身改名")
	}
	name, err = CleanName(name)
	if err != nil {
		return Entry{}, err
	}
	if name == info.Name() {
		return newEntry(s.root, src, info), nil // 名字没变
	}
	dst := filepath.Join(filepath.Dir(src), name)
	if err := s.checkInside(dst); err != nil {
		return Entry{}, err
	}
	if exists(dst) {
		return Entry{}, errf(CodeExists, "同一个文件夹里已经有叫 %s 的文件或文件夹", name)
	}
	if err := os.Rename(src, dst); err != nil {
		return Entry{}, wrapIO(err, "改名")
	}
	info, err = os.Stat(dst)
	if err != nil {
		return Entry{}, wrapIO(err, "改名")
	}
	return newEntry(s.root, dst, info), nil
}

// Move 把 paths 移到 dest 文件夹里。dest 里已经有同名的时不覆盖，自动改成 "名字 (1)"。
// 跨分区没法改名时，退化成先复制再删除。
func (s *Store) Move(paths []string, dest string) error {
	items := dedupe(paths)
	if len(items) == 0 {
		return errf(CodeBadRequest, "没有选中任何条目")
	}
	dst, err := s.dirPath(dest)
	if err != nil {
		return err
	}
	for _, p := range items {
		src, info, err := s.Stat(p)
		if err != nil {
			return err
		}
		if p == "" {
			return errf(CodeInvalid, "不能移动共享目录本身")
		}
		if samePath(filepath.Dir(src), dst) {
			return errf(CodeConflict, "%s 已经在这个文件夹里", info.Name())
		}
		if info.IsDir() && (samePath(dst, src) || under(dst, src)) {
			return errf(CodeConflict, "不能把文件夹移到它自己里面")
		}
		target := uniqueName(dst, info.Name())
		if err := s.checkInside(target); err != nil {
			return err
		}
		err = os.Rename(src, target)
		if errors.Is(err, syscall.EXDEV) {
			if err := copyTree(src, target); err != nil {
				return err
			}
			err = os.RemoveAll(src)
		}
		if err != nil {
			return wrapIO(err, "移动 "+info.Name())
		}
	}
	return nil
}

// Copy 把 paths 复制到 dest 文件夹里（文件夹会连里面的内容一起复制）。
// dest 里已经有同名的时不覆盖，自动改成 "名字 (1)"。
func (s *Store) Copy(paths []string, dest string) error {
	items := dedupe(paths)
	if len(items) == 0 {
		return errf(CodeBadRequest, "没有选中任何条目")
	}
	dst, err := s.dirPath(dest)
	if err != nil {
		return err
	}
	for _, p := range items {
		src, info, err := s.Stat(p)
		if err != nil {
			return err
		}
		if p == "" {
			return errf(CodeInvalid, "不能复制共享目录本身")
		}
		if info.IsDir() && (samePath(dst, src) || under(dst, src)) {
			return errf(CodeConflict, "不能把文件夹复制到它自己里面")
		}
		target := uniqueName(dst, info.Name())
		if err := s.checkInside(target); err != nil {
			return err
		}
		if err := copyTree(src, target); err != nil {
			return err
		}
	}
	return nil
}

// dedupe 去掉重复的路径，保持原来的顺序。
func dedupe(paths []string) []string {
	seen := make(map[string]bool, len(paths))
	out := make([]string, 0, len(paths))
	for _, p := range paths {
		if !seen[p] {
			seen[p] = true
			out = append(out, p)
		}
	}
	return out
}

// copyTree 把 src 复制到 dst（dst 可以带着还不存在的上级目录），保留权限和修改时间。
// 符号链接按它指向的目标当普通文件或文件夹复制。藏起来的那些条目不复制。
func copyTree(src, dst string) error {
	info, err := os.Stat(src)
	if err != nil {
		return wrapIO(err, "读取信息")
	}
	if info.IsDir() {
		if err := os.MkdirAll(dst, info.Mode().Perm()); err != nil {
			return wrapIO(err, "新建文件夹")
		}
		dirents, err := os.ReadDir(src)
		if err != nil {
			return wrapIO(err, "读取文件夹")
		}
		for _, d := range dirents {
			if hidden(d.Name()) {
				continue
			}
			if err := copyTree(filepath.Join(src, d.Name()), filepath.Join(dst, d.Name())); err != nil {
				return err
			}
		}
	} else if err := copyFile(src, dst, info.Mode().Perm()); err != nil {
		return err
	}
	// 保留原来的修改时间。文件系统不让设（NTFS 硬盘上，文件不属于本进程）就保持现在的时间
	if err := chtimes(dst, info.ModTime(), info.ModTime()); err != nil && !fsRefuses(err) {
		return wrapIO(err, "设置修改时间")
	}
	return nil
}

var bufPool = sync.Pool{New: func() any {
	b := make([]byte, 1<<20)
	return &b
}}

// copyFile 复制一个文件；dst 已经存在时不覆盖它，报错。
func copyFile(src, dst string, perm os.FileMode) error {
	in, err := os.Open(src)
	if err != nil {
		return wrapIO(err, "打开文件")
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, perm)
	if err != nil {
		return wrapIO(err, "写入文件")
	}
	buf := bufPool.Get().(*[]byte)
	_, copyErr := io.CopyBuffer(out, in, *buf)
	bufPool.Put(buf)
	closeErr := out.Close()
	if copyErr != nil {
		return wrapIO(copyErr, "写入文件")
	}
	if closeErr != nil {
		return wrapIO(closeErr, "写入文件")
	}
	return nil
}

// treeSize 算一个文件夹里所有文件加起来有多大。
func treeSize(dir string) int64 {
	var total int64
	filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if info, err := d.Info(); err == nil && !d.IsDir() {
			total += info.Size()
		}
		return nil
	})
	return total
}
