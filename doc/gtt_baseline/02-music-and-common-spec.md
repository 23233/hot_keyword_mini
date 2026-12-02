# 歌推推（gtt）听歌 / 音游 / 我的 / 协议 18 页及全局基础设施全量盘点规格

> **基线来源**：原版前端 `gtt` 与原版后端 `gtt_bk` 源码逐行盘点。
> **文档范围**：全局基础设施（`app.json`、`app.js`、全局请求加密与登录/绑定手机流、播放队列与歌词/分享工具）+ 其余全部 **18 个页面**（听歌模块 11 页、音游模块 3 页、我的/登录/协议模块 4 页）。
> **安全说明**：本文档不包含任何管理员 Token 或明文密钥。

---

## 零、全局基础设施与公共流

### 0.1 `app.json` 全局配置与底部 TabBar
- **全局窗口配置（`window`）**：
  - `navigationBarTextStyle`: `"black"`
  - `navigationBarTitleText`: `"歌推推"`
  - `navigationBarBackgroundColor`: `"#ffffff"`
- **组件框架与按需注入**：`componentFramework: "glass-easel"`，`lazyCodeLoading: "requiredComponents"`。
- **底部 TabBar 配置（共 3 个 Tab）**：

| 序号 | 页面路径（`pagePath`） | 文案（`text`） | 默认图标（`iconPath`） | 选中图标（`selectedIconPath`） |
| :--- | :--- | :--- | :--- | :--- |
| 1 | `pages/musicHome/index` | 听歌 | `/images/home.png` | `/images/home_selected.png` |
| 2 | `pages/gamePage/index` | 游戏 | `/images/spread.png` | `/images/spread_selected.png` |
| 3 | `pages/profilePage/index` | 我的 | `/images/profile.png` | `/images/profile_selected.png` |

### 0.2 `app.js` 全局状态、启动流与定时/回调机制
- **`globalData` 完整字段**：
  - `userInfo`: `null`（当前登录用户信息对象）
  - `isFetchUserInfo`: `false`（是否正在拉取用户信息）
  - `isMusicLogin`: `false`（是否正在执行静默登录）
  - `customerServiceInfo`: `null`（缓存客服信息 `{ wechatId, qrCodeBase64 }`）
  - `isFetchingCustomerService`: `false`、`customerServicePromise`: `null`（并发去重）
  - `userInfoReadyCallbacks`: `[]`（登录完成回调队列，登录结束后依次触发并清空）
  - `showCustomerServiceCallback`: `null`（全局客服弹窗触发回调）
  - `rankingUpdateTimeText`: `'每日10点'`、`rankingUpdateHour`: `10`（由 `/mini/kf_info` 动态覆盖）
  - `apiBaseUrl`: `'https://mini.dcyouer.com'`
  - `requestCryptoKey`: `<脱敏配置项>`（用于 `/mini` 与 `/mini_analysis` 加密信封加解密）
- **启动流程（`onLaunch`）**：
  1. 读取本地缓存 `wx.getStorageSync('token')`：
     - 有 `token`：调用 `fetchUserInfo()`（`GET /mini/u/info`）；若返回 `401` 或 `404`，清除本地 `token` 并自动降级调用 `ensureMusicLogin()`。
     - 无 `token`：直接调用 `ensureMusicLogin()`。
  2. 并行调用 `fetchCustomerServiceInfo()`（`POST /mini/kf_info`，`silentError: true`），缓存客服微信与二维码，并更新排行榜更新时间配置。
- **无定时器轮询**：`app.js` 本身不设 `setInterval` 定时器；各业务页按需管理自身定时器（如音游帧循环与节拍调度器）。

### 0.3 全局登录与绑定手机号双轨流
1. **静默听歌登录（`app.ensureMusicLogin()`）**：
   - 调用 `wx.login()` 获取 `code` → `POST /mini/code`（`{ code }`）换取 `{ token, user, info }`。
   - 若返回 `token`，写入 `wx.setStorageSync('token', token)` 与 `globalData.userInfo`，触发 `userInfoReadyCallbacks`。
   - 听歌、播放清单同步、收藏、创作、电脑上传等均采用此静默登录，**无需绑定手机号**。
2. **统一登录检查（`app.requireLogin(page, onAuthSuccess, onAuthFail, options)`）**：
   - 默认 `options = { showToast: true, navigateToLogin: false, toastMessage: '正在同步账号，请稍后再试' }`。
   - 若已登录直接执行 `onAuthSuccess`；若正在拉取则置 `page.isLoading = true` 并入队 `userInfoReadyCallbacks`；否则触发 `ensureMusicLogin()`。
3. **数据分析手机号门禁（`utils/analysisAccess.js` & `utils/request.js`）**：
   - 前端门禁 `ensureDataAnalysisAccess(page, onAllowed)`：校验 `userInfo.tel_phone` 非空；未绑定时 Toast 提示「请先绑定手机号」并跳转 `/pages/loginPage/index?bindPhone=1`。
   - 后端门禁拦截：当任意接口返回业务码 `code === 1101`（`PHONE_BINDING_REQUIRED_CODE`）时，全局弹出模态框「需要绑定手机号」，点击「去绑定」跳转 `/pages/loginPage/index?bindPhone=1`。
   - 次数用完拦截：业务码 `code === 1001` 弹出模态框并可点击「联系客服」触发 `app.showCustomerServiceModal()`。
   - `401 Unauthorized` 自动续期：清除本地 `token`，调用 `ensureMusicLogin()` 成功后自动重放原请求一次（`retryOnUnauthorized: false` 防止死循环）。

### 0.4 全局加密通信与公共工具
- **请求加密协议（`utils/request.js` + `gtt_bk/routers/secure_payload_middleware.go`）**：
  - 所有 `wx.request` 携带 `Authorization: Bearer <token>`（若有）、`X-GTT-Encrypted: 1`；逻辑 `GET` 请求实际以 HTTP `POST` 传输并附带请求头 `X-GTT-Method: GET`（后端通过 `registerSecureReadRoute` 同时注册 `GET` 与 `POST`）。
  - 请求体经 `securePayload.encryptObject(data, key)` 加密；`/mini` 与 `/mini_analysis` 响应必须为 `{ encrypted: true, payload }` 加密信封并解密。
  - 文件上传（`uploadFile`）使用 `wx.uploadFile`，携带 `Authorization`，响应体同样经 `securePayload.decryptEnvelope` 解密。
- **播放队列同步（`utils/musicQueue.js`）**：
  - 本地存储键：`music_play_queue`（含 `{ works, currentIndex, source: { type, id, title }, updatedAt }`）。
  - 云端同步：有 `token` 时调用 `PUT /mini/u/music/queue`，载荷 `{ source_type, source_id, source_title, current_work_id, work_ids }`。
