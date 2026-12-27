# 安装与运行排查

## 权限与安装

当前 SPK 使用普通权限套件账户。DSM 对需要 root 的第三方 SPK 有签名限制，旧版在 DSM 7.2.2-72806 Update 3 测试时返回 319，`invalid package privilege content`。因此 SPK 内置 root 服务材料，由 HC620 Manager 在首次操作时按需部署。安装步骤见[安装与使用指南](installation.md)。

root 服务安装需要 NAS 管理员的 SSH sudo 权限。安装普通 SPK 本身不会授予 root 权限。服务未安装或未运行时，套件启动会失败。不要将套件账户加入免密码 sudo 规则。

## 检查服务

由管理员执行以下只读命令。分享日志前请移除账号、地址等敏感信息。

```sh
sudo /usr/syno/bin/synopkg status HC620Manager
sudo systemctl status hc620-manager.service hc620-manager-guard.service
sudo journalctl -u hc620-manager.service -u hc620-manager-guard.service -n 100
sudo tail -n 100 /var/log/packages/HC620Manager.log
sudo tail -n 100 /var/log/synopkg.log
cat /etc.defaults/VERSION
uname -a
```

版本不匹配时核对 DSM 构建号、Update、平台和内核。应用无法打开时检查 DSM 桌面入口和 CGI 权限，查看服务日志。请确认使用 DSM 本地管理员账号。若打开旧版应用会导致桌面退出，请升级至 r36 并关闭旧标签页，从 DSM 桌面重新打开。若后台服务无法核验存储清单，请检查 DSM 的 synowebapi 是否可用。

卷忙时先关闭客户端访问，保留配置并重试。套件中心提示后台服务未清理时，重新启动普通套件，打开「卸载后台服务」。请确认本机 SSH 22 可用且账号有 sudo 权限。如果共享归属不符，先核对共享路径和说明，不要强制删除。若上次中断，重新进入菜单核对剩余卷并重试。成功后再回到套件中心卸载。

## 检测到旧版安装

如果存在旧版 `hc620-sa6400.installer` 配置目录，SPK 会提示检测到旧安装。安装后不要启动或安装配套 root 服务，直到旧服务已安全停用。新后台服务会拒绝接管旧版使用的磁盘，以免两套服务同时操作卷。请按 [迁移步骤](../README.md#从旧脚本迁移) 备份配置和共享设置、安排停机并完成迁移。
