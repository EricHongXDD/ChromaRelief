package studio

import (
	"context"
	"image"
	"math"
	"slices"
)

const maxPortraits = 24

type faceBox struct {
	x, y, w, h, score float64
	photo             bool
	points            [5][2]float64
}

// 检测器接受固定边长，输入等比居中，候选框和五官坐标始终换算回打印采样网格。
func detectPortraits(ctx context.Context, src []uint32, w, h int) ([]faceBox, error) {
	const side = 640
	const plane = side * side
	scale := float64(max(w, h)) / side
	dw, dh := max(1, int(math.Round(float64(w)/scale))), max(1, int(math.Round(float64(h)/scale)))
	left, top := (side-dw)/2, (side-dh)/2
	a := make([]float32, plane*3)
	for i := range a {
		a[i] = 114. / 255
	}
	for y := 0; y < dh; y++ {
		for x := 0; x < dw; x++ {
			i := (y+top)*side + x + left
			rgb := portraitSample(src, w, h, (float64(x)+.5)*scale-.5, (float64(y)+.5)*scale-.5)
			for k, v := range rgb {
				a[i+k*plane] = v / 255
			}
		}
	}
	if e := ctx.Err(); e != nil {
		return nil, e
	}
	anime, e := inferPortrait(illustrationDetector, a)
	if e != nil {
		return nil, e
	}
	var boxes []faceBox
	z := anime[0]
	n := len(z) / 5
	for j, prob := range z[n*4:] {
		if prob < .69 {
			continue
		}
		boxes = append(boxes, faceBox{x: float64(z[j]), y: float64(z[j+n]), w: float64(z[j+2*n]), h: float64(z[j+3*n]), score: float64(prob)})
	}
	if e := ctx.Err(); e != nil {
		return nil, e
	}
	for i := 0; i < plane; i++ {
		a[i], a[plane+i], a[2*plane+i] = a[2*plane+i]*255, a[plane+i]*255, a[i]*255
	}
	real, e := inferPortrait(photoDetector, a)
	if e != nil {
		return nil, e
	}
	for group, st := range []int{8, 16, 32} {
		for j, cls := range real[group] {
			prob := math.Sqrt(float64(cls * real[3+group][j]))
			if !(prob >= .80) {
				continue
			}
			s := float64(st)
			u, v := float64(j%(side/st)), float64(j/(side/st))
			p := real[6+group][4*j:]
			box := faceBox{x: (u + float64(p[0])) * s, y: (v + float64(p[1])) * s, w: math.Exp(float64(p[2])) * s, h: math.Exp(float64(p[3])) * s, score: prob, photo: true}
			pts := real[9+group][10*j:]
			for i := range box.points {
				box.points[i] = [2]float64{(u + float64(pts[2*i])) * s, (v + float64(pts[2*i+1])) * s}
			}
			boxes = append(boxes, box)
		}
	}
	return consolidateFaces(boxes, w, h, scale, left, top), nil
}

func consolidateFaces(boxes []faceBox, w, h int, scale float64, left, top int) []faceBox {
	// 照片检测器也可能命中二次元角色。两类检测器重叠时优先采用明确的插画框。
	rank := func(a faceBox) float64 {
		if a.photo {
			return a.score
		}
		return a.score + .055
	}
	slices.SortStableFunc(boxes, func(a, b faceBox) int {
		if rank(a) > rank(b) {
			return -1
		}
		if rank(a) < rank(b) {
			return 1
		}
		return 0
	})
	var keep []faceBox
	for _, b := range boxes {
		if !(min(b.w, b.h) >= 12 && max(b.w, b.h) < 960 && b.w > .40*b.h && b.w < 2*b.h) {
			continue
		}
		b.x, b.y = (b.x-float64(left))*scale, (b.y-float64(top))*scale
		b.w, b.h = b.w*scale, b.h*scale
		if min(b.w, b.h) < 22 || b.x < 0 || b.y < 0 || b.x >= float64(w) || b.y >= float64(h) {
			continue
		}
		for j, q := range b.points {
			b.points[j] = [2]float64{(q[0] - float64(left)) * scale, (q[1] - float64(top)) * scale}
		}
		overlap := false
		for _, a := range keep {
			if math.Abs(a.x-b.x) < .46*max(a.w, b.w) && math.Abs(a.y-b.y) < .46*max(a.h, b.h) {
				overlap = true
				break
			}
		}
		if !overlap {
			keep = append(keep, b)
		}
		if len(keep) >= maxPortraits*2 {
			break
		}
	}
	return keep
}