- **歌词解析（`utils/musicLyrics.js`）**：支持数组、LRC、增强 LRC、TTML/XML、逐字时间标签与翻译合并（时间容差 120ms），统一输出 `{ id, time_ms, text, translation?, timed }`。
- **分享配置（`utils/musicShare.js`）**：统一调用 `GET /mini/music/share?page_type=&object_id=` 获取 `{ title, path, query, imageUrl }`，供 `onShareAppMessage` / `onShareTimeline` 使用。

---

## 一、听歌模块（11 页）

### 1. 听歌首页（`musicHome`）
1. **页面路径 / 标题 / 入参 query**
   - 路径：`pages/musicHome/index`（TabBar 第 1 项）
   - 标题：`听歌`
   - 入参 query：无
2. **所有区域布局与视觉组件**
   - 顶部栏（`.home-topbar`）：眉标「音乐」+ 主标题 `homeCopy.heroTitle`（默认「现在听」）+ 右侧快捷播放按钮 `▶`（仅迷你播放器可见时显示）。
   - 搜索胶囊栏（`.search-pill`）：搜索图标 `⌕`、输入框、搜索按钮；已搜索时下方展示「收起搜索结果」链接。
   - 今日推荐大图卡片（`.home-hero-rail`）：展示 `recommendedWorks[0]` 的色块封面（`cover_color` 默认 `#242428`）+ 音符 `♪`、标签「今日推荐」、歌名、创作者与首个标签、右侧播放按钮 `▶`。
   - 搜索结果区（`.search-results`）：命中歌曲列表（序号、色块封面、歌名、创作者·首标签、播放 `▶`）+ 命中歌单横向滚动条（`scroll-view scroll-x`）。
   - 推荐歌单区：标题「推荐歌单」+ 横向滚动歌单卡片（色块封面、标题、简介）。
   - 推荐歌曲区：标题「推荐歌曲」+ 竖向歌曲列表（未搜索时从 `index > 0` 开始展示，已搜索时展示全部）。
   - 场景区：标题「场景」+ 横向滚动场景卡片（标题、简介）。
   - 底部悬浮迷你播放器（`.mini-player`）：色块封面、歌名、「创作者 · N 首」、右侧「继续」按钮。
3. **全部 Tab / 筛选 / 切换逻辑与默认值**
   - 无 Tab；存在「常态推荐视图」与「搜索结果视图（`hasSearched: true`）」切换。
   - 文案支持后台运营配置覆盖（`homeCopy`，默认值见 `DEFAULT_HOME_COPY`；若后台 `hero_title === '听歌'` 则回退为「现在听」）。
4. **全部按钮、弹窗、交互与跳转目标**
   - 输入框确认 / 点击「搜索」：空关键词 Toast「请输入搜索关键词」；非空调用搜索接口。
   - 点击「收起搜索结果」：清空 `searchKeyword`、`hasSearched` 与搜索列表。
   - 点击歌曲行 / 今日推荐卡片 → `wx.navigateTo('/pages/musicSong/index?work_id=<work_id>')`。
   - 点击歌曲播放 `▶`（`catchtap`）：将当前列表（`searchWorks` 或 `recommendedWorks`）写入本地及云端播放队列（`source.type` 为 `'search'` 或 `'home'`），跳转 `/pages/musicPlayer/index?work_id=<work_id>`。
   - 点击歌单卡片 → `/pages/musicPlaylist/index?playlist_id=<playlist_id>`。
   - 点击场景卡片 → `/pages/musicScene/index?scene_id=<scene_id>`。
   - 点击顶部 `▶` 或底部迷你播放器 → `/pages/musicPlayer/index?work_id=<miniPlayerWork.work_id>`。
   - 支持转发好友与分享朋友圈（`page_type='home'`）。
5. **所有权限门禁与显隐条件**
   - 公开浏览无需登录；有 `token` 时在 `onLoad`/`onShow` 优先从云端恢复播放队列（失败则回退本地 `music_play_queue`）。
   - 迷你播放器仅当播放队列非空时显示（`miniPlayerVisible`）。
6. **对应 `gtt_bk` 真实接口与前端格式化**
   - `GET /mini/music/home`（公开，加密信封）：返回 `{ recommended_works, recommended_playlists, scenes }`；前端补齐每首歌 `tags: []`、`creator.name || '未知创作者'`。
   - `GET /mini/music/search`（公开，入参 `{ keyword }`）：返回 `{ works, playlists }`。
   - `GET /mini/music/page_config`（公开，入参 `{ page_type: 'home' }`）：返回 `{ copy: { hero_title, hero_desc, ... } }`。
   - `GET /mini/music/share`（公开，入参 `{ page_type: 'home', object_id: '' }`）。
   - `GET /mini/u/music/queue` / `PUT /mini/u/music/queue`（需听歌 JWT）：同步播放队列。
7. **空态 / 加载态 / 错误态**
   - 加载态：`isLoading === true` 显示「加载中...」；搜索中按钮文案变为「搜索中」。
   - 错误态：首页加载失败显示「内容加载失败，请稍后重试」；搜索失败 Toast「搜索失败，请稍后重试」。
   - 空态：搜索无结果且非搜索中显示「暂无匹配内容」。
8. **最终态截图槽位**
   - `[SLOT: musicHome_default.png]`（首页推荐常态 + 迷你播放器）
   - `[SLOT: musicHome_search.png]`（搜索结果态）

---

### 2. 场景详情页（`musicScene`）
1. **页面路径 / 标题 / 入参 query**
   - 路径：`pages/musicScene/index`
   - 标题：`场景`
   - 入参 query：`scene_id`（必填）
2. **所有区域布局与视觉组件**
   - 顶部场景舞台卡（`.scene-stage`，背景色 `scene.cover_color`）：眉标「场景电台」、场景标题、场景描述、右侧一键播放按钮 `▶`（仅 `scene.works.length > 0` 显示）。
   - 推荐歌单卡片区（`.music-surface`）：标题「推荐歌单」+ 数量「N 个」+ 歌单行列表（色块封面、标题、简介、箭头 `›`）。
   - 场景歌曲卡片区（`.music-surface`）：标题「场景歌曲」+ 数量「N 首」+ 歌曲行列表（色块封面 `♪`、歌名、创作者·首标签、右侧播放按钮 `▶`）。
3. **全部 Tab / 筛选 / 切换逻辑与默认值**
   - 无 Tab 与筛选。
4. **全部按钮、弹窗、交互与跳转目标**
   - 点击舞台 `▶` 或歌曲行 `▶`：将 `scene.works` 写入本地与云端队列（`source: { type: 'scene', id: scene_id, title }`），跳转 `/pages/musicPlayer/index?work_id=<work_id>`。
   - 点击歌单行 → `/pages/musicPlaylist/index?playlist_id=<playlist_id>`。
   - 点击歌曲行 → `/pages/musicSong/index?work_id=<work_id>`。
   - 支持好友与朋友圈分享（`page_type='scene', object_id=sceneId`）。
5. **所有权限门禁与显隐条件**
   - 公开页面，无需登录；有 `token` 时同步播放队列。
