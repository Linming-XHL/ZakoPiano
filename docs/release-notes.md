ZakoPiano v0.2.2 改进了配套服务对已启动 VRChat 的发现。

- Windows 和 Linux Steam／Proton 可以通过最新的 VRChat 日志获取本地 OSCQuery 端口，补充 mDNS 发现。
- 托盘区分等待 OSC、已连接等待开琴、当前 Avatar 无钢琴参数与演奏中的状态。
- 静默处理 mDNS 内部查询日志，仅在状态变化时输出相关信息。

已安装 v0.2.1 Avatar 的用户只需更新配套服务。
