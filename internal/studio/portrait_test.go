package studio

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/png"
	"math"
	"slices"
	"testing"
)

// 用人工张量固定检测框和分割结果，在没有本机推理库与外部样本时也能验证整套逻辑。
func stubPortrait(t *testing.T, faces []faceBox, fail error) *int {
	t.Helper()
	old := inferPortrait
	t.Cleanup(func() { inferPortrait = old })
	calls := 0
	inferPortrait = func(m *portraitModel, src []float32) ([][]float32, error) {
		calls++
		if fail != nil {
			return nil, fail
		}
		if len(src) != m.input.size() {
			t.Fatal("输入张量尺寸错误")
		}
		switch m {
		case illustrationDetector:
			n := len(faces)
			z := make([]float32, n*5)
			for j, f := range faces {
				for k, v := range []float64{f.x, f.y, f.w, f.h, f.score} {
					z[j+k*n] = float32(v)
				}
			}
			return [][]float32{z}, nil
		case photoDetector:
			return make([][]float32, 12), nil
		case illustrationParser:
			const side = illustrationSide
			const n = side * side
			a := make([]float32, 7*n)
			for i := 0; i < n; i++ {
				x, y := float64(i%side)/side, float64(i/side)/side
				j := 0
				switch {
				case x > .24 && x < .76 && y > .19 && y < .45:
					j = 1
				case x > .37 && x < .63 && y > .49 && y < .54 && math.Abs(x-.5) > .05:
					j = 2
				case x > .46 && x < .54 && y > .64 && y < .66:
					j = 3
				case x > .32 && x < .68 && y >= .45 && y < .74:
					j = 4
				}
				a[j*n+i] = 1
			}
			return [][]float32{a}, nil
		}
		t.Fatalf("意外模型 %s", m.path)
		return nil, nil
	}
	return &calls
}
func TestPortraitDetectionControls(t *testing.T) {
	// 画布上方留白 160 格，右边的人脸置信度更高。人像编号仍按位置排序。
	boxes := []faceBox{{x: 160, y: 320, w: 100, h: 100, score: .88}, {x: 465, y: 320, w: 110, h: 95, score: .96}, {x: 158, y: 321, w: 100, h: 100, score: .8}, {x: 17, y: 13, w: 18, h: 18, score: .93}}
	calls := stubPortrait(t, boxes, nil)
	const w, h = 320, 160
	src := make([]uint32, w*h)
	for i := range src {
		src[i] = 0xffdbd5
		if i%w >= w/2 {
			src[i] = 0x936143
		}
		if i/w < 65 {
			src[i] = 0x304d82
		}
	}
	m, e := findPortraits(context.Background(), src, w, h)
	if e != nil || len(m.people) != 2 || m.people[0].x != 80 || m.people[1].x != 232.5 {
		t.Fatal("去重或坐标变换出错", e, m.people)
	}
	if m.people[0].skin[0]-m.people[1].skin[0] < 20 {
		t.Fatal("两个人的肤色参照相互污染")
	}
	for j, r := range m.people {
		if r.ladder() != "blue" {
			t.Fatalf("发色未识别 %v", r.hair)
		}
		for _, role := range []byte{faceSkin, headHair, faceEyes, faceLips} {
			if !slices.Contains(m.labels, byte(j+1)<<3|role) {
				t.Fatal("缺少分区", j, role)
			}
		}
	}
	m.excluded = 1
	view, e := m.view()
	if e != nil || len(view.Faces) != 2 || !view.Hair || view.Faces[0].X != .25 {
		t.Fatal("无效预览", e)
	}
	mask, e := png.Decode(bytes.NewReader(view.Mask))
	if e != nil || mask.Bounds() != image.Rect(0, 0, w, h) {
		t.Fatal("识别图层未对齐", e)
	}
	if mask.At(80, 80) != mask.At(0, 0) || mask.At(232, 80) == mask.At(0, 0) {
		t.Fatal("禁用人物仍被显示")
	}
	count := *calls
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := findPortraits(ctx, src, w, h); !errors.Is(err, context.Canceled) || *calls != count {
		t.Fatal("取消后继续推理")
	}
}

func TestPortraitLimitAndFeatures(t *testing.T) {
	var boxes []faceBox
	for y := 0; y < 5; y++ {
		for x := 0; x < 5; x++ {
			boxes = append(boxes, faceBox{x: float64(64 + 128*x), y: float64(64 + 128*y), w: 84, h: 84, score: .91})
		}
	}
	stubPortrait(t, boxes, nil)
	m, e := findPortraits(context.Background(), make([]uint32, 640*640), 640, 640)
	if e != nil || !m.limited || len(m.people) != maxPortraits {
		t.Fatal("超出人物上限", e, len(m.people))
	}
	b := faceBox{photo: true, w: 100, h: 120, points: [5][2]float64{{16, 28}, {57, 33}, {40, 56}, {21, 72}, {47, 78}}}
	if !b.photoFeature(17, 29) || !b.photoFeature(34, 75) || b.photoFeature(90, 40) {
		t.Fatal("未按人脸角度保护五官")
	}
	r := portraitRegion{skin: Vec{82, 9, 15}}
	if r.skinPart(.28, .05, Vec{79, 17, 14}) != faceCheek || r.skinPart(.1, .1, Vec{80, 8, 14}) != faceSkin || r.skinPart(.26, -.1, Vec{24, 10, 4}) != protectedFeature {
		t.Fatal("红晕或暗线分类错误")
	}
}

