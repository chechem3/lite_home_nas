package thumbs

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// fakeCacheFile 往缓存目录里放一个假的缩略图文件：大小和修改时间（也就是“最后使用时间”）由测试指定。
func fakeCacheFile(t *testing.T, dir, name string, size int64, mtime time.Time) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, bytes.Repeat([]byte{'x'}, int(size)), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(p, mtime, mtime); err != nil {
		t.Fatal(err)
	}
	return p
}

// 缩略图缓存加起来多大。
func cacheTotal(t *testing.T, dir string) int64 {
	t.Helper()
	des, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var total int64
	for _, d := range des {
		if info, err := d.Info(); err == nil {
			total += info.Size()
		}
	}
	return total
}

// 缓存到了上限：从最久没看的删起，删到目标为止。正在生成的（gen-*.tmp）和正在转换的（conv-*.jpg）不碰。
func TestEvict(t *testing.T) {
	dir := t.TempDir()
	svc, err := New(dir)
	if err != nil {
		t.Fatal(err)
	}
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	files := map[string]string{
		"最久没看的": fakeCacheFile(t, dir, "a.jpg", 300, base),
		"其次":    fakeCacheFile(t, dir, "b.jpg", 300, base.Add(time.Hour)),
		"较近的":   fakeCacheFile(t, dir, "c.jpg", 300, base.Add(2*time.Hour)),
		"刚看的":   fakeCacheFile(t, dir, "d.jpg", 300, base.Add(3*time.Hour)),
		"生成中的":  fakeCacheFile(t, dir, "gen-123.tmp", 5000, base),
		"转换中的":  fakeCacheFile(t, dir, "conv-123.jpg", 5000, base),
	}

	// 没到上限：什么都不动
	svc.limit, svc.target = 10_000, 8_000
	if removed, err := svc.evict(); err != nil || removed != 0 {
		t.Fatalf("没到上限不应删：%v %d", err, removed)
	}
	for name, p := range files {
		if !exists(p) {
			t.Fatalf("%s 不该被删", name)
		}
	}

	// 四张一共 1200 字节：超过 1000 就清理，清到 800 为止——删掉最久没看的两张（剩 600）
	svc.limit, svc.target = 1000, 800
	removed, err := svc.evict()
	if err != nil || removed != 2 {
		t.Fatalf("应删掉 2 张：%v %d", err, removed)
	}
	for name, p := range files {
		want := name != "最久没看的" && name != "其次"
		if exists(p) != want {
			t.Fatalf("%s 留着=%v，应为 %v", name, !want, want)
		}
	}
}

// 每生成若干张就查一次总量：缓存不会超过上限太多，最近看的还在。
func TestEvictRunsAfterGenerations(t *testing.T) {
	dir := t.TempDir()
	svc, err := New(dir)
	if err != nil {
		t.Fatal(err)
	}
	svc.evictEvery = 1 // 每生成一张就查一次
	svc.limit, svc.target = 8000, 5000
	m := time.Now()
	for i := 0; i < 20; i++ {
		p := filepath.Join(dir, "src", string(rune('a'+i))+".png")
		writeImage(t, p, solid(300, 200, red), false)
		thumb, err := svc.Ensure(p, m, 256)
		if err != nil {
			t.Fatal(err)
		}
		if !exists(thumb) {
			t.Fatalf("第 %d 张刚生成就被删了", i+1)
		}
		if total := cacheTotal(t, svc.dir); total > svc.limit {
			t.Fatalf("生成第 %d 张以后缓存有 %d 字节，超过了上限 %d", i+1, total, svc.limit)
		}
	}
	if n := len(cacheFiles(t, svc.dir)); n >= 20 {
		t.Fatalf("上限很小，20 张不该全留着：%d 张", n)
	}
}

// 缓存被用到时记一笔“最后使用时间”（就是文件的修改时间）。隔一个星期以上才真改一次，
// 不至于每看一张图就写一次系统盘。
func TestTouchOnHit(t *testing.T) {
	dir := t.TempDir()
	svc, err := New(filepath.Join(dir, "thumbs"))
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().Truncate(time.Second)
	svc.now = func() time.Time { return now }
	src := filepath.Join(dir, "a.png")
	writeImage(t, src, solid(40, 30, red), false)
	m := now.Add(-30 * 24 * time.Hour)
	if err := os.Chtimes(src, m, m); err != nil {
		t.Fatal(err)
	}
	p, err := svc.Ensure(src, m, 256)
	if err != nil {
		t.Fatal(err)
	}
	setMtime := func(at time.Time) {
		t.Helper()
		if err := os.Chtimes(p, at, at); err != nil {
			t.Fatal(err)
		}
	}
	mtime := func() time.Time {
		info, err := os.Stat(p)
		if err != nil {
			t.Fatal(err)
		}
		return info.ModTime()
	}

	// 一个小时前刚用过：不改
	setMtime(now.Add(-time.Hour))
	if _, err := svc.Ensure(src, m, 256); err != nil {
		t.Fatal(err)
	}
	if got := mtime(); !got.Equal(now.Add(-time.Hour)) {
		t.Fatalf("不久前才用过，不应改它的最后使用时间：%v", got)
	}

	// 十天没看了：改成现在
	setMtime(now.Add(-10 * 24 * time.Hour))
	if _, err := svc.Ensure(src, m, 256); err != nil {
		t.Fatal(err)
	}
	if got := mtime(); !got.Equal(now) {
		t.Fatalf("放了很久，再用到时应把最后使用时间改成现在：%v", got)
	}
}
