<p align="center"><img src="frontend/icon.png" alt="" width="78"></p>
<h1 align="center">ChromaRelief</h1>
<p align="center">在桌面上选耗材、预览叠色，把一张图片做成多色浮雕 3MF。</p>
<p align="center"><a href="README.md">English</a> · <strong>简体中文</strong> · <a href="https://github.com/EricHongXDD/ChromaRelief/releases/latest">下载最新版</a> · <a href="LICENSE">GPL-3.0-only</a></p>

![湖畔列车示例，左侧是原图，右侧是七色叠印预测，右栏显示推荐耗材和色差](docs/screens/match-zh.png)

ChromaRelief 是一款用 Go 开发的多色 FDM 打印桌面应用。打开后可以直接用「湖畔列车」示例试选色，也可以导入自己的图片。配色、人像识别和建模都在本机完成，无需账号、浏览器窗口或本地网页服务。

## 下载安装

| 平台 | 安装包 | 免安装程序 |
| --- | --- | --- |
| Windows | [x64](https://github.com/EricHongXDD/ChromaRelief/releases/latest/download/chromarelief-windows-x64-setup.exe) · [ARM64](https://github.com/EricHongXDD/ChromaRelief/releases/latest/download/chromarelief-windows-arm64-setup.exe) | [x64](https://github.com/EricHongXDD/ChromaRelief/releases/latest/download/chromarelief-windows-x64.exe) · [ARM64](https://github.com/EricHongXDD/ChromaRelief/releases/latest/download/chromarelief-windows-arm64.exe) |
| macOS | [Intel](https://github.com/EricHongXDD/ChromaRelief/releases/latest/download/chromarelief-macos-x64.dmg) · [Apple silicon](https://github.com/EricHongXDD/ChromaRelief/releases/latest/download/chromarelief-macos-arm64.dmg) | [Intel](https://github.com/EricHongXDD/ChromaRelief/releases/latest/download/chromarelief-macos-x64) · [Apple silicon](https://github.com/EricHongXDD/ChromaRelief/releases/latest/download/chromarelief-macos-arm64) |
| Linux | [x64](https://github.com/EricHongXDD/ChromaRelief/releases/latest/download/chromarelief-linux-x64.deb) · [ARM64](https://github.com/EricHongXDD/ChromaRelief/releases/latest/download/chromarelief-linux-arm64.deb) | [x64](https://github.com/EricHongXDD/ChromaRelief/releases/latest/download/chromarelief-linux-x64) · [ARM64](https://github.com/EricHongXDD/ChromaRelief/releases/latest/download/chromarelief-linux-arm64) |

[发布页](https://github.com/EricHongXDD/ChromaRelief/releases/latest)提供各版本源码和二进制文件。下载后可以用 [SHA-256 清单](https://github.com/EricHongXDD/ChromaRelief/releases/latest/download/SHA256SUMS.txt)核对文件。

- **Windows** 使用 WebView2。常见的 Intel、AMD 电脑选 x64，Windows ARM 设备选 ARM64。运行安装包可安装到当前用户，免安装版打开 EXE 即可。当前版本未做发布者签名。
- **macOS** 打开 DMG，将 ChromaRelief 拖到「应用程序」。应用采用临时签名，未经过 Apple 公证。如果设备限制未验证的应用，可以从源码构建。
- **Linux** 面向 Ubuntu 24.04，依赖 GTK 3 和 WebKitGTK 4.1。推荐用包管理器安装 DEB。Linux 和 macOS 单文件版下载后可能需要用 `chmod +x` 添加执行权限。

## 先试一次七色叠印

1. 点击「打开图片」，或拖入、粘贴一张图片。优先使用 PNG、JPEG。拖动画面上的分隔线，比较原图和预测结果。
2. 在「智能选色」中查看组合排名。内置 9 种 Polymaker 哑光 PLA，选 7 色共有 36 种组合。默认勾选「必选棉花白」时保留 28 种。切换组合可查看色差图、平均 ΔE76 和逐点叠色顺序，还能导出 CSV。
3. 在「参数」中把分析网格设成毫米，设置长边。平面作品选「朝下」会自动镜像，让观赏面贴打印板。需要真实高低差时，打开右栏「浮雕」，点击连通区域调整高度。
4. 点击「导出 3MF」，在 Bambu Studio 中**作为项目打开**。核对本机预设、喷嘴、料位顺序、分段层高和擦料塔位置，切片并检查走线后再打印。

项目面向拓竹 P3C 和 0.4 mm 喷嘴。智能选色支持 3–10 层叠色，其中 7–10 层使用近似搜索。打印范围最多 210 × 120 mm，已为擦料塔预留空间。像素网格仅供预览，导出层高至少为 0.08 mm。不同版本的 Bambu Studio 系统预设可能有差异，如有提示请重新选择本机 P3C 预设。

## 五色调色盘与独立金色

![矢量浮雕的三维视图，可查看实际凸起、配方和分段层高](docs/screens/relief-zh.png)

左侧「矢量浮雕」使用单独的六个料位。它提取共享轮廓、合并小色块，为装饰生成实际凸起。人物可以选择 5 层或 10 层叠色。叠色段使用 0.08 mm，较厚的结构段使用 0.20 mm。叠色层数不包含背板和装饰。长边最大 244 mm，短边最大 168 mm。可逐层查看耗材，也可以在 3D 视图中旋转检查高度。

| 料位 | 1 · 青 | 2 · 品红 | 3 · 黄 | 4 · 半透明黑 | 5 · 白 | 6 · PLA Silk+ 丝绸金 |
| --- | --- | --- | --- | --- | --- | --- |
| 拓竹色号 | 18600 | 18200 | 18400 | 18101 | 18100 | 13405 |

进入「耗材库」导入 Lumina 导出的 ZIP，或包含实测 `E`、`k` 的单卷 `stage_A_parameters.json` 文件，核对槽位后保存。传统 LUT 和梯度卡套件缺少所需参数。智能选色缺少档案时会用色值和透光距离 TD 估算。矢量浮雕需要五份 0.08 mm 实测档案，丝绸金 13405 单独铺在装饰表面。

也可以把五个档案按 `palette-18600.zip` 的格式用各自色号命名，放入可执行文件旁边或[用户配置目录](docs/build.md#local-data)下的 `CMYKW` 文件夹。公开安装包不附带个人耗材档案。只体验智能选色时可以直接使用内置参数。

**人像优化**可均匀肤色、降低发丝杂色。支持照片和插画，识别后可检查蒙版并逐人开关。复杂刘海和特殊画风可能影响识别。屏幕预览无法准确表现丝绸反光、打印板纹理和不同批次的料色，大幅打印前建议先打一块小样。

在「矢量浮雕 → 叠色策略」中选择配方。预览与 3MF 导出使用同一组色层。

- **标准**为默认策略，沿用原有求解结果。
- **抑制黑层压色**支持 5 层和 10 层，适用于各色相。若彩色色块含半透明黑，且实测档案预测它比原图偏暗或偏灰，程序会尝试下移或减少黑层，也会尝试保留黑层、加强底下的彩料。只有色块平均色的预测 ΔE00 降低且通过明暗检查时才替换配方。每层限用原有耗材，保留承托层、纯黑线条、已标记的五官保护区和丝绸金。部分区域可能保持原色。
- **蓝绿增彩**沿用早期的定向配方。选择后自动切到 10 层，改回 5 层会切回标准。

要复现《三阳开泰》的绿发和蓝衣增彩效果，使用 3124 × 4500 的原稿，选择「三阳开泰」、长边 240 mm、精细采样、均衡合并、均匀肤色和发丝去杂色，再开启「蓝绿增彩」。深蓝色可能更鲜艳，但个别阴影与原图的色差也可能增大。

## P3C 颜色校准

在顶部「颜色校准 → 校准档案」先备份 JSON。色卡适用 P3C、0.4 mm 喷嘴、拓竹 PLA Palette 五色，丝绸金不参与。默认档案可以直接用于第二级。

1. **单卷标定**。按色号生成 100 × 100 mm 的 3MF，每卷一张。上下两组各有 18 格，分别在白底和半透明黑底上测量不同厚度，拟合每通道的反射率 E 和衰减系数 k。无现成档案时，分别完成五卷并点「应用档案」。
2. **混色补偿**。选择作品使用的 5 层或 10 层卡。程序用 30 格估计叠色偏差，末列 6 格只验证。对照的是实拍色与模型预测色的平均 ΔE00，越小越好。验证未改善或误差过大时无法应用。切换层数或五色参数后，不匹配的补偿不会生效。

在 Bambu Studio 中以项目打开，保持原尺寸和分段层高，核对五色映射。拍摄时正对有编码的一面，使用均匀散射光，锁定曝光和白平衡，关闭滤镜，拍全白边和四个黑方块。每次上传一张 JPEG 或 PNG。若自动识别失败，可从任意角开始顺时针点选四个黑方块中心。

照片在本机处理，以卡片白边为相对白点。光照、相机处理和反光会影响测量，验证值不能代替成品实测。应用后在「矢量浮雕」中重新预览并导出 3MF。可在「校准档案」分别停用两种层数的补偿，或恢复备份。已有 3MF 保持原样。

## 快捷键

| 操作 | Windows / Linux | macOS |
| --- | --- | --- |
| 打开图片 | Ctrl+O | ⌘O |
| 导出 3MF | Ctrl+S | ⌘S |
| 保存 PNG 预览 | Ctrl+Shift+S | ⌘Shift+S |
| 适应画面 / 专注模式 / 取消 | 0 / F / Esc | 0 / F / Esc |

## 编译与许可

安装 Go 1.26、Python 3.10+ 和对应平台的依赖后，运行 `python3 scripts/build.py --check`，Windows 使用 `python`。参见[构建与打包说明](docs/build.md)。

Copyright © 2026 EricHongXDD。ChromaRelief 自写代码采用 [GNU GPL 第 3 版，仅此版本](LICENSE)。允许商用。向他人分发修改版时，受协议覆盖的作品必须继续使用 GPLv3，并按许可提供相应源码。[第三方模型、库和运行时](licenses/README.md)保留各自的许可证。

ChromaRelief 是独立项目。文中的打印机、耗材和软件名称用于说明兼容性。
