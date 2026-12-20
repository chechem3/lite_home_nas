package fsx

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

// TestDeletePermanent 没有回收站：删除就是直接把硬盘上的东西删掉，文件夹连里面的内容一起；没选中的不动。
func TestDeletePermanent(t *testing.T) {
	s := newTestStore(t)
	writeFile(t, filepath.Join(s.root, "one.txt"), "1")
	writeFile(t, filepath.Join(s.root, "dir", "two.txt"), "22")
	writeFile(t, filepath.Join(s.root, "dir", "sub", "three.txt"), "333")
	writeFile(t, filepath.Join(s.root, "keep.txt"), "k")

	if err := s.Delete([]string{"one.txt", "dir", "dir"}); err != nil {
		t.Fatalf("删除：%v", err)
	}
	for _, p := range []string{"one.txt", "dir"} {
		if _, _, err := s.Stat(p); err == nil {
			t.Errorf("删除后 %s 还在", p)
		} else {
			wantErr(t, err, CodeNotFound)
		}
	}
	if _, _, err := s.Stat("keep.txt"); err != nil {
		t.Fatalf("没选中的不能被删掉：%v", err)
	}

	// 出错的情况
	wantErr(t, s.Delete([]string{".."}), CodeInvalid)
	wantErr(t, s.Delete([]string{""}), CodeInvalid)
	wantErr(t, s.Delete([]string{"nope"}), CodeNotFound)
	wantErr(t, s.Delete(nil), CodeBadRequest)
	// 共享目录本身和没选中的文件都还在
	entries, err := s.List("", "name", "asc")
	if err != nil || join(names(entries)...) != "keep.txt" {
		t.Fatalf("根目录里应该只剩 keep.txt：%v %v", err, names(entries))
	}
}

// TestDeleteWaitsForOpenFiles 文件夹里的文件还有程序开着时（NTFS 格式的硬盘上常见），文件夹暂时报“不是空的”、
// 删不掉：删除会稍等再试，试成了就算成功；等到头还不行就带着原因报冲突，不会报成成功。别的错误不重试。
func TestDeleteWaitsForOpenFiles(t *testing.T) {
	s := newTestStore(t)
	writeFile(t, filepath.Join(s.root, "d", "a.txt"), "aaa")
	writeFile(t, filepath.Join(s.root, "e", "b.txt"), "bb")
	real := removeAll
	oldFor, oldWait := removeRetryFor, removeRetryWait
	removeRetryFor, removeRetryWait = time.Second, 0 // 测试里不真的等
	t.Cleanup(func() {
		removeAll, removeRetryFor, removeRetryWait = real, oldFor, oldWait
	})
	notEmpty := func(path string) error {
		return &os.PathError{Op: "unlinkat", Path: path, Err: syscall.ENOTEMPTY}
	}
	calls := 0
	fails := 0 // 接下来这么多次删除报“不是空的”
	removeAll = func(path string) error {
		calls++
		if fails > 0 {
			fails--
			return notEmpty(path)
		}
		return real(path)
	}

	// 前两次删不掉，第三次删掉了：成功
	fails = 2
	if err := s.Delete([]string{"d"}); err != nil {
		t.Fatalf("重试以后应该删掉：%v", err)
	}
	if calls != 3 || exists(filepath.Join(s.root, "d")) {
		t.Fatalf("应试 3 次并删掉文件夹：试了 %d 次，还在：%v", calls, exists(filepath.Join(s.root, "d")))
	}

	// 一直删不掉：试了几次以后放弃，报冲突并说明原因
	removeRetryFor = 5 * time.Millisecond
	calls = 0
	removeAll = func(path string) error {
		calls++
		return notEmpty(path)
	}
	wantErr(t, s.Delete([]string{"e"}), CodeConflict)
	if calls < 2 {
		t.Fatalf("放弃之前应该多试几次：试了 %d 次", calls)
	}
	if !exists(filepath.Join(s.root, "e")) {
		t.Fatal("模拟得不对：文件夹应该还在")
	}

	// 别的错误不重试，照常报出来
	calls = 0
	removeAll = func(string) error {
		calls++
		return &os.PathError{Op: "unlinkat", Path: "x", Err: syscall.EACCES}
	}
	wantErr(t, s.Delete([]string{"e"}), CodeIO)
	if calls != 1 {
		t.Fatalf("别的错误不该重试：试了 %d 次", calls)
	}
}

// TestSystemFoldersHidden NTFS 盘（Windows 格式的移动硬盘）上的系统文件夹，以及以前回收站留下的 .trash
// （部署时里面还有东西、没被清掉的那种），列目录看不到；搜索、遍历（打包也靠它）都不带上。
// 名字像它们、但不是它们的条目不受影响。
func TestSystemFoldersHidden(t *testing.T) {
	s := newTestStore(t)
	writeFile(t, filepath.Join(s.root, "keep.txt"), "kkk")
	writeFile(t, filepath.Join(s.root, "$RECYCLE.BIN", "old.txt"), "junk")
	writeFile(t, filepath.Join(s.root, "System Volume Information", "x.txt"), "junk")
	writeFile(t, filepath.Join(s.root, ".trash", "1-abcd0000", "item", "gone.txt"), "deleted long ago")
	// NTFS 盘上删掉一个还有程序开着的文件时，驱动先留下这么一个名字（真机上见过）
	writeFile(t, filepath.Join(s.root, ".fuse_hidden0002110700000088"), "pending delete")
	if err := os.Mkdir(filepath.Join(s.root, ".trash-old"), 0o775); err != nil {
		t.Fatal(err)
	}

	entries, err := s.List("", "name", "asc")
	if err != nil || join(names(entries)...) != ".trash-old|keep.txt" {
		t.Fatalf("根目录里不应该有系统文件夹：%v %v", err, names(entries))
	}
	found, _, err := s.Search("txt", "", 100, time.Second)
	if err != nil || join(names(found)...) != "keep.txt" {
		t.Fatalf("搜索不应该带上系统文件夹里的文件：%v %v", err, names(found))
	}
	var seen []string
	err = s.Walk("", func(abs string, info os.FileInfo) error {
		seen = append(seen, info.Name())
		return nil
	})
	if err != nil || join(seen...) != "keep.txt" {
		t.Fatalf("Walk 根目录：%v %v", err, seen)
	}
}
