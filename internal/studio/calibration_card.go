package studio

import (
	"context"
	"errors"
	"io"
	"math/bits"
	"strings"
)

// 卡号 0～4 对应 CMYKW，5、6 对应五层、十层。版式变更时须同步调整识别码和档案版本。
const calibrationVersion = "P3C-0.4-0.08-v1"

var rampSteps = [...]int{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 25}

// 每行最后一格单独用于检验，不参与补偿拟合。层序从下到上。
const mixSteps = "K KK KKK KWW KW KKW " +
	"C MC MCK MCKK MCW MCCK " +
	"YC YCK CYKW YCWW CCYW YCW " +
	"YM MYMK MYMKK MYW YMW YMKK " +
	"M CM CMW CMKW MMCK MCWK " +
	"MWWWW MYWWW MWYWW YWWW KMYWW MYWW"

func cardBit(card, i int) bool {
	return bits.OnesCount(uint((card+1)&(i+1)))%2 == 1
}

func cardLayout(card int) (printStyle, []int, []string, error) {
	o := printStyle{Long: 100, Grain: .2, Merge: 3, Depth: 5}
	if card < 0 || card > 6 {
		return o, nil, nil, errors.New("未知校准卡")
	}
	if card < 5 {
		var seq []string
		for _, base := range []string{"W", "K"} {
			for _, n := range rampSteps {
				seq = append(seq, strings.Repeat(base, 6)+strings.Repeat(paletteOrder[card:card+1], n))
			}
		}
		return o, append(repeatStep(20, 6), repeatStep(8, 25)...), seq, nil
	}
	if card == 6 {
		o.Depth = 10
	}
	base := o.colorSupport()
	seq := strings.Fields(mixSteps)
	// 十层保留独立验证列，同时覆盖长黑阶、深蓝衣褶、浅绿发束与暖色过渡。
	if o.Depth == 10 {
		seq[2], seq[3] = "KKKKKKKKKK", "KKKKWW"
		seq[6], seq[9], seq[10] = "KCCCW", "WCMCKK", "WCCMCW"
		seq[12], seq[15], seq[16] = "YCYCW", "WYCYKW", "WCCCYW"
		seq[20], seq[22] = "YYYMKK", "YYYYMK"
		seq[27], seq[28] = "MKCMKW", "WCCMCK"
		seq[30], seq[32] = "KWMYWWWWW", "KKMMYWWW"
	}
	for i, s := range seq {
		seq[i] = base + strings.Repeat("W", o.Depth-len(s)) + s
	}
	return o, append(repeatStep(20, len(base)), repeatStep(8, o.Depth)...), seq, nil
}

// 生成带白边、四个黑色定位点和七位卡号的独立实体，复用浮雕导出器及 P3C 料塔布局。
func calibrationPlan(card int) (PrintPlan, error) {
	o, steps, seq, err := cardLayout(card)
	if err != nil {
		return PrintPlan{}, err
	}
	const scale = 5
	const width = 100 * scale
	a := &engraving{title: "ChromaRelief P3C " + []string{"18600", "18200", "18400", "18101", "18100", "Mix 5", "Mix 10"}[card], order: "CMYKW", materials: officialSet[:5], inks: []finish{{}}, col: make([]int, width*width)}
	p := PrintPlan{W: width, H: width, Long: 100, Base: 2, Height: .08, Layers: o.Depth, Steps: steps[2:], art: a, Preview: make([]byte, 3*width*width)}
	rect := func(x, y, w int, s string) {
		id := len(a.inks)
		// 工程缩略图只标示表层耗材，色差从实拍提取。
		rgb := [5]uint32{0x0090da, 0xe24585, 0xfce300, 0x171717, 0xffffff}[strings.IndexByte(a.order, s[len(s)-1])]
		a.inks = append(a.inks, finish{colors: s, rgb: rgb, zone: 1})
		for j := y * scale; j < (y+w)*scale; j++ {
			for i := x * scale; i < (x+w)*scale; i++ {
				k := j*width + i
				a.col[k] = id
				p.Preview[k*3], p.Preview[k*3+1], p.Preview[k*3+2] = byte(rgb>>16), byte(rgb>>8), byte(rgb)
			}
		}
	}
	rect(0, 0, 100, "WWWWWW")
	for _, x := range []int{3, 89} {
		for _, y := range []int{3, 89} {
			rect(x, y, 8, "KKKKKK")
		}
	}
	for i := 0; i < 7; i++ {
		if cardBit(card, i) {
			rect(18+10*i, 5, 4, "KKKKKK")
		}
	}
	for i, s := range seq {
		rect(15+12*(i%6), 15+12*(i/6), 10, s)
	}
	if err := a.trace(&p); err != nil {
		return p, err
	}
	return p, p.validate()
}

func WriteCalibration(ctx context.Context, w io.Writer, card int) error {
	p, err := calibrationPlan(card)
	if err != nil {
		return err
	}
	return p.make3MF(ctx, w)
}
