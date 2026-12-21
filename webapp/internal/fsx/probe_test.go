package fsx

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
)

// 下面几个小工具在测试里现拼一个 MP4 / MOV 的文件头：只搭“目录”的骨架，没有画面数据。
// 真的视频也是这个结构（长度 + 类型的盒子一层套一层），只是 mdat 里有几十 MB 到上 GB 的数据。

func u32(n uint32) []byte {
	b := make([]byte, 4)
	binary.BigEndian.PutUint32(b, n)
	return b
}

// box 造一个盒子：4 字节长度、4 字节类型，后面是内容
func box(typ string, body ...[]byte) []byte {
	var content []byte
	for _, b := range body {
		content = append(content, b...)
	}
	out := make([]byte, 8+len(content))
	binary.BigEndian.PutUint32(out[0:4], uint32(len(out)))
	copy(out[4:8], typ)
	copy(out[8:], content)
	return out
}

// trak 造一条轨道。handler 是 vide（画面）、soun（声音）这些；codec 是 stsd 里写着的编码标记。
// 和真文件一样：一条轨道里 tkhd、mdia 并排，mdia 里面是 mdhd、hdlr、minf，minf 里面的 stbl 里有 stsd。
func trak(handler, codec string) []byte {
	hdlr := box("hdlr", make([]byte, 8), []byte(handler), make([]byte, 12))
	stsd := box("stsd", u32(0), u32(1), box(codec, make([]byte, 78)))
	stbl := box("stbl", stsd, box("stts", u32(0), u32(0)))
	mdia := box("mdia", box("mdhd", make([]byte, 24)), hdlr, box("minf", stbl))
	return box("trak", box("tkhd", make([]byte, 84)), mdia)
}

func moov(children ...[]byte) []byte {
	return box("moov", append([][]byte{box("mvhd", make([]byte, 100))}, children...)...)
}

