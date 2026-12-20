package fsx

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

// TestTrashLeftoverShell 回收站条目里的文件还有程序开着时（NTFS 格式的硬盘上常见），文件夹报“不是空的”、
// 暂时删不掉：彻底删除和清空回收站照样成功，条目从列表里消失；剩下的空壳下次启动时清掉。
func TestTrashLeftoverShell(t *testing.T) {
	s := newTestStore(t)
	for name, content := range map[string]string{"a.txt": "aaa", "b.txt": "bbb", "c.txt": "ccc"} {
		if _, _, err := s.Upload("", name, "", strings.NewReader(content), 0, true, false, nil); err != nil {
			t.Fatal(err)
		}
	}
	ids, err := s.Delete([]string{"a.txt", "b.txt"})
	if err != nil || len(ids) != 2 {
		t.Fatalf("删除：%v %v", err, ids)
	}
	a, b := ids[0], ids[1]
	dirA := filepath.Join(s.trash, a)

	// 换成“里面的文件还开着，文件夹删不掉”的 removeAll：只删掉里面的内容，文件夹本身留着，并报不是空的
	old := removeAll
	t.Cleanup(func() { removeAll = old })
	removeAll = func(path string) error {
		entries, _ := os.ReadDir(path)
		for _, e := range entries {
			_ = os.RemoveAll(filepath.Join(path, e.Name()))
		}
		return &os.PathError{Op: "unlinkat", Path: path, Err: syscall.ENOTEMPTY}
	}
	if err := s.TrashDelete([]string{a}); err != nil {
		t.Fatalf("文件夹暂时删不掉时，彻底删除应该照样成功：%v", err)
	}
	if exists(filepath.Join(dirA, "meta.json")) || exists(filepath.Join(dirA, "item")) {
		t.Fatal("里面的内容应该已经删掉")
	}
	if !exists(dirA) {
		t.Fatal("模拟得不对：文件夹本身应该还留着")
	}
	if list, err := s.TrashList(); err != nil || len(list) != 1 || list[0].ID != b {
		t.Fatalf("彻底删除以后列表里应该只剩 b.txt：%v %v", err, list)
	}
	if err := s.EmptyTrash(); err != nil {
		t.Fatalf("文件夹暂时删不掉时，清空回收站应该照样成功：%v", err)
	}
	if list, err := s.TrashList(); err != nil || len(list) != 0 {
		t.Fatalf("清空以后列表应该是空的：%v %v", err, list)
	}

	// 别的错误照常报出来
	cIDs, err := s.Delete([]string{"c.txt"})
	if err != nil || len(cIDs) != 1 {
		t.Fatalf("删除：%v %v", err, cIDs)
	}
	removeAll = func(string) error { return &os.PathError{Op: "unlinkat", Path: "x", Err: syscall.EACCES} }
	wantErr(t, s.TrashDelete(cIDs), CodeIO)

	// 下次启动：没有 meta.json 的条目（没删完的、剩下的空壳）被清掉，有 meta.json 的不动
	removeAll = old
	if _, err := New(s.root, s.trash); err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{dirA, filepath.Join(s.trash, b), filepath.Join(s.trash, cIDs[0])} {
		if exists(dir) {
			t.Errorf("启动时应该清掉 %s", dir)
		}
	}
	if _, _, err := s.Upload("", "d.txt", "", strings.NewReader("ddd"), 0, true, false, nil); err != nil {
		t.Fatal(err)
	}
	dIDs, err := s.Delete([]string{"d.txt"})
	if err != nil || len(dIDs) != 1 {
		t.Fatalf("删除：%v %v", err, dIDs)
	}
	if _, err := New(s.root, s.trash); err != nil {
		t.Fatal(err)
	}
	if !exists(filepath.Join(s.trash, dIDs[0], "meta.json")) {
		t.Error("正常的回收站条目启动时不能被清掉")
	}
}
