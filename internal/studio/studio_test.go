package studio

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"io"
	"math"
	"slices"
	"strings"
	"testing"
)

// 测试只使用合成参数，避免依赖本地的五个耗材文件与两张原稿。
func testStyle() printStyle {
	o := printStyle{Long: 60, Grain: .2, Merge: 3}
	for i, v := range []Vec{{0, .5, .9}, {.8, .02, .21}, {1, .88, 0}, {.01, .01, .02}, {.95, .96, .99}} {
		o.Profiles[i] = &Profile{E: v, K: Vec{6, 7, 8}, Height: .08}
	}
	return o
}
func flatSwatch(w, h int, c color.NRGBA) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(img, img.Bounds(), image.NewUniform(c), image.Point{}, draw.Src)
	return img
}

func TestVectorVariableHeight(t *testing.T) {
	for _, tc := range []struct {
		name        string
		layout, end int
		rgba        color.NRGBA
	}{
		{"透明处铺白", 0, 13, color.NRGBA{}},
		{"仅深红背景", 3, 5, color.NRGBA{96, 12, 26, 255}},
		{"无金色", 0, 13, color.NRGBA{25, 154, 192, 255}},
		{"金色", 0, 16, color.NRGBA{247, 196, 29, 255}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			o := testStyle()
			o.Layout = tc.layout
			ctx := context.Background()
			p, e := artwork(ctx, flatSwatch(128, 96, tc.rgba), o)
			if e != nil {
				t.Fatal(e)
			}
			if len(p.Steps)+2 != tc.end || p.art.stats.Count != tc.end {
				t.Fatal(p.Steps)
			}
			labels := vectorRaster(p, 72, 54)
			for _, n := range labels {
				if int(n) != p.art.col[0] {
					t.Fatal("纯色画板出现孔洞或杂色", n)
				}
			}
			if tc.rgba.A == 0 && !strings.HasSuffix(p.art.inks[labels[0]].colors, "WWWWWW") {
				t.Fatal("透明像素未铺白")
			}
			p.art.lit = reliefProof(p, 200)
			if p.art.lit.Bounds().Dy() != 150 {
				t.Fatal("预览宽高比错误")
			}
			var buf bytes.Buffer
			if e := p.make3MF(ctx, &buf); e != nil {
				t.Fatal(e)
			}
			verifyVectorZip(t, buf.Bytes(), tc.end)
		})
	}
}

func verifyVectorZip(t *testing.T, data []byte, end int) {
	t.Helper()
	z, e := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if e != nil {
		t.Fatal(e)
	}
	read := func(path string) []byte {
		f, e := z.Open(path)
		if e != nil {
			t.Fatal(e)
		}
		defer f.Close()
		b, e := io.ReadAll(f)
		if e != nil {
			t.Fatal(e)
		}
		return b
	}
	var settings struct {
		IDs      []string `json:"filament_ids"`
		Settings []string `json:"filament_settings_id"`
		Model    string   `json:"printer_model"`
	}
	if e = json.Unmarshal(read("Metadata/project_settings.config"), &settings); e != nil {
		t.Fatal(e)
	}
	if settings.Model != "Bambu Lab P3C" || !slices.Equal(settings.IDs, []string{"GFA20", "GFA20", "GFA20", "GFA20", "GFA20", "GFA06"}) || len(settings.Settings) != 6 || !strings.Contains(settings.Settings[5], "Bambu PLA Silk+ ") {
		t.Fatalf("机型或材料错误 %+v", settings)
	}
	var ranges struct {
		Intervals []struct {
			Start   float64 `xml:"min_z,attr"`
			End     float64 `xml:"max_z,attr"`
			Options []struct {
				Key  string `xml:"opt_key,attr"`
				Text string `xml:",chardata"`
			} `xml:"option"`
		} `xml:"object>range"`
	}
	if e = xml.Unmarshal(read("Metadata/layer_config_ranges.xml"), &ranges); e != nil {
		t.Fatal(e)
	}
	var steps []int
	z0 := 0
	for _, r := range ranges.Intervals {
		if int(math.Round(100*r.Start)) != z0 || r.End <= r.Start {
			t.Fatal("层高范围不连续", r)
		}
		h := 0
		for _, v := range r.Options {
			if v.Key == "layer_height" {
				switch v.Text {
				case "0.200000":
					h = 20
				case "0.080000":
					h = 8
				}
			}
		}
		z1 := int(math.Round(100 * r.End))
		if h == 0 || (z1-z0)%h != 0 {
			t.Fatal("非整数层高范围", r)
		}
		for z0 < z1 {
			steps = append(steps, h)
			z0 += h
		}
	}
	expect := testStyle().book().steps
	if end == 19 {
		expect = []int{20, 20, 20, 20, 20, 20, 8, 8, 8, 8, 8, 8, 8, 8, 8, 8, 20, 20, 20}
	}
	if end > len(expect) || !slices.Equal(steps, expect[:end]) {
		t.Fatal(steps)
	}
	cfg, e := png.DecodeConfig(bytes.NewReader(read("Metadata/plate_1.png")))
	if e != nil || cfg.Width <= 0 {
		t.Fatal("缩略图损坏", e)
	}
	if bytes.Contains(read("Metadata/model_settings.config"), []byte("七色叠印")) {
		t.Fatal("模型沿用了库存配色名称")
	}
}

