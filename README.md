<div align="center">

# ZakoPiano

VRChat Avatar 的 21 键钢琴 · Windows / Linux / macOS 演奏端

[下载](#下载) · [预览](#预览) · [安装](#安装) · [演奏](#演奏) · [开发](#开发)

</div>

## 项目简介

ZakoPiano 为 VRChat Humanoid Avatar 添加一架 21 键钢琴。通过轮盘开启钢琴，用实体键盘全局演奏。托盘服务根据 VRChat 的轮盘状态自动启停琴键。角色的手移向对应白键，琴键独立下沉和回弹。琴身的 VRChat 空间音源为 PC 桌面与 SteamVR 旁观者播放琴声，并按距离衰减。

- 三个八度，C3–B5，自然音按原神风物之诗琴的默认键位排列。
- 四音复音。每只手跟随本音区最近按下的琴键，同手和弦的其余琴键也各自下沉发声。
- 支持配置琴高、前后距离、琴体比例、左右手触键偏移和听音距离。
- 钢琴使用单材质顶点颜色和零新增贴图。四个音源共享七个 24 kHz 单声道采样。默认听音范围约 12 米。

## 预览

![ZakoPiano 托盘菜单示意图](docs/preview.png)

托盘菜单示意图。菜单外观随操作系统和桌面主题变化。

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

已安装旧版的 Avatar 可以原地更新：

1. 导入 v0.2.4 的 Avatar 安装包，在 Hierarchy 选中 Avatar 根节点。
2. 打开 **Tools → ZakoPiano → Install on Avatar**。点击 **Fit to Avatar** 加载新版默认琴位，再按需调节 **Keyboard position (local)** 的 Z 值并检查场景预览。曾自定义指尖偏移的 Avatar，可在此重新填入原来的数值。
3. 点击 **Update Installed Piano**，保存场景后重新构建。此操作会更新琴位、手部动画及钢琴音源。
4. 只想修复音频和 Write Defaults 空动画警告时，可直接使用 **Tools → ZakoPiano → Repair Installed Avatar**。如果 SDK 仍提示空动画，请检查 Avatar 其他层中的空片段。

首次安装步骤如下。

1. 用 VRChat Creator Companion 打开使用 Unity 2022.3.22f1 和 Avatars SDK 的工程。安装器参照 SDK 3.10.6 编写。
2. 导入 `.unitypackage`。在场景中选中带 **VRC Avatar Descriptor** 的有效 **Humanoid** Avatar，建议先复制一份作测试。
3. 打开 **Tools → ZakoPiano → Install on Avatar**。用 **Fit to Avatar** 自动定位，在场景预览中按需调整琴的位置、大小和左右手触点。
4. 点击 **Install ZakoPiano**，保存场景。安装器复制现有的 FX、Action、根菜单和参数配置，再在新资产中加入钢琴功能。安装需要一个根菜单空位和 70 位同步参数空间。
5. 使用 **Build & Test** 检查琴体、角色手部姿势及原有 Avatar 功能。随后将 PC 版本上传用于多人测试。已安装后可通过 **Update Installed Piano** 更新琴位和动画。

### 托盘服务

- **Windows**：解压 ZIP 并运行 `ZakoPiano.exe`。图标出现在系统托盘，可能收在折叠区。
- **Linux**：解压并运行 `./ZakoPiano`。需要支持 StatusNotifier/AppIndicator 的托盘，例如 KDE Plasma。使用 evdev 和 uinput，因此在 KDE Wayland 下也使用同一套输入方式。
- **macOS**：解压后运行 `ZakoPiano.app`，图标显示在菜单栏。在 **系统设置 → 隐私与安全性** 中授予应用 **输入监控** 和 **辅助功能** 权限。重新运行应用后再开启钢琴。预发布是未公证的应用包，macOS 可能提示无法验证开发者。
- 可运行 `./ZakoPiano --help` 查看参数。macOS 的可执行文件位于 `ZakoPiano.app/Contents/MacOS/ZakoPiano`。

#### Linux 输入权限

开琴抓取需要读取键盘的 `/dev/input/event*`，并用 `/dev/uinput` 转发其他键。下载附带的规则向当前本地会话授予这些设备的访问权。请以普通桌面用户运行程序。在使用 systemd-logind 的发行版，可按需安装规则：

```sh
sudo modprobe uinput
sudo install -m 0644 70-zakopiano.rules /etc/udev/rules.d/70-zakopiano.rules
sudo udevadm control --reload-rules
sudo udevadm trigger --subsystem-match=input
sudo udevadm trigger --subsystem-match=misc --sysname-match=uinput
```

如果系统仍未授予权限，重新连接键盘或退出并重新登录桌面。组合设备中同时承载鼠标轴的接口会保留给系统。缺少完整琴键的输入设备也保留原样。

#### 局域网控制

macOS 可控制另一台电脑上的 VRChat。将示例地址替换成实际的局域网地址。

| 位置 | 设置 |
| --- | --- |
| VRChat 所在电脑 | Steam 启动选项 `--osc=9000:192.168.1.20:9001`，其中 `192.168.1.20` 是 Mac 的 IP |
| Mac | `./ZakoPiano.app/Contents/MacOS/ZakoPiano --target 192.168.1.10:9000 --listen 192.168.1.20:9001`，其中 `192.168.1.10` 是 VRChat 电脑的 IP |

局域网默认等待轮盘发出的 OSC 状态变化。若已知 VRChat 的 OSCQuery 地址，也可以通过 `--oscquery http://IP:端口` 指定它。

## 演奏

1. 开启托盘服务。在 VRChat 轮盘菜单 **Options → OSC** 中启用 OSC，再在 **Expressions** 打开 **ZakoPiano**。
2. 托盘显示「演奏中」后，直接用实体键盘弹奏。游戏可以继续保持焦点。
3. 按 **Esc**、从 VRChat 轮盘关闭钢琴，或选择托盘的 **收起钢琴**。服务会清理已按下的琴键，恢复正常键盘输入。

| 音区 | Do | Re | Mi | Fa | Sol | La | Si |
| --- | --- | --- | --- | --- | --- | --- | --- |
| C5–B5 | Q | W | E | R | T | Y | U |
| C4–B4 | A | S | D | F | G | H | J |
| C3–B3 | Z | X | C | V | B | N | M |

按键按 QWERTY 的物理位置识别，只有这 21 个位置和 Esc 会在演奏期间被消费。其他键继续交给系统。Linux 对 evdev 键盘短暂独占后转发其他事件，收琴时归还设备。服务发送的 OSC 只包含音符、手部及开关状态。

### MIDI 播放

1. 在托盘点击 **导入 MIDI…**，选择本地 `.mid` 或 `.midi` 文件。支持按节拍计时的 MIDI 0 型和 1 型，文件上限为 16 MiB。Linux 文件选择需要 `kdialog` 或 `zenity`。
2. 点击 **播放 MIDI**。钢琴处于关闭状态时，程序先请求 VRChat 开琴，收到确认后从头播放。
3. 点击 **停止 MIDI** 可立即结束并清空琴键，随后可继续手弹。按 **Esc** 或在游戏里收琴也会停止播放。

音域转换借鉴 [Open Note Block Studio](https://github.com/OpenNBS/NoteBlockStudio/blob/main/scripts/import_midi/import_midi.gml) 的整八度折叠。超出 C3–B5 的音按八度搬回，黑键映射至最近的白键，距离相同时取较低的白键。播放使用 MIDI 的速度变化和音符时序，跳过通用 MIDI 鼓组。超过四音的同时起奏和弦优先保留最低音、最高音和力度较大的内声部。曲目通过现有的 Avatar 音源播放，快速音符和密集和弦的远端听感受 VRChat 同步限制。

### 联调

服务通过 UDP 接收轮盘状态，并尝试用 OSCQuery 读取已经打开的钢琴。在 Linux Steam／Proton 和 Windows 上，服务也会从本机最新的 VRChat 日志读取公布的 OSCQuery 端口，只使用端口数字。托盘会区分等待 OSC、已连接等待开琴、当前 Avatar 无钢琴参数及正在演奏。

若 VRChat 已启动，托盘仍显示「等待 VRChat OSC」，在游戏的 **Options → OSC → Enabled** 开启 OSC，切换到装有 ZakoPiano 的 Avatar，再从 **Expressions** 切换一次 ZakoPiano 的开关。若仍收不到消息，在 Steam 的 VRChat 启动选项加入 `--osc=9000:127.0.0.1:9001`，重启 VRChat。检查 UDP 9000／9001 是否已被其他 OSC 服务占用。VRChat 当前没有原生 macOS 客户端，macOS 下载项是配套服务。

远端通过同步的 Avatar 参数触发琴声。快速同音连击、多人环境下的短音、机械键盘的多键同时按下能力，以及各系统的真实键盘抓取行为，需要按实际设备测试。Avatar 音频也受旁观者的 Avatar 音量、安全设置及世界设置影响。

## 开发

依赖项为 **Go 1.25+**、**Python 3.9+**。演奏程序使用原生托盘和系统输入接口。Linux 可交叉编译 Windows 包。macOS 包需要在安装 Xcode 命令行工具的 Mac 上构建。

```sh
go test ./...
go run ./companion
python3 tools/build.py --avatar-only
python3 tools/build.py --version 0.2.0 --target linux-amd64 --target windows-amd64
# On macOS
python3 tools/build.py --version 0.2.0 --companion-only --target darwin-arm64
```

| 目录 | 内容 |
| --- | --- |
| `avatar/` | Unity 编辑器安装器、手部动画烘焙、低面数琴体和顶点色着色器 |
| `companion/` | 托盘服务、系统键盘抓取、OSC 和四音分配 |
| `tools/` | 原创钢琴采样合成、Unity 导入包、跨平台程序及校验文件构建 |
| `docs/` | 托盘菜单预览和发布说明 |

Unity 端修改后重新构建并导入 .unitypackage。在一个兼容的 PC Avatar 和两个客户端上检查轮盘开关、Esc、双手落点、四音和弦、同音连击、原有菜单及近远听感。

## 参考

- [VRChat OSC Avatar Parameters](https://docs.vrchat.com/docs/osc-avatar-parameters)
- [VRChat Spatial Audio Source](https://creators.vrchat.com/worlds/components/vrc_spatialaudiosource/)
