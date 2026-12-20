// Package thumbs 生成图片的缩略图，并缓存在磁盘上。
//
// 能处理的格式：JPEG、PNG、GIF（取第一帧）、WebP、BMP、TIFF。JPEG 会按 EXIF 里记的拍摄方向转正。
package thumbs

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"image/jpeg"
	_ "image/png" // 注册解码器
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	_ "golang.org/x/image/bmp" // 注册解码器
	xdraw "golang.org/x/image/draw"
	_ "golang.org/x/image/tiff" // 注册解码器
	_ "golang.org/x/image/webp" // 注册解码器
)

// ErrUnsupported 表示这个文件不是能处理的图片（格式不支持、太大或已经坏了）。
var ErrUnsupported = errors.New("这种文件不能生成缩略图")

const (
	jpegQuality  = 82
	maxPixels    = 60_000_000 // 超过 6000 万像素的不解码，免得把内存吃光
	maxDimension = 2048       // 缩略图最长边的上限
	maxFileBytes = 128 << 20  // 超过 128MB 的文件不当图片处理
)

// Service 生成并缓存缩略图。
type Service struct {
	dir   string
	sem   chan struct{} // 同时最多生成几个缩略图，保护这块小板子的内存
	locks sync.Map      // 每个缓存键一把锁，同一个缩略图不重复生成；值是 *sync.Mutex
}

// New 建缩略图服务，缓存放在 dir。
func New(dir string) (*Service, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("建缩略图缓存目录 %s：%w", dir, err)
	}
	return &Service{dir: dir, sem: make(chan struct{}, 2)}, nil
}

// Ensure 保证 abs 这个文件的缩略图（最长边不超过 size）已经在缓存里，返回缓存文件的路径。
// 缓存键里有文件的修改时间：文件变了，旧缩略图就自然不用了。
func (s *Service) Ensure(abs string, mtime time.Time, size int) (string, error) {
	if size <= 0 || size > maxDimension {
		size = 256
	}
	key := cacheKey(abs, mtime, size)
	cachePath := filepath.Join(s.dir, key+".jpg")
	if _, err := os.Stat(cachePath); err == nil {
		return cachePath, nil
	}
	lockIface, _ := s.locks.LoadOrStore(key, &sync.Mutex{})
	lock := lockIface.(*sync.Mutex)
	lock.Lock()
	defer lock.Unlock()
	s.locks.Delete(key) // 等下一个用到它的人重新拿一把新的
	if _, err := os.Stat(cachePath); err == nil {
		return cachePath, nil // 等锁的时候别人已经生成好了
	}
	s.sem <- struct{}{}
	defer func() { <-s.sem }()
	if err := s.generate(abs, cachePath, size); err != nil {
		return "", err
	}
	return cachePath, nil
}

func cacheKey(abs string, mtime time.Time, size int) string {
	sum := sha256.Sum256([]byte(fmt.Sprintf("%s|%d|%d", abs, mtime.UnixNano(), size)))
	return hex.EncodeToString(sum[:])[:32]
}

// generate 解码图片、转正、缩小，写成 JPEG 到 cachePath。先写临时文件再改名，别人不会读到半截。
func (s *Service) generate(abs, cachePath string, size int) error {
	f, err := os.Open(abs)
	if err != nil {
		return err
	}
	data, err := io.ReadAll(io.LimitReader(f, maxFileBytes+1))
	f.Close()
	if err != nil {
		return err
	}
	if len(data) > maxFileBytes {
		return ErrUnsupported
	}
	if cfg, _, err := image.DecodeConfig(bytes.NewReader(data)); err != nil || cfg.Width <= 0 || cfg.Height <= 0 {
		return ErrUnsupported
	} else if int64(cfg.Width)*int64(cfg.Height) > maxPixels {
		return ErrUnsupported
	}
	src, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return ErrUnsupported
	}
	rgba := image.NewRGBA(image.Rect(0, 0, src.Bounds().Dx(), src.Bounds().Dy()))
	draw.Draw(rgba, rgba.Rect, src, src.Bounds().Min, draw.Src)
	if strings.Contains(strings.ToLower(filepath.Ext(abs)), ".jp") {
		rgba = applyOrientation(rgba, jpegOrientation(data))
	}
	out := resizeToFit(rgba, size)

	tmp, err := os.CreateTemp(s.dir, "gen-*.tmp")
	if err != nil {
		return err
	}
	name := tmp.Name()
	err = jpeg.Encode(tmp, out, &jpeg.Options{Quality: jpegQuality})
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(name)
		return err
	}
	return os.Rename(name, cachePath)
}

// resizeToFit 把图片等比缩小到最长边不超过 limit；已经够小就原样返回。
func resizeToFit(src *image.RGBA, limit int) *image.RGBA {
	w, h := src.Rect.Dx(), src.Rect.Dy()
	if w <= limit && h <= limit {
		return src
	}
	scale := float64(limit) / float64(max(w, h))
	nw := max(1, int(float64(w)*scale+0.5))
	nh := max(1, int(float64(h)*scale+0.5))

	// 要缩小很多时，先每次减半几次，再缩到最后的大小，细节才不会糊成一片
	cur := src
	for cur.Rect.Dx() > 4*nw && cur.Rect.Dx() > 2 && cur.Rect.Dy() > 2 {
		half := image.NewRGBA(image.Rect(0, 0, cur.Rect.Dx()/2, cur.Rect.Dy()/2))
		xdraw.ApproxBiLinear.Scale(half, half.Rect, cur, cur.Rect, xdraw.Src, nil)
		cur = half
	}
	dst := image.NewRGBA(image.Rect(0, 0, nw, nh))
	xdraw.ApproxBiLinear.Scale(dst, dst.Rect, cur, cur.Rect, xdraw.Src, nil)
	return dst
}