func TestSpringArtwork(t *testing.T) {
	ctx := context.Background()
	for _, layout := range []int{1, 2} {
		o := testStyle()
		o.Layout = layout
		o.Long = 85
		src := flatSwatch(590, 850, color.NRGBA{83, 12, 26, 255})
		for _, r := range []image.Rectangle{image.Rect(130, 100, 203, 167), image.Rect(208, 791, 254, 819), image.Rect(23, 240, 56, 274)} {
			draw.Draw(src, r, image.NewUniform(color.NRGBA{250, 193, 27, 255}), image.Point{}, draw.Src)
		}
		p, e := artwork(ctx, src, o)
		if e != nil {
			t.Fatal(e)
		}
		if !slices.Equal(append([]int{20, 20}, p.Steps...), []int{20, 20, 20, 20, 20, 20, 20, 20, 8, 8, 8, 8, 8, 20, 20, 20}) {
			t.Fatal("分段层高错误", p.Steps)
		}
		b := o.book()
		for _, v := range []int{b.letter, b.gold, b.bg} {
			if !slices.Contains(p.art.col, v) {
				t.Fatal("区域缺失", layout, v)
			}
		}
		for i, ink := range b.inks {
			gold := strings.Count(ink.colors, "G")
			if i == b.gold && gold != 2 || i == b.letter && gold != 3 || i != b.gold && i != b.letter && gold != 0 || !strings.HasSuffix(ink.colors, strings.Repeat("G", gold)) {
				t.Fatal("金料进入叠色层", i, ink)
			}
		}
		for _, v := range b.paint {
			if len(b.inks[v].colors) != 13 {
				t.Fatal("人物表面不等高", v)
			}
		}
		var buf bytes.Buffer
		if e = p.make3MF(ctx, &buf); e != nil {
			t.Fatal(e)
		}
		verifyVectorZip(t, buf.Bytes(), 16)
	}
}

func TestTinyIslandsAndFrame(t *testing.T) {
	b := testStyle().book()
	p := painter{w: 96, h: 84, mm: .2, colors: make([]int, 96*84), special: make([]byte, 96*84), inks: b.inks}
	for i := range p.colors {
		p.colors[i] = b.bg
	}
	p.colors[252] = b.letter
	for x := 30; x < 50; x++ {
		p.colors[41*p.w+x] = b.letter
	}
	p.islands(3)
	if p.colors[252] != b.bg || p.stats.Removed != 1 || p.stats.Recolored != 1 || p.colors[41*p.w+48] != b.letter {
		t.Fatal("微点或长笔画过滤错误", p.stats)
	}
	for i := range p.colors {
		x, y := i%p.w, i/p.w
		d := min(x, y, p.w-1-x, p.h-1-y)
		if d >= 1 && d <= 5 {
			p.colors[i] = b.red
		}
	}
	p.colors[40] = b.red
	p.colors[2*p.w+28] = b.bg
	p.colors[54*p.w+1] = b.gold
	p.squareRim(b)
	if p.colors[40] != b.bg || p.colors[2*p.w+28] != b.red || p.colors[54*p.w+1] != b.gold {
		t.Fatal("边框不连续或金色装饰被覆盖")
	}
}

func TestVectorInputLimits(t *testing.T) {
	src := flatSwatch(100, 100, color.NRGBA{255, 255, 255, 255})
	for _, change := range []func(*printStyle){
		func(o *printStyle) { o.Depth = 6 }, func(o *printStyle) { o.Merge = math.NaN() }, func(o *printStyle) { o.Long = 245 },
		func(o *printStyle) { o.Long = 169 }, func(o *printStyle) { o.Layout = 1 },
		func(o *printStyle) { o.Profiles[0].Height = .2 }, func(o *printStyle) { o.Profiles[4] = nil },
		func(o *printStyle) { o.Profiles[4].K[1] = math.Inf(1) },
	} {
		o := testStyle()
		change(&o)
		if _, e := artwork(context.Background(), src, o); e == nil {
			t.Fatal("未拒绝无效参数", o)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, e := artwork(ctx, src, testStyle()); !errors.Is(e, context.Canceled) {
		t.Fatal(e)
	}
	if _, e := artwork(context.Background(), nil, testStyle()); e == nil {
		t.Fatal("未拒绝空图")
	}
	var buf bytes.Buffer
	if e := png.Encode(&buf, src); e != nil {
		t.Fatal(e)
	}
	if presetForImage(buf.Bytes()) != 0 {
		t.Fatal("陌生文件不应套用年画选区")
	}
	ctx = context.Background()
	o := testStyle()
	o.Layout = -1
	settings, _ := json.Marshal(o)
	view, err := Preview(ctx, buf.Bytes(), settings)
	if err != nil || view.Key == "" || view.Layout != 0 {
		t.Fatal("预览失败", err)
	}
	var out bytes.Buffer
	if err = WritePlate(ctx, &out, buf.Bytes(), settings); err == nil || out.Len() != 0 {
		t.Fatal("接受了无凭据的导出")
	}
	o.PreviewKey = view.Key
	settings, _ = json.Marshal(o)
	if err = WritePlate(ctx, &out, buf.Bytes(), settings); err != nil {
		t.Fatal(err)
	}
	verifyVectorZip(t, out.Bytes(), 13)
}
