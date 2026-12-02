<!-- readme.md -->
# 通用 SDUI 2.0 动态小程序引擎

本项目是面向微信小程序的 **纯 SDUI 2.0 服务端驱动动态引擎**，采用 **Golang (Iris + GORM + PostgreSQL 原生 JSONB)** 与 **Taro 4 + React**。全链路统一使用 `X-SDUI-Version: 2.0` 与 `"protocol_version": "2.0"`，零 1.1 历史兼容包袱。

## 核心目的

1. **极致灵活解耦，最大程度减少微信小程序提审次数**：前端只发布一次极简通用壳（运行时 Mini-Tailwind JIT + **18 个无样式原子原语** + 全量微信原生能力映射 + `<RootPortal>` 隐私弹窗合规闭环），所有页面结构、排版、间距、色彩、渐变与交互编排 **100% 由后端 JSON 协议驱动**，线上秒级热改，零前端业务 CSS 包袱。
2. **当前首个实战标杆 — 完整 1:1 覆盖「歌推推」**：在不改动原 `gtt_bk`（MongoDB）业务后端的前提下，通过 BFF 代理（`gtt_jwt_mint` + XXTEA 双向加解密）与老 VIP 幂等迁移，以纯 SDUI 2.0 覆盖歌推推全部听歌、数据分析中心、定制榜、个人资料与音游入口。
3. **一脑多控多租户与双模式构建**：一套后端与同一套小程序通用壳，通过 `app_id` 物理隔离；前端默认构建为**纯净通用基座**（无音游分包、无后台音频权限），通过双构建开关按需启用歌推推专属特性。

---

## 权威文档导航

- [doc/SDUI-2.0-架构与协议设计.md](./doc/SDUI-2.0-架构与协议设计.md) — 选型结论（含 PixiJS/GPU UI 调研）、运行时 Mini-Tailwind JIT、**18 原子原语协议**、`$env`/`$storage`、26 Safe Pipes、17 条件操作符、全量微信原生能力映射、`<RootPortal>` 隐私合规闭环与质量门禁。
- [doc/歌推推覆盖与部署运维指南.md](./doc/歌推推覆盖与部署运维指南.md) — 歌推推 1:1 覆盖范围、纯净通用基座默认构建 vs 歌推推双开关构建、PostgreSQL 生产部署与老 VIP 迁移运维手册。

---

## 技术栈与关键路径

| 模块 | 技术栈 / 路径 | 说明 |
|---|---|---|
| 后端服务 | Go + Iris v12 + GORM + PostgreSQL (JSONB) | 路由：`routers/index.go`；模型：`models/`；业务与协议：`services/` |
| 小程序前端 | Taro 4 + React + TypeScript | 目录：`minifront/`；线上默认接口域名：`https://wx.a0free.com`；协议头：`X-SDUI-Version: 2.0` |
| 后台工作台 | `/admin`（纯 SDUI 2.0 可视化编排工作台） | 模板：`templates/admin.html`；同时提供 HTTP / Stdio MCP 编排接口 |
| 协议 Schema | `schema/sdui.schema.json` | 纯 SDUI 2.0 JSON Schema（锁死 `protocol_version: "2.0"`、18 原语与标准动作枚举） |

---

## 常用开发与门禁命令

```bash
# 1. 后端全量单测与编译门禁
go test -count=1 ./...
go build ./...

# 2. 后端生产构建
go build -tags pro -o app .

# 3. 前端类型检查与协议单测
pnpm --dir minifront run type-check
pnpm --dir minifront run test:sdui

# 4. 模式 A：纯净通用基座默认构建（默认指向 https://wx.a0free.com，无音游分包、无后台音频权限）
pnpm --dir minifront run build:weapp

# 5. 模式 B：歌推推完整构建（双开关启用音游分包与后台音频播放）
TARO_APP_ENABLE_SUBGAMES=true TARO_APP_ENABLE_BG_AUDIO=true pnpm --dir minifront run build:weapp

# 6. 微信官方 WXSS 编译器零报错硬门禁（严禁任何 * 通配符）
wechatide -c Antigravity compile_wxss --project <本地绝对路径>/minifront/dist --file-path common.wxss
```