6. **对应 `gtt_bk` 真实接口与前端格式化**
   - `GET /mini/music/scene`（公开，入参 `{ scene_id }`）：返回 `{ scene_id, title, description, cover_color, playlists, works }`；前端规范化 `playlists`/`works` 为数组并兜底 `creator.name = '未知创作者'`。
   - `GET /mini/music/share`（公开，入参 `{ page_type: 'scene', object_id: sceneId }`）。
7. **空态 / 加载态 / 错误态**
   - 加载态：「加载中...」。
   - 错误态：缺 `scene_id` 显示「缺少场景ID」；请求失败显示「场景加载失败」。
   - 空态：无歌单显示「暂无推荐歌单」；无歌曲显示「暂无场景歌曲」。
8. **最终态截图槽位**
   - `[SLOT: musicScene_detail.png]`

---

### 3. 歌单详情页（`musicPlaylist`）
1. **页面路径 / 标题 / 入参 query**
   - 路径：`pages/musicPlaylist/index`
   - 标题：`歌单`
   - 入参 query：`playlist_id`（必填；支持公开歌单 ID、`userpl-` 开头用户私密歌单、`local-` 开头本地兜底歌单）
2. **所有区域布局与视觉组件**
   - 歌单头部舞台（`.playlist-stage`）：色块封面、眉标「歌单」、标题、简介、创建者名称（若有）。
   - 工具栏（`.playlist-toolbar`）：歌曲数「N 首歌曲」、可点击标签列表、右侧「编辑」按钮（仅 `canEditPlaylist` 可见）与「播放全部」按钮 `▶`（仅 `works.length > 0` 可见）。
   - 歌曲列表（`.track-list`）：色块封面 `♪`、歌名、创作者·首标签（可点击进创作者页）、右侧单曲播放 `▶`。
   - 编辑歌单弹窗（`.edit-mask` / `.edit-panel`）：歌单封面预览与更换（支持 `jpg/png/webp`）、歌单标题（`maxlength=40`）、简介（`maxlength=200`）、歌单场景（最多 3 个，空格分隔）、歌单标签（最多 5 个，空格分隔）、「保存」按钮。
3. **全部 Tab / 筛选 / 切换逻辑与默认值**
   - 无 Tab；按 `playlist_id` 前缀自动分流加载策略：`local-` 读本地 `music_local_playlists`，`userpl-` 调用户歌单接口，其余调公开歌单接口。
4. **全部按钮、弹窗、交互与跳转目标**
   - 点击标签 → `/pages/musicTag/index?tag=<encodeURIComponent(tag)>`。
   - 点击歌曲行 → `/pages/musicSong/index?work_id=<work_id>`；点击创作者名 → `/pages/musicCreator/index?creator_id=<creator_id>`。
   - 点击「播放全部」或歌曲 `▶`：保存并同步队列（`source.type='playlist'`），跳转 `/pages/musicPlayer/index?work_id=<work_id>`。
   - 点击「编辑」：打开编辑弹窗；点击封面行调用 `wx.chooseMedia`/`wx.chooseImage` 并上传封面；点击「保存」校验标题非空，按空白/逗号/顿号/斜杠拆分场景（截断前 3）与标签（截断前 5）提交保存，成功 Toast「已保存」并关闭弹窗。
   - 支持好友与朋友圈分享（`page_type='playlist', object_id=playlistId`）。
5. **所有权限门禁与显隐条件**
   - 公开歌单免登录；`userpl-` 歌单需登录态且显示「编辑」按钮（`canEditPlaylist: true`）。
6. **对应 `gtt_bk` 真实接口与前端格式化**
   - 公开歌单：`GET /mini/music/playlist`（入参 `{ playlist_id }`）。
   - 用户私密歌单：`GET /mini/u/music/playlist`（需听歌 JWT，入参 `{ playlist_id }`）。
   - 上传封面：`POST /mini/u/music/cover/upload`（`multipart/form-data`，字段 `cover`、`business_type='music_playlist'`、`business_id=playlist_id`），返回 `{ cover_key, cover_url }`。
   - 更新元信息：`POST /mini/u/music/playlist/update`（需听歌 JWT，入参 `{ playlist_id, title, description, cover_key, scenes, tags }`）。
7. **空态 / 加载态 / 错误态**
   - 加载态：「加载中...」；封面上传中显示「上传中」。
   - 错误态：缺参数「缺少歌单ID」；本地未找到「歌单不存在」；接口失败「歌单加载失败」；保存空标题 Toast「请填写歌单标题」。
   - 空态：无歌曲显示「暂无歌曲」。
8. **最终态截图槽位**
   - `[SLOT: musicPlaylist_detail.png]`
   - `[SLOT: musicPlaylist_edit_modal.png]`

---

### 4. 歌曲详情页（`musicSong`）
1. **页面路径 / 标题 / 入参 query**
   - 路径：`pages/musicSong/index`
   - 标题：`歌曲`
   - 入参 query：`work_id` 或 `share_token`（二选一）
2. **所有区域布局与视觉组件**
   - 歌曲头部区（`.song-detail-stage`）：封面（优先 `cover_url` 图片，否则 `cover_color` + `♪`）、歌名、创作者链接（`name ›`）、简介。
   - 操作按钮行（`.action-row`）：「立即播放」（主按钮）、「收藏 / 已收藏」、「加入歌单」。
   - 标签区：可点击标签列表。
   - 歌词区（仅 `work.lyrics.length > 0` 显示）：标题「歌词」+ 副文案「跟随播放查看完整歌词」+ 完整歌词与翻译列表。
   - 版权与播放区：版权说明 `rights_note`、时长 `MM:SS`、音频格式 `audio_format`。
   - 加入歌单底部选择器弹窗（`.playlist-picker-mask`）：列出用户歌单标题与歌曲数。
3. **全部 Tab / 筛选 / 切换逻辑与默认值**
   - 无 Tab；详情加载优先级：有 `share_token` 走公开分享接口 → 否则有 `token` 优先查 `getMyMusicWorkDetail`（失败降级 `getMusicWork`）→ 否则查公开 `getMusicWork`。
4. **全部按钮、弹窗、交互与跳转目标**
   - 「立即播放」：构建单曲队列（`source.type='single'`），写入本地与云端，跳转 `/pages/musicPlayer/index?work_id=<work_id>`。
   - 「收藏 / 已收藏」：未登录先静默登录；已登录调用收藏/取消收藏并 Toast「已收藏 / 已取消收藏」。
   - 「加入歌单」：未登录先静默登录；拉取我的歌单，若为空 Toast「请先创建一个歌单」，否则弹出选择器；选中后支持写入本地 `local-` 歌单或调用后端接口加入，成功 Toast「已加入歌单」。
   - 点击创作者 → `/pages/musicCreator/index?creator_id=<creator_id>`；点击标签 → `/pages/musicTag/index?tag=<tag>`。
   - 分享：`share_token` 模式使用本地构造的 `shareConfig`，否则拉取 `/mini/music/share`。
