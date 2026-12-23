package studio

import (
	"context"
	"fmt"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"testing"
)

// 试色件沿用两幅整画已求出的逐点配方。先计算整图再取样，避免缩放或
// 重新生成局部色盘使眼线宽度、肤色和实物的层序发生变化。
func sampleStrip(pair [2]PrintPlan, hair bool) (PrintPlan, error) {
	depth := pair[0].Layers
	if depth != 5 && depth != 10 {
		return PrintPlan{}, fmt.Errorf("试色仅支持 5、10 层")
	}
	const width, border, band, top, bottom = 324, 10, 48, 282, 242
	const w, h = width + border*2, top + bottom + band + border*2
	a := &engraving{title: fmt.Sprintf("五色调色盘 · %d 层试色", depth), order: paletteOrder, materials: officialSet, inks: []finish{{}}, col: make([]int, w*h)}
	p := PrintPlan{W: w, H: h, Long: 240. * h / 2250, Base: 2, Height: .08, Layers: depth, Steps: slices.Clone(pair[0].Steps), Preview: make([]byte, w*h*3), art: a}
	indices := map[string]int{}
	insert := func(ink finish) int {
		if id, ok := indices[ink.colors]; ok {
			return id
		}
		a.inks = append(a.inks, ink)
		id := len(a.inks) - 1
		indices[ink.colors] = id
		return id
	}
	// 发色试样上下两格分别取自三阳开泰的绿发与金发，保持原图物理比例。
	if hair {
		pair[0] = pair[1]
	}
	for j, source := range pair {
		if source.art == nil || source.W != 1562 || source.H != 2250 || source.Layers != depth || source.Long != 240 || !slices.Equal(p.Steps, source.Steps) || len(source.art.inks) < 5 {
			return PrintPlan{}, fmt.Errorf("试色件需要等比例的两幅 240 mm 竖版原工程")
		}
		if j == 0 {
			a.evenSkin = source.art.evenSkin
			if hair {
				a.hairLayout = source.art.hairLayout
			}
			// 红边中间的五道或十道金色短线区分样件，金色总面积相同。
			red := insert(source.art.inks[2])
			gold := insert(source.art.inks[4])
			for i := range a.col {
				a.col[i] = red
			}
			for i := range depth {
				dx := 300 / depth
				x0 := (w-300)/2 + dx*i + dx/4
				for y := border + top + 9; y < border+top+band-9; y++ {
					for x := x0; x < x0+dx/2; x++ {
						a.col[y*w+x] = gold
					}
				}
			}
		}
		cx, cy, rows, y0 := 171., 417., top, border
		if j == 1 {
			cx, cy, rows, y0 = 330., 151., bottom, border+top+band
		}
		if hair {
			if j == 0 {
				cx, cy = 323, 107
			} else {
				cx, cy = 175, 285
			}
		}
		left := int(math.Round(cx*float64(source.W)/590)) - width/2
		start := int(math.Round(cy*float64(source.H)/850)) - rows/2
		for y := 0; y < rows; y++ {
			for x := 0; x < width; x++ {
				id := source.art.col[(start+y)*source.W+left+x]
				a.col[(y0+y)*w+x+border] = insert(source.art.inks[id])
			}
		}
	}
	for i, id := range a.col {
		c := a.inks[id].rgb
		p.Preview[3*i], p.Preview[3*i+1], p.Preview[3*i+2] = byte(c>>16), byte(c>>8), byte(c)
	}
	a.stats = EngraveStats{Pixels: w * h, Count: len(p.Steps) + 2, Long: p.Long, Short: p.short(), Area: p.Long * p.short()}
	if err := a.trace(&p); err != nil {
		return PrintPlan{}, err
	}
	return p, p.validate()
}

func TestPressStrip(t *testing.T) {
	dir := os.Getenv("CHROMARELIEF_BENCH")
	tag := os.Getenv("CHROMARELIEF_STRIP")
	if dir == "" || tag == "" {
		t.Skip("未指定试色项目")
	}
	depth, err := strconv.Atoi(os.Getenv("CHROMARELIEF_DEPTH"))
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	o := printStyle{Long: 240, Grain: 240. / 2250, Merge: 3, Depth: depth, Profiles: paletteFiles(dir)}
	o.RemoveBlush = os.Getenv("CHROMARELIEF_NO_BLUSH") == "1"
	o.EvenSkin = os.Getenv("CHROMARELIEF_EVEN_SKIN") == "1"
	o.CleanHair = os.Getenv("CHROMARELIEF_CLEAN_HAIR") == "1"
	var pair [2]PrintPlan
	for i := range pair {
		input, e := os.Open(os.Getenv(fmt.Sprintf("CHROMARELIEF_IMAGE%d", i+1)))
		if e != nil {
			t.Fatal(e)
		}
		src, e := png.Decode(input)
		input.Close()
		if e != nil {
			t.Fatal(e)
		}
		o.Layout = i + 1
		pair[i], e = artwork(ctx, src, o)
		if e != nil {
			t.Fatal(e)
		}
		if label := os.Getenv("CHROMARELIEF_LABEL"); label != "" {
			ids, e := os.ReadFile(filepath.Join(dir, fmt.Sprintf("%s%d-ids.raw", label, i+1)))
			if e != nil || len(ids) != len(pair[i].art.col) {
				t.Fatal("未找到整图配方索引", e)
			}
			for idx, id := range ids {
				if int(id) != pair[i].art.col[idx] {
					t.Fatal("试色取样与目标整图不一致", i+1, idx)
				}
			}
		}
	}
	p, e := sampleStrip(pair, o.CleanHair)
	if e != nil {
		t.Fatal(e)
	}
	stem := filepath.Join(dir, tag)
	p.art.lit = reliefProof(p, 900)
	out, e := os.Create(stem + "-proof.png")
	if e != nil {
		t.Fatal(e)
	}
	if err := png.Encode(out, p.art.lit); err != nil {
		t.Fatal(err)
	}
	if err := out.Close(); err != nil {
		t.Fatal(err)
	}
	file, e := os.Create(stem + ".3mf")
	if e != nil {
		t.Fatal(e)
	}
	if err := p.make3MF(ctx, file); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	t.Log("试色件导出完成", p.art.stats)
}
