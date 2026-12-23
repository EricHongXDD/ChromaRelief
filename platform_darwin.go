//go:build darwin && cgo

package main

// Wails 的系统打开和保存对话框用 UTType 过滤扩展名。
// 直接执行 go build 和 go test 时也要链接这个系统框架。

// #cgo LDFLAGS: -framework UniformTypeIdentifiers
import "C"
