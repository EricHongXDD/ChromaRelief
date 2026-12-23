# ChromaRelief · Third-party notices

The project code uses GPL-3.0-only. The components below retain their original licenses.
The installers and portable binaries contain the notices under About. The exact ONNX Runtime notice is taken from each verified distribution. See [the version lock](../scripts/runtime-lock.json) and [Go module notices](Go.txt).

自写代码采用 GPL-3.0-only。下列组件保留各自的许可。独立程序及安装版的「关于」包含许可全文，构建时会嵌入对应平台的 ONNX Runtime 声明。详见[版本清单](../scripts/runtime-lock.json)和 [Go 依赖声明](Go.txt)。

## 组件与授权

| 随包文件 | 用途和来源 | 授权文件 |
| --- | --- | --- |
| anime.onnx | 插画人脸检测，[DeepGHS face_detect_v1.4_n](https://huggingface.co/deepghs/anime_face_detection/tree/784dc4c0bb692351ddcdbe6131a050b17d3025d5/face_detect_v1.4_n) | [MIT](DeepGHS.txt) |
| anime_parts.onnx | 插画面部与发区解析，[siyeong0 的 Anime-Face-Segmentation](https://github.com/siyeong0/Anime-Face-Segmentation)。本项目将 UNet.pth 的参数按原网络结构转换为 ONNX，输出七类概率。原始权重 Git blob 为 `e4a938d4aff61a1a639f55bc559f7fe1c9237f1a` | [MIT](Anime-Face-Segmentation.txt) |
| yunet.onnx | 照片人脸与关键点检测，[OpenCV Zoo 的 YuNet 2023mar](https://github.com/opencv/opencv_zoo/tree/main/models/face_detection_yunet) | [MIT](YuNet.txt) |
| selfie.onnx | 照片面部、头发与衣饰分区，[MediaPipe 多类自拍分割说明](https://storage.googleapis.com/mediapipe-assets/Model%20Card%20Multiclass%20Segmentation.pdf)及 [senty-au 的 ONNX 转换版](https://huggingface.co/senty-au/selfie_multiclass_256x256-ONNX/tree/6db8421a7150ac20558f2c24675078eb3a1a04d0/onnx) | [Apache 2.0](Selfie.txt) |
| ONNX Runtime | [Microsoft ONNX Runtime](https://github.com/microsoft/onnxruntime) CPU 1.32.0，Intel Mac 使用 1.23.2 | [MIT](ONNX-Runtime.txt) · [第三方声明](ONNX-Runtime-ThirdParty.txt) |


The anime parser was converted from the linked UNet weights to ONNX with the same seven output classes. The model files under internal/studio/models are not covered by the project GPL grant. Each is distributed under the terms in its linked license.
