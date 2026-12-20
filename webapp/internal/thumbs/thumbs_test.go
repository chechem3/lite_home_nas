package thumbs

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func solid(w, h int, c color.Color) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, c)
		}
	}
	return img
}

func sameColor(a, b color.Color) bool {
	r1, g1, b1, a1 := a.RGBA()
	r2, g2, b2, a2 := b.RGBA()
	return r1 == r2 && g1 == g2 && b1 == b2 && a1 == a2
}

// near 判断两个颜色是否差不多：JPEG 是有损压缩，解出来会和原来差一点点。
func near(a, b color.Color) bool {
	r1, g1, b1, a1 := a.RGBA()
	r2, g2, b2, a2 := b.RGBA()
	const tol = 60 << 8
	return abs32(r1, r2) <= tol && abs32(g1, g2) <= tol && abs32(b1, b2) <= tol && a1 == a2
}

func abs32(a, b uint32) uint32 {
	if a > b {
		return a - b
	}
	return b - a
}

func TestTransforms(t *testing.T) {
	const w, h = 4, 2
	src := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			src.SetRGBA(x, y, color.RGBA{uint8(x * 40), uint8(y * 100), 7, 255})
		}
	}
	check := func(name string, dst *image.RGBA, at func(X, Y int) color.Color) {
		t.Helper()
		if dst.Rect.Dx() == 0 {
			t.Fatalf("%s：结果为空", name)
		}
		for Y := 0; Y < dst.Rect.Dy(); Y++ {
			for X := 0; X < dst.Rect.Dx(); X++ {
				if !sameColor(dst.At(X, Y), at(X, Y)) {
					t.Fatalf("%s：(%d,%d) 的颜色不对", name, X, Y)
				}
			}
		}
	}
	r90 := rot90(src)
	if r90.Rect.Dx() != h || r90.Rect.Dy() != w {
		t.Fatalf("转 90° 后尺寸应变成 %d×%d，实际 %d×%d", h, w, r90.Rect.Dx(), r90.Rect.Dy())
	}
	check("顺时针 90°", r90, func(X, Y int) color.Color { return src.At(Y, h-1-X) })
	check("顺时针 270°", rot270(src), func(X, Y int) color.Color { return src.At(w-1-Y, X) })
	check("顺时针 180°", rot180(src), func(X, Y int) color.Color { return src.At(w-1-X, h-1-Y) })
	check("左右翻", flipH(src), func(X, Y int) color.Color { return src.At(w-1-X, Y) })
	check("上下翻", flipV(src), func(X, Y int) color.Color { return src.At(X, h-1-Y) })
}

func TestApplyOrientation(t *testing.T) {
	red := color.RGBA{255, 0, 0, 255}
	src := solid(4, 2, color.RGBA{0, 0, 0, 255})
	src.SetRGBA(0, 0, red)

	// 方向 6（顺时针转 90°）：原来左上角的点应落到右上角
	out := applyOrientation(src, 6)
	if out.Rect.Dx() != 2 || out.Rect.Dy() != 4 {
		t.Fatalf("转正后尺寸应为 2×4，实际 %d×%d", out.Rect.Dx(), out.Rect.Dy())
	}
	if !sameColor(out.At(1, 0), red) || sameColor(out.At(0, 0), red) {
		t.Fatal("方向 6：左上角的红点应落到右上角")
	}
	// 方向 8（逆时针转 90°）：应落到左下角
	out = applyOrientation(src, 8)
	if !sameColor(out.At(0, 3), red) {
		t.Fatal("方向 8：左上角的红点应落到左下角")
	}
	// 方向 3：应落到右下角
	out = applyOrientation(src, 3)
	if !sameColor(out.At(3, 1), red) {
		t.Fatal("方向 3：左上角的红点应落到右下角")
	}
	// 方向 2：左右翻，落到右上角
	out = applyOrientation(src, 2)
	if !sameColor(out.At(3, 0), red) {
		t.Fatal("方向 2：左上角的红点应落到右上角")
	}
	// 方向 1 和不认识的值：不动
	if got := applyOrientation(src, 1); got != src {
		t.Fatal("方向 1 不应改动图片")
	}
	if got := applyOrientation(src, 99); got != src {
		t.Fatal("不认识的方向不应改动图片")
	}
}

