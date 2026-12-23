package studio

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

func TestHairRecipes(t *testing.T) {
	var designs [][]hairGuide
	raw, err := assets.ReadFile("recipes/hair.json")
	if err != nil || json.Unmarshal(raw, &designs) != nil || len(designs) != 2 {
		t.Fatal("发色模板缺失", err)
	}
	for j, list := range designs {
		if len(list) != 3 {
			t.Fatal("每幅图应包含三个独立发区")
		}
		for _, depth := range []int{5, 10} {
			o := testStyle()
			o.Depth = depth
			o.Layout = j + 1
			base := o.colorSupport()
			b := swatchBook{steps: append(repeatStep(20, len(base)), repeatStep(8, depth)...)}
			p := painter{inks: []finish{{}}}
			for _, guide := range list {
				if len(guide.Area) < 3 || guide.Name == "" {
					t.Fatal("发区不完整", guide)
				}
				style := hairTones(guide.Tone, depth)
				ids := p.hairInks(o, b, style)
				if len(ids) < 7 || !slices.Equal(ids, p.hairInks(o, b, style)) {
					t.Fatal("重复添加发色或缺少明暗阶梯", guide.Name)
				}
				for _, id := range ids {
					v := p.inks[id]
					if v.zone != 1 || !strings.HasPrefix(v.colors, base) || len(v.colors) != len(b.steps) || strings.Trim(v.colors, "CMYKW") != "" || v.rgb != o.reflectance(b.steps, v.colors) || v.lab != lab(v.rgb) {
						t.Fatal("新配方须保持人物高度，按本次档案重新计算", guide.Name, v)
					}
					if depth == 10 && (strings.Contains(v.colors[len(base):len(base)+5], "C") || strings.ContainsAny(v.colors[len(base):len(base)+3], "CM")) {
						t.Fatal("前段引入额外换色", v.colors)
					}
				}
			}
			ctx, cancel := context.WithCancel(context.Background())
			cancel()
			if err := p.refineHair(ctx, nil, b, o); err != context.Canceled {
				t.Fatal("应响应取消", err)
			}
		}
	}
}

func TestHairOnlyReplacesWholeLocks(t *testing.T) {
	const w, h = 59, 85
	c := uint32(0x98c7af)
	p := painter{w: w, h: h, mm: .11, colors: make([]int, w*h), special: make([]byte, w*h), inks: []finish{
		{}, {colors: "MKW", zone: 1, lab: lab(0x92c1ae)}, {colors: "CYW", zone: 1, lab: lab(c)}, {colors: "KKK", zone: 1, lab: lab(0x202020)}, {colors: "WWG", zone: 2}, {colors: "WW", zone: 1},
	}}
	src := make([]uint32, w*h)
	for j := range src {
		src[j] = c
	}
	at := func(x, y int) int { return y*w + x }
	for _, row := range []int{12, 17, 22, 27, 32} {
		for x := 12; x <= 26; x++ {
			p.colors[at(x, row)] = 1
		}
	}
	p.special[at(23, 17)] = 2
	p.colors[at(9, 27)] = 1
	p.colors[at(10, 27)] = 1
	p.colors[at(11, 27)] = 1
	for x := 12; x <= 26; x++ {
		src[at(x, 32)] = 0xe14761
	}
	p.colors[at(20, 37)] = 4
	p.colors[at(20, 38)] = 5
	g := hairGuide{Tone: "jade", Area: [][2]float64{{100, 100}, {440, 100}, {440, 410}, {100, 410}}}
	protected := artworkGuide{Faces: [][][2]float64{{{210, 216}, {227, 216}, {227, 230}, {210, 230}}}}
	want := slices.Clone(p.colors)
	for x := 12; x <= 26; x++ {
		want[at(x, 12)] = 2
	}
	p.hairPatch(g, protected, hairTones("jade", 5), []int{2, 3}, src, 3)
	if !slices.Equal(p.colors, want) {
		t.Fatal("改变了连到保护区的发束、其他颜色、金饰或不同高度的部分")
	}
}

func TestHairStrandAndSpeck(t *testing.T) {
	const w = 31
	ink := []finish{{}, {zone: 1, lab: lab(0xbbd8cc)}, {zone: 1, lab: lab(0x417464)}}
	p := painter{w: w, h: w, mm: .106, inks: ink}
	src := make([]uint32, w*w)
	grid := make([]int, w*w)
	for y := 1; y < w-1; y++ {
		for x := 1; x < w-1; x++ {
			n := y*w + x
			grid[n] = 1
			src[n] = 0xbbd8cc
			if x == 14 && y >= 8 && y <= 20 {
				grid[n] = 2
				src[n] = 0x417464
			}
		}
	}
	grid[14*w+5] = 2
	p.joinHair(grid, w, src, func(i int) int { return i }, 3, 0)
	if grid[14*w+5] != 1 || p.stats.Removed != 1 {
		t.Fatal("孤立色点没有并入周围发束")
	}
	for y := 8; y <= 20; y++ {
		if grid[y*w+14] != 2 {
			t.Fatal("有连续明暗证据的短发线不能被小色块过滤吞掉")
		}
	}
}

func TestHairFillSelection(t *testing.T) {
	for _, v := range []struct {
		layout, depth  int
		width, overlap string
	}{
		{1, 5, "0.42", "28%"}, {1, 10, "0.44", "30%"}, {2, 5, "0.44", "30%"}, {2, 10, "0.42", "28%"},
	} {
		a := engraving{order: paletteOrder, materials: officialSet, evenSkin: true, fineFaceFill: v.layout == 1, hairLayout: v.layout}
		conf := map[string]any{"different_settings_to_system": []string{"layer_height"}}
		a.configure(PrintPlan{W: 1562, H: 2250, Long: 240, Layers: v.depth}, conf)
		keys := conf["different_settings_to_system"].([]string)[0]
		if conf["internal_solid_infill_line_width"] != v.width || conf["infill_wall_overlap"] != v.overlap || conf["detect_narrow_internal_solid_infill"] != "0" || strings.Count(keys, ";detect_narrow_internal_solid_infill") != 1 || conf["outer_wall_line_width"] != "0.4" {
			t.Fatal("发丝工艺不匹配", v)
		}
		if (conf["wall_transition_angle"] == "20") != (v.layout == 2 && v.depth == 10) {
			t.Fatal("花蕊需要保留原外墙转角", v)
		}
	}
}
