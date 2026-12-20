package fsx

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"syscall"
	"time"
)

// TrashEntry 是回收站里的一个条目。
type TrashEntry struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`      // 删除前的文件名或文件夹名
	Path      string    `json:"path"`      // 删除前的路径
	DeletedAt time.Time `json:"deletedAt"` // 删除时间
	IsDir     bool      `json:"isDir"`
	Size      int64     `json:"size"` // 文件大小；文件夹是里面所有文件的总和
}

// trashMeta 是回收站每个条目旁边记的信息，存在 meta.json 里。
type trashMeta struct {
	Original string    `json:"original"`
	Deleted  time.Time `json:"deleted"`
	IsDir    bool      `json:"isDir"`
}

var idRe = regexp.MustCompile(`^[0-9]+-[0-9a-f]{8}$`)

// removeAll 删掉一个文件夹和里面的全部内容。写成变量是为了测试里能换成“文件夹暂时删不掉”的版本
var removeAll = os.RemoveAll

// newID 生成回收站条目的 id：纳秒时间戳加 4 个随机字节。
func newID(now time.Time) string {
	b := make([]byte, 4)
	_, _ = rand.Read(b)
	return fmt.Sprintf("%d-%s", now.UnixNano(), hex.EncodeToString(b))
}

// Delete 把条目移进回收站，返回它们在回收站里的 id。
// 回收站和共享目录在同一个分区时，删除只是改名，不搬数据。
func (s *Store) Delete(paths []string) ([]string, error) {
	items := dedupe(paths)
	if len(items) == 0 {
		return nil, errf(CodeBadRequest, "没有选中任何条目")
	}
	ids := make([]string, 0, len(items))
	for _, p := range items {
		src, info, err := s.Stat(p)
		if err != nil {
			return ids, err
		}
		if p == "" {
			return ids, errf(CodeInvalid, "不能删除共享目录本身")
		}
		id := newID(s.now())
		entryDir := filepath.Join(s.trash, id)
		if err := os.MkdirAll(entryDir, 0o775); err != nil {
			return ids, wrapIO(err, "写回收站")
		}
		item := filepath.Join(entryDir, "item")
		err = os.Rename(src, item)
		if errors.Is(err, syscall.EXDEV) {
			// 回收站不在同一个分区：只能复制过去再删
			if err := copyTree(src, item); err != nil {
				return ids, err
			}
			err = os.RemoveAll(src)
		}
		if err != nil {
			return ids, wrapIO(err, "移进回收站")
		}
		meta := trashMeta{Original: p, Deleted: s.now(), IsDir: info.IsDir()}
		if err := writeJSONFile(filepath.Join(entryDir, "meta.json"), &meta); err != nil {
			return ids, wrapIO(err, "写回收站")
		}
		ids = append(ids, id)
	}
	return ids, nil
}

// TrashList 列出回收站里的条目，最新删除的排在前面。
func (s *Store) TrashList() ([]TrashEntry, error) {
	dirents, err := os.ReadDir(s.trash)
	if err != nil {
		return nil, wrapIO(err, "读取回收站")
	}
	entries := []TrashEntry{}
	for _, d := range dirents {
		if !d.IsDir() {
			continue
		}
		meta, err := readJSONFile[trashMeta](filepath.Join(s.trash, d.Name(), "meta.json"))
		if err != nil {
			continue // 没有 meta.json 的是没删完的，先不显示
		}
		item := filepath.Join(s.trash, d.Name(), "item")
		info, err := os.Stat(item)
		if err != nil {
			continue
		}
		size := info.Size()
		if info.IsDir() {
			size = treeSize(item)
		}
		entries = append(entries, TrashEntry{
			ID:        d.Name(),
			Name:      filepath.Base(meta.Original),
			Path:      meta.Original,
			DeletedAt: meta.Deleted,
			IsDir:     info.IsDir(),
			Size:      size,
		})
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].DeletedAt.After(entries[j].DeletedAt) })
	return entries, nil
}

// Restore 把回收站里的条目放回原来的位置，返回放回去以后的路径。
// 原来的位置被占了时不覆盖，自动改成 "名字 (1)"。
func (s *Store) Restore(ids []string) ([]string, error) {
	restored := []string{}
	for _, id := range dedupe(ids) {
		entryDir, meta, err := s.trashEntry(id)
		if err != nil {
			return restored, err
		}
		orig, err := CleanRel(meta.Original)
		if err != nil {
			return restored, errf(CodeIO, "回收站条目 %s 记录的原路径不合法", id)
		}
		target := filepath.Join(s.root, filepath.FromSlash(orig))
		if err := s.checkInside(target); err != nil {
			return restored, err
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o775); err != nil {
			return restored, wrapIO(err, "新建文件夹")
		}
		target = uniqueName(filepath.Dir(target), filepath.Base(target))
		item := filepath.Join(entryDir, "item")
		err = os.Rename(item, target)
		if errors.Is(err, syscall.EXDEV) {
			if err := copyTree(item, target); err != nil {
				return restored, err
			}
			err = os.RemoveAll(item)
		}
		if err != nil {
			return restored, wrapIO(err, "恢复 "+filepath.Base(orig))
		}
		if err := os.RemoveAll(entryDir); err != nil {
			return restored, wrapIO(err, "恢复 "+filepath.Base(orig))
		}
		restored = append(restored, s.relPath(target))
	}
	return restored, nil
}

// TrashDelete 彻底删除回收站里的条目。
func (s *Store) TrashDelete(ids []string) error {
	for _, id := range dedupe(ids) {
		entryDir, _, err := s.trashEntry(id)
		if err != nil {
			return err
		}
		if err := removeEntry(entryDir); err != nil {
			return wrapIO(err, "彻底删除")
		}
	}
	return nil
}

// EmptyTrash 清空回收站。
func (s *Store) EmptyTrash() error {
	dirents, err := os.ReadDir(s.trash)
	if err != nil {
		return wrapIO(err, "读取回收站")
	}
	for _, d := range dirents {
		if err := removeEntry(filepath.Join(s.trash, d.Name())); err != nil {
			return wrapIO(err, "清空回收站")
		}
	}
	return nil
}

// removeEntry 彻底删掉回收站里的一个条目：先删 meta.json（它在界面上立刻消失），再删整个文件夹。
// NTFS 格式的硬盘上，一个文件要等最后一个打开它的程序关掉，名字才真正从文件夹里消失；Windows 那边
// 通过共享刚读过它时常会这样。这时文件夹暂时删不掉，不算错：剩下的空壳下次启动或清空回收站时一并删掉。
// 回收站里的零散文件（正常情况下没有）也在这里删掉。
func removeEntry(entryDir string) error {
	info, err := os.Lstat(entryDir)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return os.Remove(entryDir)
	}
	if err := os.Remove(filepath.Join(entryDir, "meta.json")); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	err = removeAll(entryDir)
	if err != nil && stillOpen(err) {
		return nil
	}
	return err
}

// stillOpen 报告删除文件夹失败的错误是不是“里面的文件还有程序开着”（见 removeEntry）：
// 这种文件删掉以后名字还占着位置，文件夹报“不是空的”。
func stillOpen(err error) bool {
	return errors.Is(err, syscall.ENOTEMPTY) || errors.Is(err, syscall.EBUSY)
}

// sweepLeftovers 清掉回收站里没有 meta.json 的条目：没删完的，或者 removeEntry 留下的空壳。
// 它们在回收站里列不出来，也没法恢复。只在启动时做：那时不会有删除正在进行到一半。
func (s *Store) sweepLeftovers() {
	dirents, err := os.ReadDir(s.trash)
	if err != nil {
		return
	}
	for _, d := range dirents {
		if d.IsDir() && exists(filepath.Join(s.trash, d.Name(), "meta.json")) {
			continue
		}
		_ = removeEntry(filepath.Join(s.trash, d.Name()))
	}
}

// relPath 把共享目录里的绝对路径变回接口用的相对路径。
func (s *Store) relPath(abs string) string {
	rel, err := filepath.Rel(s.root, abs)
	if err != nil || rel == "." {
		return ""
	}
	return filepath.ToSlash(rel)
}

// trashEntry 取出一个回收站条目的目录和它记的信息；id 的格式不对或不存在都算找不到。
func (s *Store) trashEntry(id string) (string, *trashMeta, error) {
	if !idRe.MatchString(id) {
		return "", nil, errf(CodeNotFound, "回收站里没有这个条目")
	}
	entryDir := filepath.Join(s.trash, id)
	meta, err := readJSONFile[trashMeta](filepath.Join(entryDir, "meta.json"))
	if err != nil {
		return "", nil, errf(CodeNotFound, "回收站里没有这个条目")
	}
	return entryDir, meta, nil
}

func writeJSONFile(path string, v any) error {
	data, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o664)
}

func readJSONFile[T any](path string) (*T, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var v T
	if err := json.Unmarshal(data, &v); err != nil {
		return nil, err
	}
	return &v, nil
}
