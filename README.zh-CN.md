# ZUI · 自建 ZeroTier Planet，搭建 ZeroTier 私有根节点服务

[English](README.md) | **简体中文**

ZUI 是一个用于在 Linux 上搭建私有根节点服务、管理自托管 ZeroTier 控制器的 Web 控制台。自定义 Planet 指定了 ZeroTier One 要联系的根节点。你可以通过 ZUI 为自己的根节点生成签名的 `planet` 文件，并分发给设备。

你也可以在控制台创建网络、授权设备、查看设备的连接方式。Web 界面内嵌在 `zerotier-zui` 可执行文件中。ZeroTier One 独立运行，停止 ZUI 后仍会继续提供网络服务。

## 特性

- **私有根节点服务**支持在一个 Planet 中配置 1 至 4 个根节点。每项配置包含该节点的 ZeroTier 公共身份，以及设备可达的 IP 地址和端口。
- **管理网络与节点**时，可按名称或 ID 查找网络、分享加入链接，查看 IPv4 直连网段与在线节点数。你可以为私有网络中的节点授权或分配 IP，并在有数据时查看直连或中继状态、延迟和客户端版本。
- **网络配置**支持管理路由、IPv4 和 IPv6 地址池、DNS 服务器、MTU、多播和广播设置。
- **路由规则**使用 CodeMirror 编辑。校验草稿会高亮错误行，保存后规则对当前网络生效。
- **服务控制**支持在控制台启动、停止或重启本机 ZeroTier One。
- **登录与外观**支持管理密码、可选的两步验证（2FA）、英文和简体中文。主题与语言偏好由各浏览器保存。

## Web 管理端

**网络概览** · 网络 ID、IPv4 网段与在线节点数。

![明亮主题的网络列表，显示网络名称、ID、CIDR 和在线节点数](screenshot/home.png)

**暗黑主题** · 同一网络列表在暗黑模式下的外观。

![暗黑主题下的网络概览](screenshot/darken.png)

**节点管理** · 查看授权状态、已分配地址和连接方式。

![节点列表中的授权开关、IP 地址和连接状态](screenshot/node.png)

**网络配置** · 编辑网络设置和管理路由。

![网络配置页的分组导航和管理路由表](screenshot/config.png)

**路由规则** · 编辑并校验当前网络的流量规则。

![路由规则编辑器中的网络策略与校验操作](screenshot/rules.png)

## 快速开始