5. **所有权限门禁与显隐条件**
   - 公开歌曲/分享歌曲免登录浏览；收藏与加入歌单需静默登录态（`app.requireLogin`）。
6. **对应 `gtt_bk` 真实接口与前端格式化**
   - `GET /mini/music/work`（公开，`{ work_id }`） / `POST /mini/u/music/work/detail`（需 JWT，`{ work_id }`） / `POST /mini/music/shared_work`（公开，`{ share_token }`）。
   - `GET /mini/u/music/work/favorite/status`、`POST /mini/u/music/work/favorite`、`POST /mini/u/music/work/unfavorite`（需 JWT，`{ work_id }`）。
   - `GET /mini/u/music/playlists/list`、`POST /mini/u/music/work/add_to_playlist`（需 JWT，`{ playlist_id, work_id }`）。
   - 前端格式化：`duration_sec` 格式化为 `MM:SS`；歌词经 `musicLyrics.normalizeLyrics` 解析。
7. **空态 / 加载态 / 错误态**
   - 加载态：「加载中...」。
   - 错误态：缺参「缺少歌曲ID」；加载失败「歌曲加载失败」。
8. **最终态截图槽位**
   - `[SLOT: musicSong_detail.png]`
   - `[SLOT: musicSong_playlist_picker.png]`

---

### 5. 音乐播放器页（`musicPlayer`）
1. **页面路径 / 标题 / 入参 query**
   - 路径：`pages/musicPlayer/index`
   - 标题：`播放`
   - 入参 query：`work_id`（可选；若在本地队列中命中则定位到该曲，未命中或队列为空则拉取单曲并重建队列）
2. **所有区域布局与视觉组件**
   - 播放舞台区（`.player-stage`）：大图封面（`cover_url` 或 `cover_color + ♪`）、歌名、创作者链接、收藏心形按钮（`♥ / ♡`）、标签行、进度条与时间（当前时间 `MM:SS` / `-总时长`）、主控按钮组（上一首 `‹`、播放/暂停 `Ⅱ / ▶`、下一首 `›`）、反馈按钮行（「喜欢」「跳过」「适合这个场景」）、举报入口（「举报作品」）。
   - 底部内容区（`.player-content`）：双 Tab 切换（「歌词」/「播放清单 · N」）。
     - 歌词面板：带滚动定位（`scroll-into-view="{{activeLyricId}}"`）的高亮歌词与翻译；无歌词时显示纯音乐占位卡片（「纯音乐 / 这一段声音没有歌词，专心听就好」）。
     - 播放清单面板：标题「接下来播放」+ 右侧「存为歌单」按钮 + 队列列表（当前播放显示 `▶`，其余显示序号、歌名、创作者）。
3. **全部 Tab / 筛选 / 切换逻辑与默认值**
   - 面板 Tab：`playerPanel` 默认 `'lyrics'`，可切换 `'queue'`。
   - 播放循环：列表循环（`playNext` / `playPrev` 取模循环），曲终 `onEnded` 自动上报完播并切换下一首。
4. **全部按钮、弹窗、音频控制与跳转目标**
   - 音频引擎：`wx.createInnerAudioContext()`，页面卸载 `onUnload` 自动 `destroy()`。
   - 播控：播放/暂停、上一首、下一首、点击队列项切歌（同步持久化队列）。
   - 播放埋点：首次 `onPlay` 上报 `event_type='start'`；`onEnded` 上报 `event_type='complete', completed=true, played_ms`。
   - 听众反馈：点击「喜欢(`like`) / 跳过(`skip`) / 适合这个场景(`scene_match`)」，成功 Toast「反馈已记录」。
   - 举报作品：弹出可编辑模态框「举报这首歌」填写原因 → 提交举报 → 可选调用 `wx.chooseMessageFile` 上传证据文件 → Toast「已提交人工审核」。
   - 存为歌单：已登录调后端接口创建（失败降级本地 `music_local_playlists`），成功 Toast「已创建歌单」。
   - 点击创作者 → `/pages/musicCreator/index?creator_id=<id>`；点击标签 → `/pages/musicTag/index?tag=<tag>`。
5. **所有权限门禁与显隐条件**
   - 播放公开歌曲免登录；有 `token` 时请求 `/mini/u/music/work/play_url`（支持播放私密作品），否则请求 `/mini/music/work/play_url`。
   - 收藏需静默登录；反馈/举报/存为云端歌单依赖登录态。
6. **对应 `gtt_bk` 真实接口与前端格式化**
   - 播放地址：`GET /mini/music/work/play_url` 或 `GET /mini/u/music/work/play_url`（入参 `{ work_id }`），返回 `{ play_url }`，经 `api.resolveAssetUrl` 补全域名。
   - 播放事件：`POST /mini/u/music/work/play_event`（`silentError: true`，入参 `{ work_id, played_ms, event_type, completed, playback_session_id, source_playlist_id, device_type }`）。
   - 听众反馈：`POST /mini/u/music/work/feedback`（入参 `{ work_id, action, scene }`）。
   - 投诉举报：`POST /mini/u/music/work/complaint`（入参 `{ work_id, reason }`）+ 证据上传 `POST /mini/u/music/work/risk/evidence`（`formData: { record_id }`，文件字段 `evidence`）。
   - 存为歌单：`POST /mini/u/music/queue/save_as_playlist`（入参 `{ title, description, work_ids }`）。
   - 歌词同步：按 `currentTime * 1000` 匹配最大 `time_ms <= currentMS` 行并驱动 `scroll-into-view`。
7. **空态 / 加载态 / 错误态**
   - 空态：`!currentWork && !isLoading` 显示「暂无播放内容」；无歌词显示「纯音乐」引导。
   - 错误态：无播放地址 Toast「暂无可播放音频」；获取地址失败 Toast「获取播放地址失败」；音频解码错误 Toast「播放失败」。
8. **最终态截图槽位**
   - `[SLOT: musicPlayer_lyrics.png]`
   - `[SLOT: musicPlayer_queue.png]`

---

### 6. 创作者主页（`musicCreator`）
1. **页面路径 / 标题 / 入参 query**
   - 路径：`pages/musicCreator/index`
   - 标题：`创作者`
   - 入参 query：`creator_id`（必填）
2. **所有区域布局与视觉组件**
   - 创作者头部卡片：色块头像（「音」）、眉标「创作者」、创作者名称、简介 `bio`。
   - 双 Tab 栏：「公开歌曲」/「公开歌单」。
   - 公开歌曲列表：色块封面 `♪`、歌名、首标签·音频格式、右侧播放按钮 `▶`。
   - 公开歌单列表：色块封面、歌单标题、「N 首歌曲」、右侧箭头 `›`。
3. **全部 Tab / 筛选 / 切换逻辑与默认值**
   - `activeTab` 默认 `'works'`，可切换 `'playlists'`。