func TestPortraitFallback(t *testing.T) {
	for _, failure := range []error{nil, errors.New("未找到组件")} {
		t.Run(map[bool]string{true: "组件丢失", false: "无人脸"}[failure != nil], func(t *testing.T) {
			calls := stubPortrait(t, nil, failure)
			o := testStyle()
			o.Depth = 5
			im := flatSwatch(150, 120, color.NRGBA{68, 92, 125, 255})
			a, e := artwork(context.Background(), im, o)
			if e != nil || a.art.portrait != nil || *calls != 0 {
				t.Fatal("未启用时仍加载模型", e)
			}
			o.EvenSkin = true
			o.CleanHair = true
			b, e := artwork(context.Background(), im, o)
			if e != nil || b.art.portrait == nil || *calls == 0 {
				t.Fatal("未正常回退", e)
			}
			v, e := portraitView(b)
			if e != nil || v.Key == "" || len(v.Faces) != 0 || len(v.Mask) != 0 || (failure == nil) != (v.Warning == "") {
				t.Fatal("回退状态错误", e, v)
			}
			if portraitKey(a) != v.Key || !bytes.Equal(a.Preview, b.Preview) {
				t.Fatal("回退后改变了分色")
			}
			b.art.col[0]++
			if portraitKey(b) == v.Key {
				t.Fatal("未检测到预览过期")
			}
			o.Layout = 1
			if o.usePortraits() {
				t.Fatal("专用模板调用了人像模型")
			}
			o.Layout = 3
			if !o.usePortraits() {
				t.Fatal("通用红金未开启检测")
			}
		})
	}
}

// 整条通用分色链路按每个人的实际区域决定是否回写，不能全图替换相同颜色。
func TestPortraitVectorSwitches(t *testing.T) {
	boxes := []faceBox{{x: 160, y: 320, w: 124, h: 124, score: .92}, {x: 480, y: 320, w: 124, h: 124, score: .95}}
	stubPortrait(t, boxes, nil)
	im := flatSwatch(640, 320, color.NRGBA{243, 218, 201, 255})
	for y := 0; y < 320; y++ {
		for x := 0; x < 640; x++ {
			u := x % 320
			switch {
			case y < 128:
				im.SetRGBA(x, y, color.RGBA{249, 189, 29, 255})
			case y > 152 && y < 179 && u > 184 && u < 212:
				im.SetRGBA(x, y, color.RGBA{239, 161, 139, 255})
			case y > 140 && y < 147 && u > 110 && u < 138:
				im.SetRGBA(x, y, color.RGBA{33, 42, 83, 255})
			}
		}
	}
	for _, depth := range []int{5, 10} {
		o := testStyle()
		o.Depth = depth
		o.Grain = .2
		gen := func(s printStyle) PrintPlan {
			p, e := artwork(context.Background(), im, s)
			if e != nil {
				t.Fatal(e)
			}
			return p
		}
		base := gen(o)
		o.EvenSkin = true
		o.CleanHair = true
		o.Excluded = 1
		p := gen(o)
		m := p.art.portrait
		if len(m.people) != 2 {
			t.Fatal("缺少人物", len(m.people))
		}
		changed := 0
		for i, ink := range p.art.col {
			if p.art.inks[ink].colors == base.art.inks[base.art.col[i]].colors {
				continue
			}
			changed++
			if m.labels[i]>>3 != 2 || m.labels[i]&roleBits == protectedFeature || i%p.W < p.W/2 {
				t.Fatal("改动影响到了非目标区", i, m.labels[i])
			}
		}
		if changed == 0 {
			t.Fatal("没有处理启用的人物")
		}
		o.Excluded = 3
		if portraitKey(gen(o)) != portraitKey(base) {
			t.Fatal("全部关闭没有复现原配方")
		}
		for _, skin := range []bool{true, false} {
			o.Excluded = 0
			o.CleanHair = !skin
			o.EvenSkin = skin
			out := gen(o)
			diff := 0
			for i, v := range out.art.col {
				if out.art.inks[v].colors == base.art.inks[base.art.col[i]].colors {
					continue
				}
				role := out.art.portrait.labels[i] & roleBits
				if role == 0 || role == protectedFeature || skin == (role == headHair) {
					t.Fatal("两个开关串色", role, skin)
				}
				diff++
			}
			if diff == 0 {
				t.Fatal("单独打开时未生效", skin)
			}
		}
	}
}