// exifSegment 造一个只带“拍摄方向”这一个标签的 EXIF 段（APP1）。
func exifSegment(bo binary.ByteOrder, orientation uint16) []byte {
	byteOrderMark := []byte("II")
	if bo == binary.BigEndian {
		byteOrderMark = []byte("MM")
	}
	var tiff bytes.Buffer
	tiff.Write(byteOrderMark)
	_ = binary.Write(&tiff, bo, uint16(0x2A))
	_ = binary.Write(&tiff, bo, uint32(8))
	_ = binary.Write(&tiff, bo, uint16(1)) // 一个条目
	_ = binary.Write(&tiff, bo, uint16(0x0112))
	_ = binary.Write(&tiff, bo, uint16(3)) // SHORT
	_ = binary.Write(&tiff, bo, uint32(1))
	_ = binary.Write(&tiff, bo, orientation)
	_ = binary.Write(&tiff, bo, uint16(0)) // 值域补齐
	_ = binary.Write(&tiff, bo, uint32(0)) // 没有下一个 IFD

	body := append([]byte("Exif\x00\x00"), tiff.Bytes()...)
	size := len(body) + 2
	return append([]byte{0xFF, 0xE1, byte(size >> 8), byte(size)}, body...)
}

func TestJpegOrientation(t *testing.T) {
	// 前面先放一个无关的 APP0 段，EXIF 段在它后面
	app0 := []byte{0xFF, 0xE0, 0x00, 0x05, 'J', 'F', 'I'} // 长度 5 = 两个长度字节 + 三个内容字节
	jpegWith := func(seg []byte) []byte {
		return append(append([]byte{0xFF, 0xD8}, app0...), seg...)
	}
	if got := jpegOrientation(jpegWith(exifSegment(binary.LittleEndian, 6))); got != 6 {
		t.Fatalf("小端 EXIF：应读到 6，实际 %d", got)
	}
	if got := jpegOrientation(jpegWith(exifSegment(binary.BigEndian, 3))); got != 3 {
		t.Fatalf("大端 EXIF：应读到 3，实际 %d", got)
	}
	if got := jpegOrientation([]byte{0xFF, 0xD8}); got != 1 {
		t.Fatalf("没有 EXIF 应为 1，实际 %d", got)
	}
	if got := jpegOrientation([]byte("not a jpeg at all")); got != 1 {
		t.Fatalf("不是 JPEG 应为 1，实际 %d", got)
	}
	if got := jpegOrientation(jpegWith(exifSegment(binary.LittleEndian, 6))[:20]); got != 1 {
		t.Fatalf("被截断的文件应为 1，实际 %d", got)
	}
	if got := jpegOrientation(append([]byte{0xFF, 0xD8}, bytes.Repeat([]byte{0}, 300_000)...)); got != 1 {
		t.Fatalf("全是零的文件应为 1，实际 %d", got)
	}
}

func TestResizeToFit(t *testing.T) {
	dims := func(img image.Image) (int, int) { return img.Bounds().Dx(), img.Bounds().Dy() }
	if w, h := dims(resizeToFit(solid(400, 200, color.RGBA{0, 0, 0, 255}), 256)); w != 256 || h != 128 {
		t.Fatalf("400×200 缩到最长边 256 应为 256×128，实际 %d×%d", w, h)
	}
	if w, h := dims(resizeToFit(solid(200, 400, color.RGBA{0, 0, 0, 255}), 256)); w != 128 || h != 256 {
		t.Fatalf("200×400 缩到最长边 256 应为 128×256，实际 %d×%d", w, h)
	}
	if w, h := dims(resizeToFit(solid(100, 50, color.RGBA{0, 0, 0, 255}), 256)); w != 100 || h != 50 {
		t.Fatalf("已经够小的图不应放大，实际 %d×%d", w, h)
	}
	if w, h := dims(resizeToFit(solid(3000, 2000, color.RGBA{0, 0, 0, 255}), 256)); w != 256 || h != 171 {
		t.Fatalf("缩小很多次时也应保持比例，实际 %d×%d", w, h)
	}
	// 缩小后颜色不应跑偏
	out := resizeToFit(solid(1000, 1000, color.RGBA{200, 40, 10, 255}), 128)
	if !sameColor(out.At(64, 64), color.RGBA{200, 40, 10, 255}) {
		t.Fatal("纯色图缩小后颜色应保持不变")
	}
}