func portraitSample(src []uint32, w, h int, x, y float64) [3]float32 {
	x = min(max(x, 0), float64(w-1))
	y = min(max(y, 0), float64(h-1))
	u, v := int(x), int(y)
	a, b := float32(x-float64(u)), float32(y-float64(v))
	i, j := v*w+u, min(v+1, h-1)*w+u
	d := min(u+1, w-1) - u
	var out [3]float32
	for k := range out {
		shift := uint(16 - 8*k)
		p := float32(src[i]>>shift&255)*(1-a) + float32(src[i+d]>>shift&255)*a
		q := float32(src[j]>>shift&255)*(1-a) + float32(src[j+d]>>shift&255)*a
		out[k] = p*(1-b) + q*b
	}
	return out
}

const (
	faceSkin         byte = 1
	headHair         byte = 2
	protectedFeature byte = 3
	faceCheek        byte = 4
	faceEyes         byte = 5
	faceLips         byte = 6
	faceMark         byte = 7
	roleBits         byte = 7
)

type parsedHead struct {
	faceBox
	box       image.Rectangle
	side      int
	role      []byte
	certainty []byte
}

func parseHead(src []uint32, w, h int, b faceBox) (*parsedHead, error) {
	size := max(b.w, b.h) * 2.25
	return parseCrop(src, w, h, b, size, .565)
}

func parseCrop(src []uint32, w, h int, b faceBox, size, rise float64) (*parsedHead, error) {
	model, side := illustrationParser, illustrationSide
	if b.photo {
		model, side = photoParser, 256
	}
	// 同一张合照里的每张脸单独按实际大小重新采样，照片模型和插画模型使用不同的张量布局。
	box := image.Rect(int(b.x-size*.5), int(b.y-size*rise), int(math.Ceil(b.x+size*.5)), int(math.Ceil(b.y+size*(1-rise)))).Intersect(image.Rect(0, 0, w, h))
	n := side * side
	data := make([]float32, n*3)
	for y := 0; y < side; y++ {
		for x := 0; x < side; x++ {
			u := float64(box.Min.X) + (float64(x)+.5)*float64(box.Dx())/float64(side) - .5
			v := float64(box.Min.Y) + (float64(y)+.5)*float64(box.Dy())/float64(side) - .5
			rgb := portraitSample(src, w, h, u, v)
			for k, c := range rgb {
				i := y*side + x
				if b.photo {
					data[3*i+k] = c / 255
				} else {
					data[k*n+i] = c / 255
				}
			}
		}
	}
	results, e := inferPortrait(model, data)
	if e != nil {
		return nil, e
	}
	p := &parsedHead{b, box, side, make([]byte, n), make([]byte, n)}
	scores := results[0]
	skin, eyes := 0, 0
	for i := 0; i < n; i++ {
		var kind byte
		var prob float64
		if b.photo {
			// 照片模型输出未归一化的六类分数，单独排除四肢、衣服和配饰。
			logits := scores[6*i : 6*i+6]
			idx := 0
			for j, t := range logits {
				if t > logits[idx] {
					idx = j
				}
			}
			if idx != 1 && idx != 3 {
				continue
			}
			sum := 0.
			for _, t := range logits {
				sum += math.Exp(float64(t - logits[idx]))
			}
			prob = 1 / sum
			if idx == 1 {
				kind = headHair
			} else {
				kind = faceSkin
			}
		} else {
			roles := [7]byte{0, headHair, faceEyes, faceLips, faceSkin, 0, 0}
			for j, k := range roles {
				if v := float64(scores[j*n+i]); v > prob {
					prob, kind = v, k
				}
			}
		}
		if prob < .46 || kind == 0 {
			continue
		}
		p.role[i] = kind
		p.certainty[i] = byte(min(255, math.Round(prob*255)))
		x := float64(box.Min.X) + (float64(i%side)+.5)*float64(box.Dx())/float64(side)
		y := float64(box.Min.Y) + (float64(i/side)+.5)*float64(box.Dy())/float64(side)
		if math.Abs(x-b.x) < b.w*.51 && math.Abs(y-b.y) < b.h*.52 {
			if kind == faceSkin && prob > .64 {
				skin++
			}
			if kind == faceEyes && y < b.y+b.h*.16 {
				eyes++
			}
		}
	}
	area := float64(n) * b.w * b.h / float64(box.Dx()*box.Dy())
	if float64(skin) < area*.09 || (!b.photo && float64(eyes) < area*.006) {
		return nil, nil
	}
	return p, nil
}
