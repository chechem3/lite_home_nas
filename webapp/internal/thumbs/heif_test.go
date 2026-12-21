package thumbs

import (
	"bytes"
	"image/color"
	"image/jpeg"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

// 电脑上没有真的 heif-convert（板子上也不跑测试），所以让测试程序自己冒充它：
// SetConverter 指向这个测试程序本身，环境变量 NASWEB_FAKE_HEIF_CONVERT 让它走 fakeConverter，而不是跑测试。
func TestMain(m *testing.M) {
	if os.Getenv("NASWEB_FAKE_HEIF_CONVERT") != "" {
		fakeConverter()
		return
	}
	os.Exit(m.Run())
}

// fakeHeic 是测试里当 HEIC 用的内容：文件头是 HEIC 的（盒子长度、ftyp、牌号 heic），后面是约定的一串字。
var fakeHeic = append([]byte("\x00\x00\x00\x18ftypheic\x00\x00\x00\x00mif1heic"), []byte("fake heic: not a real photo")...)

var red = color.RGBA{255, 0, 0, 255}

// fakeConverter 假装是 heif-convert。参数和真的一样（-q 95 输入 输出）：把输入“转”成一张 64×48 的 JPEG
// （左上角一块红）写到输出文件里。输入不是约定的那种、或者环境变量要求它失败、卡住时，就像真的那样
// 带着错误退出，或者一直不动。每转一次往 FAKE_HEIF_LOG 指的文件里记一行。
func fakeConverter() {
	data, err := os.ReadFile(os.Args[len(os.Args)-2])
	if log := os.Getenv("FAKE_HEIF_LOG"); log != "" {
		f, _ := os.OpenFile(log, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
		if f != nil {
			f.WriteString("convert\n")
			f.Close()
		}
	}
	switch {
	case err != nil, os.Getenv("FAKE_HEIF_FAIL") != "", !bytes.Contains(data, []byte("fake heic")) && !bytes.Contains(data, []byte("ftyp")):
		os.Stderr.WriteString("Invalid input: file contains no image\n")
		os.Exit(1)
	case os.Getenv("FAKE_HEIF_HANG") != "":
		time.Sleep(time.Hour)
	}
	img := solid(64, 48, color.RGBA{0, 0, 255, 255})
	for y := 0; y < 8; y++ {
		for x := 0; x < 8; x++ {
			img.SetRGBA(x, y, red)
		}
	}
	f, err := os.Create(os.Args[len(os.Args)-1])
	if err != nil {
		os.Exit(2)
	}
	defer f.Close()
	if err := jpeg.Encode(f, img, &jpeg.Options{Quality: 95}); err != nil {
		os.Exit(2)
	}
	// 真的 heif-convert 遇到带深度图的照片（iPhone 的人像模式）会在输出旁边多写一个“-depth.jpg”，这里照样留一个
	if aux, _ := os.Create(os.Args[len(os.Args)-1] + "-depth.jpg"); aux != nil {
		aux.WriteString("depth map")
		aux.Close()
	}
}

// fakeEnv 是一套用假转换工具的服务，外加“数它被调了几次”的办法。
type fakeEnv struct {
	svc  *Service
	log  string
	mtim time.Time
}

// newFake 建服务：转换工具指向测试程序自己，extra 是这一次要给假转换工具的额外环境变量。
func newFake(t *testing.T, extra map[string]string) *fakeEnv {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("NASWEB_FAKE_HEIF_CONVERT", "1")
	for k, v := range extra {
		t.Setenv(k, v)
	}
	f := &fakeEnv{log: filepath.Join(t.TempDir(), "convert.log"), mtim: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)}
	t.Setenv("FAKE_HEIF_LOG", f.log)
	if f.svc, err = New(filepath.Join(t.TempDir(), "thumbs")); err != nil {
		t.Fatal(err)
	}
	f.svc.SetConverter(exe)
	f.svc.timeout = 20 * time.Second
	return f
}

func (f *fakeEnv) converts() int {
	data, _ := os.ReadFile(f.log)
	return bytes.Count(data, []byte("convert\n"))
}

// photo 在 dir 里放一张假的 HEIC，返回它的路径和修改时间。
func (f *fakeEnv) photo(t *testing.T, dir, name string, content []byte) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, content, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(p, f.mtim, f.mtim); err != nil {
		t.Fatal(err)
	}
	return p
}

