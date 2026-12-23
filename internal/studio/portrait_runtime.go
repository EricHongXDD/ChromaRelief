package studio

import (
	"fmt"
)

type tensorSpec struct {
	name  string
	shape []int64
}

func (s tensorSpec) size() int {
	n := 1
	for _, d := range s.shape {
		n *= int(d)
	}
	return n
}

type portraitModel struct {
	path, digest string
	input        tensorSpec
	outputs      []tensorSpec
}

var illustrationDetector = &portraitModel{
	"anime.onnx", "fd860b650a4377046842c3cd80d01b0b408bdfbdb4acee5759630f82c6ef04a9",
	tensorSpec{"images", []int64{1, 3, 640, 640}}, []tensorSpec{{"output0", []int64{1, 5, 8400}}},
}
var photoDetector = func() *portraitModel {
	m := &portraitModel{"yunet.onnx", "8f2383e4dd3cfbb4553ea8718107fc0423210dc964f9f4280604804ed2552fa4",
		tensorSpec{"input", []int64{1, 3, 640, 640}}, nil}
	for i, group := range []string{"cls", "obj", "bbox", "kps"} {
		for _, step := range []int{8, 16, 32} {
			n := int64(640 / step)
			m.outputs = append(m.outputs, tensorSpec{fmt.Sprintf("%s_%d", group, step), []int64{1, n * n, []int64{1, 1, 4, 10}[i]}})
		}
	}
	return m
}()

const illustrationSide = 384

var illustrationParser = &portraitModel{
	"anime_parts.onnx", "41da7c2d74d8c356b3b3941029f89f74feb8bd6bc5651e807514a965f2c3cf84",
	tensorSpec{"rgb", []int64{1, 3, illustrationSide, illustrationSide}}, []tensorSpec{{"parts", []int64{1, 7, illustrationSide, illustrationSide}}},
}
var photoParser = &portraitModel{
	"selfie.onnx", "35ec1ecd9ee7f85073c99c00020b7f6751b69506eeacf683bc8665f6117f85b0",
	tensorSpec{"input_29", []int64{1, 256, 256, 3}}, []tensorSpec{{"Identity", []int64{1, 256, 256, 6}}},
}

// 自动识别和测试共用同一个推理入口。
var inferPortrait = runModel