1. 在 Linux amd64 主机安装带控制器功能的 ZeroTier One。运行 ZUI 的账号需要能访问守护进程的运行目录，并读取其中的 `authtoken.secret`。
2. 将 Linux amd64 版 `zerotier-zui` 放到主机上。如需从源码构建，请参阅[开发](#开发)。在可执行文件所在目录启动 ZUI。

   ```sh
   chmod +x ./zerotier-zui
   ./zerotier-zui -data ./zui-data
   ```

3. 在该主机打开 <http://127.0.0.1:8080>。首次启动时，ZUI 会生成随机管理密码并写入 `./zui-data/config.json` 的 `security.password` 字段。使用该密码登录后，可在「设置 → 安全」修改密码并启用两步验证。
4. 如果 ZeroTier One 已停止，在「设置 → ZeroTier」中启动它。返回首页，选择「创建网络」。对于私有网络，先让设备通过网络 ID 或分享链接加入，再到「节点管理」中为它授权。

运行 `./zerotier-zui -v` 查看版本，运行 `./zerotier-zui -h` 查看全部启动参数。「设置 → ZUI」也会显示当前运行的服务端版本。

### 搭建私有根节点服务

1. 打开「设置 → Planet」，点击「管理」。为每个根节点填入其 `identity.public` 文件的内容，并按 `IP/端口` 格式填写设备可达的地址，例如 `203.0.113.10/9993`。
2. 点击「生成并重启」。ZUI 会签发 Planet，替换本机 ZeroTier One 运行目录中的 `planet` 文件，并重启本机 ZeroTier One。
3. 点击「复制地址」分发根文件。在其余根节点和需要接入此 Planet 的客户端上，将文件下载为 `planet`，放入各自的 ZeroTier One 运行目录，然后重启对应的 ZeroTier One 服务。

## 常见问题

**ZUI 如何找到 ZeroTier One？**

| 项目 | 查找顺序 |
| --- | --- |
| 程序 | `./zerotier-one` → `/usr/bin/zerotier-one` → `/usr/sbin/zerotier-one` |
| 运行目录 | `./one-data` → `/var/lib/zerotier-one` |

这里的 `./` 指 **ZUI 可执行文件所在目录**。若使用该目录下的 `one-data`，其中需有有效的节点私有身份，或可供首次启动使用的有效 `local.conf` 或 `planet`。在「设置 → ZeroTier」可以分别指定程序路径和运行目录，相对路径也从 ZUI 可执行文件所在目录解析。要恢复自动识别，先停止 ZUI，从 `config.json` 中删除对应的 `zerotier.path` 或 `zerotier.home` 字段后重新启动。

**如何从其他设备访问，或使用 HTTPS？**

ZUI 默认监听本机回环地址。需要局域网访问时，以 `./zerotier-zui -data ./zui-data -bind 0.0.0.0` 启动。显式指定的 `-bind` 和 `-port` 会保留到下次启动。如需 HTTPS，可让 ZUI 继续监听回环地址，把下面的 `location` 放进已配置 TLS 证书的 Nginx `server` 块。

```nginx
location / {
    proxy_pass http://127.0.0.1:8080;
    proxy_set_header Host $http_host;
    proxy_set_header X-Forwarded-Proto $scheme;
}
```

**修改端口何时生效？**

在「设置 → ZUI」保存的 Web 端口会在下次启动 ZUI 时生效。在「设置 → ZeroTier」保存的端口会写入守护进程的 `local.conf`，重启 ZeroTier One 后生效。

**遗失两步验证器后如何登录？**

先停止 ZUI，再使用原数据目录清除两步验证绑定。重新启动 ZUI 后即可使用原管理密码登录。

```sh
./zerotier-zui -data ./zui-data -reset-2fa
./zerotier-zui -data ./zui-data
```

**应将哪个 Planet 下载地址发给远程设备？**

使用远程设备可访问的地址打开 ZUI，再到「设置 → Planet」点击「复制地址」。得到的 `/planet` 链接使用当前访问的主机和端口，设备无需登录即可下载。请在 ZUI 数据目录中保留 `planet-signing.key`，以便后续签发同一 Planet 的更新。

## 开发者

### 技术原理

Svelte 前端使用 Bits UI 和 Lucide，通过同源 API 与 Go 服务端通信。Go 将 `web/dist` 中的生产资源嵌入程序，通过 ZeroTier 本机 API 查询网络、成员和对等节点的连接状态，并提交配置更改。规则编辑器与服务端使用同一 ZeroTier 规则编译器进行校验。

| 存储位置 | 内容 |
| --- | --- |
| ZeroTier One 运行目录 | 节点身份、控制器管理的网络和成员、当前使用的 Planet 文件。运行中的守护进程提供实时连接路径和延迟。 |
| ZUI 数据目录的 `config.json` | Web 监听配置、会话有效期、自定义 ZeroTier 路径、管理密码和两步验证设置。文件权限为 `0600`。 |
| ZUI 数据目录的 `zui.db` | 按网络 ID 保存的描述与可编辑的规则原文。 |

登录会话保存在内存中，重启 ZUI 后需要重新登录。默认会话有效期为 12 小时，可设为 1–480 小时。浏览器会随 API 请求发送所选语言，服务端以对应语言返回提示。

### 开发

构建 Linux amd64 程序需要 Go 1.26 或更高版本、Node.js 22.12+ 或 24、npm 和 Make。以下命令在仓库根目录执行。

```sh
npm --prefix web ci
make build
./build/linux-amd64/zerotier-zui -data ./zui-data
```

安装 Web 依赖后，可用 Vite 启动开发服务，在浏览器中用示例网络调试界面。

```sh
npm --prefix web run dev
```

打开 Vite 输出的地址，选择「进入演示」，或使用 `ZUI-demo-2026` 登录。Mock 将变更保存在浏览器中，无需本机运行 ZeroTier 服务。

运行 Go 测试前，先完成一次构建，以生成嵌入程序的 Web 资源。竞态检测需要 C 编译器。首次运行浏览器测试需为 Playwright 安装 Chromium。

```sh
(cd web && npx playwright install chromium)
go test -race ./...
npm --prefix web run check
npm --prefix web run test:review
```

可选的守护进程集成测试使用临时运行目录和端口。要启用它，请将 `ZUI_TEST_ZEROTIER` 设为 `zerotier-one` 可执行文件的绝对路径，并将 `zerotier-idtool` 放在同一目录。

项目源码分为 [Go 程序入口](cmd/zerotier-zui)、[后端实现](internal/server)和 [Web 管理端](web/src)。