// cacheFiles 列出缓存目录里的全部文件（连临时文件也算）。
func cacheFiles(t *testing.T, dir string) []string {
	t.Helper()
	des, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, d := range des {
		names = append(names, d.Name())
	}
	return names
}

func TestConvertsHeic(t *testing.T) {
	f := newFake(t, nil)
	dir := t.TempDir()
	heic := f.photo(t, dir, "IMG_0001.HEIC", fakeHeic)

	p, err := f.svc.Ensure(heic, f.mtim, 256)
	if err != nil {
		t.Fatalf("HEIC 应能转出缩略图：%v", err)
	}
	img := decodeJPEG(t, p)
	if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 48 {
		t.Fatalf("转出来的缩略图应为 64×48，实际 %d×%d", img.Bounds().Dx(), img.Bounds().Dy())
	}
	if !near(img.At(3, 3), red) || near(img.At(40, 30), red) {
		t.Fatal("转出来的图内容不对：左上角应是红色")
	}

	// 一次转换把两种尺寸都做出来了：再要大图时不用再转
	big := filepath.Join(f.svc.dir, cacheKey(heic, f.mtim, 1024)+".jpg")
	if _, err := os.Stat(big); err != nil {
		t.Fatalf("一次转换应把 1024 的也做出来：%v", err)
	}
	if p2, err := f.svc.Ensure(heic, f.mtim, 1024); err != nil || p2 != big {
		t.Fatalf("要 1024 的：%v %s != %s", err, p2, big)
	}
	if n := f.converts(); n != 1 {
		t.Fatalf("同一张照片只应转一次，实际 %d 次", n)
	}
	// 缓存目录里只有这两张，没有留下转换时的临时文件
	if got, want := cacheFiles(t, f.svc.dir), 2; len(got) != want {
		t.Fatalf("缓存里应有 %d 个文件，实际 %d 个：%v", want, len(got), got)
	}

	// 照片改了（修改时间变了）：重新转
	m2 := f.mtim.Add(time.Hour)
	if err := os.Chtimes(heic, m2, m2); err != nil {
		t.Fatal(err)
	}
	if p3, err := f.svc.Ensure(heic, m2, 256); err != nil || p3 == p {
		t.Fatalf("照片变了应生成新的缩略图：%v %s %s", err, p3, p)
	}
	if n := f.converts(); n != 2 {
		t.Fatalf("照片变了应再转一次，实际一共 %d 次", n)
	}
}

// 列表同时要同一张照片的两种尺寸（还有别的照片）：同一张只转一次，谁都不出错。
func TestConvertsOnceUnderLoad(t *testing.T) {
	f := newFake(t, nil)
	dir := t.TempDir()
	var paths []string
	for i := 0; i < 3; i++ {
		paths = append(paths, f.photo(t, dir, "IMG_000"+string(rune('1'+i))+".HEIC", fakeHeic))
	}
	var wg sync.WaitGroup
	errs := make(chan error, 60)
	for round := 0; round < 10; round++ {
		for _, p := range paths {
			for _, size := range []int{256, 1024} {
				wg.Add(1)
				go func(p string, size int) {
					defer wg.Done()
					if _, err := f.svc.Ensure(p, f.mtim, size); err != nil {
						errs <- err
					}
				}(p, size)
			}
		}
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Errorf("并发生成缩略图出错：%v", err)
	}
	if n, want := f.converts(), len(paths); n != want {
		t.Fatalf("%d 张照片应各转一次（共 %d 次），实际 %d 次", len(paths), want, n)
	}
	if got, want := cacheFiles(t, f.svc.dir), 2*len(paths); len(got) != want {
		t.Fatalf("缓存里应有 %d 个文件，实际 %d 个：%v", want, len(got), got)
	}
}

