package studio

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/color"
	"image/draw"
	"math"
	"slices"
	"strings"
	"testing"
)

func TestColorCostPairs(t *testing.T) {
	// Sharma、Wu、Dalal 的 CIEDE2000 校验样例，覆盖蓝色、灰色和跨 360° 的色相。
	for _, v := range []struct {
		x, y Vec
		want float64
	}{
		{Vec{50, 2.6772, -79.7751}, Vec{50, 0, -82.7485}, 2.0425},
		{Vec{50, 3.1571, -77.2803}, Vec{50, 0, -82.7485}, 2.8615},
		{Vec{50, 2.8361, -74.0200}, Vec{50, 0, -82.7485}, 3.4412},
		{Vec{50, 0, 0}, Vec{50, -1, 2}, 2.3669},
		{Vec{50, 2.49, -.001}, Vec{50, -2.49, .0009}, 7.1792},
		{Vec{50, 2.49, -.001}, Vec{50, -2.49, .0011}, 7.2195},
		{Vec{60.2574, -34.0099, 36.2677}, Vec{60.4626, -34.1751, 39.4387}, 1.2644},
		{Vec{100, 0, 0}, Vec{0, 0, 0}, 100},
	} {
		a, b := math.Sqrt(de00sq(v.x, v.y)), math.Sqrt(de00sq(v.y, v.x))
		if math.Abs(a-v.want) > .00006 || math.Abs(b-a) > 1e-10 || de00sq(v.x, v.x) != 0 || math.IsNaN(a) {
			t.Fatalf("色差不合预期 %v %v，正反向结果 %v %v，应为 %v", v.x, v.y, a, b, v.want)
		}
	}
}

func TestVariableColorDepth(t *testing.T) {
	ctx := context.Background()
	src := flatSwatch(256, 320, color.NRGBA{105, 10, 26, 255})
	for j, c := range []color.NRGBA{{248, 197, 47, 255}, {242, 220, 212, 255}, {65, 80, 154, 255}, {75, 40, 50, 255}} {
		draw.Draw(src, image.Rect(20, 16+j*70, 228, 74+j*70), image.NewUniform(c), image.Point{}, draw.Src)
	}
	var earlier []uint32
	for _, d := range []int{5, 10} {
		o := testStyle()
		o.Layout, o.Depth = 3, d
		p, e := artwork(ctx, src, o)
		if e != nil {
			t.Fatal(e)
		}
		if p.Layers != d || p.art.stats.Count != map[int]int{5: 16, 10: 19}[d] {
			t.Fatal("叠色层数与物理总层数错误", d, p.Steps)
		}
		steps := append([]int{20, 20}, p.Steps...)
		thin := 0
		for _, h := range steps {
			if h == 8 {
				thin++
			}
		}
		if thin != d {
			t.Fatal("薄层数错误", steps)
		}
		fixed := []uint32{}
		for i, v := range p.art.inks[1:] {
			z := 0
			if len(v.colors) > len(steps) {
				t.Fatal("台阶越界", v)
			}
			for _, s := range steps[:len(v.colors)] {
				z += s
			}
			want := 200
			if i < 4 {
				want = []int{100, 176, 240, 260}[i]
				fixed = append(fixed, v.rgb)
			}
			if z != want || v.rgb != o.reflectance(steps, v.colors) {
				t.Fatal("层序与光学结果不符", v, z)
			}
			if i == 2 || i == 3 {
				if !strings.HasSuffix(v.colors, strings.Repeat("G", i)) || v.rgb != silkRGB {
					t.Fatal("丝绸金未独立铺料", v)
				}
			} else if strings.Contains(v.colors, "G") {
				t.Fatal("金色参与混色", v)
			}
		}
		if earlier != nil && !slices.Equal(fixed, earlier) {
			t.Fatal("更改人物叠色不应改变底色和金色", fixed, earlier)
		}
		earlier = fixed
		var out bytes.Buffer
		if e := p.make3MF(ctx, &out); e != nil {
			t.Fatal(e)
		}
		verifyVectorZip(t, out.Bytes(), len(steps))
		if d == 10 {
			again, err := artwork(ctx, src, o)
			if err != nil || !slices.Equal(p.art.col, again.art.col) || !slices.Equal(p.art.inks, again.art.inks) {
				t.Fatal("重复求解不一致", err)
			}
		}
	}
}
func TestSilkSlot(t *testing.T) {
	id := goldID
	if material(id).Hex != "#F4A925" || material(id).ID != "13405" || silkRGB != 0xf4a925 {
		t.Fatal(material(id))
	}
	for _, p := range []PrintPlan{
		{art: &engraving{materials: officialSet, order: paletteOrder}, W: 20, H: 40, Long: 80, Height: .08},
		{IDs: []int{0, 1, 2, 3, 4, 5, goldID}, Accent: &id, Height: .08},
	} {
		var s map[string]any
		if err := json.Unmarshal(p.settings(), &s); err != nil {
			t.Fatal(err)
		}
		n := 7
		if p.art != nil {
			n = 6
		}
		for k, want := range map[string]string{"filament_ids": "GFA06", "filament_colour": "#F4A925", "filament_density": "1.27", "filament_settings_id": "Bambu PLA Silk+ @BBL P3C", "filament_max_volumetric_speed": "12", "nozzle_temperature": "230", "nozzle_temperature_initial_layer": "230"} {
			row, ok := s[k].([]any)
			if !ok || len(row) != n || row[n-1] != want {
				t.Fatal("料位参数错误", n, k, row)
			}
		}
	}
}

