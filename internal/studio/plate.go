package studio

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg"
	"image/png"
	"io"
	"math"
	"os"
	"path/filepath"
)

// 矢量入口直接使用原文件，防止缩放插值改变可打印的细线。
func presetForImage(data []byte) int {
	switch fmt.Sprintf("%x", sha256.Sum256(data)) {
	case "1801b84981ef5a951e983b09d61135f9e37335854b3d0019ba732b90a20ca688":
		return 1
	case "b9ccbfec8cb900dd548a037a3400429dcb2e2ba3d87d87404cb578d771aa1a1f":
		return 2
	}
	return 0
}

// 用户的本地档案独立存放，程序和源代码不嵌入社区耗材数据。
func paletteFiles(root string) (profiles [5]*Profile) {
	for i, f := range officialSet[:5] {
		name := "palette-" + f.ID + ".zip"
		file := filepath.Join(root, "CMYKW", name)
		if info, e := os.Stat(file); e != nil || !info.Mode().IsRegular() || info.Size() > 16<<20 {
			continue
		}
		raw, e := os.ReadFile(file)
		if e != nil {
			continue
		}
		out, e := readArchive(name, raw)
		if e == nil && len(out.Profiles) == 1 && math.Abs(out.Profiles[0].Height-.08) < 1e-5 {
			profiles[i] = &out.Profiles[0]
		}
	}
	return
}

type displayInk struct {
	Stack string
	RGB   uint32
	Z     int
}
type PlatePreview struct {
	Key, Title   string
	Layout, W, H int
	Stats        EngraveStats
	Steps        []int
	Inks         []displayInk
	Labels, PNG  []byte
	Portrait     *portraitPreview `json:",omitempty"`
}

func renderPlate(p PrintPlan, layout int) (PlatePreview, error) {
	// 旋转视图按毫米等比采样。静态图和导出都使用原始矢量边。
	maxSide := max(p.W, p.H)
	x := PlatePreview{Title: p.art.title, Layout: layout, Stats: p.art.stats, Steps: append([]int{20, 20}, p.Steps...)}
	x.W = max(1, int(math.Round(1080*float64(p.W)/float64(maxSide))))
	x.H = max(1, int(math.Round(1080*float64(p.H)/float64(maxSide))))
	labels := vectorRaster(p, x.W, x.H)
	x.Labels = make([]byte, len(labels))
	for i, c := range labels {
		x.Labels[i] = byte(c)
	}
	for _, m := range p.art.inks {
		z := 0
		for _, v := range x.Steps[:min(len(m.colors), len(x.Steps))] {
			z += v
		}
		x.Inks = append(x.Inks, displayInk{m.colors, m.rgb, z})
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, reliefProof(p, 1950)); err != nil {
		return x, err
	}
	x.PNG = buf.Bytes()
	var err error
	x.Portrait, err = portraitView(p)
	x.Key = portraitKey(p)
	return x, err
}

type Presets struct {
	Slots        []Filament
	Profiles     [5]*Profile
	LocalMachine bool
}

func Defaults() Presets {
	d := Presets{Slots: officialSet, LocalMachine: installedMachine() != nil}
	if exe, e := os.Executable(); e == nil {
		d.Profiles = paletteFiles(filepath.Dir(exe))
	}
	if dir, e := os.UserConfigDir(); e == nil {
		for i, p := range paletteFiles(filepath.Join(dir, "ChromaRelief")) {
			if p != nil {
				d.Profiles[i] = p
			}
		}
	}
	return d
}

func CheckImage(data []byte) (string, error) {
	if len(data) > 96<<20 {
		return "", errors.New("图片上限 96 MB")
	}
	cfg, kind, e := image.DecodeConfig(bytes.NewReader(data))
	if e != nil || (kind != "png" && kind != "jpeg") || cfg.Width < 1 || cfg.Height < 1 || cfg.Width > 8192 || cfg.Height > 8192 || cfg.Width*cfg.Height > 24_000_000 {
		return "", errors.New("请选择 2400 万像素、单边 8192 像素以内的 PNG 或 JPEG")
	}
	return kind, nil
}

func buildPlate(ctx context.Context, data, settings []byte) (PrintPlan, printStyle, error) {
	var o printStyle
	var empty PrintPlan
	if err := ctx.Err(); err != nil {
		return empty, o, err
	}
	if len(settings) > 1<<20 || json.Unmarshal(settings, &o) != nil {
		return empty, o, errors.New("请检查建模参数")
	}
	kind, e := CheckImage(data)
	if e != nil {
		return empty, o, e
	}
	if o.Layout == -1 {
		o.Layout = presetForImage(data)
	}
	if e = o.check(); e != nil {
		return empty, o, e
	}
	im, _, e := image.Decode(bytes.NewReader(data))
	if e != nil {
		return empty, o, errors.New("无法打开图片，请检查文件完整性")
	}
	if kind == "jpeg" {
		if orient := jpegOrientation(data); orient != 1 {
			im = uprightPhoto{im, orient}
		}
	}
	p, e := artwork(ctx, im, o)
	if e == nil {
		e = ctx.Err()
	}
	return p, o, e
}

func Preview(ctx context.Context, data, settings []byte) (PlatePreview, error) {
	p, o, e := buildPlate(ctx, data, settings)
	if e != nil {
		return PlatePreview{}, e
	}
	return renderPlate(p, o.Layout)
}

// WritePlate 重新计算矢量几何，并核对预览，防止写入过期的分色结果。
func WritePlate(ctx context.Context, w io.Writer, data, settings []byte) error {
	p, o, e := buildPlate(ctx, data, settings)
	if e != nil {
		return e
	}
	if o.PreviewKey == "" || o.PreviewKey != portraitKey(p) {
		return errors.New("分色结果已变化，请刷新预览后再导出")
	}
	p.art.lit = reliefProof(p, 900)
	return p.make3MF(ctx, w)
}