func writeProbeFile(t *testing.T, name string, data []byte) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(p, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestVideoCodec(t *testing.T) {
	// iPhone 拍的 MOV：先是一条画面的轨道（H.265），再是一条声音的轨道；moov 在文件末尾
	mov := writeProbeFile(t, "IMG_0001.MOV", bytes.Join([][]byte{
		box("ftyp", []byte("qt  "), make([]byte, 12)),
		box("mdat", make([]byte, 1000)),
		moov(trak("vide", "hvc1"), trak("soun", "mp4a")),
	}, nil))
	if codec, name := mustCodec(t, mov); codec != "hvc1" || name != "H.265" {
		t.Fatalf("MOV 应认出 hvc1 / H.265，实际 %q / %q", codec, name)
	}

	// H.264 的 MP4：声音的轨道排在前面，要跳过它去找画面的那条
	mp4 := writeProbeFile(t, "clip.mp4", bytes.Join([][]byte{
		box("ftyp", []byte("isom"), make([]byte, 12)),
		moov(trak("soun", "mp4a"), trak("vide", "avc1")),
		box("mdat", make([]byte, 1000)),
	}, nil))
	if codec, name := mustCodec(t, mp4); codec != "avc1" || name != "H.264" {
		t.Fatalf("MP4 应认出 avc1 / H.264，实际 %q / %q", codec, name)
	}

	// 认识的编码标记各有名字；不认识的把标记本身当名字
	for fourcc, want := range map[string]string{"hev1": "H.265", "av01": "AV1", "vp09": "VP9", "ap4h": "ProRes", "s263": "s263"} {
		p := writeProbeFile(t, "x.mp4", moov(trak("vide", fourcc)))
		if codec, name := mustCodec(t, p); codec != fourcc || name != want {
			t.Fatalf("%s 应是 %q，实际 %q / %q", fourcc, want, codec, name)
		}
	}

	// 没有画面轨道的（只有声音）、不是 MP4 家族的、坏了一半的：都认不出来，但不报错
	for what, data := range map[string][]byte{
		"只有声音":     moov(trak("soun", "mp4a")),
		"没有 moov":  bytes.Join([][]byte{box("ftyp", []byte("isom")), box("mdat", make([]byte, 50))}, nil),
		"一张 PNG":   append([]byte("\x89PNG\r\n\x1a\n"), make([]byte, 100)...),
		"moov 被截断": moov(trak("vide", "hvc1"))[:40],
		"盒子的长度不合法（比头还短）": append([]byte{0, 0, 0, 4, 'm', 'o', 'o', 'v'}, make([]byte, 40)...),
		"空的": nil,
	} {
		if codec, name, err := VideoCodec(writeProbeFile(t, "bad.bin", data)); err != nil || codec != "" || name != "" {
			t.Fatalf("%s：应为空且不报错，实际 %q / %q / %v", what, codec, name, err)
		}
	}

	// 大个头的盒子（长度要用 64 位写）和“一直延到文件末尾”的盒子（长度写 0），moov 都还能找到
	largeFree := make([]byte, 16)
	binary.BigEndian.PutUint32(largeFree[0:4], 1)
	copy(largeFree[4:8], "free")
	binary.BigEndian.PutUint64(largeFree[8:16], 16)
	if codec, _ := mustCodec(t, writeProbeFile(t, "large.mov", bytes.Join([][]byte{largeFree, moov(trak("vide", "hvc1"))}, nil))); codec != "hvc1" {
		t.Fatalf("64 位长度的盒子应能跳过，实际 %q", codec)
	}
	openEnded := moov(trak("vide", "hvc1"))
	binary.BigEndian.PutUint32(openEnded[0:4], 0)
	if codec, _ := mustCodec(t, writeProbeFile(t, "open.mov", openEnded)); codec != "hvc1" {
		t.Fatalf("长度写 0 的盒子应算作延到文件末尾，实际 %q", codec)
	}

	// 读不了的要报错
	if _, _, err := VideoCodec(filepath.Join(t.TempDir(), "nope.mov")); err == nil {
		t.Fatal("不存在的文件应报错")
	}
	if _, _, err := VideoCodec(t.TempDir()); err == nil {
		t.Fatal("文件夹应报错")
	}
}

func mustCodec(t *testing.T, path string) (string, string) {
	t.Helper()
	codec, name, err := VideoCodec(path)
	if err != nil {
		t.Fatal(err)
	}
	return codec, name
}

// sparseReader 模拟一个很大的文件：开头是 head，中间全是零（不占内存），末尾是 tail。顺便数一共读了多少字节。
type sparseReader struct {
	head []byte
	tail []byte
	size int64
	read int64
}

func (s *sparseReader) ReadAt(p []byte, off int64) (int, error) {
	if off >= s.size {
		return 0, os.ErrNotExist
	}
	n := min(int64(len(p)), s.size-off)
	tailStart := s.size - int64(len(s.tail))
	for i := int64(0); i < n; i++ {
		pos := off + i
		switch {
		case pos >= tailStart:
			p[i] = s.tail[pos-tailStart]
		case pos < int64(len(s.head)):
			p[i] = s.head[pos]
		default:
			p[i] = 0
		}
	}
	s.read += n
	return int(n), nil
}

// 一个 1 GB 的视频：moov 在末尾。认编码不能把文件整个读一遍。
func TestVideoCodecReadsLittle(t *testing.T) {
	head := make([]byte, 8) // mdat 的盒子头：长度是 8 字节的头 + 1 GB 的画面数据
	binary.BigEndian.PutUint32(head[0:4], 8+1<<30)
	copy(head[4:8], "mdat")
	tail := moov(trak("vide", "hvc1"), trak("soun", "mp4a"))
	size := int64(len(head)+1<<30) + int64(len(tail))
	r := &sparseReader{head: head, tail: tail, size: size}
	codec := videoCodecIn(r, size)
	if codec != "hvc1" {
		t.Fatalf("应认出 hvc1，实际 %q", codec)
	}
	if r.read > 4096 {
		t.Fatalf("1 GB 的文件只应读几 KB，实际读了 %d 字节", r.read)
	}
}