4. **全部按钮、弹窗、交互与跳转目标**
   - 点击歌曲行 → `/pages/musicSong/index?work_id=<work_id>`。
   - 点击歌曲 `▶`：将创作者全部公开歌曲写入队列（`source.type='creator'`），跳转 `/pages/musicPlayer/index?work_id=<work_id>`。
   - 点击歌单行 → `/pages/musicPlaylist/index?playlist_id=<playlist_id>`。
   - 支持好友与朋友圈分享（`page_type='creator', object_id=creatorId`）。
5. **所有权限门禁与显隐条件**
   - 公开页面，无需登录。
6. **对应 `gtt_bk` 真实接口与前端格式化**
   - `GET /mini/music/creator`（公开，入参 `{ creator_id }`）：返回 `{ creator_id, name, avatar, bio, works, playlists }`。
7. **空态 / 加载态 / 错误态**
   - 加载态：「加载中...」；错误态：缺参「缺少创作者ID」、失败「创作者加载失败」；空态：「暂无公开歌曲」/「暂无公开歌单」。
8. **最终态截图槽位**
   - `[SLOT: musicCreator_works.png]`

---

### 7. 标签聚合页（`musicTag`）
1. **页面路径 / 标题 / 入参 query**
   - 路径：`pages/musicTag/index`
   - 标题：`标签`
   - 入参 query：`tag`（必填，URL 编码）
2. **所有区域布局与视觉组件**
   - 标签头部：眉标「标签」、`#{{tagName}}`、统计「N 首歌曲 · M 个歌单」。
   - 歌曲区块：色块封面 `♪`、歌名、创作者·首标签（可点进创作者页）、右侧播放 `▶`。
   - 歌单区块：色块封面、标题、简介、箭头 `›`。
3. **全部 Tab / 筛选 / 切换逻辑与默认值**
   - 无 Tab，按 `decodeURIComponent(tag)` 检索。
4. **全部按钮、弹窗、交互与跳转目标**
   - 点击歌曲 → `/pages/musicSong/index?work_id=<id>`；点击创作者 → `/pages/musicCreator/index?creator_id=<id>`；点击歌单 → `/pages/musicPlaylist/index?playlist_id=<id>`。
   - 点击播放 `▶`：写入队列（`source.type='tag'`）并跳转 `/pages/musicPlayer/index?work_id=<id>`。
   - 支持好友与朋友圈分享（`page_type='tag', object_id=tagName`）。
5. **所有权限门禁与显隐条件**
   - 公开页面，无需登录。
6. **对应 `gtt_bk` 真实接口与前端格式化**
   - 复用 `GET /mini/music/search`（公开，入参 `{ keyword: tagName }`），返回 `{ works, playlists }`。
7. **空态 / 加载态 / 错误态**
   - 加载态：「加载中...」；错误态：「缺少标签」/「标签内容加载失败」；空态：「暂无同标签歌曲」/「暂无同标签歌单」。
8. **最终态截图槽位**
   - `[SLOT: musicTag_list.png]`

---

### 8. 通用 H5 容器页（`webView`）
1. **页面路径 / 标题 / 入参 query**
   - 路径：`pages/webView/index`
   - 标题：`歌推推`
   - 入参 query：`url`（必填，仅允许站内相对路径，如 `/creator/new` 或电脑上传会话路径）
2. **所有区域布局与视觉组件**
   - 正常态：全屏 `<web-view src="{{src}}" binderror="onWebViewError">`。
   - 异常态：居中错误提示文案（`.webview-error`）。
3. **全部 Tab / 筛选 / 切换逻辑与默认值**
   - 无 Tab。
4. **全部按钮、弹窗、交互与跳转目标**
   - 通过 `utils/webView.js` 校验路径合法性（必须 `/` 开头，禁止 `//`、反斜杠、控制字符及入参自带 `token` 参数），拼接 `apiBaseUrl + path` 并自动附加当前用户 `?token=<jwt>`。
   - 合法路径时开启好友与朋友圈分享（分享路径不含 `token`，仅含 `url=<encodedPath>`）；非法路径隐藏分享菜单。
5. **所有权限门禁与显隐条件**
   - 自动透传本地 `token` 给 H5；无 `token` 时仍可打开公开 H5。
6. **对应 `gtt_bk` 真实接口与前端格式化**
   - 无独立 JSON API，承载服务端 H5 页面（如 `/creator/new`、电脑上传页等）。
7. **空态 / 加载态 / 错误态**
   - 参数非法：「页面参数错误」；网页加载失败：「页面加载失败，请稍后重试」。
8. **最终态截图槽位**
   - `[SLOT: webView_h5.png]`

---

### 9. 创作 Token 明细页（`musicTokenLedger`）
1. **页面路径 / 标题 / 入参 query**
   - 路径：`pages/musicTokenLedger/index`
   - 标题：`Token 明细`（背景 `#f5f5f7`，开启下拉刷新 `enablePullDownRefresh: true`）
   - 入参 query：无
2. **所有区域布局与视觉组件**
   - 顶部汇总卡（`.ledger-summary`）：标签「创作 Token / 当前可用」、余额大数字、规则条（「签到 +30」「歌曲 -10」「纯音乐 -15」，由后端 `rules` 动态覆盖）。
   - 消费历史列表（`.ledger-section`）：标题「消费历史」+ 总条数「N 条」+ 明细行（正负符号圆标、动作文案、日期与变动后余额、右侧变动金额）+ 底部「查看更多」按钮。
3. **全部 Tab / 筛选 / 切换逻辑与默认值**
   - 分页加载：`page: 1, pageSize: 20`，支持下拉刷新重置与触底/点击「查看更多」翻页。
4. **全部按钮、弹窗、交互与跳转目标**
   - 下拉刷新重置第 1 页；触底或点击「查看更多」加载下一页。
5. **所有权限门禁与显隐条件**
   - 依赖本地 `token`；无 `token` 时列表置空。
6. **对应 `gtt_bk` 真实接口与前端格式化**
   - `POST /mini/u/music/credits`（需听歌 JWT，入参 `{ page, page_size }`）：返回 `{ balance, rules: { check_in, song_cost, sound_cost }, ledgers, total, has_more }`。
   - 前端格式化：
     - `action` 映射：`checkin`→「每日签到」、`reserve`→「纯音乐/歌曲生成占用」、`consume`→「纯音乐/歌曲生成」、`release`→「生成失败返还」、`refund`→「退款返还」、其余取 `reason || 'Token 变动'`。
     - 时间截取 `created_at || business_date` 前 10 位（`YYYY-MM-DD`）；金额正数前缀 `+`（`income`），负数（`expense`）。
7. **空态 / 加载态 / 错误态**
   - 加载态：「加载中」；加载失败 Toast「加载失败」；空态：「暂无 Token 记录」。
8. **最终态截图槽位**
   - `[SLOT: musicTokenLedger_list.png]`

---

### 10. 作品数据洞察页（`musicInsights`）
1. **页面路径 / 标题 / 入参 query**
   - 路径：`pages/musicInsights/index`
   - 标题：`作品数据`
   - 入参 query：无
