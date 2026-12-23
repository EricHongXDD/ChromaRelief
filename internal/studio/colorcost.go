package studio

import "math"

// CIEDE2000 色差平方。单位权重，角度计算使用弧度，色相在 0° 两侧连续。
// 求解直接比较平方值，避免把色相接近蓝色的区域错误地归入紫色。
func de00sq(x, y Vec) float64 {
	const rad = math.Pi / 180
	power := func(c float64) float64 {
		n := c / 25
		n2 := n * n
		a := n2 * n2 * n2 * n
		return math.Sqrt(a / (a + 1))
	}
	c1 := math.Sqrt(x[1]*x[1] + x[2]*x[2])
	c2 := math.Sqrt(y[1]*y[1] + y[2]*y[2])
	g := 1.5 - .5*power((c1+c2)*.5)
	a1, a2 := g*x[1], g*y[1]
	c1 = math.Sqrt(a1*a1 + x[2]*x[2])
	c2 = math.Sqrt(a2*a2 + y[2]*y[2])
	h1, h2 := math.Atan2(x[2], a1), math.Atan2(y[2], a2)
	if h1 < 0 {
		h1 += 2 * math.Pi
	}
	if h2 < 0 {
		h2 += 2 * math.Pi
	}
	dh, h := h2-h1, (h1+h2)*.5
	if c1*c2 == 0 {
		dh = 0
		h = h1 + h2
	} else if math.Abs(dh) > math.Pi {
		dh -= math.Copysign(2*math.Pi, dh)
		if h < math.Pi {
			h += math.Pi
		} else {
			h -= math.Pi
		}
	}
	c := (c1 + c2) * .5
	t := 1 - .17*math.Cos(h-30*rad) + .24*math.Cos(2*h) + .32*math.Cos(3*h+6*rad) - .20*math.Cos(4*h-63*rad)
	k := (h - 275*rad) / (25 * rad)
	rt := -2 * power(c) * math.Sin(60*rad*math.Exp(-k*k))
	l := (x[0]+y[0])*.5 - 50
	dl := (y[0] - x[0]) / (1 + .015*l*l/math.Sqrt(20+l*l))
	dc := (c2 - c1) / (1 + .045*c)
	dH := 2 * math.Sqrt(c1*c2) * math.Sin(dh*.5) / (1 + .015*c*t)
	return dl*dl + dc*dc + dH*dH + rt*dc*dH
}

// 给明度轮廓小幅附加权重。先用明度差下界裁剪，再做完整色差求解。
func printCost(x, y Vec, limit float64) float64 {
	dl := x[0] - y[0]
	if .47*dl*dl > limit {
		return math.Inf(1)
	}
	return de00sq(x, y) + .16*dl*dl
}
