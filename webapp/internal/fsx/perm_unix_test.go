//go:build unix

package fsx

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

// TestFilePermissions 核对新建出来的文件和文件夹的权限：和 Samba 那边保持一致
// （文件 664、文件夹 775，属组可写），两边互相看到的文件才都能改。
func TestFilePermissions(t *testing.T) {
	old := syscall.Umask(0o022)
	defer syscall.Umask(old)
	s := newTestStore(t)

	if _, _, err := s.Upload("", "p.txt", "", strings.NewReader("p"), 0, true, false, nil); err != nil {
		t.Fatal(err)
	}
	e, err := s.Mkdir("", "d")
	if err != nil {
		t.Fatal(err)
	}
	file, err := os.Stat(filepath.Join(s.root, "p.txt"))
	if err != nil {
		t.Fatal(err)
	}
	dir, err := os.Stat(filepath.Join(s.root, e.Name))
	if err != nil {
		t.Fatal(err)
	}
	if got := file.Mode().Perm(); got != 0o664 {
		t.Errorf("上传的文件权限应为 664，实际 %o", got)
	}
	if got := dir.Mode().Perm(); got != 0o775 {
		t.Errorf("新建文件夹权限应为 775，实际 %o", got)
	}
}
