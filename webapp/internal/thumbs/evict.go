package thumbs

// 缩略图的缓存在板子的系统盘上（不在硬盘上），系统盘只剩几 GB。照片越拍越多，缓存不能没有上限：
// 每生成若干张就查一次总量，超过上限就删掉最久没看的，直到降到目标以下。
// 删掉的只是缓存，硬盘上的照片不动；下次用到再生成。

import (
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const (
	cacheLimit  = 512 << 20          // 缓存总共超过这么多就清理
	cacheTarget = 384 << 20          // 清理到这么多为止
	evictEvery  = 64                 // 每生成这么多张查一次总量
	touchAfter  = 7 * 24 * time.Hour // 缓存被用到时，离上次更新“最后使用时间”超过这么久才真改一次
)

// touch 记一笔“这个缓存文件刚被用过”：它的修改时间就是它的最后使用时间。
// 不至于每看一张图就写一次系统盘，隔一个星期以上才真改一次。
func (s *Service) touch(path string, info os.FileInfo) {
	if s.now().Sub(info.ModTime()) < touchAfter {
		return
	}
	now := s.now()
	_ = os.Chtimes(path, now, now)
}

// evictIfNeeded 每生成若干张缩略图查一次缓存的总大小。
func (s *Service) evictIfNeeded() {
	if s.generated.Add(1) < s.evictEvery {
		return
	}
	if !s.evictMu.TryLock() {
		return // 别人正在清，不用跟着再清一遍
	}
	defer s.evictMu.Unlock()
	s.generated.Store(0)
	if removed, err := s.evict(); err != nil {
		log.Printf("清理缩略图缓存出错：%v", err)
	} else if removed > 0 {
		log.Printf("缩略图缓存超过了上限，删掉了 %d 张最久没看的", removed)
	}
}

// evict 是清理的本身：缓存总量超过上限时，按“最后使用时间”从旧到新删到目标为止。返回删了几张。
func (s *Service) evict() (int, error) {
	des, err := os.ReadDir(s.dir)
	if err != nil {
		return 0, err
	}
	type item struct {
		path  string
		size  int64
		mtime time.Time
	}
	var items []item
	var total int64
	for _, d := range des {
		name := d.Name()
		// 只管生成好的缩略图。正在生成的（gen-*.tmp）不算；转换是在一个 conv-* 的临时目录里进行的，
		// 目录（和万一留在这一层、以 conv- 开头的旧东西）也不能碰
		if d.IsDir() || !strings.HasSuffix(name, ".jpg") || strings.HasPrefix(name, "conv-") {
			continue
		}
		info, err := d.Info()
		if err != nil {
			continue // 列到一半被删掉了
		}
		total += info.Size()
		items = append(items, item{path: filepath.Join(s.dir, name), size: info.Size(), mtime: info.ModTime()})
	}
	if total <= s.limit {
		return 0, nil
	}
	sort.Slice(items, func(i, j int) bool { return items[i].mtime.Before(items[j].mtime) })
	removed := 0
	for _, it := range items {
		if total <= s.target {
			break
		}
		if err := os.Remove(it.path); err == nil {
			total -= it.size
			removed++
		}
	}
	return removed, nil
}
