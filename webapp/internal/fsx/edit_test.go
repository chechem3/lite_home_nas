package fsx

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// partFiles 列出 dir（递归）里所有上传、编辑留下的临时文件；保存成功或失败以后都不该有。
func partFiles(t *testing.T, dir string) []string {
	t.Helper()
	var out []string
	filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() && strings.HasSuffix(d.Name(), ".part") {
			out = append(out, p)
		}
		return nil
	})
	return out
}

func TestCreateFile(t *testing.T) {
	s := newTestStore(t)

	e, err := s.CreateFile("", "笔记.txt")
	if err != nil {
		t.Fatalf("新建文件：%v", err)
	}
	if e.Name != "笔记.txt" || e.Type != "file" || e.Size != 0 || e.Path != "笔记.txt" {
		t.Fatalf("新建出来的条目不对：%+v", e)
	}
	data, err := os.ReadFile(filepath.Join(s.root, "笔记.txt"))
	if err != nil || len(data) != 0 {
		t.Fatalf("新建的文件应该是空的：%q, %v", data, err)
	}

	// 已经有同名的文件：不覆盖
	writeFile(t, filepath.Join(s.root, "已有.txt"), "原来的内容")
	_, err = s.CreateFile("", "已有.txt")
	wantErr(t, err, CodeExists)
	if data, _ := os.ReadFile(filepath.Join(s.root, "已有.txt")); string(data) != "原来的内容" {
		t.Fatalf("已经存在的文件被改动了：%q", data)
	}

	// 已经有同名的文件夹：也不行
	if _, err := s.Mkdir("", "文件夹"); err != nil {
		t.Fatal(err)
	}
	_, err = s.CreateFile("", "文件夹")
	wantErr(t, err, CodeExists)

	// 名字不能带路径分隔符，不能是点
	_, err = s.CreateFile("", "a/b.txt")
	wantErr(t, err, CodeInvalid)
	_, err = s.CreateFile("", "..")
	wantErr(t, err, CodeInvalid)

	// 在子文件夹里新建；文件夹不存在时报不存在
	if _, err := s.CreateFile("文件夹", "里面.md"); err != nil {
		t.Fatalf("在子文件夹里新建：%v", err)
	}
	if _, err := os.Stat(filepath.Join(s.root, "文件夹", "里面.md")); err != nil {
		t.Fatalf("子文件夹里的文件不在：%v", err)
	}
	_, err = s.CreateFile("不存在的文件夹", "x.txt")
	wantErr(t, err, CodeNotFound)
}

func TestSaveText(t *testing.T) {
	s := newTestStore(t)
	path := filepath.Join(s.root, "a", "笔记.txt")
	writeFile(t, path, "第一行\n")
	before := s.now().Add(-time.Hour)

	e, err := s.SaveText("a/笔记.txt", "第一行\n第二行 你好\n", time.Time{})
	if err != nil {
		t.Fatalf("保存：%v", err)
	}
	data, _ := os.ReadFile(path)
	if string(data) != "第一行\n第二行 你好\n" {
		t.Fatalf("保存后的内容不对：%q", data)
	}
	if e.Name != "笔记.txt" || e.Path != "a/笔记.txt" || e.Type != "file" || e.Size != int64(len(data)) {
		t.Fatalf("保存后返回的条目不对：%+v", e)
	}
	if e.MTime.Before(before) {
		t.Fatalf("修改时间应该是保存的时间，实际是 %v", e.MTime)
	}
	if left := partFiles(t, s.root); len(left) != 0 {
		t.Fatalf("保存以后还留着临时文件：%v", left)
	}

	// 带着正确的修改时间：能保存，返回新的修改时间
	e2, err := s.SaveText("a/笔记.txt", "改过了\n", e.MTime)
	if err != nil {
		t.Fatalf("带着正确的修改时间保存：%v", err)
	}
	// 保存一次修改时间就该往前走一次（它是“版本”的标识：带着旧的时间来保存会被当成别处改过了）
	if e2.MTime.Before(e.MTime) {
		t.Fatalf("保存以后修改时间反而变早了：%v → %v", e.MTime, e2.MTime)
	}

	// 带着旧的修改时间：别处改过了，拒绝，内容不变
	_, err = s.SaveText("a/笔记.txt", "要盖掉的内容\n", e.MTime)
	wantErr(t, err, CodeConflict)
	if data, _ := os.ReadFile(path); string(data) != "改过了\n" {
		t.Fatalf("冲突时内容被改了：%q", data)
	}
	if left := partFiles(t, s.root); len(left) != 0 {
		t.Fatalf("冲突以后还留着临时文件：%v", left)
	}
}