2. **所有区域布局与视觉组件**
   - 顶部横向作品切换条（`scroll-view scroll-x`）：展示用户名下全部作品标题。
   - 当前作品标题与状态标签（「公开作品」/「私密作品」）。
   - 核心指标三宫格（`.stat-grid`）：播放次数（`play_count`）、独立听众（`unique_listeners`）、完成播放（`completed_count`）。
   - 完播率行：`completion_rate` 格式化为整数百分比（`Math.round(val * 100)%`）。
   - 听众反馈列表：展示 `feedback_items` 的 `action` 与 `count`。
3. **全部 Tab / 筛选 / 切换逻辑与默认值**
   - 顶部作品 Tab 默认选中 `works[0]`，切换作品时重新拉取对应统计数据。
4. **全部按钮、弹窗、交互与跳转目标**
   - 点击作品标签切换选中作品并刷新统计。
5. **所有权限门禁与显隐条件**
   - 需听歌登录态（JWT）。
6. **对应 `gtt_bk` 真实接口与前端格式化**
   - `POST /mini/u/music/works/list`（需听歌 JWT）：返回 `{ data: [...] }`。
   - `GET /mini/u/music/work/stats`（需听歌 JWT，入参 `{ work_id }`）：返回 `{ play_count, unique_listeners, completed_count, completion_rate, feedback_items }`。
7. **空态 / 加载态 / 错误态**
   - 错误态：「作品数据暂不可用」/「作品数据加载失败，请稍后重试」；空态：「还没有可查看的作品数据」。
8. **最终态截图槽位**
   - `[SLOT: musicInsights_stats.png]`

---

### 11. 权利材料与公开申请页（`musicRights`）
1. **页面路径 / 标题 / 入参 query**
   - 路径：`pages/musicRights/index`
   - 标题：`权利材料`
   - 入参 query：`work_id`（必填）
2. **所有区域布局与视觉组件**
   - 顶部说明文案：「提交作品的权利主体和公开使用范围，审核通过后才会进入平台公开音乐库。」
   - 表单 4 项：权利主体（`holderName`，必填）、授权范围（`scope`，必填）、地域范围（`region`）、使用渠道（`channels`）。
   - 权利证明材料选择行（`.evidence-row`）：显示已选文件名或「选择文件」。
   - 底部提交按钮：「提交并申请公开」（带 `loading` 与 `disabled` 防重）。
3. **全部 Tab / 筛选 / 切换逻辑与默认值**
   - 无 Tab，所有表单字段默认空字符串。
4. **全部按钮、弹窗、交互与跳转目标**
   - 点击「权利证明材料」：调用 `wx.chooseMessageFile({ count: 1, type: 'file' })` 选择本地文件。
   - 点击「提交并申请公开」：校验 `workId`、`holderName`、`scope` 非空（否则 Toast「请填写权利主体和授权范围」）→ 串联调用：保存权利信息 →（若选了文件）上传证明材料 → 提交公开申请（固定声明「我确认拥有该作品的公开展示和播放授权。」）→ Toast「公开申请已提交」并在 500ms 后 `wx.navigateBack()`。
5. **所有权限门禁与显隐条件**
   - 需听歌登录态（JWT）。
6. **对应 `gtt_bk` 真实接口与前端格式化**
   - `POST /mini/u/music/work/rights`（需 JWT，入参 `{ work_id, holder_name, scope, region, channels }`），返回 `{ rights_id }`。
   - `POST /mini/u/music/work/rights/evidence`（需 JWT，`multipart/form-data`，文件字段 `evidence`，`formData: { rights_id }`）。
   - `POST /mini/u/music/work/public_apply`（需 JWT，入参 `{ work_id, declaration, evidence_note }`）。
7. **空态 / 加载态 / 错误态**
   - 提交中按钮 loading 禁用；失败 Toast 接口错误信息或「提交失败，请稍后重试」。
8. **最终态截图槽位**
   - `[SLOT: musicRights_form.png]`

---

## 二、音游模块（3 页）

### 12. 游戏大厅页（`gamePage`）
1. **页面路径 / 标题 / 入参 query**
   - 路径：`pages/gamePage/index`（TabBar 第 2 项）
   - 标题：`游戏`
   - 入参 query：无
2. **所有区域布局与视觉组件**
   - 顶部标题区：眉标「音乐游戏」、标题「选择一个挑战」。
   - 游戏入口卡片列表（共 2 张）：
     1. **节拍回声**（`key: 'echo'`）：四色垫视觉图、分类「节奏记忆」、描述「聆听、记忆、复现」、右侧本地历史最佳分。
     2. **聚心音符**（`key: 'orbit'`）：轨道圆环视觉图、分类「聚心挑战」、描述「全向汇聚，精准命中」、右侧本地历史最佳分。
3. **全部 Tab / 筛选 / 切换逻辑与默认值**
   - 无 Tab；每次 `onShow` 重新聚合两款游戏各难度下的本地最高分。
4. **全部按钮、弹窗、交互与跳转目标**
   - 点击「节拍回声」→ `/pages/beatEchoGame/index`。
   - 点击「聚心音符」→ `/pages/orbitBeatGame/index`。
   - 支持好友与朋友圈分享（标题「两款音乐挑战，测测你的节奏和反应」）。
5. **所有权限门禁与显隐条件**
   - 纯本地运行，免登录、无接口依赖。
6. **对应 `gtt_bk` 真实接口与前端格式化**
   - 无后端接口；读取本地 Storage：`music_game_best_score[_relaxed|_normal|_fast]` 与 `orbit_beat_best_[relaxed|normal|fast]` 取最大值。
7. **空态 / 加载态 / 错误态**
   - 无加载态与空态，最佳分默认为 `0`。
8. **最终态截图槽位**
   - `[SLOT: gamePage_lobby.png]`

---

### 13. 节拍回声游戏页（`beatEchoGame`）
1. **页面路径 / 标题 / 入参 query**
   - 路径：`pages/beatEchoGame/index`
   - 标题：`节拍回声`
   - 入参 query：`mode`（`relaxed|normal|fast`，默认 `normal`）、`challenge_score`（好友挑战目标分，可选）
2. **所有区域布局与视觉组件**
   - 顶部栏：眉标「节奏记忆」、标题「节拍回声」、当前难度「最佳成绩」。
   - 好友挑战横幅（仅 `challengeTarget > 0` 显示）：显示目标分与状态（「待完成」/「已超越」）。
   - 难度选择器（仅 `idle` 或 `game_over` 显示）：轻松（`relaxed`，1x）、标准（`normal`，1x）、极速（`fast`，2x）。
   - 舞台信息卡（`.game-stage`）：回合数、连续成功数、当前得分、节拍指示灯、状态文案与输入进度（`inputIndex + 1 / sequence.length`）。
   - 2×2 音垫网格（`.pad-grid`）：01 低音、02 和弦、03 高音、04 亮音（对应本地 `/assets/game/beat-*.mp3`）。
   - 底部控制区：`idle` 显示「开始挑战」；`game_over` 显示「再来一局」+「邀请好友」（`open-type="share"`）；进行中显示状态灯与提示文案。
