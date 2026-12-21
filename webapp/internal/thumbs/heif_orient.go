package thumbs

import (
	"encoding/binary"
	"image"
)

// iPhone 拍的竖幅照片，像素是横着存的，靠文件头里的两个属性说明怎么摆才是正的：
// irot（逆时针转多少度）和 imir（沿哪条轴翻）。
//
// 板子上那个版本的 heif-convert（libheif 1.6.1）对它们的态度不一致：主图是单独一张时会转，
// 主图是由几十小块拼成的（iPhone 的照片都是这样）时就不转。换个版本的工具有可能又不一样。
// 所以不指望它：转换以前先给转换工具一份去掉这两个属性的副本（长度不变，原文件不动），
// 它只管解码；转和翻统一由这边的程序按文件头里写的来做。
//
// 文件头的结构（盒子套盒子）：meta → pitm（哪一项是主图）、iprp → ipco（全部属性，按顺序编号）、
// ipma（每一项用了哪几号属性）。

// heifOrient 是 HEIC 文件头里写的“这张照片怎么摆才是正的”。
type heifOrient struct {
	rotDeg int // 逆时针转多少度：0、90、180、270
	mirror int // 沿哪条轴翻：-1 不翻，0 左右翻（沿着竖直的轴），1 上下翻
}

func (o heifOrient) none() bool { return o.rotDeg == 0 && o.mirror < 0 }

type heifBox struct {
	typ       string
	body, end int // 内容从哪里开始、盒子到哪里结束（都是相对整个文件的字节位置）
}

func heifFind(boxes []heifBox, typ string) *heifBox {
	for i := range boxes {
		if boxes[i].typ == typ {
			return &boxes[i]
		}
	}
	return nil
}

// heifChildren 读出 [start, end) 里的盒子。读到不合法的地方就停下，返回前面读到的。
func heifChildren(data []byte, start, end int) []heifBox {
	var out []heifBox
	for pos := start; pos+8 <= end && len(out) < 4096; {
		size := int(binary.BigEndian.Uint32(data[pos : pos+4]))
		switch size {
		case 1: // 长度放不下 32 位：后面跟着 64 位的长度
			if pos+16 > end || binary.BigEndian.Uint64(data[pos+8:pos+16]) > uint64(end-pos) {
				return out
			}
			size = int(binary.BigEndian.Uint64(data[pos+8 : pos+16]))
		case 0: // 一直延到这一层的末尾
			size = end - pos
		}
		if size < 8 || pos+size > end {
			return out
		}
		out = append(out, heifBox{string(data[pos+4 : pos+8]), pos + 8, pos + size})
		pos += size
	}
	return out
}

// heifAssoc 是 ipma 里的一条关联：主图用了几号属性，这条关联写在文件的哪里（占 1 个还是 2 个字节）。
type heifAssoc struct {
	prop  int
	at    int
	width int
}

// heifPrimary 返回 ipco 里的全部属性，和主图挂在它们上面的那几条关联（按挂上去的顺序）。
// 读不出来（不是 HEIF、文件坏了）返回 nil。
func heifPrimary(data []byte) (props []heifBox, assocs []heifAssoc) {
	meta := heifFind(heifChildren(data, 0, len(data)), "meta")
	if meta == nil {
		return nil, nil
	}
	kids := heifChildren(data, meta.body+4, meta.end) // meta 的内容开头多 4 个字节：版本和标志
	pitm, iprp := heifFind(kids, "pitm"), heifFind(kids, "iprp")
	if pitm == nil || iprp == nil || pitm.end-pitm.body < 6 {
		return nil, nil
	}
	primary := uint32(binary.BigEndian.Uint16(data[pitm.body+4:])) // 版本 0 里编号是 16 位
	if data[pitm.body] != 0 {
		if pitm.end-pitm.body < 8 {
			return nil, nil
		}
		primary = binary.BigEndian.Uint32(data[pitm.body+4:]) // 版本 1 里是 32 位
	}
	ik := heifChildren(data, iprp.body, iprp.end)
	ipco, ipma := heifFind(ik, "ipco"), heifFind(ik, "ipma")
	if ipco == nil || ipma == nil || ipma.end-ipma.body < 8 {
		return nil, nil
	}
	props = heifChildren(data, ipco.body, ipco.end)

	// ipma：版本和标志（4 字节）、条目数（4 字节），然后一条条：项的编号、用了几个属性、各是几号
	version, flags := data[ipma.body], binary.BigEndian.Uint32(data[ipma.body:ipma.body+4])&0xFFFFFF
	count := binary.BigEndian.Uint32(data[ipma.body+4 : ipma.body+8])
	idSize, width := 2, 1
	if version >= 1 {
		idSize = 4
	}
	if flags&1 != 0 {
		width = 2
	}
	pos := ipma.body + 8
	for i := uint32(0); i < count && pos+idSize+1 <= ipma.end; i++ {
		id := uint32(binary.BigEndian.Uint16(data[pos:]))
		if idSize == 4 {
			id = binary.BigEndian.Uint32(data[pos:])
		}
		pos += idSize
		n := int(data[pos])
		pos++
		for k := 0; k < n; k++ {
			if pos+width > ipma.end {
				return props, assocs
			}
			v := uint32(data[pos]) & 0x7F
			if width == 2 {
				v = uint32(binary.BigEndian.Uint16(data[pos:])) & 0x7FFF
			}
			at := pos
			pos += width
			if id == primary {
				assocs = append(assocs, heifAssoc{prop: int(v), at: at, width: width})
			}
		}
	}
	return props, assocs
}

// heifTransforms 读出主图该转多少度、该不该翻。
func heifTransforms(data []byte) heifOrient {
	o := heifOrient{mirror: -1}
	props, assocs := heifPrimary(data)
	for _, a := range assocs {
		if a.prop < 1 || a.prop > len(props) || props[a.prop-1].end-props[a.prop-1].body < 1 {
			continue
		}
		p := props[a.prop-1]
		switch p.typ {
		case "irot":
			o.rotDeg = int(data[p.body]&3) * 90
		case "imir":
			o.mirror = int(data[p.body] & 1)
		}
	}
	return o
}

// stripHeifTransforms 返回 data 的一份副本：挂在主图上的 irot、imir 都改成了什么也不做的 free 盒子
// （只改盒子的类型，长度不变，所以文件里记的数据位置不用动），关联上的“必要的”那一位也去掉了。
// 转换工具拿到这份副本就只管解码，不会自己去转、去翻。
func stripHeifTransforms(data []byte) []byte {
	out := append([]byte(nil), data...)
	props, assocs := heifPrimary(out)
	for _, a := range assocs {
		if a.prop < 1 || a.prop > len(props) {
			continue
		}
		p := props[a.prop-1]
		if p.typ != "irot" && p.typ != "imir" {
			continue
		}
		copy(out[p.body-4:p.body], "free") // 盒子的类型写在它的内容前面
		out[a.at] &^= 0x80                 // “必要的”是最高位（占 1 个、2 个字节都是）
	}
	return out
}

// applyHeifOrient 按文件头里写的把图摆正：先转，后翻。
func applyHeifOrient(src *image.RGBA, o heifOrient) *image.RGBA {
	switch o.rotDeg {
	case 90: // 文件里写的是逆时针的角度，rot90 这些是顺时针转
		src = rot270(src)
	case 180:
		src = rot180(src)
	case 270:
		src = rot90(src)
	}
	switch o.mirror {
	case 0:
		src = flipH(src)
	case 1:
		src = flipV(src)
	}
	return src
}