func TestPressMarkOnlyOnMatchedRecipe(t *testing.T) {
	p := painter{w: 59, h: 85, mm: .1, colors: make([]int, 59*85), inks: []finish{{}, {colors: "WWM"}, {colors: "WWK"}}}
	for i := range p.colors {
		p.colors[i] = 1
	}
	i := 13*59 + 11
	p.colors[i] = 2
	mark := pressJoin{XY: [5]float64{111, 131, 121, 131, .3}, From: "WWY", To: "WWM"}
	p.pressMarks([]pressJoin{mark})
	if p.colors[i] != 2 {
		t.Fatal("重新配色后误并")
	}
	mark.From = "WWK"
	p.pressMarks([]pressJoin{mark})
	if p.colors[i] != 1 {
		t.Fatal("按走线标记修整失败")
	}
}

func TestPortraitRecipes(t *testing.T) {
	// 使用相同的输入颜色，核对两幅年画的专用色阶和五层、十层的共同承托。
	for _, layout := range []int{1, 2} {
		for _, depth := range []int{5, 10} {
			o := testStyle()
			o.Layout, o.Depth = layout, depth
			src := []uint32{0x8ba3c4, 0xffdb92, 0xffedd8, 0xa3cda8}
			hints := []hint{figure | eye, figure, figure | mouth, figure}
			b, err := o.adaptiveBook(context.Background(), src, hints)
			if err != nil {
				t.Fatal(err)
			}
			seen := make(map[string]bool)
			support := map[int]string{5: "WWYMKWWW", 10: "WWYMKW"}[depth]
			for _, id := range b.paint {
				f := b.inks[id]
				if f.zone != 1 || !strings.HasPrefix(f.colors, support) || len(f.colors) != len(support)+depth || seen[f.colors] || strings.Trim(f.colors, "CMYKW") != "" {
					t.Fatalf("人物配方与层高不匹配或重复，版式 %d，层数 %d，配方 %q", layout, depth, f.colors)
				}
				seen[f.colors] = true
				if f.rgb != o.reflectance(b.steps, f.colors) {
					t.Fatal("预测色与实际层序不匹配", f.colors)
				}
			}
			if depth == 10 {
				want := map[int][]string{1: {"CMCKW", "CMWKW"}, 2: {"MWWYYW", "KWMYWWWWW"}}[layout]
				for _, s := range want {
					if !seen[support+strings.Repeat("W", 10-len(s))+s] {
						t.Fatalf("版式 %d 缺少人物过渡色 %q", layout, s)
					}
				}
			}
		}
	}
}
