package studio

import (
	"errors"
	"fmt"
	"math"
	"strings"
)

// 调色盘与库存分开。丝绸金只做表面纯色实体，不作为光学求解的第六个混色通道。
const paletteOrder = "CMYKWG"
const silkRGB = 0xF4A925
const silkProfile = "Bambu PLA Silk+ @BBL P3C"

var officialSet = []Filament{
	{Name: "调色盘 · 青 18600", ID: "18600", Hex: "#0090DA"},
	{Name: "调色盘 · 品红 18200", ID: "18200", Hex: "#E24585"},
	{Name: "调色盘 · 黄 18400", ID: "18400", Hex: "#FCE300"},
	{Name: "调色盘 · 半透明黑 18101", ID: "18101", Hex: "#000000"},
	{Name: "调色盘 · 白 18100", ID: "18100", Hex: "#FFFFFF"},
	{Name: "PLA Silk+ · 丝绸金 13405", ID: "13405", Hex: "#F4A925"},
}

type printStyle struct {
	RemoveBlush  bool
	EvenSkin     bool
	CleanHair    bool
	Excluded     uint32
	PreviewKey   string
	Depth        int
	Long         float64
	Layout       int
	Grain        float64
	Merge        float64
	Profiles     [5]*Profile
	Compensation *Compensation

	ColorStrategy  string
	BoostBlueGreen bool // 兼容旧版请求
}
type swatchBook struct {
	inks                           []finish
	bg, red, gold, letter, outline int
	paint                          []int
	steps                          []int
}

func (o printStyle) check() error {
	switch o.ColorStrategy {
	case "", "standard", "protect", "jade":
	default:
		return errors.New("未知的叠色策略")
	}
	if o.Depth != 0 && o.Depth != 5 && o.Depth != 10 {
		return errors.New("人物叠色仅支持 5 或 10 层")
	}
	if !(o.Long >= 40 && o.Long <= 244) || o.Layout < 0 || o.Layout > 3 || !(o.Merge >= .4 && o.Merge <= 5) || !(o.Grain >= .098 && o.Grain <= .24) {
		return errors.New("请检查版式、尺寸、精度和色块过滤强度")
	}
	for i, f := range o.Profiles {
		if f == nil || !f.valid() || math.Abs(f.Height-.08) > .00001 {
			return fmt.Errorf("需要 %s 的 0.08 mm 实测档案", officialSet[i].Name)
		}
	}
	if o.Compensation != nil && !o.Compensation.matches(o) {
		return errors.New("混色补偿与当前五色档案或层数不匹配")
	}
	return nil
}

// 用同组档案的白料作相对白点，扣除黑色色卡的一半暗场。保留黑料本身的透光。
// 0.20 和 0.08 mm 分别按实际厚度衰减。RGB 只用于屏幕预测，不冒充实物测色。
func (o printStyle) reflectance(steps []int, seq string) uint32 {
	if strings.HasSuffix(seq, "G") {
		return silkRGB
	}
	white := o.Profiles[4].E
	black := o.Profiles[3].E
	c := white
	for i := range seq {
		k := strings.IndexByte(paletteOrder, seq[i])
		if k >= 5 {
			continue
		}
		f := o.Profiles[k]
		for j, e := range f.E {
			c[j] = e + (c[j]-e)*math.Exp(-f.K[j]*float64(steps[i])/100)
		}
	}
	for j, v := range c {
		floor := black[j] * .5
		c[j] = min(1., max(0., (v-floor)/max(.01, white[j]-floor)))
	}
	rgb := srgb(c)
	if o.Compensation != nil && len(seq) == len(o.colorSupport())+o.Depth && strings.HasPrefix(seq, o.colorSupport()) {
		return o.Compensation.predict(rgb, seq[len(o.colorSupport()):])
	}
	return rgb
}

func (o printStyle) book() swatchBook {
	// 全幅下部做成连续色层。人物顶面等高；低层红色装饰和高层金字共享同一套 Z 分段。
	b := swatchBook{inks: []finish{{}}, steps: []int{20, 20, 20, 20, 20, 20, 20, 20, 8, 8, 8, 8, 8, 20, 20, 20}}
	const backing = "WWYMK"
	const support = backing + "WW"
	add := func(seq string, zone byte) int {
		col := o.reflectance(b.steps, seq)
		b.inks = append(b.inks, finish{colors: seq, rgb: col, lab: lab(col), zone: zone})
		return len(b.inks) - 1
	}
	b.bg = add(backing, 0)
	b.red = add(support+"YMK", 3)
	b.gold = add(support+"WWWWWWGG", 3)
	b.letter = add(support+"WWWWWWGGG", 2)
	// 连续色段共享下层；高饱和度的蓝、绿、红、皮肤及白色附近均有单独的明度阶梯。
	const paints = "W K KK KKK KKKKK KWW KWWW KWWWW " +
		"YM MYMK MYMKK MKKK YMW MWWW MWWWW KMWWW YMKW " +
		"YW YWW MY MYW MYWW MYWWW MKY MKYW MYKW MYKWW MYKK MWYWW MWWYW " +
		"C CW CWW CC MC MCW MCWW MCCK MCK MCKK MCKKK MCKW MCWK " +
		"CMW CMWW CMKW YC YCK YCKK YCKW YCW YCWW CCYW CYWW MYKCK YCWK"
	seen := map[string]bool{}
	for _, suffix := range strings.Fields(paints) {
		seq := support + strings.Repeat("W", 6-len(suffix)) + suffix
		if seen[seq] {
			continue
		}
		seen[seq] = true
		idx := add(seq, 1)
		if suffix == "KKKKK" {
			b.outline = idx
		}
		b.paint = append(b.paint, idx)
	}
	return b
}
