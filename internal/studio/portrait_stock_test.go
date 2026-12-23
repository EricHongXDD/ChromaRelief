package studio

import (
	"context"
	"math"
	"slices"
	"testing"
)

func TestPortraitStockLocal(t *testing.T) {
	base := lab(0xebc1b6)
	skin := lab(0xf2d8d6)
	gold := goldID
	for _, raised := range []bool{false, true} {
		o := Options{Layers: 5, Height: .08, Accent: &gold, Mask: []byte{0, 0, 0, 0, 1, 0, 0}}
		if raised {
			o.Tops = []byte{5, 5, 5, 5, 5, 5, 5}
			o.Zones = []byte{1, 1, 1, 1, 1, 1, 1}
			o.width = 7
		}
		f := Frame{Count: 6, Pixels: []int{0, 0, 0, 0, 0, 0, -1}, Tones: []Tone{{base, 6}}}
		m := portraitMap{w: 7, h: 1, people: []portraitRegion{{skin: skin}, {skin: skin}}, labels: []byte{8 | faceCheek, 0, 8 | faceEyes, 16 | faceSkin, 8 | faceSkin, 8 | faceLips, 8 | faceSkin}}
		if e := m.refineStock(context.Background(), &f, o, stockPortrait{EvenSkin: true, Excluded: 2}); e != nil {
			t.Fatal(e)
		}
		if !slices.Equal(f.Pixels, []int{1, 0, 0, 0, 0, 0, -1}) || f.Tones[0].Count != 5 || f.targetLab(0) != base || f.targetLab(1) != skin || f.Tones[1].Lab != base {
			t.Fatal("同色区域、五官、禁用人物或装饰色被影响")
		}
		if m.labels[6] != 0 || m.labels[4] != 0 {
			t.Fatal("选区图包含了透明或锁定区域")
		}
		res := solve(context.Background(), f, o, nil)
		var sum float64
		for i := 0; i < 6; i++ {
			p := res.Pixels[8*i:]
			rgb := uint32(p[0])<<16 | uint32(p[1])<<8 | uint32(p[2])
			if i == 4 && rgb != silkRGB {
				t.Fatal("独立丝绸金丢失")
			}
			want := math.Sqrt(sqDist(lab(rgb), base))
			if math.Abs(float64(int(p[6])*256+int(p[7]))*.01-want) > .0051 {
				t.Fatal("取色未按原图计算", raised, i, want)
			}
			sum += want
		}
		if math.Abs(res.Ranks[0].Mean-sum/6) > .00001 {
			t.Fatal("排名未保留原图误差")
		}
	}
}

func TestPortraitStockStrands(t *testing.T) {
	base := Vec{64, -24, 19}
	mid := Vec{49, -15, 13}
	for _, line := range []bool{false, true} {
		pixels := make([]int, 25)
		pixels[12] = 1
		n := 1
		if line {
			n = 3
			pixels[7] = 1
			pixels[17] = 1
		}
		f := Frame{Count: 25, Pixels: pixels, Tones: []Tone{{base, 25 - n}, {mid, n}}}
		labels := make([]byte, 25)
		for i := range labels {
			labels[i] = 8 | headHair
		}
		m := portraitMap{w: 5, h: 5, labels: labels, people: []portraitRegion{{}}}
		q := m.localHair(12, &f, Options{})
		if line && q != mid || !line && q != base {
			t.Fatal("细发丝或孤点判断错误", line, q)
		}
		if !line {
			o := Options{Tops: make([]byte, 25), Zones: make([]byte, 25)}
			o.Tops[12] = 10
			if m.localHair(12, &f, o) != mid {
				t.Fatal("跨高度混入邻色")
			}
			for i := range labels {
				if i != 12 {
					labels[i] = 16 | headHair
				}
			}
			if m.localHair(12, &f, Options{}) != mid {
				t.Fatal("另一人的发色被混入")
			}
		}
	}
}
