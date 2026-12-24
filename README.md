<p align="center"><img src="frontend/icon.png" alt="" width="78"></p>
<h1 align="center">ChromaRelief</h1>
<p align="center">Choose filaments, preview layered color and build a printable 3MF relief on your desktop.</p>
<p align="center"><strong>English</strong> · <a href="README.zh-CN.md">简体中文</a> · <a href="https://github.com/EricHongXDD/ChromaRelief/releases/latest">Download</a> · <a href="LICENSE">GPL-3.0-only</a></p>

![Lakeside Express in ChromaRelief. The divider compares the original image with a seven-filament preview.](docs/screens/match-en.png)

ChromaRelief is a local Go desktop app for multi-material FDM printing. Start with the included *Lakeside Express* illustration or open your own image. The app runs color matching, portrait segmentation and mesh generation on your computer. It needs no account, browser window or local web server.

## Download

| Platform | Installer | Standalone |
| --- | --- | --- |
| Windows | [x64](https://github.com/EricHongXDD/ChromaRelief/releases/latest/download/chromarelief-windows-x64-setup.exe) · [ARM64](https://github.com/EricHongXDD/ChromaRelief/releases/latest/download/chromarelief-windows-arm64-setup.exe) | [x64](https://github.com/EricHongXDD/ChromaRelief/releases/latest/download/chromarelief-windows-x64.exe) · [ARM64](https://github.com/EricHongXDD/ChromaRelief/releases/latest/download/chromarelief-windows-arm64.exe) |
| macOS | [Intel](https://github.com/EricHongXDD/ChromaRelief/releases/latest/download/chromarelief-macos-x64.dmg) · [Apple silicon](https://github.com/EricHongXDD/ChromaRelief/releases/latest/download/chromarelief-macos-arm64.dmg) | [Intel](https://github.com/EricHongXDD/ChromaRelief/releases/latest/download/chromarelief-macos-x64) · [Apple silicon](https://github.com/EricHongXDD/ChromaRelief/releases/latest/download/chromarelief-macos-arm64) |
| Linux | [x64](https://github.com/EricHongXDD/ChromaRelief/releases/latest/download/chromarelief-linux-x64.deb) · [ARM64](https://github.com/EricHongXDD/ChromaRelief/releases/latest/download/chromarelief-linux-arm64.deb) | [x64](https://github.com/EricHongXDD/ChromaRelief/releases/latest/download/chromarelief-linux-x64) · [ARM64](https://github.com/EricHongXDD/ChromaRelief/releases/latest/download/chromarelief-linux-arm64) |

Use the [SHA-256 list](https://github.com/EricHongXDD/ChromaRelief/releases/latest/download/SHA256SUMS.txt) to check a download. The [release page](https://github.com/EricHongXDD/ChromaRelief/releases/latest) also includes source archives.

- **Windows** uses WebView2. Run the current-user setup or launch the single EXE. These builds have no publisher signature.
- **macOS** users can drag ChromaRelief from the DMG to Applications. The app has an ad hoc signature and has not been notarized by Apple. If your device restricts unverified applications, build from source.
- **Linux** packages target Ubuntu 24.04 with GTK 3 and WebKitGTK 4.1. Install the matching DEB via your package manager. Standalone programs on macOS and Linux may need `chmod +x` after download.

## Your first print

1. Open a PNG or JPEG with **Open image**, paste it or drop it on the canvas. Drag the divider to compare the original and the predicted print.
2. In **Match**, use **Compare palettes** to compare seven-filament sets. The nine built-in Polymaker matte colors yield 36 combinations, or 28 when Cotton White is required. Select a row to inspect that palette. Move over the canvas to read the layer sequence and ΔE76. The error view and CSV help identify colors the filaments cannot match.
3. In **Settings**, pick a grid in millimeters and set the size. Use **Relief** in the right panel to assign heights to connected regions, or keep the plate flat. The flat face-down option mirrors the design for printing against the bed.
4. **Export 3MF**, open it as a project in Bambu Studio and check the printer, nozzle, filament mapping, layer sequence, printable area and prime tower. Slice and inspect the toolpaths before printing.

The project targets the Bambu Lab P3C with a 0.4 mm nozzle. Match uses an approximate search for 7–10 color layers. It supports 3–10 color layers and a footprint up to 210 × 120 mm with space for the tower. Pixel-only grids are for previews. Export requires at least 0.08 mm layers. Locally recognized system presets depend on the Bambu Studio version. Reselect your installed P3C preset if prompted.

## Vector relief

![An angled 3D preview showing the generated surface and filament panels](docs/screens/relief-en.png)

Choose **Relief** in the left rail for a separate six-filament workflow. It traces shared contours, merges small islands and builds raised ornaments. Compare 5 and 10 thin color layers, inspect individual layers and rotate the model. The segmented height profile uses 0.08 mm for blending and 0.20 mm for thicker sections. The color-layer count excludes the backing and ornaments. The long edge is limited to 244 mm and the short edge to 168 mm.

**Filament** accepts Lumina ZIP exports and individual `stage_A_parameters.json` files containing measured `E` and `k` values. Review each assignment before saving. A gradient-card kit or a legacy LUT alone cannot supply these parameters. Match can estimate uncalibrated spools from color and transmission distance. Vector relief requires all five measured 0.08 mm profiles. Gold is applied separately.

| Slot | 1 · Cyan | 2 · Magenta | 3 · Yellow | 4 · Translucent black | 5 · White | 6 · Silk+ Gold |
| --- | --- | --- | --- | --- | --- | --- |
| Bambu ID | 18600 | 18200 | 18400 | 18101 | 18100 | 13405 |

You can also put `palette-18600.zip` and the four other matching `palette-<ID>.zip` files in a `CMYKW` folder beside the executable or under the [per-user configuration directory](docs/build.md#local-data). Profiles are local and are not distributed with ChromaRelief. No spool data is required to try Match.

**Portrait** can even out skin and suppress hair speckles in photos and illustrations. Review the mask and disable individual faces when needed. Segmentation can miss stylized faces or fine lines. A display cannot predict metallic reflections, surface texture or an exact printed color. Try a small swatch before a long print.

Choose a **Color strategy** in Vector relief. The preview and 3MF export use the same filament stacks.

- **Standard** keeps the original solver output and is the default.
- **Reduce black masking** works across hues at both 5 and 10 layers. When measured profiles predict that a patch containing translucent black will look too dark or muted, the solver tries moving black deeper, using fewer black layers, or strengthening the colors underneath. A replacement must reduce predicted ΔE00 for the patch’s mean color and pass shadow checks. Each layer uses only filaments already present there. The backing, pure black outlines, marked facial features and silk gold stay intact. Some patches may remain unchanged.
- **Boost blues & greens** keeps the previous targeted recipes. Selecting it switches to 10 layers. Switching back to 5 layers restores Standard.

To reproduce the green hair and blue clothing on *Spring Festival*, use the original 3124 × 4500 image, the Spring Festival layout, a 240 mm long edge, Fine sampling, Balanced merging, Even tone and Clean up hair. Then enable Boost blues & greens. Dark blues may look richer while some shadows differ slightly more from the source.

## P3C color calibration

Back up your JSON in **Calibrate → Profiles** first. Cards use the P3C, 0.4 mm nozzles and five Bambu PLA Palette filaments. Silk+ Gold stays separate. If you already have all five profiles, you can start with step 2.

1. **Single spool**. Export a 100 × 100 mm 3MF per spool. Two ramps of 18 patches on white and translucent black estimate reflectance E and attenuation k per channel. If starting from scratch, measure and apply all five profiles.
2. **Mixed colors**. Print the card for your artwork's depth (5 or 10 layers). Thirty patches fit the correction. The final column of six measures mean ΔE00 between predicted and photographed colors. Lower is better. The app blocks corrections that fail to improve validation or have excessive initial error. Only a matching depth and five matching profiles activate the correction.

Open each card as a project in Bambu Studio, keep the original scale and variable layer heights, and check the filament mapping. Photograph the coded side straight on under diffuse light. Lock exposure and white balance, disable filters and include the white border and four black squares. Open one JPEG or PNG at a time. If needed, click the four large black centers clockwise starting at any corner.

Photos are processed locally using the card border as a relative white reference. Lighting, camera processing and glare affect measurements. Check the result on a test print. After applying, preview and export a new 3MF in Vector relief. Existing files stay unchanged. Profiles lets you disable each correction separately or restore a backup.

## Shortcuts

| Action | Windows / Linux | macOS |
| --- | --- | --- |
| Open image | Ctrl+O | ⌘O |
| Export 3MF | Ctrl+S | ⌘S |
| Save preview PNG | Ctrl+Shift+S | ⌘Shift+S |
| Fit / focus / cancel | 0 / F / Esc | 0 / F / Esc |

## Build and license

See the [build and packaging guide](docs/build.md) for native prerequisites, tests and the source layout. A native build with Go 1.26 and Python 3.10+ starts with `python3 scripts/build.py --check`. Use `python` on Windows.

Copyright © 2026 EricHongXDD. ChromaRelief's own code is licensed under [GNU GPL version 3 only](LICENSE). If you distribute a modified version, you must keep the covered work under GPLv3 and provide its corresponding source in accordance with the license. Commercial use is allowed. [Bundled models and libraries](licenses/README.md) retain their respective licenses.

ChromaRelief is an independent project. The printer, filament and profile names identify compatible products.
