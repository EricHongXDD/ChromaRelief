package studio

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"slices"
	"strings"
	"testing"
)

func TestTenLayersAndDecoration(t *testing.T) {
	for _, id := range []int{5, goldID} {
		all := groups(&id)
		want := 21
		if id == goldID {
			want = 56
		}
		if len(all) != want {
			t.Fatal(len(all))
		}
		for _, ids := range all {
			if ids[6] != id || slices.Contains(ids[:6], id) || !slices.Contains(ids[:6], 1) {
				t.Fatal(ids)
			}
		}
		ids := all[0]
		f := Frame{Tones: []Tone{{lab(0x7192ab), 2}}, Pixels: []int{0, 0}, Count: 2}
		o := Options{Layers: 10, Height: .08, Accent: &id, Mask: []byte{0, 1}}
		r := solve(context.Background(), f, o, ids)
		if len(r.Pixels) != 20 {
			t.Fatal(len(r.Pixels))
		}
		p := PrintPlan{W: 2, H: 1, Long: 15, Height: .08, Layers: 10, Base: 2, IDs: ids, Tops: []byte{10, 25}, Mask: o.Mask, Accent: &id}
		for i := 0; i < 2; i++ {
			b := r.Pixels[10*i:]
			p.Codes = append(p.Codes, b[3:8]...)
			p.Preview = append(p.Preview, b[:3]...)
		}
		if err := p.validate(); err != nil {
			t.Fatal(err)
		}
		color := Vec{1, 1, 1}
		c := coats(o)
		for j := 0; j < 25; j++ {
			pair := p.raster(j)
			if j < 10 {
				if int(pair[0]) == id {
					t.Fatal("混色误用了装饰料")
				}
				color = c[pair[0]].layer(color)
			} else if pair[0] != 255 {
				t.Fatal("低台上方应留空")
			}
			if j < 15 && pair[1] != 1 || j >= 15 && int(pair[1]) != id {
				t.Fatal("高台承托或装饰层不符", j, pair)
			}
		}
		if srgb(color) != uint32(p.Preview[0])<<16|uint32(p.Preview[1])<<8|uint32(p.Preview[2]) {
			t.Fatal("预览与十层配方不一致")
		}
		if id == goldID && !bytes.Equal(p.Codes[5:], bytes.Repeat([]byte{0x99}, 5)) {
			t.Fatal("高位配方被截断")
		}
		var out bytes.Buffer
		if err := p.make3MF(context.Background(), &out); err != nil {
			t.Fatal(err)
		}
		ar, err := zip.NewReader(bytes.NewReader(out.Bytes()), int64(out.Len()))
		if err != nil {
			t.Fatal(err)
		}
		read := func(k string) string {
			file, err := ar.Open(k)
			if err != nil {
				t.Fatal(err)
			}
			defer file.Close()
			b, err := io.ReadAll(file)
			if err != nil {
				t.Fatal(err)
			}
			return string(b)
		}
		xml := read("Metadata/layer_config_ranges.xml")
		if strings.Count(xml, "<range ") != 2 || !strings.Contains(xml, `min_z="0.400000" max_z="2.400000"`) {
			t.Fatal(xml)
		}
		var cfg map[string]any
		if json.Unmarshal([]byte(read("Metadata/project_settings.config")), &cfg) != nil || cfg["initial_layer_print_height"] != "0.2" || cfg["layer_height"] != "0.08" || cfg["sparse_infill_density"] == "100%" {
			t.Fatal("分段参数不符")
		}
		geo := read("3D/Objects/object_1.model")
		if !strings.Contains(geo, `z="2.400000"`) || !strings.Contains(geo, `z="1.200000"`) {
			t.Fatal("高度不符")
		}
		for _, modify := range []func(*PrintPlan){
			func(q *PrintPlan) { q.Tops = []byte{9, 10} },
			func(q *PrintPlan) { q.Tops = []byte{10} },
			func(q *PrintPlan) { q.Down = true },
			func(q *PrintPlan) { q.Mask = []byte{1, 0} },
			func(q *PrintPlan) { q.Accent = nil; q.IDs = []int{0, 1, 2, 3, 4, 5, 9} },
		} {
			q := p
			modify(&q)
			if q.validate() == nil {
				t.Fatal("应拒绝非法浮雕")
			}
		}
	}
}

func TestLongFlatRecipe(t *testing.T) {
	for depth := 7; depth <= 10; depth++ {
		ids := []int{0, 1, 2, 3, 4, 5, 6}
		f := Frame{Tones: []Tone{{lab(0xafbae1), 1}}, Pixels: []int{0}, Count: 1}
		o := Options{Layers: depth, Height: .08}
		b := solve(context.Background(), f, o, ids).Pixels
		p := PrintPlan{W: 1, H: 1, Long: 30, Height: .08, Layers: depth, Base: 10, IDs: ids, Preview: b[:3], Codes: b[3:8]}
		if err := p.validate(); err != nil {
			t.Fatal(err)
		}
		for j := 0; j < depth; j++ {
			p.Down = false
			up := p.raster(j)
			p.Down = true
			if !bytes.Equal(up, p.raster(depth-1-j)) {
				t.Fatal("反向层序出错")
			}
		}
	}
}
