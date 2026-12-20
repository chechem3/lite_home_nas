package fsx

import (
	"errors"
	"os"
	"syscall"
	"time"
)

// 删除文件夹时，里面的文件还有程序开着（见 removeTree）会暂时删不掉：等多试几次，还不行就报错
var (
	removeAll       = os.RemoveAll // 删掉一个文件夹和里面的全部内容。写成变量是为了测试里能换成“文件夹暂时删不掉”的版本
	removeRetryFor  = 2 * time.Second
	removeRetryWait = 200 * time.Millisecond // 两次尝试之间等多久
)

// Delete 直接删除 paths（文件或文件夹，文件夹连里面的内容一起）。没有回收站，删掉就找不回来。
func (s *Store) Delete(paths []string) error {
	items := dedupe(paths)
	if len(items) == 0 {
		return errf(CodeBadRequest, "没有选中任何条目")
	}
	for _, p := range items {
		src, info, err := s.Stat(p)
		if err != nil {
			return err
		}
		if p == "" {
			return errf(CodeInvalid, "不能删除共享目录本身")
		}
		if err := removeTree(src, info); err != nil {
			return wrapIO(err, "删除 "+info.Name())
		}
	}
	return nil
}

// removeTree 删掉一个条目；是文件夹就连里面的内容一起删。
//
// NTFS 格式的硬盘（ntfs-3g）上，一个文件要等最后一个打开它的程序关掉，名字才真正从文件夹里消失。
// Windows 那边通过共享刚读过文件夹里的文件时，这个文件夹会暂时报“不是空的”：稍等再试，最多 removeRetryFor。
// 到时候还删不掉就报冲突（带上原因，界面好告诉人），不会出现“界面说删了、东西还在”。
func removeTree(path string, info os.FileInfo) error {
	if !info.IsDir() {
		return os.Remove(path)
	}
	deadline := time.Now().Add(removeRetryFor)
	for {
		err := removeAll(path)
		if err == nil || !stillOpen(err) {
			return err
		}
		if !time.Now().Before(deadline) {
			return errf(CodeConflict, "还有程序在打开里面的文件，稍后再试")
		}
		time.Sleep(removeRetryWait)
	}
}

// stillOpen 报告删除文件夹失败的错误是不是“里面的文件还有程序开着”（见 removeTree）：
// 这种文件删掉以后名字还占着位置，文件夹报“不是空的”。
func stillOpen(err error) bool {
	return errors.Is(err, syscall.ENOTEMPTY) || errors.Is(err, syscall.EBUSY)
}
