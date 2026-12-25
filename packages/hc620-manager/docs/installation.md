# 安装与使用指南

本指南包含内核模块和 SPK 的构建步骤，以及在 DSM 上安装和使用 HC620 Manager 的方法。项目的数据风险提示和支持目标见[仓库首页](../../../README.md)。

## 构建 SPK

构建内核模块需要 Linux x86_64 环境、目标 DSM 对应的 Synology GPL 内核源码、平台内核配置、GCC 交叉编译工具链，以及 GNU Make、bc、ed、flex、bison、libelf 和 OpenSSL 开发包。`KERNEL` 指向解包后的内核源码树；`CROSS_COMPILE` 指向对应编译器前缀，末尾带 `-`。

以 DSM 7.2.2 为例，在仓库根目录执行：

```sh
TARGET='versions/7.2/x86_64/5.10.55+/v1000nk'
MODULES='build/7.2/x86_64/5.10.55+/v1000nk'
sh tools/build-modules.sh "$TARGET" "$KERNEL" "$CROSS_COMPILE" "$MODULES"
python3 packages/hc620-manager/build-spk.py --target "$TARGET" --modules "$MODULES"
python3 packages/hc620-manager/verify-spk.py \
  build/spk/HC620Manager-7.2.2-72806-3-v1000nk-r24.spk
```

构建器检查目标标识和模块 SHA-256，交叉编译管理程序，并将 SPK 写入 `build/spk/`。root 服务安装材料包含在 SPK 中，由套件按需部署；输出目录只需分发匹配目标的 `.spk` 文件。其它 DSM 目标需替换为对应的目标目录、模块目录和 SPK 文件名。

编译使用目标目录中由 Git 管理的 `kernel/modules/` 源码快照。更新源码生成器或 ZBC 适配输入后，应在独立目录生成源码，复核差异，再同步更新源码快照。源码来源和许可见 [NOTICE.md](../../../NOTICE.md)。

## 安装和首次启动

1. 确认 DSM 版本、Build、Update、平台和内核与 SPK 目标完全匹配。系统升级后应重新核对；不匹配时不要强行安装或加载模块。
2. 在 DSM 套件中心安装对应的 HC620 Manager SPK，然后启动套件并从 DSM 主菜单打开 HC620 Manager。
3. 首次查看硬盘时，应用会尝试使用当前 DSM 管理员会话。若无法确认权限，按提示授权查看硬盘。该授权只用于读取硬盘清单，不会启动磁盘服务。
4. 首次执行磁盘操作时，应用可能需要安装或启动内置 root 后台服务。按界面提示提供 DSM 本机管理员账号及 SSH sudo 凭据。普通 SPK 本身不授予 root 权限；不要将套件账户加入免密码 sudo 规则。

配套服务安装或启动需要 NAS 本机 SSH 可用。服务未安装或未运行时，磁盘操作无法继续。安装故障排查见[安装与运行排查](install-troubleshooting.md)。

## 管理硬盘

1. 在 HC620 Manager 中按序列号选择硬盘，点击「开启所选」。
2. 核对容量和挂载目录。目录默认使用 Btrfs Label；无卷标时使用 `HC620`，重名时自动追加 `-1`、`-2` 等后缀，也可逐盘修改。
3. 确认操作并按提示完成后台服务授权。应用只启用已有 Btrfs 卷，不初始化空盘；无法确认归属或卷状态的磁盘不会继续处理。
4. 点击「关闭所选」会正常卸载对应卷并关闭自动挂载，保留磁盘数据。若卷忙，先关闭客户端访问再重试。

密码保存时长可选「一次性」或「5分钟」。账号密码只在当前标签页内存中复用，刷新、关闭页面或主动退出后清除。验证码只提交一次；若提示验证失败，请输入最新验证码。共享设备建议使用「一次性」。

## 升级和卸载

安装升级版前，确认 SPK 与 DSM 目标匹配。升级 DSM 前先关闭受管卷；系统升级后再安装相匹配的 SPK，并确认原卷可挂载、文件可读后重新开启自动挂载。

卸载套件前先关闭客户端访问。在 HC620 Manager 中点击「卸载后台服务」，检查影响清单并确认。清理成功后，再从 DSM 套件中心卸载 HC620 Manager。若卷忙或共享归属检查失败，不要强制删除，先按[排查说明](install-troubleshooting.md)处理。

## 从旧版安装迁移

如果检测到旧版 `hc620-sa6400.installer` 配置目录，SPK 会提示旧安装存在，但不会接管旧版管理的磁盘。安装后不要启动后台服务或执行磁盘操作。先备份旧配置、共享权限和挂载目录，关闭客户端访问，并使用原有旧版管理方式安全卸载卷、停用旧服务。确认旧服务停用后，再通过 HC620 Manager 启用已有 Btrfs 卷。迁移期间不要初始化磁盘。

## 相关文档

- [验证记录](verification.md)
- [安装与运行排查](install-troubleshooting.md)
- [SATA 迁移和安全关闭说明](../../../docs/sata-operations.md)
- [套件开发设计](development.md)

