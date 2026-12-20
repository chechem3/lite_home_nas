package fsx

import (
	"io"
	"os"
	"path/filepath"
	"regexp"
	"time"
)

var uidRe = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

// 设权限、设时间。写成变量是为了测试里能换成“被文件系统拒绝”的版本
var (
	chmod   = os.Chmod
	chtimes = os.Chtimes
)

// partPath 是上传中的临时文件：同目录下的 ".名字.part"；带了上传标识 uid 时是 ".名字.uid.part"。
func partPath(target, uid string) string {
	name := "." + filepath.Base(target)
	if uid != "" {
		name += "." + uid
	}
	return filepath.Join(filepath.Dir(target), name+".part")
}

// Upload 写入一次上传的数据。dir 是目标文件夹，name 是文件名（可以带子路径，用来上传整个文件夹）。
//
//   - done 为 false：把数据写到临时文件，返回临时文件现在的大小。offset 是从临时文件的哪个字节开始写，
//     必须等于它当前的大小；offset 为 0 表示从头写。
//   - done 为 true：写完以后把临时文件改成正式名字，返回条目。offset 为 0 表示整个文件一次传完，
//     否则这是续传的最后一片。
//
// 已经有同名文件时：overwrite 为 true 就替换它，否则自动改成 "名字 (1)"。
// mtime 不为空时，用它设置文件的修改时间（保留手机上原来的时间）。
//
// uid 是前端给这一次上传起的标识，只用来区分临时文件：换了文件、取消了重传，都不会接上旧的半截数据。
func (s *Store) Upload(dir, name, uid string, r io.Reader, offset int64, done, overwrite bool, mtime *time.Time) (Entry, int64, error) {
	if uid != "" && !uidRe.MatchString(uid) {
		return Entry{}, 0, errf(CodeBadRequest, "上传标识不合法")
	}
	if offset < 0 {
		return Entry{}, 0, errf(CodeBadRequest, "offset 不能是负数")
	}
	base, err := s.dirPath(dir)
	if err != nil {
		return Entry{}, 0, err
	}
	rel, err := CleanRel(name)
	if err != nil {
		return Entry{}, 0, err
	}
	target := filepath.Join(base, filepath.FromSlash(rel))
	if err := s.checkInside(target); err != nil {
		return Entry{}, 0, err
	}
	if info, err := os.Stat(target); err == nil && info.IsDir() {
		return Entry{}, 0, errf(CodeExists, "%s 是一个文件夹，不能当文件写入", rel)
	}
	part := partPath(target, uid)
	firstPiece := offset == 0

	if firstPiece {
		if err := os.MkdirAll(filepath.Dir(target), 0o775); err != nil {
			return Entry{}, 0, wrapIO(err, "新建文件夹")
		}
	} else if info, err := os.Stat(part); err != nil || info.Size() != offset {
		return Entry{}, 0, errf(CodeConflict, "续传的位置对不上：临时文件现在不是 %d 字节", offset)
	}

	size, err := appendTo(part, offset, firstPiece, r)
	if err != nil {
		return Entry{}, 0, err
	}
	if !done {
		return Entry{}, size, nil
	}

	final := target
	if !overwrite {
		final = uniqueName(filepath.Dir(target), filepath.Base(target))
	}
	if err := os.Rename(part, final); err != nil {
		return Entry{}, 0, wrapIO(err, "保存文件")
	}
	// 权限设成 664：属组可写，和 Samba 那边建出来的文件一致。NTFS 硬盘上文件没有各自的权限位，
	// chmod 会被拒绝，那边新文件的权限挂载参数已经定好了（同组可写），不算错
	if err := chmod(final, 0o664); err != nil && !fsRefuses(err) {
		return Entry{}, 0, wrapIO(err, "保存文件")
	}
	if mtime != nil {
		// 用上传时给的修改时间（手机上原来的时间）。NTFS 硬盘上只有文件的主人能设时间，
		// 网页应用的运行账号不是主人，设不上就保持现在的时间
		if err := chtimes(final, time.Now(), *mtime); err != nil && !fsRefuses(err) {
			return Entry{}, 0, wrapIO(err, "设置修改时间")
		}
	}
	info, err := os.Stat(final)
	if err != nil {
		return Entry{}, 0, wrapIO(err, "保存文件")
	}
	return newEntry(s.root, final, info), size, nil
}

// appendTo 把 r 写进临时文件：firstPiece 时先清空，否则接在 offset 后面。返回写完后文件的大小。
func appendTo(part string, offset int64, firstPiece bool, r io.Reader) (int64, error) {
	flag := os.O_WRONLY | os.O_CREATE
	if firstPiece {
		flag |= os.O_TRUNC
	}
	f, err := os.OpenFile(part, flag, 0o664)
	if err != nil {
		return 0, wrapIO(err, "写入临时文件")
	}
	if !firstPiece {
		if _, err := f.Seek(offset, io.SeekStart); err != nil {
			f.Close()
			return 0, wrapIO(err, "写入临时文件")
		}
	}
	buf := bufPool.Get().(*[]byte)
	n, copyErr := io.CopyBuffer(f, r, *buf)
	bufPool.Put(buf)
	if err := f.Close(); copyErr == nil && err != nil {
		copyErr = err
	}
	if copyErr != nil {
		return offset + n, wrapIO(copyErr, "写入临时文件")
	}
	return offset + n, nil
}

// UploadStatus 返回一次上传已经传了多少字节（临时文件现在的大小）；没有临时文件就是 0。
func (s *Store) UploadStatus(dir, name, uid string) (int64, error) {
	if uid != "" && !uidRe.MatchString(uid) {
		return 0, errf(CodeBadRequest, "上传标识不合法")
	}
	base, err := s.dirPath(dir)
	if err != nil {
		return 0, err
	}
	rel, err := CleanRel(name)
	if err != nil {
		return 0, err
	}
	target := filepath.Join(base, filepath.FromSlash(rel))
	if err := s.checkInside(target); err != nil {
		return 0, err
	}
	info, err := os.Stat(partPath(target, uid))
	if err != nil {
		return 0, nil
	}
	return info.Size(), nil
}

// AbortUpload 丢弃一次上传已经传的临时文件。
func (s *Store) AbortUpload(dir, name, uid string) error {
	if uid != "" && !uidRe.MatchString(uid) {
		return errf(CodeBadRequest, "上传标识不合法")
	}
	base, err := s.dirPath(dir)
	if err != nil {
		return err
	}
	rel, err := CleanRel(name)
	if err != nil {
		return err
	}
	target := filepath.Join(base, filepath.FromSlash(rel))
	if err := s.checkInside(target); err != nil {
		return err
	}
	if err := os.Remove(partPath(target, uid)); err != nil && !os.IsNotExist(err) {
		return wrapIO(err, "删除临时文件")
	}
	return nil
}
