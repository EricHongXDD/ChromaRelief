package studio

import (
	"bytes"
	"context"
	"encoding/json"
	"image/color"
	"image/png"
	"slices"
	"strings"
	"testing"
)

func TestBlackGuardAcrossHues(t *testing.T) {
	for _, depth := range []int{5, 10} {
		o := testStyle()
		o.Depth, o.ColorStrategy = depth, "protect"
		b := swatchBook{steps: append(repeatStep(20, len(o.colorSupport())), repeatStep(8, depth)...)}
		for _, pigment := range []string{"M", "Y", "C", "MC", "YC", "YM"} {
			// 同一张图放入含黑的色块和无黑的参照物，验证已有的彩料可用于减黑。
			p := painter{w: 8, h: 6, mm: .2, colors: make([]int, 48), special: make([]byte, 48), inks: []finish{{}}}
			ids := p.hairInks(o, b, hairStyle{shades: pigment + "K " + pigment + pigment[len(pigment)-1:]})
			dark, light := ids[0], ids[1]
			src := make([]uint32, len(p.colors))
			hints := make([]hint, len(src))
			for i := range src {
				src[i] = p.inks[light].rgb
				p.colors[i] = dark
				if i%p.w >= 4 {
					p.colors[i] = light
				}
			}
			before := slices.Clone(p.colors)
			ctx, cancel := context.WithCancel(context.Background())
			cancel()
			if err := p.protectColor(ctx, src, hints, nil, b, o); err != context.Canceled {
				t.Fatal(err)
			}
			for _, protect := range []string{"eye", "mouth", "face", "line", "neutral", "shadow", "mixed", "none"} {
				copy(p.colors, before)
				hints[0], p.special[0] = 0, 0
				for i := range src {
					src[i] = p.inks[light].rgb
				}
				switch protect {
				case "eye":
					hints[0] = eye
				case "mouth":
					hints[0] = mouth
				case "face":
					p.special[0] = 1
				case "line":
					p.special[0] = 2
				case "neutral":
					for i := range src {
						src[i] = 0x999999
					}
				case "shadow":
					for i := range src {
						src[i] = 0x20002a
					}
				case "mixed":
					// 同一连通块底部有阴影，不应随上方亮部一起提亮。
					for i := 4 * p.w; i < len(src); i++ {
						src[i] = 0x101010
					}
				}
				if err := p.protectColor(context.Background(), src, hints, nil, b, o); err != nil {
					t.Fatal(err)
				}
				for i, id := range p.colors {
					want := before[i]
					if protect == "none" {
						want = light
					}
					if id != want {
						t.Fatalf("%d 层 %s %s，位置 %d 得到 %s，期望 %s", depth, pigment, protect, i, p.inks[id].colors, p.inks[want].colors)
					}
				}
			}
		}
	}
}

func TestBlackAlternatives(t *testing.T) {
	o := testStyle()
	o.Depth = 10
	seq := o.colorSupport() + "WWWMMKWCKK"
	steps := append(repeatStep(20, 6), repeatStep(8, 10)...)
	allowed := make([][256]bool, len(seq))
	for i := range allowed {
		for _, c := range "CMYKW" {
			allowed[i][c] = true
		}
	}
	allowed[12]['C'] = false
	choices := o.blackAlternatives(steps, seq, allowed)
	if len(choices) == 0 {
		t.Fatal("缺少替代配方")
	}
	for _, v := range choices {
		if !strings.HasPrefix(v.colors, o.colorSupport()) || len(v.colors) != len(seq) || v.zone != 1 || v.rgb != o.reflectance(steps, v.colors) {
			t.Fatal(v)
		}
		for i := len(o.colorSupport()); i < len(seq); i++ {
			if strings.Count(v.colors[i:], "K") > strings.Count(seq[i:], "K") || !allowed[i][v.colors[i]] || v.colors[i] == 'Y' {
				t.Fatalf("黑层上移或引入额外耗材 %s", v.colors)
			}
		}
	}
}

func TestBlackGuardScoring(t *testing.T) {
	old := finish{lab: Vec{43, 0, -24}}
	for _, tc := range []struct {
		target, candidate Vec
		change            bool
	}{
		{Vec{43, 0, -38}, Vec{43, 1, -36}, true},
		{Vec{51, 0, -24}, Vec{50, 1, -25}, true},
		{Vec{43, 0, -38}, Vec{50, 1, -38}, false},
		{Vec{43, 0, -38}, Vec{43, 0, 38}, false},
		{Vec{43, 0, -24}, Vec{50, 1, -25}, false},
	} {
		got := guardedInk(old, tc.target, []finish{{lab: tc.candidate}})
		if (got != old) != tc.change {
			t.Fatal(tc, got)
		}
	}
}

func TestColorStrategyPreviewExport(t *testing.T) {
	o := testStyle()
	o.Depth, o.ColorStrategy = 5, "protect"
	img := flatSwatch(96, 100, color.NRGBA{35, 76, 148, 255})
	for y := 0; y < 100; y++ {
		for x := 48; x < 96; x++ {
			img.SetRGBA(x, y, color.RGBA{212, 30, 75, 255})
		}
	}
	var source, out bytes.Buffer
	if err := png.Encode(&source, img); err != nil {
		t.Fatal(err)
	}
	settings := func() []byte {
		raw, err := json.Marshal(o)
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	ctx := context.Background()
	view, err := Preview(ctx, source.Bytes(), settings())
	if err != nil || view.Key == "" {
		t.Fatal("缺少策略预览", err)
	}
	o.PreviewKey = view.Key
	if err := WritePlate(ctx, &out, source.Bytes(), settings()); err != nil || out.Len() == 0 {
		t.Fatal("导出失败", err)
	}
	o.ColorStrategy = "invalid"
	if _, err := Preview(ctx, source.Bytes(), settings()); err == nil {
		t.Fatal("应拒绝未知策略")
	}
}
