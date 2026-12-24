package studio

import (
	"encoding/json"
	"errors"
	"math"
	"strings"
)

// 保存归一化后的实测数据，恢复时重新拟合，避免把缓存的显示色当作测量值。
type Measurement struct {
	Version string
	Card    int
	Samples []Vec
}

type ColorCheck struct {
	Stack                         string
	Expected, Measured, Corrected uint32
	Before, After                 float64
	Validation                    bool
}
type CalibrationResult struct {
	Measurement   Measurement
	Centers       []CardPoint
	Profile       *Profile
	Compensation  *Compensation
	Checks        []ColorCheck
	Before, After float64
	Usable        bool
}

type correctionPatch struct {
	Predicted, Observed uint32
	Black               int
}
type Compensation struct {
	Version string
	Depth   int
	Basis   [5]*Profile
	Points  []correctionPatch
}

func (c *Compensation) matches(o printStyle) bool {
	if c.Version != calibrationVersion || c.Depth != o.Depth || len(c.Points) != 30 {
		return false
	}
	for i, p := range c.Basis {
		if p == nil || p.E != o.Profiles[i].E || p.K != o.Profiles[i].K || p.Height != o.Profiles[i].Height {
			return false
		}
	}
	for _, p := range c.Points {
		if p.Predicted > 0xffffff || p.Observed > 0xffffff || p.Black < 0 || p.Black > c.Depth {
			return false
		}
	}
	return true
}

func channels8(rgb uint32) Vec {
	return Vec{float64(rgb >> 16), float64(rgb >> 8 & 255), float64(rgb & 255)}
}

// 预测实际印色的局部残差，交给原求解器反向选配方。远离样本时回退，限制外推幅度。
func (c *Compensation) predict(rgb uint32, layers string) uint32 {
	src := channels8(rgb)
	black := strings.Count(layers, "K")
	var delta Vec
	total := .05
	for _, p := range c.Points {
		x := channels8(p.Predicted)
		k := float64(black - p.Black)
		d := sqDist(x, src) + 900*k*k
		if d >= 10000 {
			continue
		}
		w := (1 - d/10000) / (1 + d/400)
		w *= w
		total += w
		for j, v := range channels8(p.Observed) {
			delta[j] += w * max(-28., min(28., v-x[j]))
		}
	}
	var out uint32
	for j, v := range src {
		out = out<<8 | uint32(math.Round(max(0., min(255., v+delta[j]/total))))
	}
	return out
}

func colorError(a, b uint32) float64 { return math.Sqrt(de00sq(lab(a), lab(b))) }

// 每个通道用两种实测基底联合最小二乘。给定 k 后 E 有闭式解，再按对数步长搜索 k。
func fitRoll(card int, samples []Vec) *Profile {
	f := &Profile{Name: officialSet[card].Name, Height: .08, Brand: "Bambu Lab", Source: calibrationVersion}
	for ch := 0; ch < 3; ch++ {
		best := math.Inf(1)
		for k := .05; k <= 200; k *= 1.012 {
			var num, den, sq float64
			for i, v := range samples {
				a := math.Exp(-k * .08 * float64(rampSteps[i%18]))
				y := v[ch] - samples[i/18*18][ch]*a
				num += (1 - a) * y
				den += (1 - a) * (1 - a)
				sq += y * y
			}
			e := min(1., max(0., num/den))
			if loss := sq - 2*num*e + den*e*e; loss < best {
				f.E[ch], f.K[ch], best = e, k, loss
			}
		}
	}
	return f
}

