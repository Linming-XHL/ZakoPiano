ZakoPiano v0.2.1 修复了 Avatar 的止音状态未初始化音频列表、触发 VRChat SDK 构建空引用的问题。

已安装旧版的 Avatar 可以在原项目中修复：

1. 导入此版本的 Avatar `.unitypackage`。
2. 在 Hierarchy 选中装有 ZakoPiano 的 Avatar。
3. 执行 **Tools → ZakoPiano → Repair Installed Avatar**，然后重新构建。

v0.2.0 托盘服务可继续使用。此次修改参照 SDK 3.10.6 的校验代码进行了静态核对，尚未在实际 Avatar 工程中复测。
