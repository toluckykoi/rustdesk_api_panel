<div align="center">

# RustDesk API Panel — 組織介紹

[简体中文](./ORG_INTRO.md) | [English](./ORG_INTRO_EN.md) | **繁體中文**

*為自架 RustDesk 伺服器補齊帳號與管理能力*

</div>

## 🏢 組織介紹

[RustDesk](https://rustdesk.com/) 自架伺服器（hbbs / hbbr）本身只做 ID 註冊與中繼，沒有帳號體系。**RustDesk API Panel** 以 Go 實作了 RustDesk 用戶端所需的 API，並提供配套的 Web 管理後台與網頁版用戶端：使用者、裝置、通訊錄、群組、稽核紀錄都能在瀏覽器裡管理，用戶端登入後自動同步 ID 伺服器、中繼伺服器與 Key。

**我們的定位**：讓企業與內網使用者用一套輕量服務，把遠端桌面納入可管理、可稽核、可合規的軌道——

- 🧩 **一套服務抵三件**：PC 端 API + Web 管理後台 + Web Client，單一執行檔部署，預設 SQLite，零額外依賴
- 🔐 **面向內網與合規場景**：LDAP（AD / OpenLDAP）、OAuth（GitHub / Google / OIDC）、登入 / 連線 / 檔案傳輸稽核
- 🆕 **對齊 RustDesk 1.5.x**：支援新的 `audit/alarm` 警示上報、`nonce` 冪等去重、工作階段備註等介面
- 🛡️ **安全強化**：未認證介面 IP 限流、路徑穿越防護、JWT 金鑰自動產生與持久化、Docker / systemd 非 root 執行
- 🌍 **多國語言**：en / zh-CN / zh-TW / es / fr / ko / ru

本專案是 [lejianwen/rustdesk-api](https://github.com/lejianwen/rustdesk-api) 的衍生版本，核心功能與 Web 管理後台由原作者及上游貢獻者完成，在此致謝。我們在上游基礎上追加安全強化與 RustDesk 1.5.x 稽核介面支援。

| 管理員後台 | 一般使用者後台 |
|------------|----------------|
| ![管理員後台](./docs/web_admin.png) | ![一般使用者後台](./docs/web_admin_user.png) |

## 🚀 快速開始

```bash
docker run -d --name rustdesk-api -p 21114:21114 \
  -v $PWD/rustdesk_api/data:/app/data \
  -e TZ=Asia/Shanghai \
  -e RUSTDESK_API_LANG=zh-TW \
  -e RUSTDESK_API_RUSTDESK_ID_SERVER=192.168.1.66:21116 \
  -e RUSTDESK_API_RUSTDESK_RELAY_SERVER=192.168.1.66:21117 \
  -e RUSTDESK_API_RUSTDESK_API_SERVER=http://192.168.1.66:21114 \
  -e RUSTDESK_API_RUSTDESK_KEY=<key> \
  registry.cn-hangzhou.aliyuncs.com/alidock_svc/rustdesk-api:latest
```

同時支援二進位檔 / systemd / deb 套件部署，詳見倉庫 [README](./README.md)。

## 🤝 參與貢獻

歡迎提交 Issue 與 PR；也可以透過信箱 **toluckykoi@163.com** 聯絡，說明你想參與的方向（後端 / 前端 / 文件 / 測試）。

## 📮 聯絡我們

- 倉庫：<https://gitee.com/rustdesk_api/rustdesk_api_panel>
- 信箱：toluckykoi@163.com
- 問題回報：請先查閱上游 [WIKI](https://github.com/lejianwen/rustdesk-api/wiki)，本專案相關 Issue 請提交到 Gitee 倉庫

## 📄 開源授權

以 [MIT](./LICENSE) 授權開源，上游版權歸 [lejianwen](https://github.com/lejianwen) 所有。
