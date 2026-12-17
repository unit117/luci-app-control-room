# Control Room · OpenWrt LuCI 的 Mihomo 监控面板

[English](../README.md) · [下载 IPK 和校验文件](https://github.com/unit117/luci-app-control-room/releases/tag/v2.0.0-rc1) · [MIT 许可证](../LICENSE)

想知道哪个节点正在处理流量，或切换节点后为什么还有连接走旧线路？在 **服务 → Control Room** 中打开 **Routing**，可以同时查看策略组、实际出口和仍在使用其他出口的连接数。点击 **History** 可以查看延迟、下载速率和出口切换记录。

`luci-app-control-room` 适用于已在同一台 OpenWrt 路由器上运行 Mihomo（Clash.Meta）的用户。默认只读取本机数据。软件包不包含内核、订阅或代理节点。当前面板使用英文。

![OpenWrt LuCI 中的 Mihomo 出口延迟、下载速率和事件时间线（示例数据）](overview.png)

## 安装 IPK

1. 确认固件使用 `opkg`，并已安装 LuCI、rpcd、UCI 和 ca-bundle。执行 `df -h /overlay`，至少预留 10 MiB 空间。
2. 执行 `opkg print-architecture`，按输出选择完全匹配的 `aarch64_cortex-a53`、`aarch64_generic` 或 `x86_64`。当前版本是未签名的候选版，没有 APK 包。请勿强制安装不匹配的架构。
3. 将一个 IPK 和同一版本的 `SHA256SUMS` 复制到路由器的空目录，进入该目录后运行[校验和安装命令](../README.md#install)。
4. 默认连接 `127.0.0.1:9090`。如果控制器需要认证，将现有密钥以单行形式保存在 `/etc/controlroom/secret`。目录和文件都应归 root 所有，权限分别为 0700 和 0600。无需向局域网开放控制器端口。
5. 在 `/etc/config/controlroom` 中调整端口等[配置项](../README.md#configuration)，保存后执行 `/etc/init.d/controlroom restart`，再重新登录 LuCI。只需重启监控服务。

## 网页打开慢，先看哪几项？

- **Routing** 显示当前选择和连接实际使用的出口。旧连接可能沿用之前的节点，可以发起一次新请求来对比。
- **Overview** 中的速率来自连接计数器。空闲时速率低很正常。延迟曲线有缺口，表示缺少近期测量数据。
- 按需启用 `probes` 后，可以比较 DNS、TCP 连通性和 HTTPS 首字节时间（TTFB）。**Routed web** 使用路由器自身的路由规则，也可能经过透明代理。**Explicit proxy** 需要把 `proxy_port` 设为本机回环地址上可用的 HTTP 或混合代理端口。
- **Disney+** 只检查首页可达性，无法判断地区、账号或实际播放情况。路由器和终端可能使用不同的分流规则。

[主动探测](../README.md#measurements-and-privacy)会向外部服务发送请求。监控数据保存在内存中，重启后清空。只有受信任的管理员才应查看设备地址、主机名和节点列表。

如果已有其他工具管理策略组，请保持手动切换和自动故障转移关闭。设备规则只会导出为 YAML 片段，需自行审核合并。[卸载方法](../README.md#uninstall)