func analyzeMeasurement(m Measurement, profiles [5]*Profile) (CalibrationResult, error) {
	r := CalibrationResult{Measurement: m}
	o, steps, seq, err := cardLayout(m.Card)
	if err != nil || m.Version != calibrationVersion || len(m.Samples) != 36 {
		return r, errors.New("档案版本或校准卡类型不匹配")
	}
	for _, v := range m.Samples {
		for _, x := range v {
			if x < 0 || x > 1 || math.IsNaN(x) {
				return r, errors.New("采样值无效")
			}
		}
	}
	if m.Card < 5 {
		for j, v := range m.Samples[0] {
			if v < .7 || m.Samples[18][j] > .18 {
				return r, errors.New("基底异常，请检查黑白料位、方向与曝光")
			}
		}
		f := fitRoll(m.Card, m.Samples)
		r.Profile = f
		for i, v := range m.Samples {
			predicted := f.E
			for j, k := range f.K {
				predicted[j] += (m.Samples[i/18*18][j] - f.E[j]) * math.Exp(-.08*k*float64(rampSteps[i%18]))
			}
			a, b := srgb(predicted), srgb(v)
			diff := colorError(a, b)
			r.Checks = append(r.Checks, ColorCheck{Stack: seq[i], Expected: a, Measured: b, Corrected: a, Before: diff, After: diff})
			r.After += diff / 36
		}
		// 拍照使用本卡白边作相对白点。与已有档案混用时对齐其反射率尺度，
		// 避免只标定一卷就改变整套耗材的亮度基准。
		scale := Vec{1, 1, 1}
		if white := profiles[4]; white != nil && white.valid() && min(white.E[0], white.E[1], white.E[2]) > .1 {
			scale = white.E
		}
		if old := profiles[m.Card]; old != nil && old.valid() {
			for i, v := range m.Samples {
				var previous Vec
				for j, k := range old.K {
					e := old.E[j] / scale[j]
					previous[j] = e + (m.Samples[i/18*18][j]-e)*math.Exp(-.08*k*float64(rampSteps[i%18]))
				}
				r.Before += colorError(srgb(previous), srgb(v)) / 36
			}
		} else {
			r.Before = r.After
		}
		for j := range f.E {
			f.E[j] *= scale[j]
		}
		r.Usable = r.After <= 3 && f.valid()
		// 黑白或彩料误装时，即使能拟合出平滑曲线也不应覆盖原档案。
		tint := m.Samples[17]
		switch m.Card {
		case 0:
			r.Usable = r.Usable && tint[2] > tint[0]+.05
		case 1:
			r.Usable = r.Usable && tint[0] > tint[1]+.05
		case 2:
			r.Usable = r.Usable && min(tint[0], tint[1]) > tint[2]+.05
		case 3:
			r.Usable = r.Usable && max(tint[0], tint[1], tint[2]) < .18
		case 4:
			r.Usable = r.Usable && min(tint[0], tint[1], tint[2]) > .55
		}
		// 纯黑和纯白仍需在另一种底色上出现明显阶梯。
		if sqDist(m.Samples[17], m.Samples[35]) > .25 || sqDist(m.Samples[0], m.Samples[17])+sqDist(m.Samples[18], m.Samples[35]) < .15 {
			r.Usable = false
		}
		return r, nil
	}
	o.Profiles = profiles
	if err := o.check(); err != nil {
		return r, err
	}
	c := &Compensation{Version: calibrationVersion, Depth: o.Depth, Basis: profiles}
	for i, s := range seq {
		predicted := o.reflectance(steps, s)
		measured := srgb(m.Samples[i])
		thin := s[len(o.colorSupport()):]
		hold := i%6 == 5
		if !hold {
			c.Points = append(c.Points, correctionPatch{predicted, measured, strings.Count(thin, "K")})
		}
		r.Checks = append(r.Checks, ColorCheck{Stack: thin, Expected: predicted, Measured: measured, Before: colorError(predicted, measured), Validation: hold})
	}
	for i := range r.Checks {
		v := &r.Checks[i]
		v.Corrected = c.predict(v.Expected, v.Stack)
		v.After = colorError(v.Corrected, v.Measured)
		if v.Validation {
			r.Before += v.Before / 6
			r.After += v.After / 6
		}
	}
	r.Compensation = c
	r.Usable = r.Before < 15 && r.After < r.Before-.01
	return r, nil
}

type calibrationInput struct {
	Centers     []CardPoint
	Profiles    [5]*Profile
	Measurement *Measurement
}

// 本机解码，照片由界面按正确朝向缩放后传入。只保留色块测量数据。
func Calibrate(data, settings []byte) (CalibrationResult, error) {
	var in calibrationInput
	var r CalibrationResult
	if len(settings) > 1<<20 || json.Unmarshal(settings, &in) != nil {
		return r, errors.New("校准参数无效")
	}
	if in.Measurement != nil {
		return analyzeMeasurement(*in.Measurement, in.Profiles)
	}
	photo, err := readCardPhoto(data)
	if err != nil {
		return r, err
	}
	id, c, err := photo.locate(in.Centers)
	if err != nil {
		return r, err
	}
	samples, err := photo.measure(c)
	if err != nil {
		return r, err
	}
	r, err = analyzeMeasurement(Measurement{calibrationVersion, id, samples[:]}, in.Profiles)
	r.Centers = c
	return r, err
}
