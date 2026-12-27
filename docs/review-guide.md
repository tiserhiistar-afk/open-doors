# Open Doors 1.0.0: guide for the reviewer / 审核说明

Source, tests and test report: https://github.com/tiserhiistar-afk/open-doors

## English

**Test in a few minutes**

1. Install the package and open Open Doors from the desktop. The first picture is there at once: every open port is drawn as a door.
2. After about two minutes the doors also say what answers behind them, for example a web page or SSH.
3. Choose "See an example" at the top right. It shows a NAS with one door too many: the sentence at the top reads "1 door should be closed".
4. Choose a door. A window explains what it is, who can reach it and what to do.
5. Optional, needs a phone on mobile data: choose a door, then "Test from outside", and scan the code.

**Rights.** Own system user `open-doors` without root rights. Hardened systemd unit: `ProtectSystem=strict`, `NoNewPrivileges`,
no capabilities, 128 MB memory limit. Writes only to `/usr/local/open-doors/data`, `/usr/local/open-doors/logs` and its socket
`/var/api/open-doors.sock`. Opens no port. Uses no shared folder.

**Network.** Knocks once a week at each open TCP port of the NAS itself; asks the default gateway for its UPnP port list every 30 minutes, read only; asks 1.1.1.1 by DNS for the public address only when the user starts the test from outside.

**Sign-in.** The page runs in the TOS desktop (iframe) and sends the cookie and `X-Csrf-Token` with every request through
the platform proxy.

**Removal.** Uninstalling stops the service and deletes the program; `data/` stays for a new installation.
`dpkg --purge` deletes everything.

**Known limit.** Port forwards made by hand in the router are visible only if the router lists them.

**What was not tested.** So far the app ran on a stand-in for TOS (Ubuntu 22.04 with systemd and nginx), not on a real NAS.
The program was written with an AI assistant (Claude).

## 中文

**几分钟内完成测试**

1. 安装后从桌面打开 Open Doors。每个已打开的端口都会立即显示为一扇门。
2. 约两分钟后，门上还会显示端口背后的服务，例如网页或 SSH。
3. 点击右上角“查看示例”，可看到一台多开了一扇门的 NAS，顶部提示“应关闭 1 扇门”。
4. 点击任意一扇门，窗口会说明它是什么、谁能到达以及该怎么做。
5. 可选（需要使用移动数据的手机）：打开一扇门，选择“从外部测试”，用手机扫码。

**权限。** 使用独立系统用户 `open-doors`，无 root 权限。systemd 单元已加固：`ProtectSystem=strict`、`NoNewPrivileges`、无特权能力、
内存上限 128 MB。仅写入 `/usr/local/open-doors/data`、`/usr/local/open-doors/logs` 和套接字 `/var/api/open-doors.sock`。不开放端口，不使用共享文件夹。

**网络。** 每周检查一次 NAS 自身打开的 TCP 端口；每 30 分钟以只读方式向默认网关查询 UPnP 端口列表；仅在用户启动外部测试时，通过 DNS 向 1.1.1.1 查询公网地址。

**登录。** 页面在 TOS 桌面内（iframe）运行，每个请求都通过平台代理携带 Cookie 和 `X-Csrf-Token`。

**卸载。** 卸载会停止服务并删除程序；`data/` 会保留，供重新安装时使用。`dpkg --purge` 会删除全部内容。

**已知限制。** 在路由器中手动设置的端口转发，只有在路由器提供列表时才能显示。

**尚未测试。** 目前仅在模拟 TOS 的环境（Ubuntu 22.04、systemd、nginx）中运行过，尚未在真实 NAS 上测试。程序由 AI 助手（Claude）协助编写。
