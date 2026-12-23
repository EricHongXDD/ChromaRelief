package studio

import (
	"encoding/json"
	"slices"
	"testing"
)

func TestCheekBoxes(t *testing.T) {
	raw, err := assets.ReadFile("recipes/guides.json")
	if err != nil {
		t.Fatal(err)
	}
	var guides []artworkGuide
	if err = json.Unmarshal(raw, &guides); err != nil || len(guides) != 2 {
		t.Fatal("年画引导缺失", err)
	}
	for _, g := range guides {
		if len(g.Cheeks) != 3 {
			t.Fatal("每张年画应有三处人物肤色取样", g.Title)
		}
		for _, f := range g.Cheeks {
			if f.Left[2] > f.Right[0] || f.Skin[0] <= (f.Left[0]+f.Left[2])/2 || f.Skin[0] >= (f.Right[0]+f.Right[2])/2 || f.Skin[1] < 0 || f.Skin[1] >= 850 {
				t.Fatal("双颊不应相交，取样应位于两侧中心之间", f)
			}
			for _, r := range [2][4]float64{f.Left, f.Right} {
				if r[0] >= r[2] || r[1] >= r[3] || r[0] < 0 || r[1] < 0 || r[2] > 590 || r[3] > 850 {
					t.Fatal("脸颊区域越界", r)
				}
			}
		}
	}
}

func TestCheekRecipes(t *testing.T) {
	// 以不同栅格核对左右脸、鼻侧取样、眼底暖色以及跨出选区的发丝。
	for _, scale := range []int{1, 2} {
		w, h := 590*scale, 850*scale
		p := painter{w: w, h: h, colors: make([]int, w*h), special: make([]byte, w*h), inks: []finish{
			{}, {colors: "MWYWW", rgb: 0xffe5d2, zone: 1}, {colors: "WMMYW", rgb: 0xffc5aa, zone: 1},
			{colors: "WMYWW", rgb: 0xffdbd2, zone: 1}, {colors: "KKKKK", rgb: 0x301c1c, zone: 1},
			{colors: "WWGGG", rgb: 0xffc5aa, zone: 2}, {colors: "MMYW", rgb: 0xffc5aa, zone: 1},
		}}
		guide := []cheekGuide{{[2]float64{100, 100}, [4]float64{65, 90, 95, 120}, [4]float64{105, 90, 135, 120}}}
		at := func(x, y int) int { return y*scale*w + x*scale }
		for i := range p.colors {
			p.colors[i] = 1
		}
		// 色块部分落入眼部保护椭圆，仍应整块处理。完全落入的色块应保留。
		for i := 0; i < 10*scale; i++ {
			pos := at(70, 100) + i
			p.colors[pos] = 2
			if i < 7*scale {
				p.special[pos] = 2
			}
		}
		p.colors[at(110, 103)] = 3
		p.colors[at(110, 96)] = 2
		p.special[at(110, 96)] = 2
		p.colors[at(81, 99)] = 4
		p.colors[at(90, 100)] = 5
		p.colors[at(110, 108)] = 6
		for x := 0; x < 8*scale; x++ {
			p.colors[at(62, 110)+x] = 2
		}
		want := slices.Clone(p.colors)
		for i := 0; i < 10*scale; i++ {
			want[at(70, 100)+i] = 1
		}
		want[at(110, 103)] = 1
		p.matchCheeks(guide)
		if !slices.Equal(p.colors, want) || p.stats.Recolored != 10*scale+1 {
			t.Fatal("替换越界或红晕残留", scale, p.stats)
		}
		p.matchCheeks(guide)
		if !slices.Equal(p.colors, want) || p.stats.Recolored != 10*scale+1 {
			t.Fatal("重复处理应保持结果", scale)
		}
		for i := range p.colors {
			p.colors[i] = 4
		}
		p.colors[at(110, 103)] = 2
		p.matchCheeks(guide)
		if p.colors[at(110, 103)] != 2 {
			t.Fatal("无有效肤色取样时应跳过")
		}
	}
}
