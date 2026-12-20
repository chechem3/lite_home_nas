//go:build ignore

// 生成可安装应用需要的图标（PNG），只用标准库画：
//
//	go run icons/gen.go            输出到 frontend/public/icons
//	go run icons/gen.go -out /tmp/icons
package main

import (
	"flag"
	"image"
	"image/color"
	"image/png"
	"log"
	"os"
	"path/filepath"
)

// 图形画在 100×100 的坐标里：一朵白云衬在蓝色底上。
var cloud = []struct {
	cx, cy, r float64
}{{37, 57, 15}, {55, 49, 20}, {71, 59, 13}}

const (
	cloudLeft, cloudRight = 26.0, 82.0
	cloudTop, cloudBottom = 58.0, 73.0
)

func main() {
	out := flag.String("out", "frontend/public/icons", "输出目录")
	flag.Parse()
	if err := os.MkdirAll(*out, 0o755); err != nil {
		log.Fatal(err)
	}
	type spec struct {
		name     string
		size     int
		scale    float64 // 图形占整个图的比例
		maskable bool    // 铺满整张图、不留圆角（系统会自己裁形状）
	}
	for _, s := range []spec{
		{"icon-192.png", 192, 1, false},
		{"icon-512.png", 512, 1, false},
		{"icon-maskable-512.png", 512, 0.8, true},
		{"apple-touch-icon.png", 180, 0.92, true},
	} {
		f, err := os.Create(filepath.Join(*out, s.name))
		if err != nil {
			log.Fatal(err)
		}
		if err := png.Encode(f, render(s.size, s.scale, s.maskable)); err != nil {
			log.Fatal(err)
		}
		if err := f.Close(); err != nil {
			log.Fatal(err)
		}
	}
}

// render 画一张 size×size 的图。每个像素取 3×3 个采样点求平均，边缘才不会有锯齿。
func render(size int, scale float64, maskable bool) image.Image {
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	unit := 100.0 / float64(size)
	corner := 0.0
	if !maskable {
		corner = 22 // 普通图标：圆角方块
	}
	for py := 0; py < size; py++ {
		for px := 0; px < size; px++ {
			var r, g, b, a float64
			for sy := 0; sy < 3; sy++ {
				for sx := 0; sx < 3; sx++ {
					x := (float64(px) + 0.5/3 + float64(sx)/3*0.999) * unit
					y := (float64(py) + 0.5/3 + float64(sy)/3*0.999) * unit
					cr, cg, cb, ca := sample(x, y, scale, corner)
					r += cr
					g += cg
					b += cb
					a += ca
				}
			}
			const n = 9
			img.SetNRGBA(px, py, color.NRGBA{
				uint8(r/n + 0.5), uint8(g/n + 0.5), uint8(b/n + 0.5), uint8(a/n + 0.5)})
		}
	}
	return img
}

// sample 返回坐标 (x, y) 处的颜色（各分量 0–255）。corner > 0 时底色是圆角半径为 corner 的方块。
func sample(x, y, scale, corner float64) (float64, float64, float64, float64) {
	inside := true
	if corner > 0 {
		inside = inRoundedSquare(x, y, corner)
	}
	// 把图形按 scale 缩到中心附近；maskable 图标的安全区只有中间 80%
	gx := 50 + (x-50)/scale
	gy := 50 + (y-50)/scale
	if inCloud(gx, gy) {
		return 255, 255, 255, 255
	}
	if !inside {
		return 0, 0, 0, 0
	}
	// 底色：从上到下由浅蓝到深蓝
	t := y / 100
	return 59 + t*(37-59), 130 + t*(99-130), 246 + t*(235-246), 255
}

func inRoundedSquare(x, y, r float64) bool {
	dx := max(r-x, x-(100-r), 0)
	dy := max(r-y, y-(100-r), 0)
	return dx*dx+dy*dy <= r*r
}

func inCloud(x, y float64) bool {
	for _, c := range cloud {
		dx, dy := x-c.cx, y-c.cy
		if dx*dx+dy*dy <= c.r*c.r {
			return true
		}
	}
	r := (cloudBottom - cloudTop) / 2
	cy := (cloudTop + cloudBottom) / 2
	if y >= cloudTop && y <= cloudBottom && x >= cloudLeft+r && x <= cloudRight-r {
		return true
	}
	for _, cx := range []float64{cloudLeft + r, cloudRight - r} {
		dx, dy := x-cx, y-cy
		if dx*dx+dy*dy <= r*r {
			return true
		}
	}
	return false
}
