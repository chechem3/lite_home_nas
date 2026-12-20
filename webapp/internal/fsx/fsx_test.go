package fsx

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func newTestStore(t *testing.T) *Store {
	t.Helper()
	base := t.TempDir()
	if err := os.MkdirAll(filepath.Join(base, "share"), 0o775); err != nil {
		t.Fatal(err)
	}
	s, err := New(filepath.Join(base, "share"), filepath.Join(base, "trash"))
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o775); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o664); err != nil {
		t.Fatal(err)
	}
}

func names(entries []Entry) []string {
	out := make([]string, len(entries))
	for i, e := range entries {
		out[i] = e.Name
	}
	return out
}

func join(names ...string) string { return strings.Join(names, "|") }

func wantErr(t *testing.T, err error, code string) {
	t.Helper()
	if err == nil {
		t.Fatalf("期望报错 %s，实际没报错", code)
	}
	var e *Error
	if !errors.As(err, &e) || e.Code != code {
		t.Fatalf("期望错误码 %s，实际是 %v", code, err)
	}
}

func TestCleanRelAndName(t *testing.T) {
	for _, p := range []string{"", "a", "a/b", "照片 2026/ IMG_1.jpg", ".hidden", "a..b", "名字(1).txt"} {
		if got, err := CleanRel(p); err != nil || got != p {
			t.Errorf("CleanRel(%q) = %q, %v；期望原样返回", p, got, err)
		}
	}
	for _, p := range []string{"/etc/passwd", "a/", "/a", "a//b", ".", "..", "a/../b", "a/./b", "../x", `a\b`, "a\x00b", "a/.."} {
		if _, err := CleanRel(p); err == nil {
			t.Errorf("CleanRel(%q) 没有报错", p)
		} else {
			wantErr(t, err, CodeInvalid)
		}
	}
	for _, n := range []string{"新建文件夹", "a b", ".hidden", "名字(1).txt"} {
		if got, err := CleanName(n); err != nil || got != n {
			t.Errorf("CleanName(%q) = %q, %v", n, got, err)
		}
	}
	for _, n := range []string{"", "   ", "a/b", `a\b`, ".", "..", "a\x00"} {
		_, err := CleanName(n)
		if err == nil {
			t.Errorf("CleanName(%q) 没有报错", n)
		} else {
			wantErr(t, err, CodeInvalid)
		}
	}
}

func TestListSortsAndHides(t *testing.T) {
	s := newTestStore(t)
	writeFile(t, filepath.Join(s.root, "b.txt"), "22")
	writeFile(t, filepath.Join(s.root, "A.txt"), "1")
	writeFile(t, filepath.Join(s.root, "._A.txt"), "junk")
	writeFile(t, filepath.Join(s.root, "Thumbs.db"), "x")
	writeFile(t, filepath.Join(s.root, ".b.txt.u1.part"), "x")
	// 回收站文件夹和 NTFS 盘上的系统文件夹也藏起来
	for _, d := range []string{".trash", "$RECYCLE.BIN", "System Volume Information"} {
		if err := os.Mkdir(filepath.Join(s.root, d), 0o775); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(s.root, "zdir"), 0o775); err != nil {
		t.Fatal(err)
	}
	old := time.Date(2020, 1, 1, 0, 0, 0, 0, time.Local)
	if err := os.Chtimes(filepath.Join(s.root, "b.txt"), old, old); err != nil {
		t.Fatal(err)
	}

	entries, err := s.List("", "name", "asc")
	if err != nil {
		t.Fatal(err)
	}
	if got := join(names(entries)...); got != "zdir|A.txt|b.txt" {
		t.Fatalf("按名称升序：%s", got)
	}
	entries, _ = s.List("", "name", "desc")
	if got := join(names(entries)...); got != "zdir|b.txt|A.txt" {
		t.Fatalf("按名称降序，文件夹仍应在前：%s", got)
	}
	entries, _ = s.List("", "size", "asc")
	if got := join(names(entries)...); got != "zdir|A.txt|b.txt" {
		t.Fatalf("按大小升序：%s", got)
	}
	entries, _ = s.List("", "mtime", "desc")
	if got := join(names(entries)...); got != "zdir|A.txt|b.txt" {
		t.Fatalf("按时间降序：%s", got)
	}
	if _, err := s.List("A.txt", "name", "asc"); err == nil {
		t.Fatal("列一个文件应该报错")
	} else {
		wantErr(t, err, CodeNotDir)
	}
	_, err = s.List("nope", "name", "asc")
	wantErr(t, err, CodeNotFound)
}