func TestSaveTextRefuses(t *testing.T) {
	s := newTestStore(t)
	writeFile(t, filepath.Join(s.root, "笔记.txt"), "内容\n")
	writeFile(t, filepath.Join(s.root, "图片.png"), "\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR")
	if _, err := s.Mkdir("", "文件夹"); err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		what, path, text string
		code             string
	}{
		{"文件夹", "文件夹", "x", CodeNotDir},
		{"共享目录本身", "", "x", CodeNotDir},
		{"不存在的文件", "没有这个.txt", "x", CodeNotFound},
		{"越界的路径", "../x.txt", "x", CodeInvalid},
		{"不是文本文件", "图片.png", "x", CodeUnsupported},
		{"内容太大", "笔记.txt", strings.Repeat("字", TextLimit/3+1), CodeTooLarge},
	}
	for _, c := range cases {
		_, err := s.SaveText(c.path, c.text, time.Time{})
		if err == nil {
			t.Errorf("%s：应该报错", c.what)
			continue
		}
		wantErr(t, err, c.code)
	}
	if data, _ := os.ReadFile(filepath.Join(s.root, "笔记.txt")); string(data) != "内容\n" {
		t.Fatalf("被拒绝的那些保存改动了文件：%q", data)
	}
	if left := partFiles(t, s.root); len(left) != 0 {
		t.Fatalf("被拒绝的保存留下了临时文件：%v", left)
	}
}

func TestSaveTextKeepsOriginalOnFailure(t *testing.T) {
	s := newTestStore(t)
	path := filepath.Join(s.root, "笔记.txt")
	writeFile(t, path, "原来的内容\n")

	// 改名那一步失败：原文件不变，临时文件删掉
	renamed := ""
	origRename := renameFile
	renameFile = func(old, new string) error {
		renamed = filepath.Base(old)
		return errors.New("磁盘满了")
	}
	t.Cleanup(func() { renameFile = origRename })

	_, err := s.SaveText("笔记.txt", "新的内容\n", time.Time{})
	if err == nil {
		t.Fatal("改名失败了却没报错")
	}
	wantErr(t, err, CodeIO)
	if !strings.HasPrefix(renamed, ".笔记.txt.edit-") || !strings.HasSuffix(renamed, ".part") {
		t.Fatalf("应该先把内容写进 .名字.edit-….part，实际是 %q", renamed)
	}
	if data, _ := os.ReadFile(path); string(data) != "原来的内容\n" {
		t.Fatalf("失败以后原文件被改了：%q", data)
	}
	if left := partFiles(t, s.root); len(left) != 0 {
		t.Fatalf("失败以后还留着临时文件：%v", left)
	}

	// 原文件被别的程序打开、替换不了（NTFS 盘上会这样）：回“冲突”并说明原因，同样不碰原文件
	renameFile = func(old, new string) error {
		return &os.LinkError{Op: "rename", Old: old, New: new, Err: syscall.EBUSY}
	}
	_, err = s.SaveText("笔记.txt", "新的内容\n", time.Time{})
	wantErr(t, err, CodeConflict)
	if !strings.Contains(err.Error(), "打开") {
		t.Fatalf("冲突的提示应该说明原因，实际是：%v", err)
	}
	if data, _ := os.ReadFile(path); string(data) != "原来的内容\n" {
		t.Fatalf("替换不了时原文件被改了：%q", data)
	}
	if left := partFiles(t, s.root); len(left) != 0 {
		t.Fatalf("替换不了时还留着临时文件：%v", left)
	}
}

func TestSaveTextDetectsChangeDuringWrite(t *testing.T) {
	// 写临时文件的那一小段时间里文件被别处改了：替换前再核对一次修改时间，照样拒绝
	s := newTestStore(t)
	path := filepath.Join(s.root, "笔记.txt")
	writeFile(t, path, "开始编辑时的内容\n")
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	seen := info.ModTime()

	origWrite := writeNewFile
	writeNewFile = func(p string, data []byte) error {
		if err := origWrite(p, data); err != nil {
			return err
		}
		writeFile(t, path, "别处改过的内容\n")
		return nil
	}
	t.Cleanup(func() { writeNewFile = origWrite })

	_, err = s.SaveText("笔记.txt", "要保存的内容\n", seen)
	wantErr(t, err, CodeConflict)
	if data, _ := os.ReadFile(path); string(data) != "别处改过的内容\n" {
		t.Fatalf("别处的修改被盖掉了：%q", data)
	}
}
