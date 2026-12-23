// 生成各平台共用的分层图标及 Windows 资源。请在仓库根目录执行。
package main

import (
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"log"
	"math"
	"os"
	"strings"

	"github.com/tc-hib/winres"
	"github.com/tc-hib/winres/version"
)

func main() {
	arch := flag.String("win", "", "Windows 资源架构 amd64 或 arm64")
	ver := flag.String("version", "0.0.0", "三段式版本号")
	flag.Parse()
	v := strings.TrimPrefix(*ver, "v")
	var num [4]uint16
	_, err := fmt.Sscanf(v, "%d.%d.%d", &num[0], &num[1], &num[2])
	check(err)
	check(os.MkdirAll("build", 0755))
	img := paint(1024)
	save("frontend/icon.png", func(w io.Writer) error { return png.Encode(w, img) })
	ico, err := winres.NewIconFromResizedImage(img, []int{256, 128, 96, 64, 48, 40, 32, 24, 20, 16})
	check(err)
	save("build/icon.ico", ico.SaveICO)
	if *arch == "" {
		return
	}
	if *arch != "amd64" && *arch != "arm64" {
		log.Fatal("架构无效")
	}
	var resources winres.ResourceSet
	check(resources.SetIcon(winres.ID(1), ico))
	resources.SetManifest(winres.AppManifest{Identity: winres.AssemblyIdentity{Name: "EricHongXDD.ChromaRelief", Version: num},
		Description: "ChromaRelief", DPIAwareness: winres.DPIPerMonitorV2, LongPathAware: true, UseCommonControlsV6: true, Compatibility: winres.Win10AndAbove})
	info := version.Info{FileVersion: num, ProductVersion: num}
	for k, s := range map[string]string{
		version.ProductName: "ChromaRelief", version.FileDescription: "ChromaRelief", version.CompanyName: "EricHongXDD",
		version.OriginalFilename: "ChromaRelief.exe", version.InternalName: "ChromaRelief", version.FileVersion: v,
		version.ProductVersion: v, version.LegalCopyright: "Copyright © 2026 EricHongXDD",
	} {
		check(info.Set(version.LangDefault, k, s))
	}
	resources.SetVersionInfo(info)
	save("resource_windows_"+*arch+".syso", func(w io.Writer) error { return resources.WriteObject(w, winres.Arch(*arch)) })
}

func check(e error) {
	if e != nil {
		log.Fatal(e)
	}
}
func save(path string, fn func(io.Writer) error) {
	f, e := os.Create(path)
	check(e)
	e = fn(f)
	check(f.Close())
	check(e)
}

// 用三个圆角菱形和顶层的 C 形负空间表现耗材叠色。
// 以 100 为设计坐标，高分辨率渲染后再生成各尺寸的系统图标。
func paint(size int) image.Image {
	out := image.NewNRGBA(image.Rect(0, 0, size, size))
	for v := 0; v < size; v++ {
		for u := 0; u < size; u++ {
			x, y := (float64(u)+.5)*100/float64(size)-50, (float64(v)+.5)*100/float64(size)-50
			for i, cy := range []float64{-18, 0, 18} {
				a, b := math.Abs(x), math.Abs(y-cy)
				t := min(1., max(0., ((40-a)*.52+b)/(40*(1+.52*.52))))
				d := math.Hypot(a-40*(1-t), b-20.8*t)
				if d > 6.1 && a/40+b/20.8 > 1 {
					continue
				}
				if i > 0 && y-cy < 30.4-.52*a-18 {
					continue
				}
				stops := [][2][3]float64{{{47, 177, 248}, {62, 78, 236}}, {{103, 106, 248}, {127, 59, 218}}, {{242, 111, 160}, {179, 51, 195}}}
				m := min(1., max(0., .47+x*.010+(y-cy)*.010))
				var c [3]uint8
				for j := range c {
					c[j] = uint8(stops[i][0][j]*(1-m) + stops[i][1][j]*m)
				}
				if i == 0 {
					r := math.Hypot((x+1)*.65, y-cy)
					if r > 6.2 && r < 13.8 && x < math.Abs(y-cy)*1.63+1 {
						c = [3]uint8{255, 255, 255}
					}
				}
				out.SetNRGBA(u, v, color.NRGBA{c[0], c[1], c[2], 255})
				break
			}
		}
	}
	return out
}
