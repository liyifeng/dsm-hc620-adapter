# DSM 开发与验证记录

本文记录构建环境、验证结论及其边界。测试设备的连接地址、账号和凭据不属于项目文档内容。实机数据操作前应参考[风险评估](risk-assessment.md)和[SATA 直挂操作说明](sata-operations.md)。

## 我的硬盘需要初始化吗？

套件使用 **dm-zoned 管理顺序写入，在映射设备上挂载普通 Btrfs 卷**。在 Ubuntu 上直接对物理盘执行 `mkfs.btrfs -O zoned` 创建的是原生 Btrfs Zoned 卷。当前套件无法直接挂载这种卷，也无法将其无损转换为本项目的布局。

r37 起，硬盘列表会根据检测结果提示下一步操作。

| 列表提示 | 建议操作 |
| --- | --- |
| 可启用 | 已有本项目的 dm-zoned 和普通 Btrfs 卷时，勾选硬盘并点击「开启所选」。 |
| 需要初始化 · 原生 Btrfs Zoned | 盘上已有原生文件系统。请先备份并验证数据，确认可以清盘后再使用「初始格式化」。 |
| 需要初始化 · 未检测到卷标识 | 抽查的盘头为零，仍可能存在数据。仅在确认可以清盘时使用「初始格式化」。 |
| 无法直接挂载 · F2FS 等或未知文件系统 | 需要保留数据时请先备份。仅在确认可清空整盘后使用「强制格式化」。 |
| 格式未确认 | 套件不提供格式化按钮。先检查磁盘来源、控制器和元数据，避免覆盖已有数据。 |


## 验证目标

| DSM 目标 | 内核与平台 | 验证环境和范围 |
| --- | --- | --- |
| 7.1.1-42962 Update 2 | `5.10.55+` / `epyc7002` | 虚拟机模块构建、加载和基础服务检查；未连接 HC620 实盘。 |
| 7.2.2-72806 Update 3 | `5.10.55+` / `v1000nk` | 虚拟机模块和服务检查；另有 7.2 物理机 HC620 挂载及写入记录，见[验证记录](../packages/hc620-manager/docs/verification.md)。 |
| 7.3.2-86009 Update 6 | `5.10.55+` / `v1000nk` | 虚拟机模块构建和基础服务检查；未连接 HC620 实盘。 |
| 7.4.1-90080 Update 2 | `5.10.55+` / `epyc7002` | 按对应目标构建；实机验证状态及限制见[验证记录](../packages/hc620-manager/docs/verification.md)。 |

## 虚拟机检查

| 项目 | 7.1 | 7.2 | 7.3 |
| --- | --- | --- | --- |
| 两枚内核模块分别构建 | 通过 | 通过 | 通过 |
| 与同机原生模块比较结构尺寸和 init/exit 入口偏移 | 一致 | 一致 | 一致 |
| 模块加载、`hc620-zoned v2.0.0` 注册和卸载 | 通过 | 通过 | 通过 |
| systemd unit 校验 | 通过 | 通过 | 通过 |
| 隔离挂载命名空间中的只读占位与普通文件保护 | 通过 | 通过 | 通过 |

这些虚拟机没有 HM-SMR 硬盘。测试不能证明实盘设备识别、区域读写、原卷挂载、多盘并发、掉电恢复或长时间写入行为。源码能够编译、模块能够加载，也不能代替目标 DSM 上的实盘验证。现有实机记录不能外推到不同平台、内核或 DSM 更新。

## 构建输入来源

- **DSM 7.1**：使用官方 42962 `epyc7002` Linux 5.10 源码和 GCC 8.5 工具链。生成器适配该版本的 SCSI 探测、命名和移除逻辑。旧链接器处理 ELF 压缩 DWARF 段失败，该目标关闭 DWARF 调试信息并保留 ORC。[42962 GPL 源码档案](https://archive.synology.com/download/ToolChain/Synology%20NAS%20GPL%20Source/7.1.1-42962) · [7.1 工具链](https://archive.synology.com/download/ToolChain/toolchain/7.1-42661)
- **DSM 7.2**：使用官方 72806 `epyc7002` 路径发布的 Linux 5.10 源码树。该源码包缺少 `v1000nk` 配置，因此从对应官方开发套件提取 `.config` 和 `Module.symvers`。配置在版本目录中由 Git 管理，符号表留在本地构建输入。使用官方 `v1000nk` GCC 12.2 构建。[72806 GPL 源码档案](https://archive.synology.com/download/ToolChain/Synology%20NAS%20GPL%20Source/7.2-72806) · [7.2 开发套件](https://archive.synology.com/download/ToolChain/toolkit/7.2) · [7.2 工具链](https://archive.synology.com/download/ToolChain/toolchain/7.2-72806)
- **DSM 7.3**：使用官方 86009 `v1000nk` 源码、配置及 GCC 12.2 工具链。生成器适配这一版 SCSI 设备移除回调。[86009 GPL 源码档案](https://archive.synology.com/download/ToolChain/Synology%20NAS%20GPL%20Source/7.3-86009) · [7.3 工具链](https://archive.synology.com/download/ToolChain/toolchain/7.3-86009)
- **DSM 7.4**：许可和源码来源见[项目 NOTICE](../NOTICE.md)。

已记录的构建输入校验值：

| 输入 | SHA-256 |
| --- | --- |
| 7.1 内核源码 | `96a6a6f05b7fb126612947c011966bf678d75478d82a7dfb435afd2e43dc803e` |
| 7.1 工具链 | `ec341c279ba0595d24c78c48690560dfcf6b75b45d17ec94e2c3f34e68d8befc` |
| 7.2 内核源码 | `b1ef589d9370a543230b69046205e1489cd71a2bfcc7dacbc7752d8478e4bc92` |
| 7.2 工具链 | `d6bde6e430167921769e723ff8c1a6e0b5bd0a9df100870146ed2e06bfff707c` |
| 7.2 `v1000nk` 开发套件 | `9540d414a1102992cd41053e69a3a5003715f368aa840dd0a7afdd12400db883` |
| 7.2 `v1000nk` 内核配置 | `ce8634b470e094a146489c05a625409c009c222ed6a8f50639d6ada2885ae7af` |
| 7.2 `v1000nk` 符号表 | `da770052118c45e1abe06ee0ae3a370387c1f1cea34a80b21827f325b9d3100a` |
| 7.3 内核源码 | `f6984b9133b62c67c24541c180fdcc1c7cc23671de41a45aad23c1f71cc55161` |
| 7.3 工具链 | `95e755d0ab08ba073bce78ed26467d9ff70a86e8b5566808e7d49f1c6a346758` |

