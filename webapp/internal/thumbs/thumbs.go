// Package thumbs 生成图片的缩略图，并缓存在磁盘上。
//
// 能处理的格式：JPEG、PNG、GIF（取第一帧）、WebP、BMP、TIFF。JPEG 会按 EXIF 里记的拍摄方向转正。
// 浏览器不认的 HEIC / HEIF（iPhone 拍的照片）先在板子上转成 JPEG，再按同样的办法缩小，见 heif.go。
// 缓存有上限，超过就删掉最久没看的，见 evict.go。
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
	"sync/atomic"
	"time"

	_ "golang.org/x/image/bmp" // 注册解码器
	xdraw "golang.org/x/image/draw"
	_ "golang.org/x/image/tiff" // 注册解码器
	_ "golang.org/x/image/webp" // 注册解码器
)

// ErrUnsupported 表示这个文件不是能处理的图片（格式不支持、太大或已经坏了）。
var ErrUnsupported = errors.New("这种文件不能生成缩略图")

// ErrNoConverter 表示这是 HEIC 一类要靠转换工具的图片，而板子上没有装这个工具。
var ErrNoConverter = errors.New("板子上没有装 HEIC 的转换工具")

// NoConverterMessage 是给界面上看的人的说明，接口原样返回。
const NoConverterMessage = "板子上没有装看 HEIC 照片用的转换工具（软件包 libheif-examples）。重新部署一次网页应用会装上。"

const (
	jpegQuality  = 82
	maxPixels    = 60_000_000 // 超过 6000 万像素的不解码，免得把内存吃光
	maxDimension = 2048       // 缩略图最长边的上限
	maxFileBytes = 128 << 20  // 超过 128MB 的文件不当图片处理
)

// Service 生成并缓存缩略图。
type Service struct {
	dir        string
	sem        chan struct{}           // 同时最多生成几个缩略图，保护这块小板子的内存
	locks      sync.Map                // 每个缓存键一把锁，尽量不让同一个缩略图重复生成；值是 *sync.Mutex
	convLocks  [convStripes]sync.Mutex // 同一张照片只转换一次（不分尺寸）；按缓存键分散到这几把锁上
	converter  string                  // 转换工具在 PATH 里的名字
	timeout    time.Duration           // 转换最多等多久
	limit      int64                   // 缓存总共最多这么大
	target     int64                   // 超了以后清到这么大为止
	evictEvery int64                   // 每生成这么多张查一次总量
	generated  atomic.Int64            // 上次查过以后新生成了多少张
	evictMu    sync.Mutex
	now        func() time.Time
}

// New 建缩略图服务，缓存放在 dir。
func New(dir string) (*Service, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("建缩略图缓存目录 %s：%w", dir, err)
	}
	return &Service{
		dir:        dir,
		sem:        make(chan struct{}, 2),
		converter:  "heif-convert",
		timeout:    convertTimeout,
		limit:      cacheLimit,
		target:     cacheTarget,
		evictEvery: evictEvery,
		now:        time.Now,
	}, nil
}

// SetConverter 换一个转换工具（在 PATH 里找的那个程序的名字）。默认是 heif-convert；测试里换成假的。
func (s *Service) SetConverter(name string) { s.converter = name }

// Dir 是缓存目录。
func (s *Service) Dir() string { return s.dir }

// Ensure 保证 abs 这个文件的缩略图（最长边不超过 size）已经在缓存里，返回缓存文件的路径。
// 缓存键里有文件的修改时间：文件变了，旧缩略图就自然不用了。
func (s *Service) Ensure(abs string, mtime time.Time, size int) (string, error) {
	if size <= 0 || size > maxDimension {
		size = 256
	}
	key := cacheKey(abs, mtime, size)
	cachePath := filepath.Join(s.dir, key+".jpg")
	if info, err := os.Stat(cachePath); err == nil {
		s.touch(cachePath, info)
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
	if err := s.generate(abs, mtime, size); err != nil {
		return "", err
	}
	s.evictIfNeeded()
	return cachePath, nil
}

func cacheKey(abs string, mtime time.Time, size int) string {
	sum := sha256.Sum256([]byte(fmt.Sprintf("%s|%d|%d", abs, mtime.UnixNano(), size)))
	return hex.EncodeToString(sum[:])[:32]
}

// generate 生成 abs 的缩略图（最长边不超过 size），写进缓存。
// Go 自己认得的格式直接解码；HEIC 这些它不认的，交给转换工具（见 heif.go）。
func (s *Service) generate(abs string, mtime time.Time, size int) error {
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
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 || int64(cfg.Width)*int64(cfg.Height) > maxPixels {
		if isHeif(data) {
			return s.convert(abs, mtime, size, data)
		}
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
	return s.writeJPEG(resizeToFit(rgba, size), cacheKey(abs, mtime, size))
}

// writeJPEG 把 img 写成 JPEG，存进缓存里键为 key 的那个位置。先写临时文件再改名，别人不会读到半截。
func (s *Service) writeJPEG(img image.Image, key string) error {
	tmp, err := os.CreateTemp(s.dir, "gen-*.tmp")
	if err != nil {
		return err
	}
	name := tmp.Name()
	err = jpeg.Encode(tmp, img, &jpeg.Options{Quality: jpegQuality})
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(name)
		return err
	}
	return os.Rename(name, filepath.Join(s.dir, key+".jpg"))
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
