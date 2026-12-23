package studio

import (
	"bufio"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// 可选的 Bambu Studio 试切复核。仅分析本工具生成的竖图、绝对坐标及相对挤出形式。
// 消耗量与时间使用切片器的报告；光学复核从挤出线重建每层覆盖，不能代替实体试打。
type layerAudit struct {
	Z              float64
	Area, AboveGap float64
	Inks           string
	Changes        int
	Mass           [6]float64
	Groups         int
	Detached       int
	Thin           int
}
type pathAudit struct {
	Time                         string
	Layers                       []layerAudit
	Bounds, Model, Tower, Motion [4]float64
	Changes, Extrusions          int
	Mass                         [6]float64
}

func (a *pathAudit) bounds(b *[4]float64, x, y, r float64) {
	b[0] = min(b[0], x-r)
	b[1] = min(b[1], y-r)
	b[2] = max(b[2], x+r)
	b[3] = max(b[3], y+r)
}
func TestPathAudit(t *testing.T) {
	stem := os.Getenv("CHROMARELIEF_AUDIT")
	if stem == "" {
		t.Skip("未指定本地试切数据")
	}
	blob, err := os.ReadFile(filepath.Join(stem, "result.json"))
	if err != nil {
		t.Fatal(err)
	}
	var job struct {
		Code   int `json:"return_code"`
		Plates []struct {
			Warning string `json:"warning_message"`
			Objects []struct {
				Box struct{ X, Y, Width, Depth, Height float64 } `json:"bbox"`
			} `json:"objects"`
		} `json:"sliced_plates"`
	}
	if json.Unmarshal(blob, &job) != nil || job.Code != 0 || len(job.Plates) != 1 || len(job.Plates[0].Objects) != 1 {
		t.Fatal("未获得单盘试切数据")
	}
	if job.Plates[0].Warning != "" {
		t.Errorf("切片警告 %v", job.Plates[0].Warning)
	}
	box := job.Plates[0].Objects[0].Box
	var opt printStyle
	for i, ink := range officialSet[:5] {
		file := "palette-" + ink.ID + ".zip"
		raw, e := os.ReadFile(filepath.Join(filepath.Dir(stem), file))
		if e != nil {
			t.Fatal(e)
		}
		imp, e := readArchive(file, raw)
		if e != nil || len(imp.Profiles) != 1 {
			t.Fatal(file, e)
		}
		opt.Profiles[i] = &imp.Profiles[0]
	}
	// 第二次可选用 0.05 mm 网格复验细小接触，独立输出报告，不覆盖标准回放图。
	fine := os.Getenv("CHROMARELIEF_FINE") != ""
	// 细网格可另存光学图，便于区分走线缺口和采样位置导致的孤点。
	colorPass := !fine || os.Getenv("CHROMARELIEF_FINE_COLOR") == "1"
	res := 10.
	if fine {
		res = 20
	}
	w, h := int(math.Round(box.Depth*res)), int(math.Round(box.Width*res))
	if w < 1 || h < 1 || w*h > 18000000 {
		t.Fatal(box)
	}
	reader, err := os.Open(filepath.Join(stem, "plate_1.gcode"))
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	file := bufio.NewScanner(reader)
	file.Buffer(make([]byte, 65536), 4<<20)
	var audit pathAudit
	for _, b := range []*[4]float64{&audit.Bounds, &audit.Tower, &audit.Model, &audit.Motion} {
		*b = [4]float64{1e4, 1e4, -1e4, -1e4}
	}
	var current, prev []byte
	n := w * h
	size := 0
	if colorPass {
		size = n
	}
	if fine {
		stem += "-fine"
	}
	rgb := make([][3]float32, size)
	metal := make([]byte, size)
	heights := make([]byte, size)
	for i := range rgb {
		for j, v := range opt.Profiles[4].E {
			rgb[i][j] = float32(v)
		}
	}
	var x, y, z, dy, linewidth float64
	var layer *layerAudit
	ink := 4
	var sparse int
	feature := ""
	finishLayer := func() {
		if current == nil {
			return
		}
		var coat [5]Coat
		for i, pr := range opt.Profiles {
			coat[i].E = pr.E
			for j, k := range pr.K {
				coat[i].A[j] = math.Exp(-k * dy)
			}
		}
		var total, missing int
		var used [6]bool
		for k, m := range current {
			if m == 0 {
				continue
			}
			total++
			used[m-1] = true
			if prev != nil && prev[k] == 0 {
				missing++
			}
			if !colorPass {
				continue
			}
			heights[k] = byte(math.Round(z * 50))
			if m == 6 {
				metal[k] = 1
				continue
			}
			metal[k] = 0
			d := coat[m-1]
			for j, v := range d.E {
				rgb[k][j] = float32(v + (float64(rgb[k][j])-v)*d.A[j])
			}
		}
		for i, v := range used {
			if v {
				layer.Inks += string(paletteOrder[i])
			}
		}
		if prev != nil {
			groups, gaps, thin := contactReport(w, prev, current, func(points []int32, support int, ink byte) {
				var sx, sy int64
				for _, v := range points {
					sx += int64(int(v) % w)
					sy += int64(int(v) / w)
				}
				x, y := float64(sx)/float64(len(points))+.5, float64(sy)/float64(len(points))+.5
				t.Logf("走线复核 %d %c %.4f %.4f %d/%d", len(audit.Layers), paletteOrder[ink-1], x/float64(w), y/float64(h), support, len(points))
			})
			layer.Groups = groups
			layer.Detached = len(gaps)
			layer.Thin = thin
			for _, g := range gaps {
				t.Errorf("第 %d 层材料 %c 在 (%.2f, %.2f) mm 处有 %.2f mm² 的色块与前层走线无重叠", len(audit.Layers), paletteOrder[g.ink-1], float64(g.seed%w)/res, float64(g.seed/w)/res, float64(g.area)/(res*res))
			}
		}
		layer.Area = float64(total) / (res * res)
		layer.AboveGap = float64(missing) / (res * res)
		if os.Getenv("CHROMARELIEF_LAYERS") != "" {
			img := image.NewPaletted(image.Rect(0, 0, w, h), color.Palette{color.RGBA{55, 55, 55, 255}, color.RGBA{0, 160, 205, 255}, color.RGBA{224, 0, 125, 255}, color.RGBA{255, 221, 0, 255}, color.RGBA{0, 0, 0, 255}, color.RGBA{255, 255, 255, 255}, color.RGBA{244, 169, 37, 255}})
			copy(img.Pix, current)
			f, e := os.Create(fmt.Sprintf("%s-layer%02d.png", stem, len(audit.Layers)))
			if e != nil {
				t.Fatal(e)
			}
			e = png.Encode(f, img)
			f.Close()
			if e != nil {
				t.Fatal(e)
			}
		}
		prev = current
	}
	// 长斜线逐扫描行绘制胶囊形铺料区，避免按整个包围盒逐点枚举。
	capsule := func(x0, y0, x1, y1, r float64) {
		if y0 > y1 {
			x0, x1 = x1, x0
			y0, y1 = y1, y0
		}
		dX, dY := x1-x0, y1-y0
		d2 := dX*dX + dY*dY
		if d2 == 0 {
			return
		}
		for row := max(0, int(y0-r)); row <= min(h-1, int(y1+r)); row++ {
			fy := float64(row) + .5 - y0
			lo, hi := 0., 1.
			if dY > 1e-8 {
				lo = max(0., (fy-r)/dY)
				hi = min(1., (fy+r)/dY)
			}
			if dX < 0 {
				lo, hi = hi, lo
			}
			for col := max(0, int(x0+lo*dX-r)); col <= min(w-1, int(x0+hi*dX+r)); col++ {
				fx := float64(col) + .5 - x0
				u := min(1., max(0., (fx*dX+fy*dY)/d2))
				dx, dy := fx-u*dX, fy-u*dY
				if dx*dx+dy*dy <= r*r {
					current[row*w+col] = byte(ink + 1)
				}
			}
		}
	}
	parse := func(s string) float64 {
		v, e := strconv.ParseFloat(strings.TrimSpace(s), 64)
		if e != nil {
			t.Fatal(e)
		}
		return v
	}
	for file.Scan() {
		s := file.Text()
		// 自定义起止代码中的装卸料、回零与清洁动作不属于盘上挤出。
		if current != nil && strings.HasPrefix(s, "; FEATURE: Custom") {
			break
		}
		if strings.HasPrefix(s, "T") && len(s) > 1 && s[1] >= '0' && s[1] <= '9' {
			slot := int(parse(strings.Fields(s)[0][1:]))
			if slot >= 0 && slot < len(paletteOrder) {
				ink = slot
			} else if current != nil {
				t.Fatal("无效的换头编号", slot)
			}
			continue
		}
		if current == nil && !strings.HasPrefix(s, "; Z_HEIGHT:") && !strings.HasPrefix(s, "; model printing time:") {
			continue
		}
		switch {
		case strings.HasPrefix(s, "; model printing time:"):
			audit.Time = s
		case strings.HasPrefix(s, "; Z_HEIGHT:"):
			finishLayer()
			next := parse(s[len("; Z_HEIGHT:"):])
			dy = next - z
			z = next
			current = make([]byte, n)
			audit.Layers = append(audit.Layers, layerAudit{Z: z})
			layer = &audit.Layers[len(audit.Layers)-1]
		case strings.HasPrefix(s, "; LINE_WIDTH:"):
			linewidth = parse(s[len("; LINE_WIDTH:"):])
		case strings.HasPrefix(s, "; FEATURE: "):
			feature = strings.TrimSpace(s[len("; FEATURE: "):])
			if feature == "Sparse infill" {
				sparse++
			}
		case strings.HasPrefix(s, "M1020 S"):
			ink = int(parse(strings.Fields(s)[1][1:]))
			if ink > 5 || ink < 0 {
				t.Fatal("耗材槽越界")
			}
		case strings.HasPrefix(s, "; toolchange #"):
			layer.Changes++
			audit.Changes++
		case strings.HasPrefix(s, "G3 Z") && !strings.Contains(s, " X") && !strings.Contains(s, " Y") && !strings.Contains(s, " E"):
			// P3C 的整圆跳 Z 动作没有挤出，起止 XY 相同。
			continue
		case strings.HasPrefix(s, "G2 ") || strings.HasPrefix(s, "G3 ") || strings.HasPrefix(s, "G91"):
			t.Fatal("需使用直线绝对坐标输出")
		case strings.HasPrefix(s, "G1 ") || strings.HasPrefix(s, "G0 "):
			ox, oy := x, y
			e := 0.
			for _, f := range strings.Fields(s)[1:] {
				if f[0] == ';' {
					break
				}
				switch f[0] {
				case 'X':
					x = parse(f[1:])
				case 'Y':
					y = parse(f[1:])
				case 'E':
					e = parse(f[1:])
				}
			}
			if current == nil || ox == x && oy == y {
				continue
			}
			audit.bounds(&audit.Motion, x, y, 0)
			if e <= 0 {
				continue
			}
			audit.Extrusions++
			lenMM := math.Hypot(x-ox, y-oy)
			width := e*math.Pi*.875*.875/(lenMM*dy) + dy*(1-math.Pi/4)
			if width < .07 || width > 1.12 {
				width = linewidth
			}
			isTower := feature == "Prime tower" || y > box.Y+box.Depth+1
			dest := &audit.Model
			if isTower {
				dest = &audit.Tower
			}
			if feature == "Skirt" {
				dest = &audit.Bounds
			}
			for _, b := range []*[4]float64{dest, &audit.Bounds} {
				audit.bounds(b, x, y, width/2)
				audit.bounds(b, ox, oy, width/2)
			}
			mass := e * math.Pi * .875 * .875 * 1.26 / 1000
			if ink == 5 {
				mass *= 1.27 / 1.26
			}
			layer.Mass[ink] += mass
			audit.Mass[ink] += mass
			if !isTower && feature != "Skirt" {
				capsule((oy-box.Y)*res, (ox-box.X)*res, (y-box.Y)*res, (x-box.X)*res, (width+.006)*.5*res)
			}
		}
	}
	if err = file.Err(); err != nil {
		t.Fatal(err)
	}
	finishLayer()
	t.Log(audit.Time, len(audit.Layers), audit.Changes, "次切换", "稀疏填充", sparse, "模型", audit.Model, "料塔", audit.Tower, "全盘", audit.Bounds, "移动", audit.Motion)
	t.Log("按走线计算的耗材克数", audit.Mass)
	report, _ := json.MarshalIndent(audit, "", "  ")
	if err = os.WriteFile(stem+"-audit.json", report, 0644); err != nil {
		t.Fatal(err)
	}
	if sparse > 0 || len(audit.Layers) == 0 || math.Abs(audit.Layers[len(audit.Layers)-1].Z-box.Height) > .001 {
		t.Error("实心填充或总层高校验失败", box.Height)
	}
	if audit.Bounds[0] < 0 || audit.Bounds[1] < 0 || audit.Bounds[2] > 256 || audit.Bounds[3] > 256 || audit.Tower[1]-audit.Model[3] < 1 {
		t.Error("平台净空不足")
	}
	if !colorPass {
		return
	}
	pic := image.NewNRGBA(image.Rect(0, 0, w, h))
	for i, row := range rgb {
		var s Vec
		for j, v := range row {
			floor := opt.Profiles[3].E[j] * .5
			s[j] = min(1., max(0., (float64(v)-floor)/(opt.Profiles[4].E[j]-floor)))
		}
		col := srgb(s)
		if metal[i] != 0 {
			col = silkRGB
		}
		pic.SetNRGBA(i%w, i/w, color.NRGBA{byte(col >> 16), byte(col >> 8), byte(col), 255})
	}
	out, e := os.Create(stem + "-paths.png")
	if e != nil {
		t.Fatal(e)
	}
	if e = png.Encode(out, pic); e != nil {
		t.Fatal(e)
	}
	out.Close()
	if e = os.WriteFile(stem+"-z.bin", heights, 0644); e != nil {
		t.Fatal(e)
	}
}
