package thumbs

import (
	"bytes"
	"encoding/binary"
	"image"
)

// jpegOrientation 从 JPEG 文件开头读 EXIF 里的拍摄方向（1–8）；读不到或不是 JPEG 时返回 1（不用转）。
// 只看文件开头 256KB，EXIF 都在这一段里。
func jpegOrientation(data []byte) int {
	if len(data) < 4 || data[0] != 0xFF || data[1] != 0xD8 {
		return 1
	}
	if len(data) > 256<<10 {
		data = data[:256<<10]
	}
	exif := []byte("Exif\x00\x00")
	pos := 2
	for pos+4 <= len(data) {
		if data[pos] != 0xFF {
			return 1
		}
		marker := int(data[pos+1])
		pos += 2
		// 这些标记后面没有长度字段
		if marker == 0xD8 || marker == 0x01 || (marker >= 0xD0 && marker <= 0xD7) {
			continue
		}
		if pos+2 > len(data) {
			return 1
		}
		size := int(data[pos])<<8 | int(data[pos+1])
		if size < 2 || pos+size > len(data) {
			return 1
		}
		seg := data[pos+2 : pos+size]
		if marker == 0xE1 && bytes.HasPrefix(seg, exif) {
			return tiffOrientation(seg[len(exif):])
		}
		pos += size
	}
	return 1
}

// tiffOrientation 在 EXIF 的 TIFF 部分里找方向标签（0x0112）。
func tiffOrientation(b []byte) int {
	if len(b) < 8 {
		return 1
	}
	var bo binary.ByteOrder
	switch {
	case b[0] == 0x49 && b[1] == 0x49: // "II"：小端
		bo = binary.LittleEndian
	case b[0] == 0x4D && b[1] == 0x4D: // "MM"：大端
		bo = binary.BigEndian
	default:
		return 1
	}
	if bo.Uint16(b[2:4]) != 0x2A {
		return 1
	}
	off := int(bo.Uint32(b[4:8])) // 第一个 IFD 的位置
	if off < 8 || off+2 > len(b) {
		return 1
	}
	count := int(bo.Uint16(b[off : off+2]))
	for i := 0; i < count; i++ {
		e := off + 2 + i*12 // 每个条目 12 个字节
		if e+12 > len(b) {
			return 1
		}
		if bo.Uint16(b[e:e+2]) == 0x0112 {
			// SHORT 类型的值放在 4 字节值域的开头
			if v := int(bo.Uint16(b[e+8 : e+10])); v >= 1 && v <= 8 {
				return v
			}
		}
	}
	return 1
}

// applyOrientation 按 EXIF 的拍摄方向把图片转正。
//
//	1 不转      2 左右翻    3 转 180°  4 上下翻
//	5 转 90° 再左右翻       6 转 90°   7 转 90° 再上下翻   8 转 270°
func applyOrientation(src *image.RGBA, orientation int) *image.RGBA {
	switch orientation {
	case 2:
		return flipH(src)
	case 3:
		return rot180(src)
	case 4:
		return flipV(src)
	case 5:
		return flipH(rot90(src))
	case 6:
		return rot90(src)
	case 7:
		return flipV(rot90(src))
	case 8:
		return rot270(src)
	}
	return src
}

// 下面几个变换都是“顺时针”的方向，输入输出都是左上角为原点的图。

func rot90(src *image.RGBA) *image.RGBA {
	w, h := src.Rect.Dx(), src.Rect.Dy()
	dst := image.NewRGBA(image.Rect(0, 0, h, w))
	for y := 0; y < h; y++ {
		row := src.Pix[src.PixOffset(0, y):src.PixOffset(w, y)]
		for x := 0; x < w; x++ {
			i := dst.PixOffset(h-1-y, x)
			dst.Pix[i+0], dst.Pix[i+1], dst.Pix[i+2], dst.Pix[i+3] = row[x*4], row[x*4+1], row[x*4+2], row[x*4+3]
		}
	}
	return dst
}

func rot180(src *image.RGBA) *image.RGBA {
	return flipV(flipH(src))
}

func rot270(src *image.RGBA) *image.RGBA {
	return rot90(rot90(rot90(src)))
}

func flipH(src *image.RGBA) *image.RGBA {
	w, h := src.Rect.Dx(), src.Rect.Dy()
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		row := src.Pix[src.PixOffset(0, y):src.PixOffset(w, y)]
		for x := 0; x < w; x++ {
			i := dst.PixOffset(w-1-x, y)
			dst.Pix[i+0], dst.Pix[i+1], dst.Pix[i+2], dst.Pix[i+3] = row[x*4], row[x*4+1], row[x*4+2], row[x*4+3]
		}
	}
	return dst
}

func flipV(src *image.RGBA) *image.RGBA {
	w, h := src.Rect.Dx(), src.Rect.Dy()
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		copy(dst.Pix[dst.PixOffset(0, h-1-y):dst.PixOffset(0, h-y)], src.Pix[src.PixOffset(0, y):src.PixOffset(0, y+1)])
	}
	return dst
}
