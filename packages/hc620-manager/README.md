# HC620 Manager

HC620 Manager 是 Synology DSM 上的 HC620 硬盘管理套件。它支持单盘初始格式化、批量开启或关闭自动挂载、设置挂载目录和共享读写用户。每块硬盘独立使用，不加入 DSM 存储池。

## 首次使用

1. 按[仓库首页](../../README.md)核对 DSM 版本、平台、内核和实测接入方式，安装匹配的 SPK。查看硬盘列表使用当前 DSM 管理员的桌面会话。
2. 若列表显示「检查格式」，按提示通过本机 SSH 授权并启动后台服务。安装或升级服务需要 sudo 权限。升级前请关闭受管共享上的文件。
3. 已有 **dm-zoned 上的普通 Btrfs 卷** 时，直接点击「开启所选」。Ubuntu 使用 `mkfs.btrfs -O zoned` 创建的原生 Btrfs Zoned 卷无法直接挂载。
4. r37 起，确认可清空且显示「需要初始化」的硬盘可单独执行「初始格式化」。核对 WWID 并输入完整序列号后，套件会创建 dm-zoned 映射和普通 Btrfs 卷。完成后再勾选新卷，点击「开启所选」。
5. 「关闭所选」会卸载卷并关闭开机自动挂载，保留盘上数据。

> [!WARNING]
> **初始格式化会清除目标盘上的全部数据，无法无损转换原生 Zoned 卷。** 请先备份并验证。未检测到卷标识也不能证明硬盘为空。若提示「格式未确认」，请先排查磁盘和控制器。

## 文档

- [安装、构建与使用](docs/installation.md)
- [SATA 迁移、启停与升级](../../docs/sata-operations.md)
- [安装与运行排查](docs/install-troubleshooting.md)
- [验证记录](docs/verification.md)
- [套件开发设计](docs/development.md)

## 开发辅助

在仓库根目录执行 `python3 packages/hc620-manager/dev-preview.py`，打开[离线界面原型](http://127.0.0.1:8765/prototype/index.html#format)即可体验单盘格式化确认流程。原型使用模拟硬盘，不会访问 NAS 或写入真实设备。请勿输入真实密码。

- [server/](server/) 包含 Go 后台程序、界面资源和单元测试。
- [tests/](tests/) 包含套件生命周期、格式化保护和界面流程测试。
