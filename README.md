<div align="center">

# RustDesk API Panel

*为自建 RustDesk 服务器提供 API、Web 管理后台与网页版客户端，附带登录鉴权、审计日志与安全加固*

[简体中文](./README.md) | [English](./README_EN.md)

[![License](https://img.shields.io/badge/license-MIT-blue)](./LICENSE)
[![Go](https://img.shields.io/badge/go-1.23-00ADD8)](https://go.dev/)
[![Gin](https://img.shields.io/badge/gin-1.10.0-lightBlue)](https://github.com/gin-gonic/gin)
[![GORM](https://img.shields.io/badge/gorm-1.25.10-green)](https://gorm.io/)

</div>

## 📖 简介

[RustDesk](https://rustdesk.com/) 自建服务器（hbbs / hbbr）本身只做 ID 注册与中继，没有账号体系。本项目用 Go 实现了 RustDesk 客户端所需的 API，并提供配套的 Web 管理后台和网页版客户端：用户、设备、地址簿、群组、审计记录都可以在浏览器里管理，客户端登录后自动同步 ID 服务器、中继服务器和 Key。

- **一套服务顶三件**：PC 端 API + Web Admin + Web Client，单二进制部署，默认 SQLite，无需额外数据库。
- **面向内网与合规场景**：支持 LDAP（AD / OpenLDAP）、OAuth（GitHub / Google / OIDC）、登录与连接审计、文件传输审计。
- **对齐 RustDesk 1.5.x**：支持新的 `audit/alarm` 告警上报、按 `nonce` 幂等去重、会话备注等接口。

## 🙏 上游与致谢

本项目是 [lejianwen/rustdesk-api](https://github.com/lejianwen/rustdesk-api) 的衍生版本。**核心功能、Web 管理后台、Web Client、数据库模型与绝大多数提交均由原作者 [lejianwen](https://github.com/lejianwen) 及上游贡献者完成**，没有他们的工作就没有这个项目。

- 上游仓库：<https://github.com/lejianwen/rustdesk-api>
- 上游前端：<https://github.com/lejianwen/rustdesk-api-web>
- 配套服务端：<https://github.com/lejianwen/rustdesk-server>

本仓库在上游基础上追加了安全加固与 RustDesk 1.5.x 审计接口（见[功能特性](#-功能特性)），并通过 Gitee 镜像分发。遇到通用问题请优先查阅上游 [WIKI](https://github.com/lejianwen/rustdesk-api/wiki) 与 Issue。

## ✨ 功能特性

- **PC 端 API**
  - 登录、地址簿、群组、Peer 管理，兼容 Personal 版接口（`rustdesk.personal` / `RUSTDESK_API_RUSTDESK_PERSONAL`）
  - 授权登录：GitHub、Google、OIDC、Web 后台单点登录
  - LDAP 登录（AD 与 OpenLDAP 均已验证），校验失败回落到本地用户
  - i18n：`en`、`zh-CN`、`zh-TW`、`es`、`fr`、`ko`、`ru`
- **Web 管理后台**（`/_admin/`）
  - 用户、设备、地址簿、标签、群组、OAuth 管理
  - 登录日志、连接日志、文件传输日志
  - 服务端指令控制：简易模式（图形化）与高级模式（自定义命令）
  - 一键跳转 Web Client，或生成临时分享链接给游客
- **Web Client**（`/webclient/`）
  - 自动获取 API Server、ID Server、Relay 与 Key
  - 登录后自动同步地址簿，游客可通过分享链接直连设备
- **审计与安全（本仓库新增）**
  - `/api/audit/alarm` 告警入库；审计记录按 `nonce` 去重并生成 `guid`
  - `GET /audit/conn/active` 查询活跃会话、`PUT /api/audit` 写入会话备注
  - 未认证接口 IP 令牌桶限流（heartbeat / sysinfo / audit / OIDC / 注册 / 分享）
  - 上传文件名清洗防路径穿越；日志不再记录 URL query，避免 OAuth code 泄露
  - `jwt.key` 未配置时自动生成 64 位随机密钥并持久化到 `data/jwt.key`
  - Docker / systemd / deb 包均以非 root 用户运行
- **CLI**
  - 重置管理员密码、重置任意用户密码

## 🖼️ 界面预览

| 管理员后台 | 普通用户后台 |
|------------|--------------|
| ![管理员后台](./docs/web_admin.png) | ![普通用户后台](./docs/web_admin_user.png) |

| PC 端登录 | PC 端地址簿 | 群组 |
|-----------|-------------|------|
| ![PC 登录](./docs/pc_login.png) | ![地址簿](./docs/pc_ab.png) | ![群组](./docs/pc_gr.png) |

| 服务端指令（简易模式） | 服务端指令（高级模式） | OAuth 配置 |
|------------------------|------------------------|------------|
| ![简易模式](./docs/rustdesk_command_simple.png) | ![高级模式](./docs/rustdesk_command_advance.png) | ![OAuth](./docs/web_admin_oauth.png) |

## 🚀 快速开始

### 环境要求

| 依赖 | 版本 | 说明 |
|------|------|------|
| Go | >= 1.23 | 源码编译必需；官方二进制无需 |
| SQLite | 内置 | 默认数据库，零配置 |
| MySQL / PostgreSQL | 5.7+ / 12+ | 可选，通过 `gorm.type` 切换 |
| Node.js | >= 18 | 仅编译管理后台前端时需要 |
| 操作系统 | Linux（amd64 / arm64 / armv7l）、Windows amd64 | 见 CI 构建矩阵 |

### 方式一：Docker 运行

```bash
docker run -d --name rustdesk-api -p 21114:21114 \
  -v $PWD/rustdesk_api/data:/app/data \
  -e TZ=Asia/Shanghai \
  -e RUSTDESK_API_LANG=zh-CN \
  -e RUSTDESK_API_RUSTDESK_ID_SERVER=192.168.1.66:21116 \
  -e RUSTDESK_API_RUSTDESK_RELAY_SERVER=192.168.1.66:21117 \
  -e RUSTDESK_API_RUSTDESK_API_SERVER=http://192.168.1.66:21114 \
  -e RUSTDESK_API_RUSTDESK_KEY=<key> \
  registry.cn-hangzhou.aliyuncs.com/alidock_svc/rustdesk-api:latest
```

或使用仓库内的 `docker-compose.yaml`：

```bash
docker compose up -d
```

> 镜像默认来自阿里云容器镜像服务 `registry.cn-hangzhou.aliyuncs.com/alidock_svc/rustdesk-api`。如需使用本仓库自建的版本，先执行 `./build.sh` 生成 `release/`，再用根目录 `Dockerfile` 自行构建镜像。

启动后通过日志查看首次生成的管理员密码：

```bash
docker logs rustdesk-api | grep "Admin Password"
```

### 方式二：下载 Release

从 [Releases](https://github.com/lejianwen/rustdesk-api/releases) 下载对应平台压缩包，解压后直接运行 `apimain`（Windows 为 `apimain.exe`）。

运行目录下必须存在 `conf`、`resources`、`docs` 三个目录；如需在其他路径运行，用 `-c` 与 `RUSTDESK_API_GIN_RESOURCES_PATH` 指定绝对路径：

```bash
RUSTDESK_API_GIN_RESOURCES_PATH=/opt/rustdesk-api/resources \
  ./apimain -c /opt/rustdesk-api/conf/config.yaml
```

### 方式三：源码编译

管理后台前端以 **git 子模块** 形式存放在 `resources/rustdesk_api_web/`，克隆时请一并拉取：

```bash
git clone --recurse-submodules git@gitee.com:toluckykoi/rustdesk_api_panel.git
# 如果已经克隆过，补拉子模块：
git submodule update --init --recursive

cd rustdesk_api_panel

go mod tidy
# 可选：生成 Swagger 文档需要 swag
go install github.com/swaggo/swag/cmd/swag@latest
```

然后执行 `./build.sh`（Linux）或 `build.bat`（Windows），脚本会自动编译子模块中的前端，并把产物复制到 `resources/admin/`，无需手动操作。

编译并运行：

```bash
# Linux
./build.sh
# Windows
build.bat

# 或直接运行（开发调试）
go run cmd/apimain.go
```

`build.sh` / `build.bat` 会把二进制、`resources`、`docs`、`conf` 一并输出到 `release/` 目录。

#### 编译后运行

`release/` 是自包含的运行目录，配置中的 `gin.resources-path`、日志 `logger.path`、SQLite 数据库 `./data/rustdeskapi.db` 等均为相对当前工作目录的路径，**请先进入 `release/` 再启动**：

```bash
cd release

# Linux
./apimain
# Windows
apimain.exe
```

启动后在浏览器访问（默认监听 `0.0.0.0:21114`）：

- 管理后台：`http://<服务器IP>:21114/_admin/`
- Web Client：`http://<服务器IP>:21114/webclient/`
- PC 端 API 地址：`http://<服务器IP>:21114`

首次启动会在控制台输出随机生成的管理员密码（见[首次登录](#首次登录)），并自动创建 `data/rustdeskapi.db`、`data/jwt.key` 与 `runtime/log.txt`。

常用启动方式：

```bash
# 指定配置文件（绝对路径）
./apimain -c /opt/rustdesk-api/conf/config.yaml

# 通过环境变量覆盖配置（前缀 RUSTDESK_API_，配置路径的 . 与 - 转为 _ 并大写）
RUSTDESK_API_RUSTDESK_ID_SERVER=192.168.1.66:21116 \
RUSTDESK_API_RUSTDESK_RELAY_SERVER=192.168.1.66:21117 \
RUSTDESK_API_RUSTDESK_API_SERVER=http://192.168.1.66:21114 \
RUSTDESK_API_RUSTDESK_KEY=<key> \
./apimain
```

> 提示：如果不在 `release/` 目录下运行，需用 `-c` 指定配置文件绝对路径，并通过 `RUSTDESK_API_GIN_RESOURCES_PATH` 指定 `resources` 绝对路径，否则会找不到静态资源、模板与 i18n 文件。后台常驻可用仓库内的 `systemd/rustdesk-api.service`。

### 首次登录

打开 `http://<your server[:port]>/_admin/`，用户名为 `admin`，密码在首次启动时随机生成并**仅打印在控制台 stdout**（不写入持久化日志文件）：

```
Admin Password Is: xxxxxxxxxxxxxxxx
```

![初始化管理员密码](./docs/init_admin_pwd.png)

> 安全提示：初始密码只在首次建库时生成一次，请立即登录并修改；日志采集系统不会记录该密码。

忘记密码时用 CLI 重置（新密码长度需 ≥ 8 且不能为常见弱密码）：

```bash
./apimain reset-admin-pwd <new-pwd>
```

### 与 RustDesk 服务端搭配

推荐配合 [lejianwen/rustdesk-server](https://github.com/lejianwen/rustdesk-server)（官方 rustdesk-server 的 fork，解决了 API 连接超时，可强制登录后再发起连接，支持客户端 WebSocket）。使用 `s6` 合并镜像时，API 与 hbbs/hbbr 同容器运行：

```yaml
services:
  rustdesk:
    image: registry.cn-hangzhou.aliyuncs.com/alidock_svc/rustdesk-server-s6:latest
    ports:
      - 21114:21114
      - 21115:21115
      - 21116:21116
      - 21116:21116/udp
      - 21117:21117
      - 21118:21118
      - 21119:21119
    environment:
      - RELAY=<relay_server[:port]>
      - ENCRYPTED_ONLY=1
      - MUST_LOGIN=N
      - TZ=Asia/Shanghai
      - RUSTDESK_API_RUSTDESK_ID_SERVER=<id_server[:21116]>
      - RUSTDESK_API_RUSTDESK_RELAY_SERVER=<relay_server[:21117]>
      - RUSTDESK_API_RUSTDESK_API_SERVER=http://<api_server[:21114]>
      - RUSTDESK_API_KEY_FILE=/data/id_ed25519.pub
      - RUSTDESK_API_JWT_KEY=<jwt key>
    volumes:
      - /data/rustdesk/server:/data
      - $PWD/rustdesk_api/data:/app/data
    restart: unless-stopped
```

## ⚙️ 配置说明

配置文件：[`conf/config.yaml`](./conf/config.yaml)。所有配置项都可以用环境变量覆盖，变量名为 `RUSTDESK_API_` + 配置路径（`.` 与 `-` 转 `_`，全大写），例如 `app.web-client` → `RUSTDESK_API_APP_WEB_CLIENT`。

### 常用配置项

| 配置项 | 环境变量 | 默认值 | 说明 |
|--------|----------|--------|------|
| `lang` | `RUSTDESK_API_LANG` | `zh-CN` | 界面语言，可选 `en`、`zh-CN`、`zh-TW` 等 |
| `app.web-client` | `RUSTDESK_API_APP_WEB_CLIENT` | `1` | 是否启用 Web Client |
| `app.register` | `RUSTDESK_API_APP_REGISTER` | `false` | 是否开放注册 |
| `app.register-status` | `RUSTDESK_API_APP_REGISTER_STATUS` | `1` | 新用户默认状态，`1` 启用 / `2` 禁用 |
| `app.captcha-threshold` | `RUSTDESK_API_APP_CAPTCHA_THRESHOLD` | `3` | 验证码阈值：`<0` 关闭、`0` 始终启用、`>0` 失败 N 次后启用 |
| `app.ban-threshold` | `RUSTDESK_API_APP_BAN_THRESHOLD` | `10` | 同 IP 失败 N 次后封禁，`0` 关闭 |
| `app.disable-pwd-login` | `RUSTDESK_API_APP_DISABLE_PWD_LOGIN` | `false` | 禁用密码登录（仅保留 OAuth / LDAP） |
| `app.token-expire` | `RUSTDESK_API_APP_TOKEN_EXPIRE` | `168h` | 登录 token 有效期 |
| `app.show-swagger` | `RUSTDESK_API_APP_SHOW_SWAGGER` | `0` | 是否对外暴露 Swagger 文档 |
| `gin.api-addr` | `RUSTDESK_API_GIN_API_ADDR` | `0.0.0.0:21114` | API 监听地址 |
| `gin.resources-path` | `RUSTDESK_API_GIN_RESOURCES_PATH` | `resources` | 静态资源目录 |
| `gorm.type` | `RUSTDESK_API_GORM_TYPE` | `sqlite` | 数据库类型：`sqlite` / `mysql` / `postgresql` |
| `rustdesk.id-server` | `RUSTDESK_API_RUSTDESK_ID_SERVER` | — | hbbs 地址，如 `192.168.1.66:21116` |
| `rustdesk.relay-server` | `RUSTDESK_API_RUSTDESK_RELAY_SERVER` | — | hbbr 地址，如 `192.168.1.66:21117` |
| `rustdesk.api-server` | `RUSTDESK_API_RUSTDESK_API_SERVER` | — | 本服务对外地址，如 `http://192.168.1.66:21114` |
| `rustdesk.key` | `RUSTDESK_API_RUSTDESK_KEY` | — | RustDesk 公钥 |
| `rustdesk.key-file` | `RUSTDESK_API_RUSTDESK_KEY_FILE` | `/data/id_ed25519.pub` | 公钥文件路径，与 `key` 二选一 |
| `rustdesk.personal` | `RUSTDESK_API_RUSTDESK_PERSONAL` | `1` | 是否启用 Personal 版 API |
| `rustdesk.ws-host` | `RUSTDESK_API_RUSTDESK_WS_HOST` | 空 | 自定义 WebSocket Host，如 `wss://192.168.1.3:4443` |
| `jwt.key` | `RUSTDESK_API_JWT_KEY` | 空 | 自定义 JWT Key；留空时自动生成并保存到 `data/jwt.key` |
| `jwt.expire-duration` | `RUSTDESK_API_JWT_EXPIRE_DURATION` | `168h` | JWT 有效期 |
| `ldap.enable` | `RUSTDESK_API_LDAP_ENABLE` | `false` | 启用 LDAP 登录 |
| `ldap.tls-verify` | `RUSTDESK_API_LDAP_TLS_VERIFY` | `true` | 校验 LDAPS 证书，生产环境务必保持开启 |
| `proxy.enable` | `RUSTDESK_API_PROXY_ENABLE` | `false` | 出站代理开关（OAuth 等外呼） |

### 数据库

- 默认 SQLite，数据文件在 `data/rustdeskapi.db`，无需额外配置。
- MySQL：设置 `gorm.type: mysql` 与 `mysql.*`；`mysql.tls` 可选 `true` / `false` / `skip-verify` / `custom`。
- PostgreSQL：设置 `gorm.type: postgresql` 与 `postgresql.*`（`host`、`port`、`user`、`password`、`dbname`、`sslmode`、`time-zone`）。

### 反向代理

部署在 Nginx / Traefik 之后时，把 `gin.trust-proxy` 设为实际代理 IP（逗号分隔），否则所有请求都会被识别为同一 IP，导致限流与封禁误伤。同时确保 `rustdesk.api-server` 填写的是浏览器可访问的外部地址，OAuth 回调依赖该值。

## 🧩 使用说明

### 管理后台

- 地址：`http://<your server[:port]>/_admin/`
- 普通用户只能看到自己的地址簿与设备；管理员可管理全部用户与日志。
- 每个用户可拥有多个地址簿，并共享给其他用户；群组分为 `共享组` 与 `普通组`。

### OAuth 配置

1. 在后台「OAuth」页面新建应用。
2. GitHub / Google：`Issuer`、`Scopes` 留空即可；GitHub 应用在 `Settings → Developer settings → OAuth Apps` 创建。
3. OIDC：必须填写 `Issuer`，`Scopes` 默认 `openid,profile,email`，并确保可返回 `sub`、`email`、`preferred_username`。
4. 回调地址统一填 `http://<your server[:port]>/api/oidc/callback`。

### API 文档

| 文档 | 地址 |
|------|------|
| 管理端 | `http://<your server[:port]>/admin/swagger/index.html` |
| PC 端 | `http://<your server[:port]>/swagger/index.html` |

需将 `app.show-swagger` 设为 `1` 才会对外暴露。

![Swagger 文档](./docs/api_swag.png)

### CLI

```bash
./apimain -h                      # 查看帮助
./apimain -c /path/config.yaml    # 指定配置文件
./apimain reset-admin-pwd <pwd>   # 重置管理员密码
./apimain reset-pwd <userId> <pwd> # 重置指定用户密码
```

### systemd / deb 部署

仓库提供 `systemd/rustdesk-api.service` 与 `debian/` 打包脚本，均以专用用户 `rustdesk-api` 运行（非 root）。手动部署时需自行创建该用户并授权工作目录：

```bash
sudo useradd -r -s /usr/sbin/nologin rustdesk-api
sudo mkdir -p /var/lib/rustdesk-api /var/log/rustdesk-api
sudo chown -R rustdesk-api:rustdesk-api /var/lib/rustdesk-api /var/log/rustdesk-api
```

## 🏗️ 项目结构

```text
rustdesk_api_panel/
├── cmd/apimain.go          # 入口与 CLI 命令
├── config/                 # 配置结构体（app / gorm / rustdesk / ldap / jwt …）
├── conf/config.yaml        # 默认配置文件
├── global/                 # 全局单例（Config / DB / Logger / Cache）
├── http/
│   ├── controller/api/     # RustDesk 客户端接口
│   ├── controller/admin/   # 管理后台接口
│   ├── middleware/         # JWT、限流、鉴权、日志
│   ├── request/response/   # 请求与响应模型
│   └── router/             # 路由注册
├── lib/                    # cache / jwt / lock / logger / orm / upload
├── model/                  # GORM 数据模型（用户、Peer、地址簿、审计…）
├── service/                # 业务逻辑层
├── resources/              # 静态资源（web client、i18n、模板、版本号）
│   └── rustdesk_api_web/   # 管理后台前端（git 子模块，构建产物输出到 resources/admin）
├── docs/                   # Swagger 产物与 README 截图
├── debian/                 # deb 打包脚本
├── systemd/                # systemd unit
├── build.sh / build.bat    # 编译脚本
├── Dockerfile              # 运行镜像（非 root）
└── Dockerfile_full_s6      # API + hbbs/hbbr 合并镜像
```

## ❓ FAQ

**Q：客户端提示连接超时？**
A：RustDesk 官方服务端对 API 请求有兼容问题，建议换用 [lejianwen/rustdesk-server](https://github.com/lejianwen/rustdesk-server)，详见上游 [issue #92](https://github.com/lejianwen/rustdesk-api/issues/92)。

**Q：首次启动没有看到管理员密码？**
A：密码只在首次初始化数据库时生成一次，请查看启动日志中的 `Admin Password Is:`；已错过可用 `./apimain reset-admin-pwd <pwd>` 重置。

**Q：登录频繁被要求输入验证码或 IP 被封？**
A：由 `app.captcha-threshold`（默认 3）与 `app.ban-threshold`（默认 10）控制。反向代理场景下务必配置 `gin.trust-proxy`，否则所有请求共用代理 IP。

**Q：为什么没有 webclient2 了？**
A：上游因 DMCA 投诉移除了 webclient2 相关资源，本仓库同步了该变更，只保留 `/webclient/`。

**Q：升级后数据会丢吗？**
A：不会。数据库位于 `data/`（SQLite 为 `data/rustdeskapi.db`），升级只替换二进制与静态资源，注意保留 `data/` 与 `conf/`。

**Q：源码编译时前端没有构建？**
A：管理后台前端位于 git 子模块 `resources/rustdesk_api_web/`。如果克隆时没有拉取子模块，该目录为空，`build.sh` / `build.bat` 会跳过前端编译。执行 `git submodule update --init --recursive` 补拉后再编译。

## 🔐 安全说明

### 安全加固内容

本项目相对上游做了以下安全加固（详见代码注释）：

- **凭证存储**：登录 token（`user_tokens.token`）与 Web 端分享密码（`share_records.password`）均只存 SHA-256 摘要，数据库泄露不再直接等同于会话/密码泄露。
- **初始管理员密码**：仅在首次初始化时输出到 stdout（不写入持久化日志文件），长度提升至 16 位随机字符。
- **分享规则权限**：普通用户创建地址簿分享规则时，强制校验目标组/用户属于本组织。
- **审计上报接口**：`/api/audit/conn|file|alarm` 虽为协议性未认证接口，但会校验 `peer_id` 真实存在，阻断伪造数据灌库。
- **文件上传**：限制 20MB、文件名清洗、目录权限 0750、同名文件追加时间戳，且不再提供未认证的 `/upload` 静态访问。
- **LIKE 查询**：所有模糊查询对 `%`、`_`、`\` 做转义，防止通配符注入放大结果集。
- **配置 JS 注入**：`/admin/config.js` 对 `api-server`、`ws-host` 做 JS 字符串转义，防止配置值注入 XSS。
- **OAuth**：绑定 Cookie 增加 `Secure` 属性，state/nonce 熵提升至 32 字符。
- **OSS 回调**：公钥 URL 白名单限定阿里云官方域名（当前该路由未启用，属预防性加固）。
- **CLI 重置密码**：`reset-admin-pwd` / `reset-pwd` 拒绝弱密码（长度 ≥ 8，拒绝常见默认密码）。

### 升级注意事项（破坏性变更）

- **token 哈希化**：升级后所有已登录会话（包括 RustDesk 客户端保存的 token）将失效，需重新登录。请提前通知用户。
- **分享密码哈希化**：升级前创建的 fixed 类型分享记录中若存有旧格式明文密码，将无法再匹配（哈希长度校验不通过），建议升级后重新创建分享。

### 部署限制

- 登录限流、IP 封禁与 OAuth state 缓存目前为**进程内存态**，仅支持**单实例部署**。多副本/负载均衡场景下限流与封禁会因状态分散而失效，请勿水平扩容 API 进程；如需多实例，需先将限流/缓存迁移到 Redis 等共享存储。
- Docker 示例中的 `RUSTDESK_API_RUSTDESK_KEY=changeme-please-use-strong-random-key` 仅为占位符，上线前务必改为与 hbbs/hbbr 一致的强随机密钥。
- 日志文件（`runtime/log.txt`）不含明文密码，但可能包含用户名、设备 ID 等信息，请按敏感日志妥善管理权限。

## 🤝 贡献指南

欢迎提交 Issue 与 Pull Request。上游的功能性问题请优先提到 [lejianwen/rustdesk-api](https://github.com/lejianwen/rustdesk-api)，与本仓库的安全加固相关的问题提到本仓库。

1. Fork 本仓库
2. 创建分支：`git checkout -b feature/<name>`
3. 提交更改：`git commit -m "feat: <描述>"`
4. 推送并发起 Pull Request

## 📄 许可证

本项目基于 [MIT](./LICENSE) 许可证开源，版权归 Lejianwen and contributors 所有。

## 🙏 致谢

- 感谢原作者 **[lejianwen](https://github.com/lejianwen)** 创建并长期维护 [rustdesk-api](https://github.com/lejianwen/rustdesk-api)，本项目的架构、Web 后台、Web Client 与数据模型均源自该项目。
- 感谢 [RustDesk](https://github.com/rustdesk/rustdesk) 团队开源的远程桌面方案。
- 感谢所有向上游提交代码、文档与翻译的贡献者：

<a href="https://github.com/lejianwen/rustdesk-api/graphs/contributors">
  <img src="https://contrib.rocks/image?repo=lejianwen/rustdesk-api" alt="上游贡献者" />
</a>

如果这个项目对你有帮助，欢迎给上游仓库点一个 ⭐️。
