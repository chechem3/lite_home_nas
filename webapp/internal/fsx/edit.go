package fsx

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"syscall"
	"time"
)

// TextLimit 是一个文本文件最多多大（按字节算）还能在网页里编辑，和预览的上限一样：
// 预览只读前 256KB，比这大的文件编辑了也只能保存前一半，所以干脆不开放编辑。
const TextLimit = 256 << 10

// 改名。写成变量是为了测试里能换成失败的版本
var renameFile = os.Rename

// 写一个新文件。写成变量是为了测试里能在“写完以后”做点别的事
var writeNewFile = func(path string, data []byte) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o664)
	if err != nil {
		return wrapIO(err, "写入临时文件")
	}
	_, err = f.Write(data)
	closeErr := f.Close()
	if err == nil {
		err = closeErr
	}
	if err != nil {
		os.Remove(path)
		return wrapIO(err, "写入临时文件")
	}
	return nil
}

// CreateFile 在 dir 里新建一个空文件。已经有同名的文件或文件夹时回 CodeExists，不覆盖它。
func (s *Store) CreateFile(dir, name string) (Entry, error) {
	base, err := s.dirPath(dir)
	if err != nil {
		return Entry{}, err
	}
	name, err = CleanName(name)
	if err != nil {
		return Entry{}, err
	}
	target := filepath.Join(base, name)
	if err := s.checkInside(target); err != nil {
		return Entry{}, err
	}
	// 已经有同名的文件或文件夹：不覆盖。（Windows 上对一个已存在的文件夹直接创建，报的是“是个目录”，所以先看一眼）
	if exists(target) {
		return Entry{}, errf(CodeExists, "已经有叫 %s 的文件或文件夹", name)
	}
	f, err := os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o664)
	if err != nil {
		if errors.Is(err, os.ErrExist) {
			return Entry{}, errf(CodeExists, "已经有叫 %s 的文件或文件夹", name)
		}
		return Entry{}, wrapIO(err, "新建文件")
	}
	f.Close()
	// 权限设成 664：属组可写，和上传、Samba 那边建出来的文件一致。NTFS 硬盘上设不上不算错（见 Upload）
	if err := chmod(target, 0o664); err != nil && !fsRefuses(err) {
		return Entry{}, wrapIO(err, "新建文件")
	}
	info, err := os.Stat(target)
	if err != nil {
		return Entry{}, wrapIO(err, "新建文件")
	}
	return newEntry(s.root, target, info), nil
}

// SaveText 用 text 替换一个文本文件的全部内容，返回替换以后的条目。
//
// expectMtime 不为零时，文件现在的修改时间必须和它一样，否则回 CodeConflict：从开始编辑到现在，
// 文件在别处被改过了，不能盖掉。它是接口返回条目时给的那个 mtime。
//
// 内容先写进同目录下的临时文件，写完再改名替换原文件：写到一半出错时，原文件还是原来的样子。
// 替换不了（原文件正被别的程序打开）时回 CodeConflict 并说明原因，同样不碰原文件。
func (s *Store) SaveText(path, text string, expectMtime time.Time) (Entry, error) {
	target, info, err := s.Stat(path)
	if err != nil {
		return Entry{}, err
	}
	if info.IsDir() {
		return Entry{}, errf(CodeNotDir, "%s 是文件夹，不是文本文件", info.Name())
	}
	if len(text) > TextLimit {
		return Entry{}, errf(CodeTooLarge, "内容超过了 %d KB，网页里编辑不了", TextLimit>>10)
	}
	if err := unchangedSince(info, expectMtime); err != nil {
		return Entry{}, err
	}
	if err := checkText(target); err != nil {
		return Entry{}, err
	}

	// 临时文件的名字以点开头、以 .part 结尾：界面上看不到，打包时也不会被带上
	tmp := partPath(target, "edit-"+randomID())
	if err := writeNewFile(tmp, []byte(text)); err != nil {
		return Entry{}, err
	}
	// 没走到改名那一步（出错、或者发现别处改过了）就把它删掉；改名成功以后它已经不存在，删不掉也不算错
	defer os.Remove(tmp)
	// 权限和上传的文件一致。NTFS 硬盘上设不上不算错
	if err := chmod(tmp, 0o664); err != nil && !fsRefuses(err) {
		return Entry{}, wrapIO(err, "保存文件")
	}

	// 写临时文件的这一小段时间里也可能被别处改了：替换以前再核对一次
	if info, err = os.Stat(target); err != nil {
		return Entry{}, wrapIO(err, "保存文件")
	}
	if err := unchangedSince(info, expectMtime); err != nil {
		return Entry{}, err
	}
	if err := renameFile(tmp, target); err != nil {
		if errors.Is(err, syscall.EBUSY) {
			return Entry{}, errf(CodeConflict, "%s 正被别的程序打开，暂时替换不了。关掉它再保存", info.Name())
		}
		return Entry{}, wrapIO(err, "保存文件")
	}
	info, err = os.Stat(target)
	if err != nil {
		return Entry{}, wrapIO(err, "保存文件")
	}
	return newEntry(s.root, target, info), nil
}

// unchangedSince 报告文件从 expectMtime 那时起到现在有没有被改过。expectMtime 为零表示不核对。
// 时间按接口给出的完整精度比（不是只比到秒）：同一秒里的两次修改也分得出来。
func unchangedSince(info os.FileInfo, expectMtime time.Time) error {
	if expectMtime.IsZero() || info.ModTime().Equal(expectMtime) {
		return nil
	}
	return errf(CodeConflict, "文件在别处被改过了")
}

// checkText 报告这个文件是不是文本：开头的 8KB 里有空字节就当它是二进制文件（图片、压缩包……），不让在网页里改。
// 和文本预览的判断是同一个。
func checkText(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return wrapIO(err, "打开文件")
	}
	defer f.Close()
	buf := make([]byte, 8192)
	n, _ := io.ReadFull(f, buf)
	if bytes.IndexByte(buf[:n], 0) >= 0 {
		return errf(CodeUnsupported, "这不是文本文件，不能在网页里编辑")
	}
	return nil
}

// randomID 给临时文件名出一个随机后缀，避免两次保存撞名
func randomID() string {
	b := make([]byte, 6)
	if _, err := rand.Read(b); err != nil {
		return fmt.Sprintf("%x", time.Now().UnixNano())
	}
	return hex.EncodeToString(b)
}
