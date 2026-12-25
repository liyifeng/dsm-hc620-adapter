# HC620 Manager

HC620 Manager 是运行于 Synology DSM 的图形套件，用于管理 HC620 SATA 硬盘上的已有 Btrfs 卷和自动挂载。支持多盘选择、挂载目录设置、共享权限用户及操作记录。当前不会初始化空盘。

开始使用前，请阅读 [安装与使用指南](docs/installation.md)。项目风险和支持目标见[仓库首页](../../README.md)。

## 文档

- [安装、构建与使用](docs/installation.md)
- [SATA 迁移、启停与升级](../../docs/sata-operations.md)
- [安装与运行排查](docs/install-troubleshooting.md)
- [验证记录](docs/verification.md)
- [套件开发设计](docs/development.md)

## 开发辅助

- `prototype/index.html`：离线界面原型。
- `python3 packages/hc620-manager/dev-preview.py`：在本机启动原型预览，访问 `http://127.0.0.1:8765`。
- `server/`：Go 后台程序及测试。
- `tests/`：套件生命周期和界面流程测试。
