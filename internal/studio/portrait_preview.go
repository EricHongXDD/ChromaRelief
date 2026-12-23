package studio

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
)

type portraitPerson struct {
	X, Y, W, H float64
	Photo      bool
}
type portraitPreview struct {
	Faces   []portraitPerson
	Mask    []byte
	Limited bool
	Hair    bool
	Warning string
	Key     string
}

// 用实际求解网格生成预览凭据。切片导出重算时若组件、图片或分色结果产生变化，须先刷新预览。
func portraitKey(p PrintPlan) string {
	h := sha256.New()
	fmt.Fprintf(h, "%d/%d/%g/%d/%d/%v/", p.W, p.H, p.Long, p.Base, p.Layers, p.Steps)
	for _, ink := range p.art.inks {
		fmt.Fprintln(h, ink.colors, ink.rgb, ink.zone)
	}
	row := make([]byte, p.W)
	for i, k := range p.art.col {
		row[i%p.W] = byte(k)
		if i%p.W == p.W-1 {
			h.Write(row[:p.W])
		}
	}
	return fmt.Sprintf("%x", h.Sum(nil))
}

func portraitView(p PrintPlan) (*portraitPreview, error) {
	m := p.art.portrait
	if m == nil {
		return nil, nil
	}
	v, e := m.view()
	if e == nil {
		v.Key = portraitKey(p)
	}
	return v, e
}

func (m *portraitMap) view() (*portraitPreview, error) {
	v := &portraitPreview{Limited: m.limited, Warning: m.warning}
	if len(m.people) == 0 {
		return v, nil
	}
	for _, r := range m.people {
		v.Faces = append(v.Faces, portraitPerson{r.x / float64(m.w), r.y / float64(m.h), r.w / float64(m.w), r.h / float64(m.h), r.photo})
	}
	factor := min(1., 1440/float64(max(m.w, m.h)))
	w, h := max(1, int(math.Round(float64(m.w)*factor))), max(1, int(math.Round(float64(m.h)*factor)))
	// 与界面图例共用颜色。阴影表示未处理位置，皮肤、头发、五官分别着色。
	palette := color.Palette{
		color.NRGBA{7, 17, 36, 138}, color.NRGBA{255, 138, 54, 153},
		color.NRGBA{10, 177, 230, 147}, color.NRGBA{178, 80, 250, 148},
	}
	mask := image.NewPaletted(image.Rect(0, 0, w, h), palette)
	for i := range mask.Pix {
		x, y := (2*(i%w)+1)*m.w/(2*w), (2*(i/w)+1)*m.h/(2*h)
		code := m.labels[y*m.w+x]
		if code == 0 || m.excluded&(1<<((code>>3)-1)) != 0 {
			continue
		}
		switch code & roleBits {
		case faceSkin, faceCheek:
			mask.Pix[i] = 1
		case headHair:
			mask.Pix[i] = 2
			v.Hair = true
		case faceEyes, faceLips, protectedFeature, faceMark:
			mask.Pix[i] = 3
		}
	}
	var data bytes.Buffer
	if err := png.Encode(&data, mask); err != nil {
		return nil, err
	}
	v.Mask = data.Bytes()
	return v, nil
}