func TestMkdirRenameMoveCopy(t *testing.T) {
	s := newTestStore(t)

	e, err := s.Mkdir("", "新建")
	if err != nil || e.Type != "dir" || e.Path != "新建" {
		t.Fatalf("新建文件夹：%v %+v", err, e)
	}
	_, err = s.Mkdir("", "新建")
	wantErr(t, err, CodeExists)
	if _, err := s.Mkdir("", "a/b/c"); err != nil {
		t.Fatal(err)
	}
	_, err = s.Mkdir("", "a/b/c/../d")
	wantErr(t, err, CodeInvalid)

	e, err = s.Rename("a/b/c", "d")
	if err != nil || e.Path != "a/b/d" {
		t.Fatalf("改名：%v %+v", err, e)
	}
	writeFile(t, filepath.Join(s.root, "a", "b", "x.txt"), "x")
	_, err = s.Rename("a/b/d", "x.txt")
	wantErr(t, err, CodeExists)
	_, err = s.Rename("a/b/x.txt", "y/z.txt")
	wantErr(t, err, CodeInvalid)
	_, err = s.Rename("", "root")
	wantErr(t, err, CodeInvalid)

	if err := s.Move([]string{"a/b/d"}, "新建"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.Stat("新建/d"); err != nil {
		t.Fatalf("移动后新位置找不到：%v", err)
	}
	if _, _, err := s.Stat("a/b/d"); err == nil {
		t.Fatal("移动后旧位置还在")
	}
	err = s.Move([]string{"新建"}, "新建")
	wantErr(t, err, CodeConflict)
	err = s.Move([]string{"a"}, "a/b")
	wantErr(t, err, CodeConflict)
	err = s.Move([]string{""}, "新建")
	wantErr(t, err, CodeInvalid)
	err = s.Move(nil, "新建")
	wantErr(t, err, CodeBadRequest)

	if err := s.Copy([]string{"新建/d", "a/b/x.txt"}, "a/b"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.Stat("新建/d"); err != nil {
		t.Fatal("复制不该删掉原来的")
	}
	for _, p := range []string{"a/b/d", "a/b/x (1).txt"} {
		if _, _, err := s.Stat(p); err != nil {
			t.Fatalf("复制后找不到 %s：%v", p, err)
		}
	}
	err = s.Copy([]string{"a"}, "a/b")
	wantErr(t, err, CodeConflict)

	// 文件夹连内容一起移动
	writeFile(t, filepath.Join(s.root, "a", "b", "x.txt"), "hello")
	if err := s.Move([]string{"a/b"}, ""); err != nil {
		t.Fatal(err)
	}
	content, err := os.ReadFile(filepath.Join(s.root, "b", "x.txt"))
	if err != nil || string(content) != "hello" {
		t.Fatalf("移动文件夹后内容不对：%v %q", err, content)
	}
}

func TestTrash(t *testing.T) {
	s := newTestStore(t)
	writeFile(t, filepath.Join(s.root, "one.txt"), "1")
	writeFile(t, filepath.Join(s.root, "dir", "two.txt"), "22")
	writeFile(t, filepath.Join(s.root, ".one.txt.u9.part"), "half")

	ids, err := s.Delete([]string{"one.txt", "dir", "dir"})
	if err != nil || len(ids) != 2 {
		t.Fatalf("删除：%v %v", err, ids)
	}
	if _, _, err := s.Stat("one.txt"); err == nil {
		t.Fatal("删除后文件还在共享目录里")
	}
	_, err = s.Delete([]string{".."})
	wantErr(t, err, CodeInvalid)
	_, err = s.Delete([]string{""})
	wantErr(t, err, CodeInvalid)

	list, err := s.TrashList()
	if err != nil || len(list) != 2 {
		t.Fatalf("回收站列表：%v %+v", err, list)
	}
	if list[0].Path != "dir" || !list[0].IsDir || list[0].Size != 2 || list[0].Name != "dir" {
		t.Fatalf("回收站条目不对：%+v", list[0])
	}
	if list[1].Path != "one.txt" || list[1].Size != 1 {
		t.Fatalf("回收站条目不对：%+v", list[1])
	}

	paths, err := s.Restore([]string{ids[0]})
	if err != nil || len(paths) != 1 || paths[0] != "one.txt" {
		t.Fatalf("恢复：%v %v", err, paths)
	}
	if c, err := os.ReadFile(filepath.Join(s.root, "one.txt")); err != nil || string(c) != "1" {
		t.Fatalf("恢复后内容不对：%v %q", err, c)
	}
	if list, _ := s.TrashList(); len(list) != 1 {
		t.Fatalf("恢复后回收站应剩 1 项：%+v", list)
	}
	_, err = s.Restore([]string{"1-deadbeef"})
	wantErr(t, err, CodeNotFound)
	_, err = s.Restore([]string{"../x"})
	wantErr(t, err, CodeNotFound)

	// 原位置被占用：恢复成 "名字 (1)"
	ids2, err := s.Delete([]string{"one.txt"})
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(s.root, "one.txt"), "new")
	if paths, err := s.Restore(ids2); err != nil || paths[0] != "one (1).txt" {
		t.Fatalf("原位置被占时应恢复成 one (1).txt：%v %v", err, paths)
	}

	if err := s.TrashDelete([]string{ids[1]}); err != nil {
		t.Fatal(err)
	}
	if list, _ := s.TrashList(); len(list) != 0 {
		t.Fatalf("彻底删除后回收站应为空：%+v", list)
	}
	// 上传到一半的临时文件不会被当成回收站条目或共享目录里的文件
	entries, _ := s.List("", "name", "asc")
	if got := join(names(entries)...); got != "one (1).txt|one.txt" {
		t.Fatalf("临时文件不该出现在列表里：%s", got)
	}

	writeFile(t, filepath.Join(s.root, "three.txt"), "3")
	if _, err := s.Delete([]string{"three.txt"}); err != nil {
		t.Fatal(err)
	}
	if err := s.EmptyTrash(); err != nil {
		t.Fatal(err)
	}
	if list, _ := s.TrashList(); len(list) != 0 {
		t.Fatalf("清空后回收站应为空：%+v", list)
	}
}

func TestSearchAndRecent(t *testing.T) {
	s := newTestStore(t)
	writeFile(t, filepath.Join(s.root, "照片", "IMG_0001.jpg"), "a")
	writeFile(t, filepath.Join(s.root, "照片", "2026", "img_0002.jpg"), "bb")
	writeFile(t, filepath.Join(s.root, "文档", "说明.txt"), "ccc")
	base := time.Date(2020, 1, 1, 0, 0, 0, 0, time.Local)
	for i, p := range []string{"照片/IMG_0001.jpg", "文档/说明.txt", "照片/2026/img_0002.jpg"} {
		m := base.Add(time.Duration(i) * time.Hour)
		if err := os.Chtimes(filepath.Join(s.root, filepath.FromSlash(p)), m, m); err != nil {
			t.Fatal(err)
		}
	}

	got, complete, err := s.Search("img", "", 100, time.Second)
	if err != nil || !complete || len(got) != 2 || got[0].Path != "照片/2026/img_0002.jpg" || got[1].Path != "照片/IMG_0001.jpg" {
		t.Fatalf("搜索 img：%v %v %+v", err, complete, got)
	}
	// 达到 limit 条就停，并说明没搜完
	got, complete, _ = s.Search("img", "照片", 1, time.Second)
	if complete || len(got) != 1 {
		t.Fatalf("limit=1 应只返回 1 条，并说明没搜完：%v %+v", complete, got)
	}
	got, complete, _ = s.Search("说明", "", 0, time.Second)
	if !complete || len(got) != 1 || got[0].Type != "file" {
		t.Fatalf("搜索中文：%v %+v", complete, got)
	}
	got, complete, _ = s.Search("nothing-here", "", 0, time.Second)
	if !complete || got == nil || len(got) != 0 {
		t.Fatalf("搜不到时应返回空列表：%v %+v", complete, got)
	}
	_, _, err = s.Search("  ", "", 0, time.Second)
	wantErr(t, err, CodeBadRequest)

	recent, complete, err := s.Recent(10, time.Second)
	if err != nil || !complete || len(recent) != 3 || recent[0].Path != "照片/2026/img_0002.jpg" || recent[2].Path != "照片/IMG_0001.jpg" {
		t.Fatalf("最近文件应从新到旧：%v %v %+v", err, complete, recent)
	}
	if recent, _, _ := s.Recent(2, time.Second); len(recent) != 2 {
		t.Fatalf("limit=2 应只返回 2 条：%+v", recent)
	}
}

// TestRecentTimeLimit 最近文件不是全盘都看：时间不够时按文件夹的修改时间从新到旧看，看完的只有排在前面的一部分，
// 并说明没看完。
func TestRecentTimeLimit(t *testing.T) {
	s := newTestStore(t)
	writeFile(t, filepath.Join(s.root, "a-old", "f.txt"), "1")
	writeFile(t, filepath.Join(s.root, "b-new", "g.txt"), "2")
	day := func(n int) time.Time { return time.Date(2020, 1, n, 0, 0, 0, 0, time.Local) }
	// 文件夹的修改时间和里面文件的修改时间故意错开：按文件夹的修改时间决定先看谁
	for path, m := range map[string]time.Time{
		"a-old":       day(1),
		"a-old/f.txt": day(30), // a-old 里的文件更新
		"b-new":       day(20),
		"b-new/g.txt": day(2),
	} {
		if err := os.Chtimes(filepath.Join(s.root, filepath.FromSlash(path)), m, m); err != nil {
			t.Fatal(err)
		}
	}
	// 时间只够看完共享目录和排在最前面的那一个文件夹
	calls := 0
	s.now = func() time.Time {
		calls++
		if calls > 3 {
			return time.Now().Add(time.Hour)
		}
		return time.Now()
	}
	recent, complete, err := s.Recent(10, time.Second)
	if err != nil || complete {
		t.Fatalf("时间到了还没看完，应该说明没看完：%v %v", err, complete)
	}
	// b-new 的修改时间比 a-old 新，所以先看它；里面的文件虽然更旧，也在结果里
	if len(recent) != 1 || recent[0].Path != "b-new/g.txt" {
		t.Fatalf("应先看修改时间更新的文件夹：%+v", recent)
	}
}

func TestUpload(t *testing.T) {
	s := newTestStore(t)
	put := func(dir, name, uid string, data string, offset int64, done, overwrite bool) (Entry, int64, error) {
		return s.Upload(dir, name, uid, strings.NewReader(data), offset, done, overwrite, nil)
	}

	// 整个文件一次传完
	e, _, err := put("", "a.bin", "u1", "0123456789", 0, true, false)
	if err != nil || e.Size != 10 || e.Path != "a.bin" || e.Type != "file" {
		t.Fatalf("一次传完：%v %+v", err, e)
	}
	// 同名不覆盖，自动改名
	e, _, err = put("", "a.bin", "u2", "x", 0, true, false)
	if err != nil || e.Path != "a (1).bin" {
		t.Fatalf("同名应自动改名：%v %+v", err, e)
	}
	// overwrite=1 才覆盖
	e, _, err = put("", "a (1).bin", "u3", "yy", 0, true, true)
	if err != nil || e.Path != "a (1).bin" || e.Size != 2 {
		t.Fatalf("覆盖：%v %+v", err, e)
	}

	// 分片：先传前 4 个字节
	_, size, err := put("", "b.bin", "u4", "0123", 0, false, false)
	if err != nil || size != 4 {
		t.Fatalf("第一片：%v %d", err, size)
	}
	got, err := s.UploadStatus("", "b.bin", "u4")
	if err != nil || got != 4 {
		t.Fatalf("查询进度：%v %d", err, got)
	}
	// 位置对不上
	_, _, err = put("", "b.bin", "u4", "x", 3, false, false)
	wantErr(t, err, CodeConflict)
	// 续传剩下的并结束
	e, _, err = put("", "b.bin", "u4", "456789", 4, true, false)
	if err != nil || e.Size != 10 {
		t.Fatalf("续传完成：%v %+v", err, e)
	}
	c, _ := os.ReadFile(filepath.Join(s.root, "b.bin"))
	if string(c) != "0123456789" {
		t.Fatalf("续传后内容不对：%q", c)
	}
	// 没有 uid 的上传和有 uid 的互不干扰
	_, _, err = put("", "b.bin", "", "abc", 0, true, true)
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := s.UploadStatus("", "b.bin", "u4"); got != 0 {
		t.Fatalf("传完以后临时文件应消失：%d", got)
	}

	// 换了 uid 就不会接上旧的半截数据
	put("", "c.bin", "old", "0123456789", 0, false, false)
	if n, _ := s.UploadStatus("", "c.bin", "new"); n != 0 {
		t.Fatalf("新的上传标识应从 0 开始：%d", n)
	}
	if err := s.AbortUpload("", "c.bin", "old"); err != nil {
		t.Fatal(err)
	}
	if n, _ := s.UploadStatus("", "c.bin", "old"); n != 0 {
		t.Fatalf("取消后临时文件应删除：%d", n)
	}

	// 带子路径的名字：整个文件夹上传
	e, _, err = put("", "子目录/更深/d.txt", "", "d", 0, true, false)
	if err != nil || e.Path != "子目录/更深/d.txt" {
		t.Fatalf("带子路径：%v %+v", err, e)
	}
	// 保留手机上的修改时间
	m := time.Date(2021, 5, 6, 7, 8, 9, 0, time.UTC)
	_, _, err = s.Upload("", "e.txt", "", strings.NewReader("e"), 0, true, false, &m)
	if err != nil {
		t.Fatal(err)
	}
	_, info, _ := s.Stat("e.txt")
	if info.ModTime().UTC() != m {
		t.Fatalf("修改时间应为 %v，实际 %v", m, info.ModTime().UTC())
	}

	// 出错的情况
	_, _, err = put("", "../x", "", "x", 0, true, false)
	wantErr(t, err, CodeInvalid)
	_, _, err = put("nope", "x", "", "x", 0, true, false)
	wantErr(t, err, CodeNotFound)
	_, _, err = put("", "d", "bad uid!", "x", 0, true, false)
	wantErr(t, err, CodeBadRequest)
	_, _, err = put("", "d", "", "x", -1, true, false)
	wantErr(t, err, CodeBadRequest)
	s.Mkdir("", "isdir")
	_, _, err = put("", "isdir", "", "x", 0, true, false)
	wantErr(t, err, CodeExists)
}

func TestSymlinkCannotEscape(t *testing.T) {
	s := newTestStore(t)
	outside := t.TempDir()
	writeFile(t, filepath.Join(outside, "secret.txt"), "top secret")
	if err := os.Symlink(outside, filepath.Join(s.root, "link")); err != nil {
		t.Skipf("这台机器上建不了符号链接：%v", err)
	}
	// 指向共享目录外面的符号链接：读不到外面的文件
	_, _, err := s.Stat("link/secret.txt")
	wantErr(t, err, CodeInvalid)
	if _, err := s.Open("link"); err == nil {
		t.Fatal("不该打开指向外面的符号链接")
	} else {
		wantErr(t, err, CodeInvalid)
	}
	// 指向共享目录里面的符号链接照常可用
	if err := os.Symlink(filepath.Join(s.root, "real"), filepath.Join(s.root, "alias")); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Mkdir("", "real"); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(s.root, "real", "f.txt"), "ok")
	f, err := s.Open("alias/f.txt")
	if err != nil {
		t.Fatalf("指向目录里面的符号链接应该可用：%v", err)
	}
	f.Close()
}

