<div align="center">

# ZakoPiano

VRChat Avatar 的 21 键钢琴 · Windows / Linux / macOS 演奏端

[下载](#下载) · [预览](#预览) · [安装](#安装) · [演奏](#演奏) · [开发](#开发)

</div>

## 项目简介

ZakoPiano 为 VRChat Humanoid Avatar 添加一架 21 键钢琴。通过轮盘开启钢琴，在桌面演奏窗口用实体键盘弹奏。角色的手移向对应白键，琴键独立下沉和回弹。琴身的 VRChat 空间音源为 PC 桌面与 SteamVR 旁观者播放琴声，并按距离衰减。

- 三个八度，C3–B5，自然音按原神风物之诗琴的默认键位排列。
- 四音复音。每只手跟随本音区最近按下的琴键，同手和弦的其余琴键也各自下沉发声。
- 支持配置琴高、前后距离、琴体比例、左右手触键偏移和听音距离。
- 钢琴使用单材质顶点颜色和零新增贴图。四个音源共享七个 24 kHz 单声道采样。默认听音范围约 12 米。

## 预览

![ZakoPiano 桌面演奏窗口，展示三排键位和收琴提示](docs/preview.png)

## 下载

前往 [GitHub Releases](https://github.com/Linming-XHL/ZakoPiano/releases) 下载 Unity 安装包和对应系统的配套服务。

| 下载项 | 用途 |
| --- | --- |
| `ZakoPiano-版本-Avatar.unitypackage` | 导入 VRChat Avatars Unity 工程 |
| `ZakoPiano-版本-Windows-*.zip` | Windows，x64 或 ARM64 |
| `ZakoPiano-版本-Linux-*.tar.gz` | Linux，x64 或 ARM64 |
| `ZakoPiano-版本-macOS-*.tar.gz` | macOS，Intel 选 x64，Apple Silicon 选 ARM64 |
| `SHA256SUMS.txt` | 下载文件的校验值 |

## 安装

### Avatar 安装包

1. 用 VRChat Creator Companion 打开使用 Unity 2022.3 和 Avatars SDK 的工程。安装器参照 SDK 3.10.6 编写。
2. 导入 `.unitypackage`。在场景中选中带 **VRC Avatar Descriptor** 的有效 **Humanoid** Avatar，建议先复制一份作测试。
3. 打开 **Tools → ZakoPiano → Install on Avatar**。用 **Fit to Avatar** 自动定位，在场景预览中按需调整琴的位置、大小和左右手触点。
4. 点击 **Install ZakoPiano**，保存场景。安装器复制现有的 FX、Action、根菜单和参数配置，再在新资产中加入钢琴功能。安装需要一个根菜单空位和 70 位同步参数空间。
5. 使用 **Build & Test** 检查琴体、角色手部姿势及原有 Avatar 功能。随后将 PC 版本上传用于多人测试。改动琴位后，如需重新生成动画，请从安装前的 Avatar 副本再装一遍。

### 桌面配套服务

- **Windows**：解压 ZIP，运行 `ZakoPiano.exe`，演奏界面会在默认浏览器打开。
- **Linux／macOS**：解压后在该目录运行 `./ZakoPiano`。演奏界面由系统浏览器显示，端口由程序自动分配。
- 运行 `./ZakoPiano --help` 或 `ZakoPiano.exe --help` 可查看参数。
- 使用 macOS 控制另一台电脑上的 VRChat 时，将下例地址换成同一局域网的实际 IP，确保两台电脑能互相访问所列的 UDP 端口。

  | 位置 | 设置 |
  | --- | --- |
  | VRChat 所在电脑 | Steam 启动选项 `--osc=9000:192.168.1.20:9001`，其中 `192.168.1.20` 是 Mac 的 IP |
  | Mac | `./ZakoPiano --target 192.168.1.10:9000 --listen 192.168.1.20:9001`，其中 `192.168.1.10` 是 VRChat 电脑的 IP |

## 演奏

1. 在 VRChat 轮盘菜单 **Options → OSC** 中启用 OSC，再在 **Expressions** 打开 **ZakoPiano**。
2. 把焦点切到 ZakoPiano 演奏窗口，按键或点按弹奏。桌面模式可把演奏窗和游戏窗并排，VR 模式可在桌面视图中聚焦演奏窗口。
3. 在演奏窗口按 **Esc** 或点击 **收起钢琴**。也可在 VRChat 轮盘关闭钢琴。切出窗口会松开已按的键。

| 音区 | Do | Re | Mi | Fa | Sol | La | Si |
| --- | --- | --- | --- | --- | --- | --- | --- |
| C5–B5 | Q | W | E | R | T | Y | U |
| C4–B4 | A | S | D | F | G | H | J |
| C3–B3 | Z | X | C | V | B | N | M |

程序按物理键位读取 QWERTY 布局，可直接对照同布局的字母琴谱。游戏窗保持焦点时由 VRChat 处理键盘，演奏窗获得焦点时由 ZakoPiano 处理琴键及 Esc。

### 联调

如果轮盘已经打开，演奏窗仍显示「等待轮盘开启」，检查两端是否占用默认的 UDP 9000/9001，并在服务开启后重新切换一次轮盘。需要显式设置本机 OSC 时，可在 Steam 使用 `--osc=9000:127.0.0.1:9001`。已有 OSC 接收器时，可以为 ZakoPiano 另配接收端口。VRChat 目前没有原生 macOS 客户端，macOS 下载项是配套服务。

远端通过同步的 Avatar 参数触发琴声。快速同音连击、多人环境下的短音、机械键盘的多键同时按下能力，以及 SteamVR 叠加界面的焦点行为，需要按实际设备测试。Avatar 音频也受旁观者的 Avatar 音量、安全设置及世界设置影响。

## 开发

依赖项为 **Go 1.22+**、**Python 3.9+**。桌面程序只用 Go 标准库，网页内嵌发行二进制，界面由系统浏览器运行。

```sh
go test ./...
go run ./companion --no-browser
python3 tools/build.py --avatar-only
python3 tools/build.py --version 0.1.0
```

| 目录 | 内容 |
| --- | --- |
| `avatar/` | Unity 编辑器安装器、手部动画烘焙、低面数琴体和顶点色着色器 |
| `companion/` | 桌面配套服务、键盘界面、OSC 和四音分配 |
| `tools/` | 原创钢琴采样合成、Unity 导入包、跨平台程序及校验文件构建 |
| `docs/` | 演奏窗口预览和发布说明 |

Unity 端修改后重新构建并导入 .unitypackage。在一个兼容的 PC Avatar 和两个客户端上检查轮盘开关、Esc、双手落点、四音和弦、同音连击、原有菜单及近远听感。

## 参考

- [VRChat OSC Avatar Parameters](https://docs.vrchat.com/docs/osc-avatar-parameters)
- [VRChat Spatial Audio Source](https://creators.vrchat.com/worlds/components/vrc_spatialaudiosource/)
- [PiliPlus](https://github.com/bggRGjQaUbCoE/PiliPlus) 的 README 导航结构
