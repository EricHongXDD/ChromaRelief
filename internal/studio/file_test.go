package studio

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"encoding/xml"
	"io"
	"os"
	"slices"
	"strings"
	"testing"
)

func testTile() PrintPlan {
	p := PrintPlan{W: 70, H: 40, Height: .08, Long: 42, Layers: 5, Base: 10, IDs: []int{0, 1, 2, 3, 4, 5, 6}, Down: true}
	for y := 0; y < p.H; y++ {
		for x := 0; x < p.W; x++ {
			code := 0
			for i := 0; i < 5; i++ {
				code = code<<4 | ((x/10 + y/8 + i) % 7)
			}
			p.Codes = append(p.Codes, byte(code>>16), byte(code>>8), byte(code))
			p.Preview = append(p.Preview, byte(x*3), byte(y*5), 40)
		}
	}
	return p
}
func TestTile(t *testing.T) {
	var b bytes.Buffer
	p := testTile()
	if err := p.make3MF(context.Background(), &b); err != nil {
		t.Fatal(err)
	}
	if dest := os.Getenv("CHROMARELIEF_TEST_TILE"); dest != "" {
		if err := os.WriteFile(dest, b.Bytes(), 0644); err != nil {
			t.Fatal(err)
		}
	}
	z, err := zip.NewReader(bytes.NewReader(b.Bytes()), int64(b.Len()))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range z.File {
		if strings.HasSuffix(f.Name, "png") {
			continue
		}
		r, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(f.Name, "project_settings") {
			var config struct {
				Colors []string `json:"filament_colour"`
				Height string   `json:"layer_height"`
				First  string   `json:"initial_layer_print_height"`
			}
			if err := json.NewDecoder(r).Decode(&config); err != nil {
				t.Fatal(err)
			}
			r.Close()
			if len(config.Colors) != 7 || config.Height != "0.08" || config.Height != config.First {
				t.Fatal(config)
			}
			for i, id := range p.IDs {
				if config.Colors[i] != stock[id].Hex {
					t.Fatal("色序错误")
				}
			}
			continue
		}
		d := xml.NewDecoder(r)
		for {
			_, e := d.Token()
			if e == io.EOF {
				break
			}
			if e != nil {
				t.Fatalf("%s %v", f.Name, e)
			}
		}
		r.Close()
	}
}

func TestOrientation(t *testing.T) {
	p := PrintPlan{W: 2, H: 2, Layers: 3, Codes: []byte{0, 1, 0x23, 0, 4, 0x56, 0, 7, 0x80, 255, 255, 255}}
	if !slices.Equal(p.raster(0), []byte{7, 1, 1, 4}) || !slices.Equal(p.raster(2), []byte{0, 1, 3, 6}) {
		t.Fatal("正打顺序错误")
	}
	p.Down = true
	if !slices.Equal(p.raster(0), []byte{1, 0, 6, 3}) || !slices.Equal(p.raster(2), []byte{1, 7, 4, 1}) {
		t.Fatal("反打顺序错误")
	}
}

func TestInvalidPlan(t *testing.T) {
	for _, change := range []func(*PrintPlan){
		func(p *PrintPlan) { p.IDs[2] = 1 },
		func(p *PrintPlan) { p.IDs[1] = 7 },
		func(p *PrintPlan) { p.Codes[2] = 0x08 },
		func(p *PrintPlan) { p.Long = 16 },
		func(p *PrintPlan) { p.Height = .06 },
		func(p *PrintPlan) { p.Codes = nil },
	} {
		p := testTile()
		change(&p)
		if p.validate() == nil {
			t.Fatal("未拦截无效参数")
		}
	}
}

func TestWatertight(t *testing.T) {
	// 穷举所有 3×3 像素图案，覆盖孤岛、对角相接、凹角和孔洞。
	for pattern := 0; pattern < 512; pattern++ {
		mask := make([]byte, 9)
		area := 0
		for i := range mask {
			mask[i] = byte(pattern >> i & 1)
			area += int(mask[i])
		}
		m := slabMesh(mask, 3, 3, 1)
		edges := map[[2]int]int{}
		doubleArea := 0
		for _, f := range m.tri {
			for i, a := range f {
				edges[[2]int{a, f[(i+1)%3]}]++
			}
			if f[0]&f[1]&f[2]&1 == 1 {
				a, b, c := m.xy[f[0]/2], m.xy[f[1]/2], m.xy[f[2]/2]
				v := (b.x-a.x)*(c.y-a.y) - (b.y-a.y)*(c.x-a.x)
				if v <= 0 {
					t.Fatal("顶面朝向错误", pattern)
				}
				doubleArea += v
			}
		}
		if doubleArea != area*2 {
			t.Fatal("顶面面积不符", pattern)
		}
		for e, n := range edges {
			if e[0] == e[1] || n != 1 || edges[[2]int{e[1], e[0]}] != 1 {
				t.Fatal("未闭合", pattern, e)
			}
		}
	}
}
