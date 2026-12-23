package studio

import (
	"cmp"
	"context"
	"image"
	"math"
	"slices"
)

type portraitRegion struct {
	faceBox
	bounds image.Rectangle
	skin   Vec
	hair   []Vec
}

type portraitMap struct {
	w, h     int
	people   []portraitRegion
	excluded uint32
	// 高五位为人物编号，低三位为区域。零值和五官保护区都不参与改色。
	labels  []byte
	limited bool
	warning string
	changed bool
}

func findPortraits(ctx context.Context, src []uint32, w, h int) (*portraitMap, error) {
	m := &portraitMap{w: w, h: h}
	boxes, e := detectPortraits(ctx, src, w, h)
	if e != nil {
		return nil, e
	}
	m.limited = len(boxes) > maxPortraits
	boxes = boxes[:min(len(boxes), maxPortraits)]
	slices.SortStableFunc(boxes, func(a, b faceBox) int {
		if a.y != b.y {
			return cmp.Compare(a.y, b.y)
		}
		return cmp.Compare(a.x, b.x)
	})
	if len(boxes) > 0 {
		m.labels = make([]byte, len(src))
	}
	for _, b := range boxes {
		if e = ctx.Err(); e != nil {
			return nil, e
		}
		p, err := parseHead(src, w, h, b)
		if err != nil {
			return nil, err
		}
		if p != nil {
			m.include(src, p)
		}
	}
	for j := range m.people {
		if e := m.extendHair(ctx, src, j); e != nil {
			return nil, e
		}
	}
	return m, ctx.Err()
}

// 每个人独立取肤色的三个通道中位数，眼睛、刘海及其他人物不会参与取样。
// 发色从头顶与两侧发根统计，允许双色发束以及与主体亮度不同的高光。
func (p *parsedHead) references(src []uint32, w int) (Vec, []Vec, bool) {
	var skin [3][256]int
	type group struct {
		sum Vec
		n   int
	}
	var hues [17]group
	var pixels, total int
	for i, kind := range p.role {
		if (kind != faceSkin && kind != headHair) || p.certainty[i] < 192 {
			continue
		}
		x := p.box.Min.X + (2*(i%p.side)+1)*p.box.Dx()/(2*p.side)
		y := p.box.Min.Y + (2*(i/p.side)+1)*p.box.Dy()/(2*p.side)
		u, v := math.Abs((float64(x)+.5-p.x)/p.w), (float64(y)+.5-p.y)/p.h
		c := src[y*w+x]
		if kind == faceSkin {
			if u > .34 || v < -.18 || v > .35 {
				continue
			}
			for k := range skin {
				skin[k][byte(c>>(16-8*k))]++
			}
			pixels++
		} else if u < .59 && v >= -.88 && v < -.14 || u > .40 && u < .70 && math.Abs(v) < .30 {
			q := lab(c)
			if q[0] < 9 {
				continue
			}
			j := 16
			if math.Hypot(q[1], q[2]) > 11 {
				j = int(math.Round(math.Atan2(q[2], q[1])*8/math.Pi)+16) & 15
			}
			for k := range q {
				hues[j].sum[k] += q[k]
			}
			hues[j].n++
			total++
		}
	}
	if pixels < 20 {
		return Vec{}, nil, false
	}
	var rgb uint32
	for _, hist := range skin {
		n := 0
		for i, a := range hist {
			n += a
			if n*2 >= pixels {
				rgb = rgb<<8 | uint32(i)
				break
			}
		}
	}
	var colors []Vec
	slices.SortStableFunc(hues[:], func(a, b group) int { return b.n - a.n })
	for _, row := range hues {
		if row.n < max(20, total/14) || len(colors) >= 5 {
			break
		}
		col := row.sum
		for k := range col {
			col[k] /= float64(row.n)
		}
		colors = append(colors, col)
	}
	return lab(rgb), colors, true
}

func (r portraitRegion) hairColor(q Vec) bool {
	// 发根对色相提供约束。避免把金饰、红色背景和贴在脸旁的手一起改色。
	if len(r.hair) == 0 {
		return false
	}
	c := math.Hypot(q[1], q[2])
	if !r.photo && r.hair[0][0] > 80 && r.hair[0][2] < 4 && q[2] > 5 && q[1] > 4 && math.Abs(q[0]-r.skin[0]) < 16 {
		return false
	}
	if c < 9 {
		return true
	}
	for _, v := range r.hair {
		sat := math.Hypot(v[1], v[2])
		if math.Hypot(q[1]-v[1], q[2]-v[2]) < 14 {
			return true
		}
		if sat > 10 && c < sat*2.2+10 && (q[1]*v[1]+q[2]*v[2]) > .66*c*sat {
			return true
		}
	}
	return false
}

