// ChromaRelief 将本地图片转换为多材料浮雕工程。
// Copyright (C) 2026 EricHongXDD
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"context"
	"embed"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/linux"
	"github.com/wailsapp/wails/v2/pkg/options/windows"
)

// 界面资源只挂载在系统内嵌视图，外部接口仅通过本进程的 Go 绑定调用。
//
//go:embed frontend/*
var interfaceFS embed.FS

//go:embed LICENSE licenses/*
var licenseFS embed.FS

var version = "dev"

func main() {
	assets, err := fs.Sub(interfaceFS, "frontend")
	if err != nil {
		panic(err)
	}
	d := &Desktop{}
	icon, _ := fs.ReadFile(assets, "icon.png")
	win := &windows.Options{DisablePinchZoom: true, WindowClassName: "ChromaRelief", DLLSearchPaths: windows.DLLSearchSystem32}
	if base, e := os.UserConfigDir(); e == nil {
		win.WebviewUserDataPath = filepath.Join(base, "ChromaRelief", "WebView")
	}
	err = wails.Run(&options.App{
		Frameless: runtime.GOOS == "windows",
		Title:     "ChromaRelief", Width: 1360, Height: 872, MinWidth: 980, MinHeight: 650,
		BackgroundColour: options.NewRGB(245, 247, 251),
		AssetServer:      &assetserver.Options{Assets: assets},
		OnStartup:        func(ctx context.Context) { d.ctx = ctx },
		OnShutdown:       func(context.Context) { d.stop() },
		Windows:          win, Linux: &linux.Options{Icon: icon, ProgramName: "chromarelief", WebviewGpuPolicy: linux.WebviewGpuPolicyNever},
		Bind: []interface{}{d},
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
