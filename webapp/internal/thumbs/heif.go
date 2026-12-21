package thumbs

import (
	"bytes"
	"context"
	"image"
	"image/draw"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// HEIC / HEIF 是苹果给照片定的格式（iPhone 默认用它），用的也是 H.265 那套压缩办法，只是用来压静止的图片。
// 浏览器里除了 Safari 都不认它，Go 的图片库也不认。办法：在板子上用 heif-convert（Ubuntu 软件源里的
// 软件包 libheif-examples）把它转成 JPEG，再按 JPEG 的办法缩小。板子上实测一张照片要 1–2 秒，
// 所以转过的结果都缓存起来：转一次，列表用的小图和点开看的大图一起做出来。

const (
	convertTimeout = 30 * time.Second // 转换工具卡住了最多等这么久
	convertQuality = 95               // 让转换工具输出多好的 JPEG（之后还要缩小，这里不用太省）
	maxStderrBytes = 4096             // 转换工具的输出最多留这么多，只用来记日志
)

// isHeif 看文件头认 HEIC / HEIF / AVIF（它们是同一种容器）：第 5 到第 8 个字节是 ftyp，后面是牌号。
// 按内容认、不看扩展名：扩展名叫 .heic 而内容不是的，就不用白跑一趟转换工具。
func isHeif(data []byte) bool {
	if len(data) < 12 || string(data[4:8]) != "ftyp" {
		return false
	}
	switch string(data[8:12]) {
	case "heic", "heix", "hevc", "hevx", "heim", "heis", "hevm", "hevs", // HEIC 的几种牌号
		"mif1", "msf1", // 通用的 HEIF
		"avif", "avis": // AVIF
		return true
	}
	return false
}

// convertStripes 是“转换锁”的把数。锁的把数固定、用完不删：按缓存键分散到这几把上，
// 偶尔有两张不同的照片撞到同一把，只是排队等一会儿。不能用“用完就删”的锁，那样前后脚来的两个请求
// 会各拿一把新锁，同一张照片就转两遍。
const convStripes = 16

// convert 把浏览器不认的照片（内容在 data 里）交给转换工具，一次把列表用的小图（256）、点开看的大图（1024）
// 和这次要的尺寸都做出来、都存进缓存（转一次要一两秒，几种尺寸共用这一次）。
// 照片该转、该翻的由这边按文件头里写的来做（见 heif_orient.go），所以给转换工具的是去掉了这些信息的副本。
func (s *Service) convert(abs string, mtime time.Time, size int, data []byte) error {
	// 不带尺寸的键：同一张照片的几种尺寸共用同一把锁
	sum := 0
	for _, c := range []byte(cacheKey(abs, mtime, 0)) {
		sum += int(c)
	}
	lock := &s.convLocks[sum%convStripes]
	lock.Lock()
	defer lock.Unlock()

	pending := map[int]string{} // 还没生成的尺寸 → 它在缓存里的键
	for _, sz := range []int{256, 1024, size} {
		if k := cacheKey(abs, mtime, sz); !exists(filepath.Join(s.dir, k+".jpg")) {
			pending[sz] = k
		}
	}
	if len(pending) == 0 {
		return nil // 等锁的时候别人已经转好了
	}
	orient := heifTransforms(data)
	var patched []byte
	if !orient.none() {
		patched = stripHeifTransforms(data)
	}
	out, err := s.runConverter(abs, patched)
	if err != nil {
		return err
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(out))
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 || int64(cfg.Width)*int64(cfg.Height) > maxPixels {
		return ErrUnsupported
	}
	src, _, err := image.Decode(bytes.NewReader(out))
	if err != nil {
		return ErrUnsupported
	}
	rgba := image.NewRGBA(image.Rect(0, 0, src.Bounds().Dx(), src.Bounds().Dy()))
	draw.Draw(rgba, rgba.Rect, src, src.Bounds().Min, draw.Src)
	for sz, k := range pending {
		if err := s.writeJPEG(applyHeifOrient(resizeToFit(rgba, sz), orient), k); err != nil {
			return err
		}
	}
	return nil
}

// runConverter 调用 heif-convert 转换 abs，返回它转出来的完整 JPEG。
// patched 不是 nil 时，转的是这份内容（写在缓存目录里的一个临时副本里），不是 abs 本身；原文件永远不动。
//
// 没装这个工具报 ErrNoConverter；转不出来、到时间还没转完，都报 ErrUnsupported（这个版本的 libheif 不认
// AVIF、文件是坏的，都在这一类里）。临时文件用完就删。
func (s *Service) runConverter(abs string, patched []byte) ([]byte, error) {
	tool, err := exec.LookPath(s.converter)
	if err != nil {
		return nil, ErrNoConverter
	}
	in := abs
	if patched != nil {
		tmpIn, err := os.CreateTemp(s.dir, "conv-*.heic")
		if err != nil {
			return nil, err
		}
		in = tmpIn.Name()
		_, werr := tmpIn.Write(patched)
		tmpIn.Close()
		if werr != nil {
			os.Remove(in)
			return nil, werr
		}
		defer os.Remove(in)
	}
	// 这个工具按输出文件名的后缀决定写成什么格式，所以临时文件要以 .jpg 结尾
	tmp, err := os.CreateTemp(s.dir, "conv-*.jpg")
	if err != nil {
		return nil, err
	}
	out := tmp.Name()
	tmp.Close()
	os.Remove(out) // 让它自己来写这个文件

	ctx, cancel := context.WithTimeout(context.Background(), s.timeout)
	defer cancel()
	stderr := limitedBuffer{max: maxStderrBytes}
	cmd := exec.CommandContext(ctx, tool, "-q", strconv.Itoa(convertQuality), in, out)
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		os.Remove(out)
		// 日志里不写是哪张照片，只写工具说的原因
		if ctx.Err() == nil && stderr.buf.Len() > 0 {
			log.Printf("转换 HEIC 没成功：%s", firstLine(stderr.buf.String()))
		}
		return nil, ErrUnsupported
	}
	data, err := os.ReadFile(out)
	os.Remove(out)
	if err != nil {
		return nil, err
	}
	return data, nil
}

func firstLine(s string) string {
	line, _, _ := strings.Cut(s, "\n")
	return strings.TrimSpace(line)
}

func exists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

// limitedBuffer 是最多留 max 字节的缓冲：转换工具的输出只用来记日志，不让它没完没了地占内存。
type limitedBuffer struct {
	buf bytes.Buffer
	max int
}

func (b *limitedBuffer) Write(p []byte) (int, error) {
	n := len(p)
	if left := b.max - b.buf.Len(); left < len(p) {
		p = p[:max(left, 0)]
	}
	b.buf.Write(p)
	return n, nil
}
