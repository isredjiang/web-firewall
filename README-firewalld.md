# Firewalld 端口管理测试版

本分支通过宿主机系统 D-Bus 管理**已运行的 firewalld**，不启动自己的 firewalld，也不在启动时写入旧的 nftables 规则。不会自动删除或迁移任何已有规则。此版本只提供入站区域端口管理；原有出站、流控、NAT 和转发管理未迁移，已从菜单隐藏。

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

选择 firewalld 区域后，可看到该区域直接配置的端口，分别显示运行中和永久配置；可添加或移除 TCP、UDP 端口和端口范围。添加时支持英文逗号分隔，逐项执行；中途失败时之前成功的项目不会撤销。

分组仅为面板整理用途，保存在 `./config/firewalld-groups.json`，不改变 firewalld 区域。现有端口也可以分组；删除分组只解除分组，不删除端口。通过 firewalld 服务、富规则、转发或 Docker 暴露的端口不包含在直接端口列表中，也不会被本页面改动。

运行配置和永久配置分别修改，不调用全局 reload。若第二步失败，会尝试回滚第一步；若回滚也失败，错误会要求手动核对。与其他工具同时更改相同端口可能导致状态发生变化，应刷新页面核对。

## 验证范围

`go test ./internal/firewalld` 使用模拟后端与模拟 D-Bus 响应验证端口、分组和错误回滚；它不能代替在真实 Rocky Linux、SELinux、系统 D-Bus 和 firewalld 环境中的联调。