func writeImage(t *testing.T, path string, img image.Image, asJPEG bool) {
	t.Helper()
	var buf bytes.Buffer
	var err error
	if asJPEG {
		err = jpeg.Encode(&buf, img, &jpeg.Options{Quality: 95})
	} else {
		err = png.Encode(&buf, img)
	}
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

func decodeJPEG(t *testing.T, path string) image.Image {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	img, err := jpeg.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	return img
}

func TestEnsure(t *testing.T) {
	dir := t.TempDir()
	svc, err := New(filepath.Join(dir, "thumbs"))
	if err != nil {
		t.Fatal(err)
	}
	cacheFiles := func() int {
		des, _ := os.ReadDir(filepath.Join(dir, "thumbs"))
		return len(des)
	}

	// 一张 400×200 的 PNG：左上角一块红
	src := solid(400, 200, color.RGBA{0, 0, 255, 255})
	red := color.RGBA{255, 0, 0, 255}
	for y := 0; y < 10; y++ {
		for x := 0; x < 10; x++ {
			src.SetRGBA(x, y, red)
		}
	}
	pngPath := filepath.Join(dir, "pics", "a.png")
	writeImage(t, pngPath, src, false)
	m := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	if err := os.Chtimes(pngPath, m, m); err != nil {
		t.Fatal(err)
	}

	p, err := svc.Ensure(pngPath, m, 256)
	if err != nil {
		t.Fatal(err)
	}
	img := decodeJPEG(t, p)
	if img.Bounds().Dx() != 256 || img.Bounds().Dy() != 128 {
		t.Fatalf("缩略图应为 256×128，实际 %d×%d", img.Bounds().Dx(), img.Bounds().Dy())
	}
	if !near(img.At(3, 3), red) {
		t.Fatal("没有 EXIF 的图片方向不该变：左上角应是红色")
	}

	// 再要一次：命中缓存，不重复生成
	p2, err := svc.Ensure(pngPath, m, 256)
	if err != nil || p2 != p || cacheFiles() != 1 {
		t.Fatalf("第二次应命中缓存：%v %s != %s，缓存文件 %d 个", err, p2, p, cacheFiles())
	}

	// 要大一号的：是另一张
	if _, err := svc.Ensure(pngPath, m, 1024); err != nil || cacheFiles() != 2 {
		t.Fatalf("不同尺寸应各有一张：%v %d", err, cacheFiles())
	}

	// 源文件改了：旧缩略图不再使用
	m2 := m.Add(time.Hour)
	if err := os.Chtimes(pngPath, m2, m2); err != nil {
		t.Fatal(err)
	}
	p3, err := svc.Ensure(pngPath, m2, 256)
	if err != nil || p3 == p {
		t.Fatalf("文件变了应生成新的缩略图：%v %s %s", err, p3, p)
	}

	// 手机拍的照片：像素是横着存的，靠 EXIF 方向 6 说明要顺时针转 90° 才是正的
	jpegPath := filepath.Join(dir, "pics", "phone.jpg")
	writeImage(t, jpegPath, src, true)
	raw, err := os.ReadFile(jpegPath)
	if err != nil {
		t.Fatal(err)
	}
	if got := jpegOrientation(raw); got != 1 {
		t.Fatalf("普通 JPEG 没有方向信息：%d", got)
	}
	withExif := append(append([]byte{0xFF, 0xD8}, exifSegment(binary.LittleEndian, 6)...), raw[2:]...)
	if err := os.WriteFile(jpegPath, withExif, 0o644); err != nil {
		t.Fatal(err)
	}
	info, _ := os.Stat(jpegPath)
	pj, err := svc.Ensure(jpegPath, info.ModTime(), 256)
	if err != nil {
		t.Fatal(err)
	}
	img = decodeJPEG(t, pj)
	if img.Bounds().Dx() != 128 || img.Bounds().Dy() != 256 {
		t.Fatalf("方向 6 的照片转正后应为 128×256，实际 %d×%d", img.Bounds().Dx(), img.Bounds().Dy())
	}
	if !near(img.At(125, 2), red) || near(img.At(2, 2), red) {
		t.Fatal("转正后原来左上角的红色应出现在右上角")
	}

	// 不是图片的、坏掉的：报“不支持”，不生成文件
	txtPath := filepath.Join(dir, "pics", "note.txt")
	if err := os.WriteFile(txtPath, []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	before := cacheFiles()
	if _, err := svc.Ensure(txtPath, m, 256); err != ErrUnsupported {
		t.Fatalf("文本文件应报不支持：%v", err)
	}
	badPath := filepath.Join(dir, "pics", "broken.jpg")
	if err := os.WriteFile(badPath, raw[:len(raw)/2], 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Ensure(badPath, m, 256); err != ErrUnsupported {
		t.Fatalf("截断的图片应报不支持：%v", err)
	}
	if _, err := svc.Ensure(filepath.Join(dir, "nope.png"), m, 256); err == nil {
		t.Fatal("不存在的文件应报错")
	}
	if cacheFiles() != before {
		t.Fatal("失败的请求不应留下缓存文件")
	}
}
