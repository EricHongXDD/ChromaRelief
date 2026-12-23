package studio

import (
	"archive/zip"
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"math"
	"math/rand"
	"slices"
	"strings"
	"testing"
)

func TestStock(t *testing.T) {
	for _, s := range stock {
		if len(s.Hex) != 7 || s.TD <= 0 {
			t.Fatal(s)
		}
	}
	combos := combinations()
	var count int
	var used [512]bool
	if len(combos) != 36 {
		t.Fatal(len(combos))
	}
	for _, a := range combos {
		k := 0
		for _, i := range a {
			k |= 1 << i
		}
		if len(a) != 7 || used[k] {
			t.Fatal(a)
		}
		used[k] = true
		if slices.Contains(a, 1) {
			count++
		}
	}
	if count != 28 {
		t.Fatal(count)
	}
}
func TestColor(t *testing.T) {
	expected := Vec{53.2408, 80.0925, 67.2032}
	if sqDist(lab(0xff0000), expected) > 0.000001 {
		t.Fatal("红色 Lab 基准不符")
	}
	for c := uint32(0); c < 1<<24; c += 997 {
		if srgb(rgbLinear(c)) != c {
			t.Fatal(c)
		}
	}
	// 开源示例真实参数对应的独立参考计算，验证白底和叠层方向。
	o := Options{Height: 0.08}
	o.Profiles[4] = &Profile{E: Vec{.539389, .079955, .285722}, K: Vec{1.839797, 18.529023, 8.61746}}
	v := Vec{1, 1, 1}
	for range 5 {
		v = coats(o)[4].layer(v)
	}
	for i, e := range o.Profiles[4].E {
		if math.Abs(v[i]-(e+(1-e)*math.Exp(-o.Profiles[4].K[i]*.4))) > 1e-12 {
			t.Fatal(v)
		}
	}
	if srgb(v) != 0xE25097 {
		t.Fatalf("实测配方参考值不符 %06x", srgb(v))
	}
}
func TestTreeAgainstAll(t *testing.T) {
	rng := rand.New(rand.NewSource(467))
	p := palette(combinations()[2], coats(Options{Height: .08}), 5)
	tree(p)
	for range 300 {
		q := lab(uint32(rng.Intn(1 << 24)))
		hit, d := nearest(p, q, nil, math.Inf(1))
		for _, b := range p {
			if d > sqDist(b.Lab, q) {
				t.Fatal(d, hit, b)
			}
		}
	}
}
func TestRankingAgainstBruteForce(t *testing.T) {
	// 用独立循环穷举 36 套三层配方，同时验证排名、像素权重与导出的层序。
	f := Frame{Tones: []Tone{{lab(0xFF0088), 1}, {lab(0xffcc77), 2}, {lab(0x102033), 1}}, Pixels: []int{0, 1, 1, 2, -1}, Count: 4}
	o := Options{Layers: 3, Height: .08}
	c := coats(o)
	r := solve(context.Background(), f, o, nil)
	prev := 0.
	if len(r.Ranks) != 36 || len(r.Pixels) != 40 {
		t.Fatal("计算不完整")
	}
	for _, row := range r.Ranks {
		var expected float64
		for _, q := range f.Tones {
			best := math.Inf(1)
			for _, a := range row.IDs {
				for _, b := range row.IDs {
					for _, d := range row.IDs {
						pred := c[d].layer(c[b].layer(c[a].layer(Vec{1, 1, 1})))
						best = min(best, sqDist(lab(srgb(pred)), q.Lab))
					}
				}
			}
			expected += math.Sqrt(best) * float64(q.Count) / 4
		}
		if math.Abs(row.Mean-expected) > 1e-9 || row.Mean < prev {
			t.Fatal(row, expected)
		}
		prev = row.Mean
	}
	for i := 0; i < 4; i++ {
		b := r.Pixels[i*8:]
		code := int(b[4])<<8 | int(b[5])
		pred := c[code&15].layer(c[code>>4&15].layer(c[code>>8].layer(Vec{1, 1, 1})))
		if srgb(pred) != uint32(b[0])<<16|uint32(b[1])<<8|uint32(b[2]) {
			t.Fatal("配方与像素不符")
		}
	}
}
func TestFrame(t *testing.T) {
	im := image.NewNRGBA(image.Rect(0, 0, 3, 1))
	im.SetNRGBA(0, 0, color.NRGBA{R: 255, A: 255})
	im.SetNRGBA(1, 0, color.NRGBA{A: 128})
	var b bytes.Buffer
	png.Encode(&b, im)
	f, err := frame(b.Bytes())
	if err != nil || f.Count != 2 || f.Pixels[2] != -1 || f.Tones[0].Lab != lab(0xff0000) || f.Tones[1].Lab != lab(0x7f7f7f) {
		t.Fatal(f, err)
	}
}
func TestLumina(t *testing.T) {
	param := "{\"parameters\":{\"channels\":[{\"color_name\":\"白\",\"k\":[4,5,6],\"E\":[0.5,0.7,0.9]}]}}"
	meta := "{\"material_name\":\"棉花白\",\"stage_a_params_file\":\"data/fit.json\",\"material_summary\":{\"layer_height_mm\":0.08}}"
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for k, v := range map[string]string{"sub/1/material.json": meta, "sub/1/data/fit.json": param, "sub/2/stage_A_parameters.json": param, "sub/2/material.json": strings.Replace(meta, "data/fit.json", "stage_A_parameters.json", 1), "../bad.json": param, "lumina_material_export.json": "{}"} {
		f, e := z.Create(k)
		if e != nil {
			t.Fatal(e)
		}
		f.Write([]byte(v))
	}
	z.Close()
	r, e := readArchive("multi.zip", b.Bytes())
	if e != nil || len(r.Profiles) != 2 {
		t.Fatal(r, e)
	}
	for _, p := range r.Profiles {
		if p.Name != "棉花白" || p.Height != .08 || p.E[1] != .7 || p.K[2] != 6 {
			t.Fatal(p)
		}
	}
	if a, e := readArchive("stage_A_parameters.json", []byte(param)); e != nil || a.Profiles[0].Name != "白" {
		t.Fatal(a, e)
	}
	if a, e := readArchive("material.json", []byte("{\"verification_runs\":[{\"params\":{\"E\":[0,0,1],\"k\":[3,3,3]}}]}")); e != nil || len(a.Profiles) != 1 {
		t.Fatal(a, e)
	}
	for _, s := range []string{"{}", meta, "PKbad", strings.Replace(param, "4,5,6", "4,-1,6", 1), strings.Replace(param, "0.5", "null", 1)} {
		if _, e := readArchive("bad.json", []byte(s)); e == nil {
			t.Fatal("不应导入", s)
		}
	}
}
func TestSolveStockInvalid(t *testing.T) {
	for _, v := range []string{"", "{}", `{"Layers":5,"Height":0.08,"IDs":[0,1,1,1,1,1,1]}`, `{"Layers":8,"Height":0.08}`} {
		if _, err := SolveStock(context.Background(), []byte(v)); err == nil {
			t.Fatalf("未拒绝无效的分色请求 %s", v)
		}
	}
}
