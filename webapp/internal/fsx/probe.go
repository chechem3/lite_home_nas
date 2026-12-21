package fsx

import (
	"encoding/binary"
	"io"
	"os"
)

// maxProbeBoxes 是认编码时一层里最多读多少个盒子。正常的文件一层里只有几个到几十个；
// 坏文件里盒子的长度乱写，靠这个兜底，不至于没完没了地读。
const maxProbeBoxes = 4096

// VideoCodec 认出一个视频用的是什么编码，返回文件头里的四字符标记（avc1、hvc1……）和给人看的名字
// （H.264、H.265……）。只读 MP4、MOV 这类文件里的“目录”（moov 那一段，通常不到 1 MB），不解码，
// 也不读画面数据本身，所以 1 GB 的文件也只是一瞬间的事。
//
// 不是这一族的文件（MKV、AVI、WebM……）、里面没有画面的轨道：两者都是空串，不报错。文件读不了才报错。
func VideoCodec(abs string) (codec, name string, err error) {
	f, err := os.Open(abs)
	if err != nil {
		return "", "", wrapIO(err, "打开文件")
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return "", "", wrapIO(err, "读取信息")
	}
	if info.IsDir() {
		return "", "", errf(CodeNotDir, "这是一个文件夹，不是视频")
	}
	codec = videoCodecIn(f, info.Size())
	return codec, codecName(codec), nil
}

// videoCodecIn 是 VideoCodec 的本体。文件用“按位置读”的接口表示，测试里可以换成一个不占内存的假文件。
func videoCodecIn(r io.ReaderAt, size int64) string {
	for _, b := range childBoxes(r, 0, size) {
		if b.typ == "moov" {
			return videoTrackCodec(r, b)
		}
	}
	return ""
}

// videoTrackCodec 在 moov 里找第一条画面的轨道（hdlr 里写着 vide 的那种），读出它的编码标记。
// 声音、字幕这些轨道要跳过——iPhone 拍的视频里，声音的轨道有时排在画面前面。
func videoTrackCodec(r io.ReaderAt, moov bmffBox) string {
	for _, trak := range childBoxes(r, moov.body, moov.end) {
		if trak.typ != "trak" {
			continue
		}
		mdia := childBoxesOf(r, childBoxes(r, trak.body, trak.end), "mdia")
		hdlr := findBox(mdia, "hdlr")
		if hdlr == nil || readTag(r, hdlr.body+8) != "vide" {
			continue
		}
		stbl := childBoxesOf(r, childBoxesOf(r, mdia, "minf"), "stbl")
		stsd := findBox(stbl, "stsd")
		if stsd == nil {
			continue
		}
		// stsd：版本和标志（4 字节）、条目数（4 字节），然后是第一个条目：长度（4 字节）、编码标记（4 字节）
		var buf [12]byte
		if n, _ := r.ReadAt(buf[:], stsd.body+4); n != len(buf) || binary.BigEndian.Uint32(buf[0:4]) == 0 {
			continue
		}
		codec := string(buf[8:12])
		for i := 0; i < len(codec); i++ {
			if codec[i] < 0x20 || codec[i] > 0x7e {
				return "" // 不是能打印的字符：文件头是坏的
			}
		}
		return codec
	}
	return ""
}

// codecName 把编码标记翻成给人看的名字；不认识的标记原样返回。
func codecName(codec string) string {
	switch codec {
	case "avc1", "avc3":
		return "H.264"
	case "hvc1", "hev1":
		return "H.265"
	case "av01":
		return "AV1"
	case "vp08":
		return "VP8"
	case "vp09":
		return "VP9"
	case "mp4v":
		return "MPEG-4"
	case "ap4h", "apch", "apcn", "apcs", "apco", "ap4a":
		return "ProRes"
	}
	return codec
}

// ---- 读 MP4 / MOV 的文件头 ----
//
// 这类文件是一个个“盒子”套起来的：每个盒子开头是 4 字节的长度和 4 字节的类型（ftyp、mdat、moov……），
// moov 里面套着 trak（一条轨道），trak 里面的 mdia 写着这条轨道是画面还是声音，再往里的 stsd 写着编码。

// bmffBox 是一个盒子：类型、内容从哪里开始、到哪里结束（都是相对文件开头的字节位置）。
type bmffBox struct {
	typ  string
	body int64
	end  int64
}

// childBoxes 读出 [start, end) 里的盒子，只看每个盒子的开头，不进到盒子里面去。
// 读到不合法的地方（长度比盒子头还短、越过 end）就停下，返回前面读到的。
func childBoxes(r io.ReaderAt, start, end int64) []bmffBox {
	var out []bmffBox
	for pos := start; pos+8 <= end && len(out) < maxProbeBoxes; {
		b, ok := nextBox(r, pos, end)
		if !ok {
			break
		}
		out = append(out, b)
		pos = b.end
	}
	return out
}

// nextBox 读 pos 上的那个盒子。
func nextBox(r io.ReaderAt, pos, end int64) (bmffBox, bool) {
	var head [16]byte
	n, _ := r.ReadAt(head[:], pos) // 到了文件末尾会少读几个字节，读到的部分照样可用
	if n < 8 {
		return bmffBox{}, false
	}
	size := int64(binary.BigEndian.Uint32(head[0:4]))
	switch size {
	case 1: // 长度放不下 32 位：后面跟着 64 位的长度
		if n < 16 {
			return bmffBox{}, false
		}
		size = int64(binary.BigEndian.Uint64(head[8:16]))
	case 0: // 一直延到这一层的末尾
		size = end - pos
	}
	if size < 8 || pos+size > end {
		return bmffBox{}, false
	}
	return bmffBox{typ: string(head[4:8]), body: pos + 8, end: pos + size}, true
}

func findBox(boxes []bmffBox, typ string) *bmffBox {
	for i := range boxes {
		if boxes[i].typ == typ {
			return &boxes[i]
		}
	}
	return nil
}

// childBoxesOf 在 boxes 里找到 typ 的盒子，读出它的子盒子；找不到返回 nil。
func childBoxesOf(r io.ReaderAt, boxes []bmffBox, typ string) []bmffBox {
	b := findBox(boxes, typ)
	if b == nil {
		return nil
	}
	return childBoxes(r, b.body, b.end)
}

// readTag 读 pos 上的 4 个字符（编码标记、轨道类型都是 4 个字符）；读不到返回空串。
func readTag(r io.ReaderAt, pos int64) string {
	var buf [4]byte
	if n, _ := r.ReadAt(buf[:], pos); n != len(buf) {
		return ""
	}
	return string(buf[:])
}
