package studio

import (
	"bytes"
	"context"
	"math"
	"slices"
	"strings"
	"testing"
)

func TestAdaptivePlate(t *testing.T) {
	gold := goldID
	ids := []int{0, 1, 2, 3, 4, 5, 9}
	o := Options{Layers: 10, Height: .08, Accent: &gold, Mask: []byte{0, 0, 0, 1}, Tops: []byte{10, 25, 20, 33}, Zones: []byte{0, 1, 2, 3}, width: 4}
	f := Frame{Tones: []Tone{{lab(0x734124), 1}, {lab(0x3e619f), 1}, {lab(0xe1a73d), 1}, {lab(0xf8ba51), 1}}, Count: 4, Pixels: []int{0, 1, 2, 3}}
	result := solve(context.Background(), f, o, ids)
	if !slices.Equal(planLayers(o, f).steps, []int{20, 20, 20, 20, 20, 20, 8, 8, 8, 8, 8, 8, 8, 8, 8, 8, 8, 8, 8, 20, 20}) {
		t.Fatal(result.Steps)
	}
	p := PrintPlan{W: 4, H: 1, Long: 32, Base: 2, Layers: 10, Height: .08, IDs: ids, Tops: o.Tops, Mask: o.Mask, Accent: &gold, Steps: result.Steps}
	for i := 0; i < 4; i++ {
		b := result.Pixels[i*10:]
		p.Codes = append(p.Codes, b[3:8]...)
		p.Preview = append(p.Preview, b[:3]...)
	}
	if err := p.validate(); err != nil {
		t.Fatal(err)
	}
	if strings.Count(p.ranges(), "<range ") < 2 || !strings.Contains(p.ranges(), `max_z="3.040000"`) {
		t.Fatal(p.ranges())
	}
	for i, top := range o.Tops {
		z := 0
		v := Vec{1, 1, 1}
		for j, h := range p.Steps {
			id := p.raster(j)[i]
			if z >= int(top)*8 {
				if id != 255 {
					t.Fatal("超出顶面")
				}
				continue
			}
			if z < (int(top)-10)*8 {
				if id != 1 {
					t.Fatal("白底承托错误")
				}
			} else if i == 3 {
				if id != goldID {
					t.Fatal("金色丢失")
				}
			} else {
				o.Height = float64(h) / 100
				v = coats(o)[id].layer(v)
			}
			z += h
		}
		if z != int(top)*8 {
			t.Fatal(z, top)
		}
		rgb := srgb(v)
		if i == 3 {
			rgb = 0xF4A925
		}
		if !bytes.Equal(p.Preview[i*3:(i+1)*3], []byte{byte(rgb >> 16), byte(rgb >> 8), byte(rgb)}) {
			t.Fatalf("分段光学预览不符 %x", rgb)
		}
	}
	var out bytes.Buffer
	if err := p.make3MF(context.Background(), &out); err != nil {
		t.Fatal(err)
	}
	p.Steps = p.Steps[:len(p.Steps)-1]
	if p.validate() == nil {
		t.Fatal("应拒绝缺层")
	}
	p.Steps = []int{20, 20, 20, 20, 12}
	if p.validate() == nil {
		t.Fatal("应拒绝非法厚度")
	}
}

func TestAdaptiveWindows(t *testing.T) {
	for d := 3; d <= 10; d++ {
		for top := d; top <= 70; top++ {
			o := Options{Layers: d, Tops: []byte{byte(d), byte(top), byte(max(top-7, d))}, Zones: []byte{0, 1, 3}}
			s := planLayers(o, Frame{Pixels: []int{0, 1, 2}})
			if len(s.steps) > top {
				t.Fatal(top)
			}
			b := s.bands[top]
			if b.end-b.start != d {
				t.Fatal("人物叠色层数丢失")
			}
			for _, h := range s.steps[b.start:b.end] {
				if h != 8 {
					t.Fatal("人物叠色层高错误")
				}
			}
			if _, err := parseSchedule(s.steps, o.Tops, d); err != nil {
				t.Fatal(err)
			}
		}
	}
}

func TestAdaptiveRank(t *testing.T) {
	f := Frame{Tones: []Tone{{lab(0xABCDEF), 2}, {lab(0x315177), 2}}, Pixels: []int{0, 1, 0, 1, -1}, Count: 4}
	o := Options{Layers: 5, Height: .08, Tops: []byte{5, 5, 10, 10, 5}, Zones: []byte{0, 0, 1, 1, 0}, width: 5}
	out := solve(context.Background(), f, o, nil)
	if len(out.Ranks) == 0 || len(out.Pixels) != 40 {
		t.Fatal("结果不完整")
	}
	var de float64
	for i := 0; i < 4; i++ {
		b := out.Pixels[i*8:]
		de += float64(int(b[6])*256+int(b[7])) / 400
	}
	if math.Abs(out.Ranks[0].Mean-de) > .006 {
		t.Fatal(de, out.Ranks[0])
	}
	if changes(0x111111, 0x111112) != 1 || changes(0x1122, 0x2211) != 4 {
		t.Fatal("用料差异计算错误")
	}
}

func TestCollapsePreservesOpticalDepth(t *testing.T) {
	a := adaptiveFrame{depth: 10, tops: []byte{10, 10}, frame: Frame{Pixels: []int{0, 1}}}
	steps := []int{8, 8, 8, 8, 8, 8, 8, 8, 8, 8}
	a.plan, _ = parseSchedule(steps, a.tops, 10)
	r := Result{Steps: steps, Pixels: []byte{0, 0, 0, 0x11, 0x11, 0x12, 0x22, 0x22, 0, 0, 0, 0, 0, 0x33, 0x33, 0x34, 0x44, 0x44, 0, 0}}
	a.collapse(&r)
	if !slices.Equal(r.Steps, []int{20, 20, 20, 20}) || !bytes.Equal(r.Pixels[3:8], []byte{0, 0, 0, 0x11, 0x22}) || !bytes.Equal(r.Pixels[13:18], []byte{0, 0, 0, 0x33, 0x44}) {
		t.Fatal(r)
	}
}