func TestNewTrashLocation(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, "share")
	if err := os.MkdirAll(root, 0o775); err != nil {
		t.Fatal(err)
	}
	// 回收站放在共享目录外面
	s, err := New(root, filepath.Join(base, "trash"))
	if err != nil || s.trashName != "" {
		t.Fatalf("回收站放在外面应该可以：%v %+v", err, s)
	}
	// 回收站直接放在共享目录下面一层：可以，记下它的名字
	s, err = New(root, filepath.Join(root, ".trash"))
	if err != nil || s.trashName != ".trash" {
		t.Fatalf("回收站直接放在共享目录里面应该可以：%v %+v", err, s)
	}
	if info, err := os.Stat(s.trash); err != nil || !info.IsDir() {
		t.Fatalf("回收站目录应该已经建好：%v", err)
	}
	// 其余几种互相包含的摆法都不行
	for name, trash := range map[string]string{
		"就是共享目录本身":   root,
		"在共享目录里藏得更深": filepath.Join(root, "a", "trash"),
		"把共享目录装在里面":  base,
	} {
		if _, err := New(root, trash); err == nil {
			t.Errorf("%s：应该报错", name)
		}
	}
}

// TestTrashInsideRoot 回收站就放在共享目录里面。板子上用的是这种摆法：硬盘的根目录是共享目录，
// 回收站是它下面的 .trash。删除、恢复照常；但回收站和里面的东西不能当普通文件看到或访问，
// 搜索、最近文件、打包都不带上它。系统文件夹（$RECYCLE.BIN 这些）也一样不带。
func TestTrashInsideRoot(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, "share")
	if err := os.MkdirAll(root, 0o775); err != nil {
		t.Fatal(err)
	}
	s, err := New(root, filepath.Join(root, ".trash"))
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(root, "a.txt"), "aaa")
	writeFile(t, filepath.Join(root, "d", "b.txt"), "bbb")
	writeFile(t, filepath.Join(root, "$RECYCLE.BIN", "old.txt"), "junk")
	writeFile(t, filepath.Join(root, "keep.txt"), "kkk")

	ids, err := s.Delete([]string{"a.txt", "d"})
	if err != nil || len(ids) != 2 {
		t.Fatalf("删除：%v %v", err, ids)
	}
	fileID, dirID := ids[0], ids[1]
	if data, err := os.ReadFile(filepath.Join(s.trash, fileID, "item")); err != nil || string(data) != "aaa" {
		t.Fatalf("删掉的文件应该在回收站里：%v %q", err, data)
	}
	if data, err := os.ReadFile(filepath.Join(s.trash, dirID, "item", "b.txt")); err != nil || string(data) != "bbb" {
		t.Fatalf("删掉的文件夹应该整个在回收站里：%v %q", err, data)
	}
	if list, err := s.TrashList(); err != nil || len(list) != 2 {
		t.Fatalf("回收站列表：%v %v", err, list)
	}

	// 列目录看不到回收站，也看不到系统文件夹
	entries, err := s.List("", "name", "asc")
	if err != nil {
		t.Fatal(err)
	}
	if got := join(names(entries)...); got != "keep.txt" {
		t.Fatalf("根目录里不应该有回收站和系统文件夹：%s", got)
	}
	// 名字像回收站、但不是回收站的条目照常可用
	if _, err := s.Mkdir("", ".trash-old"); err != nil {
		t.Fatalf(".trash-old 是普通文件夹，应该能建：%v", err)
	}
	if _, err := s.Mkdir("", "d2/.trash"); err != nil {
		t.Fatalf("子文件夹里的 .trash 也应该能建：%v", err)
	}

	// 按路径访问回收站和里面的东西都不行，换个大小写也不行
	for _, p := range []string{".trash", ".TRASH", ".trash/" + fileID, ".trash/" + fileID + "/item"} {
		_, _, err := s.Stat(p)
		wantErr(t, err, CodeInvalid)
	}
	_, err = s.Open(".trash/" + fileID + "/item")
	wantErr(t, err, CodeInvalid)
	_, err = s.List(".trash", "name", "asc")
	wantErr(t, err, CodeInvalid)
	_, err = s.Mkdir("", ".trash/x")
	wantErr(t, err, CodeInvalid)
	_, err = s.Mkdir(".trash", "x")
	wantErr(t, err, CodeInvalid)
	_, err = s.Rename(".trash", "x")
	wantErr(t, err, CodeInvalid)
	wantErr(t, s.Move([]string{"keep.txt"}, ".trash"), CodeInvalid)
	wantErr(t, s.Copy([]string{"keep.txt"}, ".trash"), CodeInvalid)
	_, err = s.Delete([]string{".trash"})
	wantErr(t, err, CodeInvalid)
	_, _, err = s.Upload(".trash", "x.txt", "u1", strings.NewReader("x"), 0, true, false, nil)
	wantErr(t, err, CodeInvalid)
	// 上传的文件名可以带子目录：借它把文件放进回收站也不行
	_, _, err = s.Upload("", ".trash/x.txt", "u2", strings.NewReader("x"), 0, true, false, nil)
	wantErr(t, err, CodeInvalid)
	_, err = s.UploadStatus(".trash", "x.txt", "u1")
	wantErr(t, err, CodeInvalid)
	wantErr(t, s.Walk(".trash", func(string, os.FileInfo) error { return nil }), CodeInvalid)
	// 用符号链接绕进回收站也不行
	if err := os.Symlink(s.trash, filepath.Join(root, "link")); err == nil {
		_, err = s.Open("link/" + fileID + "/item")
		wantErr(t, err, CodeInvalid)
		_, err = s.Mkdir("", "link/x")
		wantErr(t, err, CodeInvalid)
	}

	// 搜索、最近文件、遍历都跳过回收站和系统文件夹里的东西
	found, _, err := s.Search("txt", "", 100, time.Second)
	if err != nil || len(found) != 1 || found[0].Name != "keep.txt" {
		t.Fatalf("搜索结果里不应该有回收站里的文件：%v %v", err, names(found))
	}
	recent, _, err := s.Recent(100, time.Second)
	if err != nil || len(recent) != 1 || recent[0].Name != "keep.txt" {
		t.Fatalf("最近文件里不应该有回收站里的文件：%v %v", err, names(recent))
	}
	var seen []string
	err = s.Walk("", func(abs string, info os.FileInfo) error {
		seen = append(seen, s.relPath(abs))
		return nil
	})
	if err != nil || join(seen...) != "keep.txt" {
		t.Fatalf("Walk 根目录：%v %v", err, seen)
	}

	// 恢复：回到原来的位置
	restored, err := s.Restore([]string{fileID, dirID})
	if err != nil || join(restored...) != "a.txt|d" {
		t.Fatalf("恢复：%v %v", err, restored)
	}
	for path, want := range map[string]string{"a.txt": "aaa", "d/b.txt": "bbb"} {
		data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(path)))
		if err != nil || string(data) != want {
			t.Fatalf("恢复后的 %s 不对：%v %q", path, err, data)
		}
	}
	if list, err := s.TrashList(); err != nil || len(list) != 0 {
		t.Fatalf("恢复以后回收站应该是空的：%v %v", err, list)
	}

	// 回收站条目记的原路径落在回收站里面（记录被改过）：不放回去
	ids, err = s.Delete([]string{"keep.txt"})
	if err != nil || len(ids) != 1 {
		t.Fatalf("删除：%v %v", err, ids)
	}
	metaPath := filepath.Join(s.trash, ids[0], "meta.json")
	data, err := os.ReadFile(metaPath)
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, metaPath, strings.Replace(string(data), `"keep.txt"`, `".trash/keep.txt"`, 1))
	_, err = s.Restore(ids)
	wantErr(t, err, CodeInvalid)
}

