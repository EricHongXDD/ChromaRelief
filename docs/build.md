# Building ChromaRelief · 构建与打包

[English overview](../README.md) · [简体中文概览](../README.zh-CN.md)

## Requirements · 环境

Use a native Go 1.26 or later toolchain and Python 3.10 or later. The build scripts use the Python standard library. A first build fetches Go modules and one [pinned ONNX Runtime archive](../scripts/runtime-lock.json) for your platform. The script checks its size and SHA-256 before extracting the library and its notices. No Node toolchain or Wails CLI is required.

使用目标平台原生 Go 1.26 或更新工具链（发布流程固定为 1.27.5）和 Python 3.10 或更新版本。首次构建会下载 Go 依赖及对应架构的 ONNX Runtime，并校验文件长度和 SHA-256。桌面资源直接嵌入 Go 程序，无需启动前端服务。每个工作目录同一时间只为一种平台准备运行库。

| Host / 系统 | Build / 编译 | Packaging / 打包 |
| --- | --- | --- |
| Windows x64 / ARM64 | WebView2, Go with CGO disabled | NSIS 3 with `makensis` on PATH |
| macOS Intel / Apple silicon | Xcode Command Line Tools | `sips`, `iconutil`, `codesign`, `hdiutil` |
| Ubuntu 24.04 x64 / ARM64 | `build-essential pkg-config libgtk-3-dev libwebkit2gtk-4.1-dev` | `dpkg-deb` |

## Build and test · 编译测试

Run in the repository root. On Windows use `python` for `python3`. The first command produces the standalone app. Add `--package` for the installer. The app includes its interface, four models, CPU inference library and license notices.

请在仓库根目录执行。第一条命令校验依赖、执行静态检查、单元测试及四个模型的真实推理，再编译免安装版。第二条命令给已有程序打包。输出位于 `dist/`。

```sh
python3 scripts/build.py --check --version 0.1.0
python3 scripts/build.py --package-only --version 0.1.0
```

For Go development, prepare the runtime before running the tests. To run the actual desktop app, use the binary built above. Plain `go test` without a matching runtime skips the inference smoke test. Release builds require it.

开发时可以单独准备动态库并运行测试。开发环境缺少运行库会跳过真实推理测试，发布流程则强制运行。

```sh
python3 scripts/prepare_runtime.py
go test -count=1 -tags desktop,production,webkit2_41 ./...
```

The [release workflow](../.github/workflows/release.yml) runs six native builds. It tests Linux window startup under Xvfb, inspects Windows installer payloads, compares Debian contents, verifies macOS app signatures and disk images, then checks the PE, ELF and Mach-O architectures. A version tag builds a draft. Only an exact match between all remote digests and the twelve local files plus their SHA-256 list allows publication.

[发布流程](../.github/workflows/release.yml)分别在六种原生环境构建。普通提交只生成测试产物。版本标签触发草稿发布，核对十二个程序和安装包、校验清单共十三项文件的服务端摘要后公开。

## Local data

| Platform | Optional CMYKW profile directory / 可选耗材目录 |
| --- | --- |
| Windows | `%APPDATA%\ChromaRelief\CMYKW` |
| macOS | `~/Library/Application Support/ChromaRelief/CMYKW` |
| Linux | `$XDG_CONFIG_HOME/ChromaRelief/CMYKW` or `~/.config/ChromaRelief/CMYKW` |

Use `palette-18600.zip`, `palette-18200.zip`, `palette-18400.zip`, `palette-18101.zip` and `palette-18100.zip`, each containing a single matching 0.08 mm profile. Saved assignments take precedence over discovered files. Check **Filament** before exporting.

耗材库内保存的分配优先于自动发现的文件。每份 ZIP 仅放一卷匹配色号的 0.08 mm 档案。WebView 只持久化已选择的耗材参数、界面语言和主题等设置。原图不会随源码发布。首次推理会把对应系统的运行库写入用户缓存目录中 `ChromaRelief/runtime` 下以内容摘要命名的文件夹。

## Source map · 源码结构

| Path | Responsibility / 职责 |
| --- | --- |
| `main.go`, `desktop.go`, `output.go` | App lifecycle, native dialogs, cancellation and safe saves / 桌面窗口、系统文件对话框、取消与保存 |
| `frontend/` | Embedded interface, controls and local 3D preview / 内嵌界面、交互与光照预览 |
| `internal/studio/` | Profiles, color matching, portrait processing, geometry and 3MF / 耗材档案、叠色、人像分割、几何与 3MF |
| `internal/studio/models/`, `licenses/` | Offline inference weights and [notices](../licenses/README.md) / 模型和第三方许可 |
| `tools/resources/`, `packaging/`, `scripts/` | Icon generation, platform packaging and verification / 图标、打包与校验 |
