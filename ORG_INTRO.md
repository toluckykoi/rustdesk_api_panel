<div align="center">

# RustDesk API Panel — 组织介绍

**简体中文** | [English](./ORG_INTRO_EN.md) | [繁體中文](./ORG_INTRO_ZH_TW.md)

*为自建 RustDesk 服务器补齐账号与管理能力*

</div>

## 🏢 组织介绍

[RustDesk](https://rustdesk.com/) 自建服务器（hbbs / hbbr）本身只做 ID 注册与中继，没有账号体系。**RustDesk API Panel** 用 Go 实现了 RustDesk 客户端所需的 API，并提供配套的 Web 管理后台和网页版客户端：用户、设备、地址簿、群组、审计记录都可以在浏览器里管理，客户端登录后自动同步 ID 服务器、中继服务器和 Key。

**我们的定位**：让企业和内网用户用一套轻量服务，把远程桌面纳入可管理、可审计、可合规的轨道——

- 🧩 **一套服务顶三件**：PC 端 API + Web 管理后台 + Web Client，单二进制部署，默认 SQLite，零额外依赖
- 🔐 **面向内网与合规场景**：LDAP（AD / OpenLDAP）、OAuth（GitHub / Google / OIDC）、登录 / 连接 / 文件传输审计
- 🆕 **对齐 RustDesk 1.5.x**：支持新的 `audit/alarm` 告警上报、`nonce` 幂等去重、会话备注等接口
- 🛡️ **安全加固**：未认证接口 IP 限流、路径穿越防护、JWT 密钥自动生成与持久化、Docker / systemd 非 root 运行
- 🌍 **多语言**：en / zh-CN / zh-TW / es / fr / ko / ru

本项目是 [lejianwen/rustdesk-api](https://github.com/lejianwen/rustdesk-api) 的衍生版本，核心功能与 Web 管理后台由原作者及上游贡献者完成，在此致谢。我们在上游基础上追加了安全加固与 RustDesk 1.5.x 审计接口支持。

| 管理员后台 | 普通用户后台 |
|------------|--------------|
| ![管理员后台](./docs/web_admin.png) | ![普通用户后台](./docs/web_admin_user.png) |

## 🚀 快速开始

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

也支持二进制 / systemd / deb 包部署，详见仓库 [README](./README.md)。

## 🤝 参与贡献

欢迎提交 Issue 与 PR；也可以通过邮件 **toluckykoi@163.com** 联系，说明你想参与的方向（后端 / 前端 / 文档 / 测试）。

## 📮 联系我们

- 仓库：<https://gitee.com/rustdesk_api/rustdesk_api_panel>
- 邮箱：toluckykoi@163.com
- 问题反馈：优先查阅上游 [WIKI](https://github.com/lejianwen/rustdesk-api/wiki)，本项目相关 Issue 请提交到 Gitee 仓库

## 📄 开源协议

基于 [MIT](./LICENSE) 协议开源，上游版权归 [lejianwen](https://github.com/lejianwen) 所有。