// 没装转换工具（电脑上就是这样）：报“没装”，说清楚怎么装，不留任何东西。
func TestNoConverter(t *testing.T) {
	dir := t.TempDir()
	svc, err := New(filepath.Join(dir, "thumbs"))
	if err != nil {
		t.Fatal(err)
	}
	svc.SetConverter("this-heif-convert-does-not-exist")
	heic := filepath.Join(dir, "a.heic")
	if err := os.WriteFile(heic, fakeHeic, 0o644); err != nil {
		t.Fatal(err)
	}
	m := time.Now()
	if _, err := svc.Ensure(heic, m, 256); err != ErrNoConverter {
		t.Fatalf("没装转换工具应报 ErrNoConverter，实际 %v", err)
	}
	if got := cacheFiles(t, svc.dir); len(got) != 0 {
		t.Fatalf("什么也不该留下：%v", got)
	}
}

// 转换工具转不出来（文件是坏的、工具不认这种编码——板子上的 libheif 就不认 AVIF）：报“不支持”。
func TestConverterFails(t *testing.T) {
	f := newFake(t, map[string]string{"FAKE_HEIF_FAIL": "1"})
	heic := f.photo(t, t.TempDir(), "broken.heic", fakeHeic)
	if _, err := f.svc.Ensure(heic, f.mtim, 256); err != ErrUnsupported {
		t.Fatalf("转不出来应报不支持，实际 %v", err)
	}
	if got := cacheFiles(t, f.svc.dir); len(got) != 0 {
		t.Fatalf("转不出来时什么也不该留下：%v", got)
	}
}

// 转换工具卡住了：到时间就结束它，不留半截的临时文件。
func TestConverterTimesOut(t *testing.T) {
	f := newFake(t, map[string]string{"FAKE_HEIF_HANG": "1"})
	f.svc.timeout = 500 * time.Millisecond
	heic := f.photo(t, t.TempDir(), "stuck.heic", fakeHeic)
	start := time.Now()
	if _, err := f.svc.Ensure(heic, f.mtim, 256); err != ErrUnsupported {
		t.Fatalf("卡住应按转不出来处理，实际 %v", err)
	}
	if took := time.Since(start); took > 5*time.Second {
		t.Fatalf("应在 0.5 秒左右放弃，实际等了 %v", took)
	}
	if got := cacheFiles(t, f.svc.dir); len(got) != 0 {
		t.Fatalf("卡住以后临时文件应删掉：%v", got)
	}
	// 名额没有占着：别的图照常能生成
	png := filepath.Join(t.TempDir(), "a.png")
	writeImage(t, png, solid(40, 30, red), false)
	if _, err := f.svc.Ensure(png, f.mtim, 256); err != nil {
		t.Fatalf("超时以后别的缩略图应照常生成：%v", err)
	}
}

// 扩展名是 .heic，内容却不是 HEIF 的：不用麻烦转换工具，直接按“不支持”处理。
func TestNotHeifIsNotConverted(t *testing.T) {
	f := newFake(t, nil)
	for name, data := range map[string][]byte{
		"a.heic": []byte("this is not a heif file at all, just some text"),
		"b.heic": []byte("\x00\x00\x00\x18ftypisom\x00\x00\x00\x00isom"),
		"c.heic": {0x00, 0x00, 0x00, 0x18, 'f', 't', 'y'},
	} {
		if _, err := f.svc.Ensure(f.photo(t, t.TempDir(), name, data), f.mtim, 256); err != ErrUnsupported {
			t.Errorf("%s 不是 HEIF，应报不支持，实际 %v", name, err)
		}
	}
	if n := f.converts(); n != 0 {
		t.Fatalf("这些不该去转，实际转了 %d 次", n)
	}
	// 内容是 HEIF 的，不管扩展名是什么（iPhone 存的也有用大写 .HEIC 的、有写成 .jpg 的）都能转
	for _, name := range []string{"IMG_0001.HEIC", "photo.Heic", "photo.jpg", "noext"} {
		if _, err := f.svc.Ensure(f.photo(t, t.TempDir(), name, fakeHeic), f.mtim, 256); err != nil {
			t.Errorf("%s 应能转：%v", name, err)
		}
	}
}