3. **全部 Tab / 筛选 / 切换逻辑与默认值**
   - 状态机：`idle` → `showing`（系统演示）→ `input`（玩家复现）→ `round_complete`（680ms 后进入下一回合）→ `game_over`（按错中断）。
   - 难度默认 `'normal'`；回合加速公式：`max(minDelay, baseDelay - (round - 1) * acceleration)`；每回合得分 `round * 10 * multiplier`。
4. **全部按钮、弹窗、音频控制与跳转目标**
   - 音频：预创建 4 个 `wx.createInnerAudioContext()`（音量 `0.72`），页面卸载时销毁并清理全部 `setTimeout`。
   - 分享携带 `challenge_score=<bestScore>&mode=<selectedMode>`。
5. **所有权限门禁与显隐条件**
   - 纯本地运行，免登录。
6. **对应 `gtt_bk` 真实接口与前端格式化**
   - 无后端接口；最佳分写入 `music_game_best_score_<mode>`（`normal` 模式同步写入 `music_game_best_score`）。
7. **空态 / 加载态 / 错误态**
   - 无网络错误态。
8. **最终态截图槽位**
   - `[SLOT: beatEchoGame_playing.png]`

---

### 14. 聚心音符游戏页（`orbitBeatGame`）
1. **页面路径 / 标题 / 入参 query**
   - 路径：`pages/orbitBeatGame/index`
   - 标题：`聚心音符`（`disableScroll: true`）
   - 入参 query：`speed`（`relaxed|normal|fast`，默认 `normal`）、`challenge_score`（好友挑战目标分，可选）
2. **所有区域布局与视觉组件**
   - 顶部栏：眉标「聚心挑战」、标题「聚心音符」、当前速度「最佳」。
   - 好友挑战条（仅 `challengeTarget > 0` 显示）。
   - 模式选择器（仅 `idle` 显示）：时长模式（「45 秒」`timed` / 「不限时」`unlimited`）+ 速度模式（「舒缓」`relaxed` / 「标准」`normal` / 「疾速」`fast`）。
   - 计分板：得分、连击、剩余/已用时长。
   - 音符判定场（`.note-field`）：全向飞入音符、双层判定圆环（核心圆 100 分 / 外环 50 分）、命中反馈浮层、倍速指示（`paceLabel`）、失误计数（`MISS N / 4`）；非运行态覆盖提示/结算层。
   - 底部图例与操作区：`idle` 显示开始按钮；`finished` 显示「再来一局」「邀请挑战」「调整模式与速度」；`running` 且不限时模式显示「结束并结算」。
3. **全部 Tab / 筛选 / 切换逻辑与默认值**
   - 默认 `durationMode: 'timed'`（45 秒）、`selectedSpeed: 'normal'`；帧循环 `32ms`，判定容差窗口 `48ms`，最多同屏 6 个音符，连续 MISS 4 次提前结束。
   - 连击加分：`min(combo - 1, 10) * 5`。
4. **全部按钮、弹窗、音频控制与跳转目标**
   - 音频：核心命中 `/assets/game/beat-top.mp3`（音量 `0.88`）、外环命中 `/assets/game/beat-mid.mp3`（音量 `0.76`），卸载时清理定时器与音频实例。
   - 分享携带 `challenge_score=<bestScore>&speed=<selectedSpeed>`。
5. **所有权限门禁与显隐条件**
   - 纯本地运行，免登录。
6. **对应 `gtt_bk` 真实接口与前端格式化**
   - 无后端接口；最佳分写入 `orbit_beat_best_<speed>`。
7. **空态 / 加载态 / 错误态**
   - 无网络错误态。
8. **最终态截图槽位**
   - `[SLOT: orbitBeatGame_running.png]`

---

## 三、我的 / 登录 / 协议模块（4 页）

### 15. 我的页面（`profilePage`）
1. **页面路径 / 标题 / 入参 query**
   - 路径：`pages/profilePage/index`（TabBar 第 3 项）
   - 标题：`我的`（引入组件 `customer-service-modal`）
   - 入参 query：无
2. **所有区域布局与视觉组件**
   - 个人头部卡（`.profile-hero`）：头像（默认 `/images/profile.png`）、昵称（`display_name || nick_name || tel_phone || '已登录'`，未登录显示「未登录」）、副文案、右侧「登录」按钮（仅未登录显示）。
   - 快捷入口宫格（`.profile-quick-grid`）：
     - 「数据中心」（排行榜与歌单分析）
     - 「音乐创作」（仅 `musicFeatures.creation_entry_enabled === true` 显示，已登录时展示 Token 余额）
     - 「电脑上传」（导入私密音乐）
   - 我的播放清单行（仅 `currentMusicQueueVisible` 显示）：封面、当前歌名、「N 首歌曲 · 继续播放」。
   - 我的收藏歌曲列表（仅非空显示）。
   - 我的歌单列表（仅非空显示）。
   - 我的私密音乐列表（仅非空显示）：每行含歌名、格式·公开状态文案，以及条件按钮「申请公开」「数据」「申诉」。
   - 公开申请记录列表（仅非空显示）：作品标题、审核状态、时间、审核意见。
   - 投诉与申诉记录列表（仅非空显示）：类型（投诉/申诉）、作品 ID、状态、原因、处理意见。
   - 电脑上传弹窗（`.upload-modal`，`uploadSession` 非空时显示）：二维码图片、引导文案、「在当前设备打开」按钮、「复制电脑上传链接」按钮。
3. **全部 Tab / 筛选 / 切换逻辑与默认值**
   - 无 Tab；`onLoad` 与 `onShow` 均刷新功能开关、用户态、播放队列、歌单、收藏与私密作品。
4. **全部按钮、弹窗、交互与跳转目标**
   - 「登录」：触发 `app.requireLogin` 静默登录。
   - 「数据中心」：走 `analysisAccess.ensureDataAnalysisAccess`（校验手机号绑定）→ `/pages/index/index`。
   - 「音乐创作」→ `/pages/webView/index?url=%2Fcreator%2Fnew`。
   - 「电脑上传」：调用 `createMusicUploadSession()` 弹出二维码弹窗；「在当前设备打开」→ `/pages/webView/index?url=<upload_url>`；「复制电脑上传链接」写入剪贴板并 Toast「链接已复制」。
   - 我的播放清单 → `/pages/musicPlayer/index?work_id=<work_id>`；收藏歌曲/私密音乐行 → `/pages/musicSong/index?work_id=<work_id>`；我的歌单 → `/pages/musicPlaylist/index?playlist_id=<playlist_id>`。
   - 私密音乐行按钮：「申请公开」→ `/pages/musicRights/index?work_id=<work_id>`；「数据」→ `/pages/musicInsights/index`；「申诉」弹出可编辑模态框提交申诉并刷新列表。