// 暗芯必须确实存在，且远离鼻尖、眼线、装饰和其他人。不能把小红晕放大成痣。
func TestPortraitMarkBoundaries(t *testing.T) {
	const n = 100
	const skin, ink, blush = 0xffdfd3, 0x431420, 0xf8b4aa
	for _, tc := range []struct {
		name        string
		x           int
		col         uint32
		next        byte
		photo, want bool
	}{
		{"插画暗芯", 75, ink, 8 | faceCheek, false, true},
		{"鼻尖阴影", 50, ink, 8 | faceCheek, false, false},
		{"脸颊红晕", 75, blush, 8 | faceSkin, false, false},
		{"眼线边缘", 75, ink, 8 | faceEyes, false, false},
		{"另一人物", 75, ink, 16 | faceSkin, false, false},
		{"照片", 75, ink, 8 | faceCheek, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := portraitMap{w: n, h: n, labels: make([]byte, n*n), people: []portraitRegion{{faceBox: faceBox{x: 50, y: 50, w: 80, h: 80, photo: tc.photo}, skin: lab(skin), bounds: image.Rect(0, 0, n, n)}}}
			src := make([]uint32, n*n)
			p := painter{w: n, h: n, mm: .16, colors: make([]int, n*n), inks: []finish{{}, {zone: 1, lab: lab(skin)}, {zone: 1, lab: lab(ink)}}}
			for i := range m.labels {
				m.labels[i], src[i], p.colors[i] = 8|faceSkin, skin, 1
			}
			k := n*58 + tc.x
			for _, i := range []int{k, k + 1, k + n, k + n + 1} {
				m.labels[i], src[i] = 8|protectedFeature, tc.col
			}
			m.labels[k-1] = tc.next
			p.retainMarks(&m, 0, src, swatchBook{paint: []int{1, 2}})
			count := 0
			for i, v := range p.colors {
				if v == 2 {
					if m.labels[i] != 8|faceMark || math.Hypot(float64(i%n-tc.x)-.5, float64(i/n-58)-.5) > .34/p.mm {
						t.Fatalf("扩大到了不相关的区域 %d", i)
					}
					count++
				}
			}
			if tc.want && count <= 4 || !tc.want && count != 0 {
				t.Fatal("暗芯覆盖格数异常", count)
			}
		})
	}
}

// 边沿被切下来的小色块只允许向同一人物的有效改动区域靠拢。
func TestPortraitSeamOwnership(t *testing.T) {
	const n = 13
	const k = n*6 + 6
	for _, item := range []struct {
		code     byte
		excluded uint32
		merge    bool
	}{
		{0, 0, true}, {8 | faceSkin, 0, true}, {8 | faceSkin, 1, false}, {16 | faceSkin, 0, false},
		{8 | faceMark, 0, false}, {8 | faceEyes, 0, false}, {8 | headHair, 0, false},
	} {
		m := portraitMap{w: n, h: n, labels: make([]byte, n*n), people: make([]portraitRegion, 2)}
		before := make([]byte, n*n)
		p := painter{w: n, h: n, mm: .16, colors: make([]int, n*n), inks: []finish{{}, {zone: 1}, {zone: 1}}}
		for i := range before {
			p.colors[i], before[i] = 2, 2
		}
		before[k], before[k-1] = 1, 1
		p.colors[k] = 1
		m.labels[k-1], m.labels[k] = 8|faceSkin, item.code
		p.mendPortraitEdges(&m, before, make([]uint32, n*n), printStyle{Merge: 3, EvenSkin: true, Excluded: item.excluded})
		if (p.colors[k] == 2) != item.merge || item.merge && m.labels[k] != 8|faceSkin {
			t.Fatal("错误的边沿归属", item)
		}
	}
}

// 仅通用人像产生实际改色后才调整分辨率，关闭时保留原设置。
func TestPortraitSliceSettings(t *testing.T) {
	for _, n := range []int{5, 10} {
		for _, active := range []bool{false, true} {
			p := PrintPlan{W: 400, H: 620, Long: 80, Layers: n}
			a := engraving{order: paletteOrder, materials: officialSet, portrait: &portraitMap{changed: active}}
			params := map[string]any{"different_settings_to_system": []string{""}}
			a.configure(p, params)
			res := "0.01"
			if active && n == 10 {
				res = "0.005"
			}
			if params["resolution"] != res || (params["wall_transition_angle"] == "20") != active {
				t.Fatalf("叠色层数 %d，是否启用 %t，分辨率 %v，过渡角 %v", n, active, params["resolution"], params["wall_transition_angle"])
			}
		}
	}
}

func TestPreviewKeyGuardsPhysicalSettings(t *testing.T) {
	p := PrintPlan{W: 1, H: 1, Long: 100, Steps: []int{8}, art: &engraving{
		inks: []finish{{colors: "W", rgb: 0xfefefe}}, col: []int{0},
	}}
	key := portraitKey(p)
	p.Long = 100.01
	if portraitKey(p) == key {
		t.Fatal("长边修改后不能继续使用旧预览")
	}
	p.Long = 100
	p.Steps[0] = 20
	if portraitKey(p) == key {
		t.Fatal("分段层高变化未被识别")
	}
	p.Steps[0] = 8
	p.art.inks[0].rgb = 0xfffaff
	if portraitKey(p) == key {
		t.Fatal("预测颜色变更未被识别")
	}
}
