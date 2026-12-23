package studio

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

func TestEvenSkinFill(t *testing.T) {
	// 只有指定的整幅均肤方案调整顶面和内部线宽。外轮廓和旧版工艺保持原值。
	for _, test := range []struct {
		even, tuned           bool
		layers                int
		direction, width, top string
		regular               bool
	}{
		{false, false, 10, "45", "0.52", "0.4", false},
		{true, false, 10, "90", "0.52", "0.4", false},
		{true, true, 5, "90", "0.52", "0.38", false},
		{true, true, 10, "90", "0.46", "0.42", true},
	} {
		a := engraving{materials: officialSet, order: paletteOrder, evenSkin: test.even, fineFaceFill: test.tuned}
		conf := map[string]any{"different_settings_to_system": []string{"layer_height"}}
		a.configure(PrintPlan{W: 1562, H: 2250, Long: 240, Layers: test.layers}, conf)
		if conf["internal_solid_infill_line_width"] != test.width || conf["infill_direction"] != test.direction || conf["outer_wall_line_width"] != "0.4" || conf["top_surface_line_width"] != test.top {
			t.Fatal("填充工艺或外壁线宽不符", test)
		}
		const name = "detect_narrow_internal_solid_infill"
		changed := strings.Contains(conf["different_settings_to_system"].([]string)[0], ";"+name)
		if changed != test.regular || (conf[name] == "0") != test.regular {
			t.Fatal("需将狭窄区改动同步写入预设差异列表", test)
		}
	}
}

func TestComplexionGuides(t *testing.T) {
	raw, err := assets.ReadFile("recipes/guides.json")
	if err != nil {
		t.Fatal(err)
	}
	var guides []artworkGuide
	if err := json.Unmarshal(raw, &guides); err != nil || len(guides) != 2 {
		t.Fatal("年画版式未就绪", err)
	}
	for _, g := range guides {
		if len(g.Faces) != 3 || len(g.Cheeks) != len(g.Faces) || len(g.Mouths) < len(g.Faces) {
			t.Fatal("缺少人物面部标记", g.Title)
		}
		for j, face := range g.Faces {
			anchor := g.Cheeks[j].Skin
			if !insideFace(face, anchor[0], anchor[1]) {
				t.Fatal("鼻侧基准点应在脸内", g.Title, j)
			}
			for _, pt := range face {
				if pt[0] < 0 || pt[0] > 590 || pt[1] < 0 || pt[1] > 850 {
					t.Fatal("脸部轮廓越界", g.Title, pt)
				}
			}
			for _, eye := range g.Eyes {
				if insideFace(face, eye[0], eye[1]) {
					t.Fatal("脸部轮廓不应覆盖眼睛中心", g.Title, j)
				}
			}
		}
	}
	if insideFace(nil, 1, 1) || insideFace([][2]float64{{1, 1}, {3, 3}}, 1, 1) {
		t.Fatal("残缺轮廓应当跳过")
	}
}

func TestComplexionTone(t *testing.T) {
	for _, rgb := range []uint32{0xffe5d2, 0xf7dad2, 0xf5dad2, 0xffede6, 0xffdbd2} {
		if !complexionTone(finish{rgb: rgb, zone: 1}) || complexionTone(finish{rgb: rgb, zone: 2}) {
			t.Fatalf("浅暖色或装饰色判断错误 %06X", rgb)
		}
	}
	for _, rgb := range []uint32{0xffffff, 0xeeeefe, 0x932636, 0x3a201c, 0xffc5aa, 0xedaae4, 0xffeda0, 0x4986fb} {
		if complexionTone(finish{rgb: rgb, zone: 1}) {
			t.Fatalf("误将五官或发色当成肤色 %06X", rgb)
		}
	}
}

func TestEvenSkinContour(t *testing.T) {
	// 同时覆盖缩放后的轮廓、肤色断开、单格异色、唇边及不同高度的例外。
	for _, scale := range []int{1, 2} {
		w, h := 590*scale, 850*scale
		inks := []finish{
			{}, {colors: "MWYWW", rgb: 0xf7dad2, zone: 1}, {colors: "YMMWW", rgb: 0xffede6, zone: 1},
			{colors: "MYMKK", rgb: 0x932636, zone: 1}, {colors: "WWWWW", rgb: 0xffffff, zone: 1},
			{colors: "KMMMW", rgb: 0xf5dad2, zone: 2}, {colors: "MYWW", rgb: 0xffdbd2, zone: 1},
			{colors: "KMMMM", rgb: 0xffc5aa, zone: 1},
		}
		p := painter{w: w, h: h, colors: make([]int, w*h), inks: inks}
		src := make([]uint32, w*h)
		g := artworkGuide{
			Cheeks: []cheekGuide{{Skin: [2]float64{100, 100}}},
			Faces:  [][][2]float64{{{80, 80}, {111, 80}, {111, 110}, {120, 110}, {120, 120}, {80, 120}}},
			Mouths: [][4]float64{{100, 111, 5, 4}},
		}
		pos := func(x, y int) int { return scale*y*w + scale*x }
		for y := 78 * scale; y < 122*scale; y++ {
			for x := 78 * scale; x < 122*scale; x++ {
				i := y*w + x
				p.colors[i], src[i] = 1, 0xffead3
			}
		}
		p.colors[pos(85, 98)] = 2
		p.colors[pos(118, 114)] = 2
		p.colors[pos(118, 101)] = 2
		p.colors[pos(79, 102)] = 2
		p.colors[pos(103, 87)] = 2
		src[pos(103, 87)] = 0x201722
		// 与鼻侧相隔眼线的暖色区域，以及仅对角相接的单格都保持不变。
		j := pos(90, 88)
		p.colors[j] = 2
		for _, n := range []int{j - 1, j + 1, j - w, j + w} {
			p.colors[n] = 3
		}
		for id := 3; id <= 7; id++ {
			p.colors[pos(92+id, 92)] = id
		}
		i := pos(100, 110)
		p.colors[i], src[i] = 2, 0xaf4235
		for _, n := range []int{i - 1, i + w - 1, i + w, i + w + 1} {
			p.colors[n] = 3
		}
		base := slices.Clone(p.colors)
		p.evenFaces(g, nil)
		p.evenFaces(artworkGuide{Faces: g.Faces}, src)
		if !slices.Equal(p.colors, base) {
			t.Fatal("缺失引导或取样时不应修改配方")
		}
		want := slices.Clone(base)
		want[pos(85, 98)], want[pos(118, 114)], want[i] = 1, 1, 1
		for count := 0; count < 2; count++ {
			p.evenFaces(g, src)
			if !slices.Equal(p.colors, want) || p.stats.Recolored != 3 {
				t.Fatal("肤色不连续、修改越界或重复处理不一致", scale, p.stats)
			}
		}
		p.colors = base
		for y := 96 * scale; y < 104*scale; y++ {
			for x := 96 * scale; x < 104*scale; x++ {
				src[y*w+x] = 0x201722
			}
		}
		p.evenFaces(g, src)
		if p.stats.Recolored != 3 {
			t.Fatal("基准点缺失时应跳过整张脸")
		}
	}
}