// readFixture 读端到端测试也用的那几个 HEIC 小图（板子上用 heif-enc 做的 96×64：左上角一块红、右下角一块绿）。
// tiny.heic 是原样的；另外两个在文件头里挂了 irot（逆时针转 270°）、imir（左右翻）。
func readFixture(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "e2e", "fixtures", name))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestHeifTransforms(t *testing.T) {
	for name, want := range map[string]heifOrient{
		"tiny.heic":        {0, -1},
		"tiny-rot.heic":    {270, -1},
		"tiny-mirror.heic": {0, 0},
	} {
		data := readFixture(t, name)
		if got := heifTransforms(data); got != want {
			t.Errorf("%s：应为 %+v，实际 %+v", name, want, got)
		}
		stripped := stripHeifTransforms(data)
		if len(stripped) != len(data) {
			t.Errorf("%s：去掉旋转信息不应改变长度：%d → %d", name, len(data), len(stripped))
		}
		if got := heifTransforms(stripped); !got.none() {
			t.Errorf("%s：去掉以后不该还有旋转信息，实际 %+v", name, got)
		}
		if name == "tiny.heic" && !bytes.Equal(stripped, data) {
			t.Errorf("%s：本来就没有旋转信息，应一个字节都不动", name)
		}
		// 原来的那份没被改动
		if again := heifTransforms(data); again != want {
			t.Errorf("%s：去掉旋转信息时改到了原来的数据", name)
		}
	}
	// 不是 HEIF 的、太短的：读不出来就是“不用转”，不慌
	for _, junk := range [][]byte{nil, []byte("too short"), fakeHeic[:13], []byte("\x00\x00\x00\x10meta\x00\x00\x00\x00\x00\x00\x00\x00")} {
		if !heifTransforms(junk).none() {
			t.Errorf("%q 不该读出旋转信息", junk)
		}
	}
}

// 转换工具交出来的图是躺着的（去掉旋转信息以后它不会去转）：这边按文件头里写的把它转正、翻过来。
// 原文件自始至终不动。
func TestConvertedHeicIsUpright(t *testing.T) {
	f := newFake(t, nil)
	for name, want := range map[string]struct {
		w, h    int // 缩略图的尺寸
		redX    int // 红块（原来在左上角）的中心
		redY    int
		notRedX int // 这一行上这个点不该是红的
	}{
		"tiny.heic":        {64, 48, 3, 3, 61}, // 不转不翻：还在左上角
		"tiny-rot.heic":    {48, 64, 45, 3, 3}, // 逆时针 270°（就是顺时针 90°）：左上角转到右上角
		"tiny-mirror.heic": {64, 48, 61, 3, 3}, // 左右翻：左上角翻到右上角
	} {
		p := f.photo(t, t.TempDir(), name, readFixture(t, name))
		thumb, err := f.svc.Ensure(p, f.mtim, 256)
		if err != nil {
			t.Fatalf("%s：%v", name, err)
		}
		img := decodeJPEG(t, thumb)
		if img.Bounds().Dx() != want.w || img.Bounds().Dy() != want.h {
			t.Errorf("%s：缩略图应为 %d×%d，实际 %d×%d", name, want.w, want.h, img.Bounds().Dx(), img.Bounds().Dy())
			continue
		}
		if !near(img.At(want.redX, want.redY), red) || near(img.At(want.notRedX, 3), red) {
			t.Errorf("%s：红块应在 (%d,%d) 附近，(%d,3) 不该是红的", name, want.redX, want.redY, want.notRedX)
		}
		if cur, _ := os.ReadFile(p); !bytes.Equal(cur, readFixture(t, name)) {
			t.Errorf("%s：原文件被改动了", name)
		}
	}
	if got := cacheFiles(t, f.svc.dir); len(got) != 6 {
		t.Errorf("缓存里应有 3 张照片各 2 种尺寸，共 6 个文件，临时文件都删掉：%v", got)
	}
}
