package studio

import (
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strconv"
	"testing"
)

// 可选的本地大图回归实验，不将原图和耗材档案打包进程序。
func TestPrintBench(t *testing.T) {
	dir := os.Getenv("CHROMARELIEF_BENCH")
	if dir == "" {
		t.Skip("无本地样本")
	}
	setting := func(key string, def float64) float64 {
		s := os.Getenv("CHROMARELIEF_" + key)
		if s == "" {
			return def
		}
		v, err := strconv.ParseFloat(s, 64)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	o := printStyle{Depth: int(setting("DEPTH", 5)), Long: setting("LONG", 234), Grain: setting("PITCH", .104), Merge: setting("MERGE", 1)}
	o.RemoveBlush = os.Getenv("CHROMARELIEF_NO_BLUSH") == "1"
	o.EvenSkin = os.Getenv("CHROMARELIEF_EVEN_SKIN") == "1"
	o.CleanHair = os.Getenv("CHROMARELIEF_CLEAN_HAIR") == "1"
	o.BoostBlueGreen = os.Getenv("CHROMARELIEF_BOOST_BLUE_GREEN") == "1"
	o.ColorStrategy = os.Getenv("CHROMARELIEF_COLOR_STRATEGY")
	for i, f := range officialSet[:5] {
		name := "palette-" + f.ID + ".zip"
		b, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		in, err := readArchive(name, b)
		if err != nil || len(in.Profiles) != 1 {
			t.Fatal(name, in, err)
		}
		o.Profiles[i] = &in.Profiles[0]
		t.Log(f.Name, o.Profiles[i].Height)
	}
	for k := 1; k <= 2; k++ {
		path := os.Getenv(fmt.Sprintf("CHROMARELIEF_IMAGE%d", k))
		if path == "" {
			continue
		}
		file, err := os.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		im, err := png.Decode(file)
		file.Close()
		if err != nil {
			t.Fatal(err)
		}
		o.Layout = k
		p, err := artwork(context.Background(), im, o)
		if err != nil {
			t.Fatal(err)
		}
		stem := filepath.Join(dir, fmt.Sprintf("%s%d", os.Getenv("CHROMARELIEF_LABEL"), k))
		out := func(name string, im image.Image) {
			f, e := os.Create(stem + name + ".png")
			if e != nil {
				t.Fatal(e)
			}
			if e = png.Encode(f, im); e != nil {
				t.Fatal(e)
			}
			f.Close()
		}
		out("-map", mapPicture(p))
		out("-proof", reliefProof(p, 1950))
		p.art.lit = reliefProof(p, 900)
		a := p.art
		ids := make([]byte, len(a.col))
		for i, n := range a.col {
			ids[i] = byte(n)
		}
		if e := os.WriteFile(stem+"-ids.raw", ids, 0644); e != nil {
			t.Fatal(e)
		}
		hist := make([]int, len(a.inks))
		for _, u := range a.col {
			hist[u]++
		}
		var result []string
		for i, count := range hist {
			if count > 0 {
				m := a.inks[i]
				result = append(result, fmt.Sprintf("%d %s #%06X %d %.3f", i, m.colors, m.rgb, m.zone, float64(count)*100/float64(len(a.col))))
			}
		}
		t.Log(p.W, p.H, a.stats)
		if os.Getenv("CHROMARELIEF_MAP") == "" {
			f, e := os.Create(stem + ".3mf")
			if e != nil {
				t.Fatal(e)
			}
			e = p.make3MF(context.Background(), f)
			f.Close()
			if e != nil {
				t.Fatal(e)
			}
			t.Log("导出完成", stem, a.stats)
		}
		info, _ := json.MarshalIndent(map[string]any{"stats": a.stats, "recipes": result}, "", "  ")
		if err := os.WriteFile(stem+".json", info, 0644); err != nil {
			t.Fatal(err)
		}
	}
}
