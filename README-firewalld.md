# Firewalld 端口管理测试版

本分支通过宿主机系统 D-Bus 管理**已运行的 firewalld**，不启动自己的 firewalld，也不在启动时写入旧的 nftables 规则。此版本提供入站端口和宿主机出站目标端口拒绝；原有流控、NAT 和转发管理未迁移，已从菜单隐藏。

## 使用前

- 确认宿主机 firewalld 已运行：`systemctl status firewalld`。如果当前服务已停用，先检查其永久配置和 SSH 放行规则，再决定如何启动；不要在不确认现有网络策略的情况下重载。
- 原项目以前创建的 `inet web-firewall` 表不会被本版本删除。如果它仍存在，它可能继续拦截流量，需要单独检查。Docker 规则同样保持不变。
- 确认宿主机 firewalld、其他现有规则都允许 SSH 和面板的 TCP 8000。保留控制台或其他可恢复访问的途径。
- Compose 挂载宿主机系统 D-Bus，并使用特权容器，面板具备管理主机防火墙的权限。只在可信网络使用，及时更改默认密码。

## 部署

镜像：`ghcr.io/isredjiang/web-firewall:firewalld-0.01`。仓库中的 `compose.yaml` 已包含 D-Bus socket 和 `./config`、`./log` 映射。等待 GitHub Actions 构建成功并确认镜像公开后，在 Compose 文件目录执行：

```sh
docker compose pull
docker compose up -d
docker compose logs --tail=50
```

然后访问 `http://服务器IP:8000`。首次启动会补齐缺失的面板配置和数据库，不覆盖已有文件。宿主机需要提供 `/run/dbus/system_bus_socket`；如系统路径不同，调整 Compose 的左侧挂载路径。默认账号密码见原项目说明，请及时修改。

## 端口和分组

选择 firewalld 区域后，可看到该区域直接允许的端口和简单端口阻止规则，分别显示运行中和永久配置；可添加、编辑或移除 TCP、UDP 端口和端口范围。阻止使用 firewalld 的 reject 富规则，通常只影响新连接；已建立连接或其他规则可能影响最终结果。添加时支持英文逗号分隔，逐项执行；中途失败时之前成功的项目不会撤销。

分组及备注仅为面板整理用途，保存在 `./config/firewalld-groups.json`，不改变 firewalld 区域。现有端口也可以分组；删除分组只解除分组，不删除端口。通过 firewalld 服务、复杂富规则、转发或 Docker 暴露的端口不包含在入站列表中，也不会被入站页面改动。旧项目数据库中的备注不会自动迁移。

添加入站端口或出站规则后，面板会自动执行 firewalld reload；页面顶部也提供手动 reload 按钮。**reload 会丢失 firewalld 中尚未写入永久配置的临时规则**，请先确认 SSH 和已有服务配置。若修改过程中失败，面板会报告错误并在适用时尝试回滚，但仍需手动核对运行和永久状态。

出站规则保存在 `web-firewall-outbound` firewalld 策略中，可添加、编辑或移除指定 TCP/UDP 目标端口的拒绝规则；其余流量在本策略中继续交由其他规则处理。它作用于宿主机发出的流量，不承诺拦截 Docker bridge 容器的转发流量。已有其他出站策略仍可能拦截流量。

## 验证范围

`go test ./internal/firewalld` 使用模拟后端与模拟 D-Bus 响应验证端口、分组和错误回滚；它不能代替在真实 Rocky Linux、SELinux、系统 D-Bus 和 firewalld 环境中的联调。
