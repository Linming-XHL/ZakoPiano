ZakoPiano v0.2.0 将演奏端换成系统托盘服务。

- VRChat 轮盘开启钢琴后自动启动全局演奏键位。Esc 清掉琴键并向 Avatar 发送关琴。
- 捕获范围为 21 个实体琴键和 Esc。Windows 和 macOS 将其余事件交给系统，Linux 使用 uinput 转发其余键盘事件。
- Linux 下载附带可选的 udev 规则。macOS 需要允许输入监控和辅助功能。
- 继续提供同版本的 VRChat Avatar 安装包。旧版 Avatar 使用同一 OSC 协议，可与新版服务联用。

本版本为预发布。真实 Wayland、Windows、macOS 键盘与双客户端 VRChat 环境仍需实机验证。
