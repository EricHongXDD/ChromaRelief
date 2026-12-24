package studio

import (
	"bytes"
	"context"
	"encoding/json"
	"image/color"
	"image/png"
	"slices"
	"testing"
)

func TestBoostPreset(t *testing.T) {
	o := testStyle()
	o.Layout, o.Depth = 2, 10
	b := swatchBook{steps: append(repeatStep(20, 6), repeatStep(8, 10)...)}
	const w, h = 295, 425
	p := painter{w: w, h: h, mm: .2, colors: make([]int, w*h), inks: []finish{{}}}
	ids := p.hairInks(o, b, hairStyle{shades: "YCYCW MMCK"})
	gold := len(p.inks)
	p.inks = append(p.inks, finish{colors: "WWYMKWWWWWWWWWWWGG", zone: 3})
	src := make([]uint32, w*h)
	hints := make([]hint, len(src))
	for i := range src {
		p.colors[i] = ids[0]
		src[i] = 0x78c496
		if i/w >= h/2 {
			p.colors[i] = ids[1]
			src[i] = 0x2860c3
		}
	}
	hair, robe := 50*w+150, 350*w+250
	hints[hair+1] = eye
	p.colors[robe+1] = gold
	before := slices.Clone(p.colors)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := p.boostBlueGreen(ctx, src, hints, nil, b, o); err != context.Canceled || !slices.Equal(before, p.colors) {
		t.Fatal("取消后更改了配方")
	}
	if err := p.boostBlueGreen(context.Background(), src, hints, nil, b, o); err != nil {
		t.Fatal(err)
	}
	for i, seq := range map[int]string{hair: boostBase + "WWWYCW", robe: boostBase + "WCCMCK"} {
		ink := p.inks[p.colors[i]]
		if ink.colors != seq || ink.zone != 1 || ink.rgb != o.reflectance(b.steps, seq) {
			t.Fatalf("位置 %d 的增彩配方不正确 %v", i, ink)
		}
	}
	for _, i := range []int{hair + 1, robe + 1, 0, 350 * w, 245*w + 208} {
		if p.colors[i] != before[i] {
			t.Fatal("改动了五官、金饰或分区外的配方", i)
		}
	}
}

func TestBoostBands(t *testing.T) {
	p := painter{w: 30, h: 30, colors: make([]int, 900)}
	mask := make([]bool, 900)
	var points []int
	for i := range mask {
		x, y := i%30, i/30
		if x >= 4 && x <= 16 && y >= 4 && y <= 16 || x >= 22 && x <= 26 && y >= 22 && y <= 26 {
			points = append(points, i)
			mask[i] = i != 310
		}
	}
	p.fillToneBands(points, mask, 2, 45, 3)
	if p.colors[310] != 3 || p.colors[24*30+24] != 0 || p.colors[0] != 0 {
		t.Fatal("高光未补齐或生成了孤点")
	}
}

func TestCoolPatchGuards(t *testing.T) {
	p := painter{inks: []finish{{lab: Vec{55, 1, -15}}, {lab: Vec{56, 2, -30}}, {lab: Vec{73, 1, -36}}}}
	for _, tc := range []struct {
		target Vec
		want   int
	}{
		{Vec{56, 2, -36}, 1}, {Vec{56, 2, -15}, 0}, {Vec{56, 20, 36}, 0}, {Vec{73, 1, -36}, 1},
	} {
		if got := p.coolInk(0, tc.target, []int{1, 2}); got != tc.want {
			t.Fatalf("彩度与明度约束异常 %v %d", tc, got)
		}
	}
}

func TestBoostReference(t *testing.T) {
	img := flatSwatch(2, 2, color.NRGBA{0, 1, 2, 255})
	img.SetRGBA(0, 0, color.RGBA{1, 2, 3, 255})
	dst := make([]uint32, 1)
	sampleBoostReference(dst, img)
	if dst[0] != 0x010203 {
		t.Fatalf("两次取样应分别舍入，得到 %06x", dst[0])
	}
}

func TestBoostFiveLayerUnchanged(t *testing.T) {
	o := testStyle()
	o.Depth = 5
	img := flatSwatch(100, 120, color.NRGBA{30, 110, 190, 255})
	a, err := artwork(context.Background(), img, o)
	if err != nil {
		t.Fatal(err)
	}
	o.BoostBlueGreen = true
	b, err := artwork(context.Background(), img, o)
	if err != nil {
		t.Fatal(err)
	}
	if portraitKey(a) != portraitKey(b) {
		t.Fatal("五层不应使用十层增彩配方")
	}
}

func TestBoostPreviewAndExport(t *testing.T) {
	o := testStyle()
	o.Layout, o.Depth, o.BoostBlueGreen = 2, 10, true
	var imageData, out bytes.Buffer
	if err := png.Encode(&imageData, flatSwatch(312, 450, color.NRGBA{45, 95, 175, 255})); err != nil {
		t.Fatal(err)
	}
	settings := func() []byte {
		data, err := json.Marshal(o)
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	ctx := context.Background()
	v, err := Preview(ctx, imageData.Bytes(), settings())
	if err != nil {
		t.Fatal(err)
	}
	// 纯蓝测试图没有金色凸起，只检查十个混色薄层。
	if v.Key == "" || len(v.Steps) < 16 || !slices.Equal(v.Steps[6:16], repeatStep(8, 10)) {
		t.Fatal("增彩预览缺失或分段层高异常", v.Steps)
	}
	o.PreviewKey = v.Key
	if err := WritePlate(ctx, &out, imageData.Bytes(), settings()); err != nil || out.Len() == 0 {
		t.Fatal("预览与导出不一致", err)
	}
	o.BoostBlueGreen = false
	if err := WritePlate(ctx, &out, imageData.Bytes(), settings()); err == nil {
		t.Fatal("错误接受了过期的增彩预览")
	}
}