5. **所有权限门禁与显隐条件**
   - 音乐创作入口受服务端开关 `musicFeatures.creation_entry_enabled` 控制。
   - 「申请公开」仅当 `visibility === 'private'` 且 `rights_status` 为 `unsubmitted` 或 `rejected` 时显示；「申诉」仅当 `visibility === 'suspended'` 时显示。
   - 「数据中心」强依赖手机号绑定门禁。
6. **对应 `gtt_bk` 真实接口与前端格式化**
   - `GET /mini/music/features`（公开，返回 `{ creation_entry_enabled }`）。
   - `GET /mini/u/info`、`GET /mini/u/music/queue`、`GET /mini/u/music/playlists/list`、`GET /mini/u/music/favorites`、`POST /mini/u/music/works/list`、`GET /mini/u/music/work/public_applications`、`GET /mini/u/music/work/risks`、`POST /mini/u/music/credits`、`POST /mini/u/music/upload/session`、`POST /mini/u/music/work/appeal`（均需听歌 JWT）。
   - 公开状态映射：`public`→「已公开」、`suspended`→「已暂停，等待处理」、`rights_status=reviewing`→「权利材料审核中」、`rights_status=approved && content_review_status=pending`→「内容审核中」、`content_review_status=rejected`→「内容审核未通过」、`rights_status=rejected`→「权利材料未通过，可重新申请」、默认「仅自己可见」。
7. **空态 / 加载态 / 错误态**
   - 未登录时各云端区块自动隐藏；播放清单与歌单在无 `token` 或接口失败时降级读取本地 Storage；电脑上传会话失败 Toast「上传入口暂不可用」。
8. **最终态截图槽位**
   - `[SLOT: profilePage_logged_in.png]`
   - `[SLOT: profilePage_upload_modal.png]`

---

### 16. 绑定手机号 / 登录页（`loginPage`）
1. **页面路径 / 标题 / 入参 query**
   - 路径：`pages/loginPage/index`
   - 标题：继承全局「歌推推」
   - 入参 query：`bindPhone=1`（必填；非 `bindPhone=1` 直接 `wx.reLaunch('/pages/musicHome/index')`）
2. **所有区域布局与视觉组件**
   - 顶部引导舞台（`.phone-bind-stage`）：图标 `▣`、眉标「数据分析」、标题「绑定手机号」、副文案「用于识别数据分析权益和账户安全校验」、隐私提示条「听歌与创作无需绑定手机号」。
   - 底部操作区（`.bind-actions`）：
     - 授权按钮：「授权手机号并绑定」（`open-type="getPhoneNumber"`，仅 `isBindPhoneMode` 显示，未勾选协议时禁用）。
     - 协议勾选栏：复选框 + 「我已阅读并同意《用户服务协议》及《隐私政策》」。
3. **全部 Tab / 筛选 / 切换逻辑与默认值**
   - `isAgreed` 默认 `false`；页面加载时自动执行 `preloadLogin()` 预取 `openid` 与 `sessionKey`。
4. **全部按钮、弹窗、交互与跳转目标**
   - 勾选/取消协议复选框切换 `isAgreed`。
   - 点击《用户服务协议》→ `/pages/serviceAgreement/index`；点击《隐私政策》→ `/pages/privacyPolicy/index`。
   - 点击「授权手机号并绑定」：校验 `isAgreed`、校验 `sessionInfo.sessionKey`（过期则重跑预登录）、校验用户同意授权 → 调 `POST /mini/login` → 写入新 `token` 与 `globalData.userInfo` → Toast「登录成功」→ `wx.navigateBack()`（失败则 `reLaunch('/pages/musicHome/index')`）。
5. **所有权限门禁与显隐条件**
   - 仅作为数据分析业务的手机号绑定入口；若非 `bindPhone=1` 模式自动回跳听歌首页。
6. **对应 `gtt_bk` 真实接口与前端格式化**
   - `POST /mini/code`（公开，入参 `{ code }`）：返回 `{ token?, user?, info: { openid, sessionKey } }`。
   - `POST /mini/login`（公开，入参 `{ openid, sessionKey, encryptedData, iv }`）：解密手机号并绑定/登录，返回 `{ token, user }`。
7. **空态 / 加载态 / 错误态**
   - 登录中全屏 Loading「登录中...」；错误态 Toast：「请先阅读并同意用户服务协议和隐私政策」「登录会话已过期，请重试」「您已拒绝授权」「预登录失败，请稍后重试」「登录失败，请稍后再试」。
8. **最终态截图槽位**
   - `[SLOT: loginPage_bind_phone.png]`

---

### 17. 用户服务协议页（`serviceAgreement`）
1. **页面路径 / 标题 / 入参 query**
   - 路径：`pages/serviceAgreement/index`
   - 标题：`用户服务协议`
   - 入参 query：无
2. **所有区域布局与视觉组件**
   - 静态法律文书容器（`.legal-document`）：主标题「歌推推用户服务协议」、发布/生效日期（2025年10月17日）、运营主体（重庆鼎铛有耳文化传播有限公司）、七大章节（一、服务内容；二、用户注册与账户；三、用户行为规范；四、知识产权；五、免责声明；六、协议的终止与修订；七、法律适用与争议解决）。
3. **全部 Tab / 筛选 / 切换逻辑与默认值**：无。
4. **全部按钮、弹窗、交互与跳转目标**：无交互按钮，仅支持滚动阅读与返回。
5. **所有权限门禁与显隐条件**：完全公开，免登录。
6. **对应 `gtt_bk` 真实接口与前端格式化**：无后端接口，纯静态 WXML。
7. **空态 / 加载态 / 错误态**：无。
8. **最终态截图槽位**：`[SLOT: serviceAgreement_doc.png]`

---

### 18. 隐私政策页（`privacyPolicy`）
1. **页面路径 / 标题 / 入参 query**
   - 路径：`pages/privacyPolicy/index`
   - 标题：`隐私政策`
   - 入参 query：无
2. **所有区域布局与视觉组件**
   - 静态法律文书容器（`.legal-document`）：主标题「歌推推隐私政策」、更新/生效日期（2025年10月17日）、五大章节（一、如何收集和使用个人信息：明确区分听歌微信登录无需手机号、数据分析需手机号、附加昵称头像；二、存储和保护；三、您的权利；四、政策更新；五、联系我们：公司名称与客服微信）。
3. **全部 Tab / 筛选 / 切换逻辑与默认值**：无。
4. **全部按钮、弹窗、交互与跳转目标**：无交互按钮，仅支持滚动阅读与返回。
5. **所有权限门禁与显隐条件**：完全公开，免登录。
6. **对应 `gtt_bk` 真实接口与前端格式化**：无后端接口，纯静态 WXML。
7. **空态 / 加载态 / 错误态**：无。
8. **最终态截图槽位**：`[SLOT: privacyPolicy_doc.png]`