// 去掉与头部脱离的衣饰和其他人的发束。头顶或侧面应有可靠的发根证据。
func (p *parsedHead) connectedHair() {
	used := make([]bool, len(p.role))
	var q []int
	for i, kind := range p.role {
		if used[i] || kind != headHair {
			continue
		}
		q = append(q[:0], i)
		used[i] = true
		seeds := 0
		for j := 0; j < len(q); j++ {
			a := q[j]
			x, y := a%p.side, a/p.side
			u := (float64(p.box.Min.X) + (float64(x)+.5)*float64(p.box.Dx())/float64(p.side) - p.x) / p.w
			v := (float64(p.box.Min.Y) + (float64(y)+.5)*float64(p.box.Dy())/float64(p.side) - p.y) / p.h
			if math.Abs(u) < .67 && v > -.82 && v < .27 && p.certainty[a] >= 210 {
				seeds++
			}
			for _, d := range [4]int{-1, 1, -p.side, p.side} {
				k := a + d
				if k < 0 || k >= len(used) || d == -1 && x == 0 || d == 1 && x == p.side-1 {
					continue
				}
				if !used[k] && p.role[k] == headHair {
					used[k] = true
					q = append(q, k)
				}
			}
		}
		if seeds < 12 {
			for _, j := range q {
				p.role[j] = 0
			}
		}
	}
}

func (b faceBox) photoFeature(x, y float64) bool {
	a, c := b.points[0], b.points[1]
	angle := math.Atan2(c[1]-a[1], c[0]-a[0])
	sn, cs := math.Sincos(angle)
	inside := func(p [2]float64, rx, ry float64) bool {
		dx, dy := x-p[0], y-p[1]
		u, v := (dx*cs+dy*sn)/rx, (dy*cs-dx*sn)/ry
		return u*u+v*v <= 1
	}
	for _, eye := range b.points[:2] {
		if inside(eye, .164*b.w, .099*b.h) {
			return true
		}
	}
	l, r := b.points[3], b.points[4]
	lip := [2]float64{.5 * (l[0] + r[0]), .5 * (l[1] + r[1])}
	return inside(lip, max(.19*b.w, .72*math.Hypot(l[0]-r[0], l[1]-r[1])), .108*b.h)
}

func (r portraitRegion) skinPart(u, v float64, q Vec) byte {
	dl, da, db := q[0]-r.skin[0], q[1]-r.skin[1], q[2]-r.skin[2]
	if !r.photo && math.Abs(u) < .20 && v > .10 && v < .38 && dl < -12 && (da > 10 || dl < -32) {
		return faceLips
	}
	cheek := math.Abs(u) > .12 && math.Abs(u) < .51 && v > -.17 && v < .29
	if cheek && da > 3 && da < 26 && math.Abs(db) < 15 && dl >= -18 && dl < 6 {
		return faceCheek
	}
	// 浅色高光、口腔与眉眼的暗线不属于肤色。照片保留更宽的自然明暗范围。
	light, chroma := 9., 12.
	if r.photo {
		light, chroma = 24, 17
	}
	if math.Abs(dl) > light || math.Hypot(da, db) > chroma || !r.photo && q[0] > 98 && r.skin[0] < 96 {
		return protectedFeature
	}
	return faceSkin
}

func (m *portraitMap) include(src []uint32, p *parsedHead) {
	p.connectedHair()
	skin, hair, ok := p.references(src, m.w)
	if !ok {
		return
	}
	r := portraitRegion{p.faceBox, p.box, skin, hair}
	id := len(m.people) + 1
	m.people = append(m.people, r)
	for y := p.box.Min.Y; y < p.box.Max.Y; y++ {
		v := (float64(y) + .5 - p.y) / p.h
		sy := (2*(y-p.box.Min.Y) + 1) * p.side / (2 * p.box.Dy())
		for x := p.box.Min.X; x < p.box.Max.X; x++ {
			u := (float64(x) + .5 - p.x) / p.w
			sx := (2*(x-p.box.Min.X) + 1) * p.side / (2 * p.box.Dx())
			a := sy*p.side + sx
			kind := p.role[a]
			if kind == 0 {
				continue
			}
			i := y*m.w + x
			prev := m.labels[i]
			if prev != 0 {
				old := m.people[int(prev>>3)-1]
				dx, dy := (float64(x)+.5-old.x)/old.w, (float64(y)+.5-old.y)/old.h
				if dx*dx+dy*dy <= u*u+v*v {
					continue
				}
			}
			if p.photo && math.Abs(u) < .6 && math.Abs(v) < .6 && p.photoFeature(float64(x)+.5, float64(y)+.5) {
				kind = protectedFeature
			}
			switch kind {
			case faceEyes, faceLips:
				if math.Abs(u) > .52 || v < -.43 || v > .40 || (kind == faceLips && math.Abs(u) > .25) {
					continue
				}
			case faceSkin:
				if u*u+v*v > .345 || p.certainty[a] < 151 {
					continue
				}
				kind = r.skinPart(u, v, lab(src[i]))
			case headHair:
				if p.certainty[a] < 171 || !r.hairColor(lab(src[i])) {
					continue
				}
			}
			m.labels[i] = byte(id<<3) | kind
		}
	}
}
