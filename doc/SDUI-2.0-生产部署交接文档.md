<!-- SDUI-2.0-生产部署交接文档.md -->
# SDUI 2.0 生产部署交接文档

本文档面向运维与发布负责人，提供纯 **SDUI 2.0** 架构升级后的 Docker 镜像拉取、环境变量配置、容器启动、租户初始化、小程序双模式提审、上线冒烟及回滚全流程交接指引。

---

## 一、构建与镜像交付信息

- **代码仓库**：`https://github.com/23233/hot_keyword_mini`（主分支 `main`）
- **CI/CD 流水线**：`.github/workflows/go_deploy.yml`（`Go Deploy`）
  - **触发条件**：推送至仓库且最新 Commit Message 以 `deploy` 开头（如 `deploy: ...`）。
  - **流水线门禁**：自动执行后端 `go test ./...` / `go build ./...`、前端 `pnpm install --frozen-lockfile` / `type-check` / `test:sdui` / `build:weapp`，全部通过后执行 `Dockerfile` 多阶段构建并推送 Docker Hub。
- **Docker 镜像地址**：
  - 主分支最新生产包：`${DOCKERHUB_USERNAME}/hot_keyword_mini:latest`
  - 容器工作目录：`/code`（包含 `-tags pro` 编译的二进制 `/code/app`，以及 `/code/assets`、`/code/templates`、`/code/locales`）
  - 容器监听端口：`8080`（HTTP）

---

## 二、生产环境必填变量清单

所有敏感配置均支持通过容器环境变量注入（严禁将本地测试密码带入生产）：

| 环境变量 | 必填 | 示例值 / 说明 |
|---|---|---|
| `APP_ENV` | 是 | `production`（关闭调试接口并启用生产安全校验） |
| `DB_DRIVER` | 是 | `pg`（已全面收口 PostgreSQL JSONB） |
| `DB_HOST` | 是 | PostgreSQL 主机地址 |
| `DB_PORT` | 是 | PostgreSQL 端口（如 `5432`） |
| `DB_USER` | 是 | PostgreSQL 用户名 |
| `DB_PASSWORD` | 是 | PostgreSQL 密码 |
| `DB_NAME` | 是 | PostgreSQL 数据库名（如 `hot_keyword`） |
| `PUBLIC_BASE_URL` | 是 | 对外 HTTPS 根域名（如 `https://wx.a0free.com`，无尾部斜杠） |
| `JWT_SECRET` | 是 | ≥ 16 位强随机字符串（多副本必须一致） |
| `ADMIN_JWT_SECRET` | 是 | ≥ 16 位强随机字符串（管理后台鉴权密钥） |
| `CSRF_SECRET` | 是 | ≥ 16 位强随机字符串 |
| `MCP_AUTH_KEY` | 是 | ≥ 16 位强随机字符串（MCP 工具鉴权密钥） |
| `COS_SECRET_ID` | 按需 | 腾讯云 COS SecretId（启用图片上传时必填） |
| `COS_SECRET_KEY` | 按需 | 腾讯云 COS SecretKey |
| `COS_BUCKET_URL` | 按需 | COS 存储桶地址（如 `https://xxx.cos.ap-guangzhou.myqcloud.com`） |
| `COS_CDN_URL` | 可选 | 默认 CDN 加速域名（如 `https://minicdn.a0free.com`） |
| `GTT_XXTEA_KEY` | 歌推推必填 | 与上游 `gtt_bk` 一致的 XXTEA 加解密密钥 |
| `GTT_JWT_SECRET` | 歌推推必填 | 与上游 `gtt_bk` 一致的 HS256 JWT 签发密钥 |
| `REDIS_ENABLE` | 可选 | `true` / `false`（启用时配齐 `REDIS_HOST`/`REDIS_PORT`/`REDIS_PASSWORD`/`REDIS_DB`） |

---

## 三、服务器 Docker 部署示例

### 方式 A：`docker-compose.yml`（推荐）

```yaml
services:
  hot-keyword-sdui:
    image: <YOUR_DOCKERHUB_USERNAME>/hot_keyword_mini:latest
    container_name: hot_keyword_sdui
    restart: always
    ports:
      - "8080:8080"
    env_file:
      - ./.env.production
    environment:
      - TZ=Asia/Shanghai
      - APP_ENV=production
      - DB_DRIVER=pg
    healthcheck:
      test: ["CMD", "wget", "-qO-", "http://127.0.0.1:8080/ip"]
      interval: 30s
      timeout: 5s
      retries: 3
```

