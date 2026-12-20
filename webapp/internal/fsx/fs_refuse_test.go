package fsx

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// TestUploadWhenFSRefuses chmod 和设修改时间被文件系统拒绝时（NTFS 格式的硬盘上就是这样，见 fsRefuses），
// 上传和复制照样成功；别的错误照常报出来。
func TestUploadWhenFSRefuses(t *testing.T) {
	s := newTestStore(t)
	refused := func(op string) error { return &os.PathError{Op: op, Path: "x", Err: syscall.EPERM} }
	oldChmod, oldChtimes := chmod, chtimes
	t.Cleanup(func() { chmod, chtimes = oldChmod, oldChtimes })

	chmod = func(string, os.FileMode) error { return refused("chmod") }
	chtimes = func(string, time.Time, time.Time) error { return refused("chtimes") }
	when := time.Unix(1700000000, 0)
	if _, _, err := s.Upload("", "photo.jpg", "", strings.NewReader("p"), 0, true, false, &when); err != nil {
		t.Fatalf("chmod 和设时间被拒绝时上传应该照样成功：%v", err)
	}
	if data, err := os.ReadFile(filepath.Join(s.root, "photo.jpg")); err != nil || string(data) != "p" {
		t.Fatalf("上传的文件内容不对：%v %q", err, data)
	}
	if err := s.Copy([]string{"photo.jpg"}, ""); err != nil {
		t.Fatalf("复制时设不了修改时间也应该成功：%v", err)
	}

	// 不是“被拒绝”的错误：照常报出来
	chmod = func(string, os.FileMode) error { return &os.PathError{Op: "chmod", Path: "x", Err: syscall.EIO} }
	if _, _, err := s.Upload("", "photo2.jpg", "", strings.NewReader("p"), 0, true, false, nil); err == nil {
		t.Fatal("chmod 出别的错时上传应该失败")
	} else {
		wantErr(t, err, CodeIO)
	}
}
