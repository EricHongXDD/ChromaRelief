package studio

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"testing"
)

// 试切回放的每个像素引用一条材料序列。每种序列只存一份逐层颜色，
// 不需要把原稿、耗材参数、打印指令或设备信息嵌入离线预览。
func TestReplaySlices(t *testing.T) {
	stem := os.Getenv("CHROMARELIEF_REPLAY")
	if stem == "" {
		t.Skip("未指定分层覆盖图")
	}
	get := func(name string) []byte {
		b, e := os.ReadFile(name)
		if e != nil {
			t.Fatal(e)
		}
		return b
	}
	readPNG := func(name string) image.Image {
		p, e := png.Decode(bytes.NewReader(get(name)))
		if e != nil {
			t.Fatal(e)
		}
		return p
	}
	encodePNG := func(m image.Image) []byte {
		var buf bytes.Buffer
		if e := png.Encode(&buf, m); e != nil {
			t.Fatal(e)
		}
		return buf.Bytes()
	}
	var audit pathAudit
	if e := json.Unmarshal(get(stem+"-audit.json"), &audit); e != nil {
		t.Fatal(e)
	}
	depth := len(audit.Layers)
	if depth < 1 || depth > 21 {
		t.Fatal("层数超出回放索引范围", depth)
	}
	o := printStyle{Long: 240, Grain: 240. / 2250, Merge: 3, Profiles: paletteFiles(filepath.Dir(stem))}
	o.Depth, _ = strconv.Atoi(os.Getenv("CHROMARELIEF_DEPTH"))
	o.RemoveBlush = os.Getenv("CHROMARELIEF_NO_BLUSH") == "1"
	o.EvenSkin = os.Getenv("CHROMARELIEF_EVEN_SKIN") == "1"
	o.CleanHair = os.Getenv("CHROMARELIEF_CLEAN_HAIR") == "1"
	if m := os.Getenv("CHROMARELIEF_MERGE"); m != "" {
		o.Merge, _ = strconv.ParseFloat(m, 64)
	}
	if e := o.check(); e != nil {
		t.Fatal(e)
	}
	ref := readPNG(stem + "-paths.png")
	w, h := ref.Bounds().Dx(), ref.Bounds().Dy()
	keys := make([]uint64, w*h)
	for j := range audit.Layers {
		im, ok := readPNG(fmt.Sprintf("%s-layer%02d.png", stem, j+1)).(*image.Paletted)
		if !ok || im.Bounds() != ref.Bounds() {
			t.Fatal("分层图或尺寸不符", j+1)
		}
		for i, c := range im.Pix {
			if c > 6 {
				t.Fatal("未知材料", c)
			}
			keys[i] |= uint64(c) << (3 * j)
		}
	}
	lookup := make(map[uint64]int)
	ids := image.NewNRGBA(ref.Bounds())
	var table []byte
	var wrong int
	for i, key := range keys {
		id, exists := lookup[key]
		if !exists {
			id = len(lookup)
			if id >= 1<<24 {
				t.Fatal("索引超出范围")
			}
			lookup[key] = id
			var prev [3]float32
			for c, v := range o.Profiles[4].E {
				prev[c] = float32(v)
			}
			gold := false
			z := 0.
			for j, layer := range audit.Layers {
				m := (key >> (3 * j)) & 7
				dy := math.Round((layer.Z-z)*100) / 100
				z = layer.Z
				if m != 0 {
					gold = m == 6
					if !gold {
						f := o.Profiles[m-1]
						for c, v := range f.E {
							prev[c] = float32(v + (float64(prev[c])-v)*math.Exp(-f.K[c]*dy))
						}
					}
				}
				var v Vec
				for c, n := range prev {
					black := o.Profiles[3].E[c] * .5
					v[c] = max(0., min(1., (float64(n)-black)/(o.Profiles[4].E[c]-black)))
				}
				rgb := srgb(v)
				if gold {
					rgb = silkRGB
				}
				table = append(table, byte(rgb>>16), byte(rgb>>8), byte(rgb), byte(m))
			}
		}
		ids.SetNRGBA(i%w, i/w, color.NRGBA{byte(id), byte(id >> 8), byte(id >> 16), 255})
		pos := ((id+1)*depth - 1) * 4
		r, g, b, _ := ref.At(i%w, i/w).RGBA()
		if table[pos] != byte(r>>8) || table[pos+1] != byte(g>>8) || table[pos+2] != byte(b>>8) {
			wrong++
		}
	}
	if wrong != 0 {
		t.Fatal("逐层叠色和走线复核结果不一致", wrong)
	}
	type replay struct {
		Index, Table, Shape []byte
		Inks                []displayInk
	}
	data := replay{Index: encodePNG(ids), Table: table}
	if src := os.Getenv("CHROMARELIEF_ART"); src != "" {
		original := get(src)
		o.Layout = presetForImage(original)
		im, e := png.Decode(bytes.NewReader(original))
		if e != nil {
			t.Fatal(e)
		}
		p, e := artwork(context.Background(), im, o)
		if e != nil {
			t.Fatal(e)
		}
		preview, e := renderPlate(p, o.Layout)
		if e != nil {
			t.Fatal(e)
		}
		if len(preview.Steps) != depth {
			t.Fatal("回放和模型层数不符")
		}
		data.Inks = preview.Inks
		shape := image.NewGray(image.Rect(0, 0, preview.W, preview.H))
		copy(shape.Pix, preview.Labels)
		data.Shape = encodePNG(shape)
		if proof := os.Getenv("CHROMARELIEF_PROOF"); proof != "" && !bytes.Equal(preview.PNG, get(proof)) {
			t.Fatal("光照模拟图不一致")
		}
	}
	b, e := json.Marshal(data)
	if e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(stem+"-replay.json", b, 0644); e != nil {
		t.Fatal(e)
	}
	t.Log(w, h, "叠色序列数", len(lookup), "回放数据字节数", len(b), "颜色复核不一致", wrong)
}