func TestUniqueName(t *testing.T) {
	dir := t.TempDir()
	if got := uniqueName(dir, "a.txt"); filepath.Base(got) != "a.txt" {
		t.Fatalf("%s", got)
	}
	writeFile(t, filepath.Join(dir, "a.txt"), "x")
	writeFile(t, filepath.Join(dir, "a (1).txt"), "x")
	if got := uniqueName(dir, "a.txt"); filepath.Base(got) != "a (2).txt" {
		t.Fatalf("%s", got)
	}
}

func TestCopyFileRefusesToOverwrite(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "a"), "aaa")
	writeFile(t, filepath.Join(dir, "b"), "bb")
	wantErr(t, copyFile(filepath.Join(dir, "a"), filepath.Join(dir, "b"), 0o664), CodeExists)
}

func TestTreeSizeAndWalk(t *testing.T) {
	s := newTestStore(t)
	writeFile(t, filepath.Join(s.root, "d", "a.txt"), "123")
	writeFile(t, filepath.Join(s.root, "d", "b.txt"), "12345")
	if got := treeSize(filepath.Join(s.root, "d")); got != 8 {
		t.Fatalf("treeSize = %d", got)
	}
	var seen []string
	err := s.Walk("d", func(abs string, info os.FileInfo) error {
		seen = append(seen, info.Name())
		return nil
	})
	if err != nil || join(seen...) != "a.txt|b.txt" {
		t.Fatalf("Walk：%v %v", err, seen)
	}
	seen = nil
	err = s.Walk("d/a.txt", func(abs string, info os.FileInfo) error {
		seen = append(seen, info.Name())
		return nil
	})
	if err != nil || join(seen...) != "a.txt" {
		t.Fatalf("Walk 单个文件：%v %v", err, seen)
	}
	wantErr(t, s.Walk("missing", func(string, os.FileInfo) error { return nil }), CodeNotFound)
}
