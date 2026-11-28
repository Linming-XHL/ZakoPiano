ZakoPiano v0.3.0 加入 MIDI 播放。托盘提供 **导入 MIDI…**、**播放 MIDI** 和 **停止 MIDI**。

歌曲按 MIDI 速度变化播放，采用整八度折叠将超出范围的音符搬入 C3–B5，并将黑键映射到邻近白键。播放通过现有四路 Avatar 音源，已安装的 v0.2.4 Avatar 可直接配合新版托盘程序使用。

Linux 文件选择需要 kdialog 或 zenity。发布前已验证 MIDI 解析、音域折叠、四音和弦、OSC 开琴确认和停止清键。VRChat 实际多人同步听感仍待实机验证。