### 拉取与滚动更新命令

```bash
docker compose pull hot-keyword-sdui
docker compose up -d hot-keyword-sdui
docker logs -f --tail=100 hot_keyword_sdui
```

> **自动迁移说明**：容器启动时自动执行 `system.Migrate()` 与 `system.EnsureInitialAdmin()`，无需手工执行 SQL 脚本。

---

## 四、首次上线与纯 SDUI 2.0 数据初始化

> **重要提醒**：本版本已彻底移除 SDUI 1.1 兼容，协议版本锁死 `2.0`，前端仅渲染 27 个标准纯 2.0 原语（布局：`view` / `scroll` / `swiper` / `for` / `for_virtual` / `masonry` / `sticky_group` / `field`；内容：`text` / `image` / `icon` / `webview` / `markdown` / `progress`；交互：`button` / `input` / `textarea` / `picker` / `switch` / `slider` / `modal` / `form` / `date_range` / `sortable`；媒体与可视化：`video` / `canvas_stage` / `chart`）。若线上库存在历史 1.1 测试页面，请按以下步骤直接以纯 2.0 覆盖。

1. **访问管理后台**：打开 `https://wx.a0free.com/admin`，使用管理员账号登录纯 SDUI 2.0 可视化工作台。
2. **歌推推租户全量 34 页一键初始化 / 覆盖**：
   ```bash
   curl -X POST "https://wx.a0free.com/api/v1/admin/gtt/bootstrap" \
     -H "Authorization: Bearer <ADMIN_JWT_TOKEN>" \
     -H "Content-Type: application/json" \
     -d '{
       "app_id": "<目标小程序AppID>",
       "gtt_base_url": "<上游gtt_bk服务地址>",
       "overwrite": true
     }'
   ```
3. **老 VIP 用户无感迁移（幂等可重跑）**：
   ```bash
   curl -X POST "https://wx.a0free.com/api/v1/admin/upstream-users/import" \
     -H "Authorization: Bearer <ADMIN_JWT_TOKEN>" \
     -H "Content-Type: application/json" \
     -d @gtt_vip_users.json
   ```

---

## 五、微信小程序构建与提审说明

上传前先确认 `minifront/project.config.json` 中的 `appid` 为目标提审小程序，并在微信公众平台配置好 `request` 合法域名（`https://wx.a0free.com`）与用户隐私保护指引：

- **模式 A：纯净通用基座（推荐首次提审 / 通用多租户）**
  ```bash
  pnpm --dir minifront run build:weapp
  ```
  - `minifront/dist/app.json` **不含** `subPackages` 与 `requiredBackgroundModes`，内置 `"__usePrivacyCheck__": true` 与 `<RootPortal>` 隐私弹窗闭环，主包体积最小（`common.js` ~188 KB、`common.wxss` ~11.5 KB）。
- **模式 B：歌推推完整包（含 2 款音游分包 + 锁屏后台听歌）**
  ```bash
  TARO_APP_ENABLE_SUBGAMES=true TARO_APP_ENABLE_BG_AUDIO=true pnpm --dir minifront run build:weapp
  ```
  - 需确保目标小程序主体类目支持音频后台播放与对应内容类目，建议先上传体验版真机冒烟。

---

## 六、上线冒烟清单与应急回滚

### 上线冒烟（5 分钟必测）
1. `GET https://wx.a0free.com/ip` 返回 `200`；
2. `GET https://wx.a0free.com/api/v1/page/current`（带 `X-App-ID` 与 `X-SDUI-Version: 2.0`）返回 `200` 且 `protocol_version == "2.0"`；
3. 浏览器打开 `https://wx.a0free.com/admin`，登录、切换租户/页面、点击「协议校验」通过、iPhone 同构预览正常；
4. 体验版小程序真机打开首页、数据分析页、单曲溯源页、我的页，确认零红框、零白屏、横向滚动与弹窗层级正常；
5. 在管理后台修改任意节点 `tw` 样式并发布上线，小程序下拉刷新秒级生效。

### 应急回滚
- **后端镜像回滚**：将 `docker-compose.yml` 中镜像切回上一稳定 tag 或 digest 后执行 `docker compose up -d`。
- **页面配置秒级回滚**：在管理后台 `/admin` 点击顶部「版本回滚」选择历史快照，或调用 `POST /api/v1/admin/page/rollback` 原子回退，无需重新提审小程序。
