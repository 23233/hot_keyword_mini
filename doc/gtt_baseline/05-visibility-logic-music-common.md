# 歌推推（gtt）其余 18 页逐元素显示逻辑与 SDUI 2.0 全量对比

> **对标基线**：原版前端 `C:\Users\Admin\Desktop\projects\gtt\gtt` 听歌（11页）、音游（3页）、我的/登录/协议（4页）共 **18 个页面**的 `.wxml` 与 `.js`。
> **SDUI 2.0 对照源**：`services/gtt_template.go`、`minifront/src/utils/condition.ts`、`minifront/src/pages/webview/index.tsx`、`minifront/src/subgames/beatEcho/index.tsx`、`minifront/src/subgames/orbitBeat/index.tsx`。
> **条件引擎核验**：`minifront/src/utils/condition.ts` 已实现受控白名单作用域与 `and/or/not/eq/neq/in/exists/gt/gte/lt/lte/contains/starts_with/ends_with/empty/length_gt/length_lte`；注意当 `path` 对应值为 `undefined` 时，`neq: ""` 会求值为 `true`（`isLooseEqual(undefined, "") === false`），在 `visible_when` 中需警惕未初始化字段误显风险。

---

## 一、汇总统计

| 模块 | 原版页数 | SDUI 2.0 承载方式 | 主要差异特征 |
| :--- | :---: | :--- | :--- |
| 听歌模块 | 11 | 11 个 SDUI 页面（`music_home` 等）+ 原生 `pages/webview` | 多处列表空态/条件显隐简化；`music_player` 缺少纯音乐/队列 Tab 切换与播放/暂停互斥显隐；`music_playlist` 缺少 `canEditPlaylist` 编辑弹窗与 `userpl-` 权限显隐；`music_song` 缺少收藏态切换与加入歌单弹窗；`music_insights` 缺少作品 Tab 与公开/私密状态显隐；`music_rights` 缺少提交中 `disabled/loading` 与文件选择显隐 |
| 音游模块 | 3 | `game_hub`（SDUI）+ 2 个 Taro 原生分包（`subgames/beatEcho`、`subgames/orbitBeat`） | 2 个原生分包与原版显隐/状态机 **100% 一致**；`game_hub` 缺少本地历史最佳分展示 |
| 我的/登录/协议 | 4 | `profile`、`login`、`service_agreement`、`privacy_policy`（SDUI） | `profile` 缺少未登录态「登录」按钮、`creation_entry_enabled` 门禁、私密音乐「申请公开/申诉」条件按钮与申请/风控记录显隐；`login` 缺少协议勾选框与未勾选禁用态、`bindPhone=1` 模式门禁；两份协议页无条件分支（一致） |

---

## 二、逐页逐元素显示逻辑全量对比表

### 1. `musicHome`（听歌首页）→ SDUI `music_home`

| 页面 | 元素/要素 | 原版判断逻辑(含文件行号) | SDUI页面与节点ID | SDUI当前显隐/条件逻辑 | 一致性结论(一致/偏差/缺失)与风险说明 |
| :--- | :--- | :--- | :--- | :--- | :--- |
| `musicHome` | 顶部快捷播放按钮 `▶` | `wx:if="{{miniPlayerVisible}}"`（`musicHome/index.wxml:L7`） | `music_home` / 无 | 无对应顶部按钮，仅底部悬浮 `mh_mini_player` | **缺失**：顶部栏无快捷播放入口（低风险，底部有迷你播放器兜底）。 |
| `musicHome` | 搜索按钮文案（搜索/搜索中） | `{{isSearching ? homeCopy.searchingButton : homeCopy.searchButton}}`（`musicHome/index.wxml:L22`） | `music_home` / `mh_search_btn` | 固定文案「搜索」，无 `isSearching` 态切换 | **偏差**：搜索请求期间按钮无「搜索中」状态反馈。 |
| `musicHome` | 「收起搜索结果」按钮 | `wx:if="{{hasSearched}}"`（`musicHome/index.wxml:L24`） | `music_home` / `mh_search_section` 内 `mh_search_clear` | 外层 `visible_when: {path: "$state.has_searched", eq: true}`（`gtt_template.go:L855`） | **一致**。 |
| `musicHome` | 加载态 / 错误态 | `wx:if="{{isLoading}}"` / `wx:elif="{{error}}"`（`musicHome/index.wxml:L26-L27`） | `music_home` / 全局引擎加载态 | 由 SDUI 渲染器统一处理，模板内无独立错误占位 | **一致**（由框架统一承接）。 |
| `musicHome` | 今日推荐主推卡 | `wx:if="{{!hasSearched && recommendedWorks.length > 0}}"`（`musicHome/index.wxml:L29`） | `music_home` / `mh_hero_card` | `visible_when: {path: "$state.has_searched", neq: true}`（`gtt_template.go:L890`） | **偏差**：未判断 `recommended_works.length > 0`，列表为空时仍展示带默认文案「今日主推单曲」的空卡，点击无有效 `work_id`。 |
| `musicHome` | 搜索结果区及空态 | `wx:if="{{hasSearched}}"`；无结果 `wx:if="{{!isSearching && searchWorks.length === 0 && searchPlaylists.length === 0}}"`；歌曲/歌单分别判 `length > 0`（`musicHome/index.wxml:L43-L70`） | `music_home` / `mh_search_section`、`mh_sr_works`、`mh_sr_pl` | `visible_when: {path: "$state.has_searched", eq: true}`；歌曲循环自带 `emptyText: "暂无匹配歌曲"` | **偏差**：歌单为空时无联合空态判断，且 `mh_sr_works` 独立显示「暂无匹配歌曲」而非合并判空。 |
| `musicHome` | 推荐歌单区 | `wx:if="{{!hasSearched && recommendedPlaylists.length > 0}}"`（`musicHome/index.wxml:L72`） | `music_home` / `mh_pl_section` | `visible_when: {path: "$state.has_searched", neq: true}`（`gtt_template.go:L902`） | **偏差**：未判断 `recommended_playlists` 非空，空数组时仍渲染标题「推荐歌单」。 |
| `musicHome` | 推荐歌曲区及首曲去重 | 区块 `wx:if="{{hasSearched || recommendedWorks.length > 1}}"`；单行 `wx:if="{{hasSearched || index > 0}}"`（`musicHome/index.wxml:L85-L90`） | `music_home` / `mh_works_hdr`、`mh_works` | 始终渲染全部 `recommended_works`（无 `index > 0` 跳过） | **偏差**：常态下第 1 首歌在「今日推荐」与「推荐歌曲」中重复展示。 |
| `musicHome` | 场景区 | `wx:if="{{scenes.length > 0}}"`（`musicHome/index.wxml:L104`） | `music_home` / `mh_scenes_hdr`、`mh_scenes_scroll` | 无 `visible_when`，始终渲染标题 | **偏差**：无场景数据时仍渲染空标题「场景」。 |
| `musicHome` | 底部悬浮迷你播放器 | `wx:if="{{miniPlayerVisible}}"`（`musicHome/index.wxml:L116`） | `music_home` / `mh_mini_player` | `visible_when: {path: "$app.player.currentWork.title", neq: ""}`（`gtt_template.go:L363`） | **偏差（高风险）**：`condition.ts` 中 `undefined neq ""` 求值为 `true`！未播放任何歌曲时 `$app.player.currentWork.title` 为 `undefined`，会导致迷你播放器误显（显示「未在播放」）。应改为 `{path: "$app.player.currentWork.title", exists: true}`。 |

---

### 2. `musicScene`（场景详情）→ SDUI `music_scene`

| 页面 | 元素/要素 | 原版判断逻辑(含文件行号) | SDUI页面与节点ID | SDUI当前显隐/条件逻辑 | 一致性结论(一致/偏差/缺失)与风险说明 |
| :--- | :--- | :--- | :--- | :--- | :--- |
| `musicScene` | 加载态 / 错误态 / 主体 | `wx:if="{{isLoading}}"` / `wx:elif="{{error}}"` / `wx:elif="{{scene}}"`（`musicScene/index.wxml:L2-L5`） | `music_scene` / `ms_root` | 框架统一加载态，主体始终渲染 | **一致**。 |
| `musicScene` | 顶部一键播放 `▶` | `wx:if="{{scene.works.length > 0}}"`（`musicScene/index.wxml:L12`） | `music_scene` / 无 | 无顶部一键播放按钮 | **缺失**：缺少场景一键播放入口。 |
| `musicScene` | 推荐歌单区与空态 | `wx:if="{{scene.playlists.length === 0}}"`（`musicScene/index.wxml:L20`） | `music_scene` / 无 | 未渲染场景推荐歌单区块（改为心情筛选 Chip） | **缺失**：场景歌单区缺失。 |
| `musicScene` | 场景歌曲空态 | `wx:if="{{scene.works.length === 0}}"`（`musicScene/index.wxml:L36`） | `music_scene` / `ms_tracks` | `gttMusicTrackLoop` 内置 `emptyText: "当前场景暂无曲目"` | **一致**。 |

---

### 3. `musicPlaylist`（歌单详情）→ SDUI `music_playlist`

| 页面 | 元素/要素 | 原版判断逻辑(含文件行号) | SDUI页面与节点ID | SDUI当前显隐/条件逻辑 | 一致性结论(一致/偏差/缺失)与风险说明 |
| :--- | :--- | :--- | :--- | :--- | :--- |
| `musicPlaylist` | 创建者名称 | `wx:if="{{playlist.creator.nickname || playlist.creator.name}}"`（`musicPlaylist/index.wxml:L12`） | `music_playlist` / 无 | 未展示创建者 | **缺失**。 |
| `musicPlaylist` | 歌单标签分隔符与标签 | `wx:if="{{playlist.tags.length > 0}}"`（`musicPlaylist/index.wxml:L19`） | `music_playlist` / 无 | 未展示歌单标签 | **缺失**。 |
| `musicPlaylist` | 「编辑」按钮 | `wx:if="{{canEditPlaylist}}"`（`musicPlaylist/index.wxml:L23`，`playlist_id` 以 `userpl-` 开头） | `music_playlist` / 无 | 无编辑按钮与权限判断 | **缺失**：用户私密歌单无法编辑标题/简介/封面/场景/标签。 |
| `musicPlaylist` | 「播放全部」按钮 | `wx:if="{{playlist.works.length > 0}}"`（`musicPlaylist/index.wxml:L24`） | `music_playlist` / `mpl_play_all` | 始终显示，无 `works.length > 0` 判断（`gtt_template.go:L965`） | **偏差**：空歌单时仍可点击「播放全部」。 |
| `musicPlaylist` | 歌曲列表空态 | `wx:if="{{playlist.works.length === 0}}"`（`musicPlaylist/index.wxml:L29`） | `music_playlist` / `mpl_tracks` | `emptyText: "暂无歌单曲目"` | **一致**。 |
| `musicPlaylist` | 编辑歌单弹窗及封面预览/上传态 | `wx:if="{{editingPlaylist}}"`；封面图 `wx:if="{{editingPlaylist.coverPreview && editingPlaylist.coverPreview.indexOf('http') === 0}}"`；文案 `{{editingPlaylist.isUploadingCover ? '上传中' : '更换封面'}}`（`musicPlaylist/index.wxml:L43-L60`） | `music_playlist` / 无 | 无编辑歌单弹窗 | **缺失**。 |

---

### 4. `musicSong`（歌曲详情）→ SDUI `music_song`

| 页面 | 元素/要素 | 原版判断逻辑(含文件行号) | SDUI页面与节点ID | SDUI当前显隐/条件逻辑 | 一致性结论(一致/偏差/缺失)与风险说明 |
| :--- | :--- | :--- | :--- | :--- | :--- |
| `musicSong` | 封面图与音符占位互斥 | `wx:if="{{work.cover_url}}"` / `wx:else`（`musicSong/index.wxml:L8-L9`） | `music_song` / 无 | 仅使用 `gttAppleKickerHeader`，无封面区 | **缺失**。 |
| `musicSong` | 收藏按钮状态与文案 | `class="... {{isFavorited ? 'active' : ''}}"`；文案 `{{isFavorited ? '已收藏' : '收藏'}}`（`musicSong/index.wxml:L23`） | `music_song` / 无 | `msong_actions` 仅有「立即播放」「查看传播追踪」，无收藏按钮 | **缺失**。 |
| `musicSong` | 歌词区与翻译行 | `wx:if="{{work.lyrics.length > 0}}"`；翻译 `wx:if="{{item.translation}}"`（`musicSong/index.wxml:L34-L42`） | `music_song` / 无 | 无歌词展示区块 | **缺失**。 |
| `musicSong` | 加入歌单弹窗 | `wx:if="{{playlistPickerVisible}}"`（`musicSong/index.wxml:L55`） | `music_song` / 无 | 无加入歌单按钮及弹窗 | **缺失**。 |

---

### 5. `musicPlayer`（音乐播放器）→ SDUI `music_player`

| 页面 | 元素/要素 | 原版判断逻辑(含文件行号) | SDUI页面与节点ID | SDUI当前显隐/条件逻辑 | 一致性结论(一致/偏差/缺失)与风险说明 |
| :--- | :--- | :--- | :--- | :--- | :--- |
| `musicPlayer` | 空态 / 播放主体 | `wx:if="{{!currentWork && !isLoading}}"` / `wx:if="{{currentWork}}"`（`musicPlayer/index.wxml:L2-L4`） | `music_player` / `mp_stage` | 始终渲染，无空态判断，依赖默认文案「晨光微醺」 | **偏差**：无播放内容时展示占位假歌名而非「暂无播放内容」。 |
| `musicPlayer` | 封面图与音符互斥 | `wx:if="{{currentWork.cover_url}}"` / `wx:else`（`musicPlayer/index.wxml:L7-L8`） | `music_player` / `mp_cover_img` | 直接渲染 `S2Image`（带 `cover_color` 兜底） | **一致**（由 Image 原语兜底）。 |
| `musicPlayer` | 收藏心形态 | `class="... {{isFavorited ? 'active' : ''}}"`；文案 `{{isFavorited ? '♥' : '♡'}}`（`musicPlayer/index.wxml:L18`） | `music_player` / `mp_fav_btn` | 固定红心图标，无已收藏/未收藏状态切换与取消收藏（`gtt_template.go:L1097-L1102`） | **偏差**：无法区分是否已收藏，且只能收藏不能取消收藏。 |
| `musicPlayer` | 标签行 | `wx:if="{{currentWork.tags.length > 0}}"`（`musicPlayer/index.wxml:L21`） | `music_player` / 无 | 未展示歌曲标签 | **缺失**。 |
| `musicPlayer` | 播放/暂停按钮互斥 | 单按钮 `{{isPlaying ? 'Ⅱ' : '▶'}}`（`musicPlayer/index.wxml:L32`） | `music_player` / `mp_play_btn` + `mp_pause_btn` | 并排同时展示「播放」与「暂停」两个按钮，无 `isPlaying` 显隐互斥（`gtt_template.go:L1066-L1088`） | **偏差**：与原版单钮切换不同，且进度条 `mp_progress_fill` 写死 `w-[35%]`（静态假进度）。 |
| `musicPlayer` | 歌词/播放清单双 Tab 与高亮 | `playerPanel === 'lyrics'` / `playerPanel === 'queue'`；高亮行 `index === activeLyricIndex`；纯音乐 `wx:if="{{playerPanel === 'lyrics' && currentWork.lyrics.length === 0}}"`（`musicPlayer/index.wxml:L45-L67`） | `music_player` / `mp_lrc_box` | 仅展示单行歌词文本，无「歌词/播放清单」Tab 切换、无纯音乐空态、无队列列表与「存为歌单」 | **缺失**。 |

---

### 6. `musicCreator`（创作者主页）→ SDUI `music_creator`

| 页面 | 元素/要素 | 原版判断逻辑(含文件行号) | SDUI页面与节点ID | SDUI当前显隐/条件逻辑 | 一致性结论(一致/偏差/缺失)与风险说明 |
| :--- | :--- | :--- | :--- | :--- | :--- |
| `musicCreator` | 「公开歌曲/公开歌单」双 Tab 切换 | `activeTab === 'works'` / `activeTab === 'playlists'`；各自空态 `length === 0`（`musicCreator/index.wxml:L18-L37`） | `music_creator` / `mc_songs` | 仅渲染代表作品列表，无双 Tab 与公开歌单列表（`gtt_template.go:L1134-L1141`） | **缺失**：缺少「公开歌单」Tab 与切换逻辑。 |

---

### 7. `musicTag`（标签聚合页）→ SDUI `music_tag`

| 页面 | 元素/要素 | 原版判断逻辑(含文件行号) | SDUI页面与节点ID | SDUI当前显隐/条件逻辑 | 一致性结论(一致/偏差/缺失)与风险说明 |
| :--- | :--- | :--- | :--- | :--- | :--- |
| `musicTag` | 歌曲/歌单双区块空态 | `wx:if="{{works.length === 0}}"` / `wx:if="{{playlists.length === 0}}"`（`musicTag/index.wxml:L14,L29`） | `music_tag` / `mt_chips` + `mt_list` | 新增横向标签 Chip（`conditional_tw`: `$state.tag_id eq $item.value` 绿底白字），但缺少同标签歌单区块（`gtt_template.go:L1154-L1178`） | **偏差**：歌曲空态一致，缺少同标签歌单列表；Chip 选中态逻辑正确。 |

---

### 8. `webView`（通用 H5 容器）→ SDUI `music_webview` + 原生 `pages/webview`

| 页面 | 元素/要素 | 原版判断逻辑(含文件行号) | SDUI页面与节点ID | SDUI当前显隐/条件逻辑 | 一致性结论(一致/偏差/缺失)与风险说明 |
| :--- | :--- | :--- | :--- | :--- | :--- |
| `webView` | `<web-view>` 与错误态互斥 | `wx:if="{{src}}"` / `wx:else`（`webView/index.wxml:L1-L4`） | `pages/webview/index.tsx` | 四态互斥：`if (guard)` → `if (targetUrl)` → `if (loading && !errorMsg)` → 兜底错误卡（`webview/index.tsx:L281-L326`） | **一致**（且增强了分享登录门禁 `guard` 与加载态区分）。 |

---

### 9. `musicTokenLedger`（创作 Token 明细）→ SDUI `music_token_ledger`

| 页面 | 元素/要素 | 原版判断逻辑(含文件行号) | SDUI页面与节点ID | SDUI当前显隐/条件逻辑 | 一致性结论(一致/偏差/缺失)与风险说明 |
| :--- | :--- | :--- | :--- | :--- | :--- |
| `musicTokenLedger` | 列表/空态/加载态/查看更多 | `wx:if="{{ledgers.length > 0}}"` / `wx:elif="{{!isLoading}}"` / `wx:if="{{isLoading}}"` / `wx:if="{{hasMore && !isLoading}}"`；金额正负 class `amountClass`（`musicTokenLedger/index.wxml:L21-L42`） | `music_token_ledger` / `mtl_tbl` | 表格渲染 `{{$data.ledger.records}}`，无「查看更多」分页显隐，无正负金额颜色区分（`gtt_template.go:L1212-L1216`） | **偏差**：字段名原版为 `ledgers`/`change_amount`，SDUI 模板取 `records`/`delta`（需依赖适配器转换）；缺少分页加载更多按钮。 |

---

### 10. `musicInsights`（作品数据洞察）→ SDUI `music_insights`

| 页面 | 元素/要素 | 原版判断逻辑(含文件行号) | SDUI页面与节点ID | SDUI当前显隐/条件逻辑 | 一致性结论(一致/偏差/缺失)与风险说明 |
| :--- | :--- | :--- | :--- | :--- | :--- |
| `musicInsights` | 错误态 / 空态 / 主体 | `wx:if="{{!isLoading && error}}"` / `wx:if="{{!isLoading && works.length === 0}}"` / `wx:if="{{works.length > 0}}"`（`musicInsights/index.wxml:L2-L4`） | `music_insights` / `mi_works` | 始终渲染 KPI 与作品列表（`gtt_template.go:L1228-L1235`） | **偏差**。 |
| `musicInsights` | 作品切换 Tab 与公开/私密标签 | 选中态 `item.work_id === selectedWork.work_id`；状态文案 `selectedWork.visibility === 'public' ? '公开作品' : '私密作品'`；统计区 `wx:if="{{stats}}"`（`musicInsights/index.wxml:L6-L18`） | `music_insights` / 无 | 无作品切换 Tab、无公开/私密状态标签、无完播率与听众反馈区块 | **缺失**。 |

---

### 11. `musicRights`（权利材料与公开申请）→ SDUI `music_rights`

| 页面 | 元素/要素 | 原版判断逻辑(含文件行号) | SDUI页面与节点ID | SDUI当前显隐/条件逻辑 | 一致性结论(一致/偏差/缺失)与风险说明 |
| :--- | :--- | :--- | :--- | :--- | :--- |
| `musicRights` | 材料文件名占位 | `{{evidenceName || '选择文件'}}`（`musicRights/index.wxml:L9`） | `music_rights` / 无 | 无文件选择行 | **缺失**。 |
| `musicRights` | 提交按钮防重态 | `loading="{{submitting}}" disabled="{{submitting}}"`（`musicRights/index.wxml:L10`） | `music_rights` / `mr_submit_btn` | 无 `disabled`/`loading` 动态状态绑定（`gtt_template.go:L1258`） | **偏差**：网络慢时存在重复提交风险。 |

---

### 12. `gamePage`（游戏大厅）→ SDUI `game_hub`

| 页面 | 元素/要素 | 原版判断逻辑(含文件行号) | SDUI页面与节点ID | SDUI当前显隐/条件逻辑 | 一致性结论(一致/偏差/缺失)与风险说明 |
| :--- | :--- | :--- | :--- | :--- | :--- |
| `gamePage` | 视觉图条件分支 | `wx:if="{{item.key === 'echo'}}"` / `wx:else`（`gamePage/index.wxml:L16-L28`） | `game_hub` / `gh_card_echo`、`gh_card_orbit` | 静态展开为两张独立卡片（`gtt_template.go:L1287-L1366`） | **一致**（但未展示本地历史最佳分 `bestScore`）。 |

---

### 13. `beatEchoGame`（节拍回声）→ 原生分包 `subgames/beatEcho/index.tsx`

| 页面 | 元素/要素 | 原版判断逻辑(含文件行号) | SDUI页面与节点ID | SDUI当前显隐/条件逻辑 | 一致性结论(一致/偏差/缺失)与风险说明 |
| :--- | :--- | :--- | :--- | :--- | :--- |
| `beatEchoGame` | 好友挑战横幅与超越态 | `wx:if="{{challengeTarget > 0}}"`；`{{challengeBeaten ? '已超越' : '待完成'}}`（`beatEchoGame/index.wxml:L13-L19`） | `subgames/beatEcho` | `{challengeTarget > 0 && (...)}`（`beatEcho/index.tsx:L392-L402`） | **一致**。 |
| `beatEchoGame` | 难度选择器显隐与选中态 | `wx:if="{{status === 'idle' || status === 'game_over'}}"`；选中 `selectedMode === item.key`；倍率 `wx:if="{{item.multiplier > 1}}"`（`beatEchoGame/index.wxml:L21-L35`） | `subgames/beatEcho` | `{(status === 'idle' || status === 'game_over') && (...)}`（`beatEcho/index.tsx:L404-L418`） | **一致**。 |
| `beatEchoGame` | 节拍灯/输入进度/音垫锁定/底部三态 | `status === 'showing'` / `status === 'input'` / `activePad === index` / `status !== 'input'` / `idle` vs `game_over` vs 其余（`beatEchoGame/index.wxml:L52-L87`） | `subgames/beatEcho` | 逐项 1:1 复刻（`beatEcho/index.tsx:L439-L496`） | **一致**。 |

---

### 14. `orbitBeatGame`（聚心音符）→ 原生分包 `subgames/orbitBeat/index.tsx`

| 页面 | 元素/要素 | 原版判断逻辑(含文件行号) | SDUI页面与节点ID | SDUI当前显隐/条件逻辑 | 一致性结论(一致/偏差/缺失)与风险说明 |
| :--- | :--- | :--- | :--- | :--- | :--- |
| `orbitBeatGame` | 挑战条 / 时长与速度选择器 | `wx:if="{{challengeTarget > 0}}"`；`wx:if="{{status === 'idle'}}"`；选中 `durationMode`/`selectedSpeed`（`orbitBeatGame/index.wxml:L13-L34`） | `subgames/orbitBeat` | 原生 React 条件渲染 1:1 复刻 | **一致**。 |
| `orbitBeatGame` | 计分板时长/命中反馈/遮罩/倍速/MISS/底部三态 | `durationMode === 'timed'`；`hitFeedback === '外环命中'/'核心命中'`；`status !== 'running'`；`status === 'running'`；`idle/finished/running`（`orbitBeatGame/index.wxml:L46-L118`） | `subgames/orbitBeat` | 原生 React 条件渲染 1:1 复刻 | **一致**。 |

---

### 15. `profilePage`（我的）→ SDUI `profile`

| 页面 | 元素/要素 | 原版判断逻辑(含文件行号) | SDUI页面与节点ID | SDUI当前显隐/条件逻辑 | 一致性结论(一致/偏差/缺失)与风险说明 |
| :--- | :--- | :--- | :--- | :--- | :--- |
| `profilePage` | 头部未登录态与「登录」按钮 | 昵称 `{{isLoggedIn ? userDisplayName : '未登录'}}`；副文案三元；按钮 `wx:if="{{!isLoggedIn}}"`（`profilePage/index.wxml:L7-L10`） | `profile` / `pf_hdr`、`pf_avatar`、`pf_vip_badge` | 头像 `visible_when: {path: "$data.me.avatar_url", neq: ""}`；VIP 徽章 `eq: true`；无未登录「登录」按钮（改为底部菜单入口）（`gtt_template.go:L3029-L3042`） | **偏差（高风险）**：`$data.me.avatar_url` 为 `undefined` 时 `neq: ""` 为 `true`，会渲染空 `src` 的 `<image>` 遮挡首字「林」；应改为 `exists: true`。 |
| `profilePage` | 「音乐创作」磁贴门禁 | `wx:if="{{musicFeatures.creation_entry_enabled}}"`；余额 `wx:if="{{isLoggedIn}}"`（`profilePage/index.wxml:L20-L25`） | `profile` / `pf_tile_ledger` | 固定展示「激励账本」磁贴，无 `creation_entry_enabled` 开关门禁（`gtt_template.go:L3063-L3076`） | **偏差**：无法受后端 `/mini/music/features` 开关动态隐藏。 |
| `profilePage` | 我的播放清单行 | `wx:if="{{currentMusicQueueVisible}}"`（`profilePage/index.wxml:L35`） | `profile` / 无 | 未在页面内渲染播放清单行 | **缺失**。 |
| `profilePage` | 我的收藏歌曲 / 我的歌单区块显隐 | `wx:if="{{favoriteMusicWorks.length > 0}}"` / `wx:if="{{localMusicPlaylists.length > 0}}"`（`profilePage/index.wxml:L45,L67`） | `profile` / `pf_fav_hdr`、`pf_pl_hdr` | 始终渲染标题与空态（`gtt_template.go:L3096-L3100`） | **偏差**：无数据时仍占位展示区块标题。 |
| `profilePage` | 我的私密音乐及「申请公开/申诉」条件按钮 | 区块 `wx:if="{{myMusicWorks.length > 0}}"`；申请公开 `wx:if="{{item.visibility === 'private' && (item.rights_status === 'unsubmitted' || item.rights_status === 'rejected')}}"`；申诉 `wx:if="{{item.visibility === 'suspended'}}"`（`profilePage/index.wxml:L89-L116`） | `profile` / 无 | 未渲染「我的私密音乐」列表与条件按钮 | **缺失**。 |
| `profilePage` | 公开申请记录 / 投诉与申诉记录 | `wx:if="{{publicApplications.length > 0}}"` / `wx:if="{{musicRiskRecords.length > 0}}"`；审核意见 `wx:if="{{item.review_note}}"`（`profilePage/index.wxml:L118-L143`） | `profile` / 无 | 未渲染两类记录区块 | **缺失**。 |
| `profilePage` | 电脑上传弹窗与二维码 | `wx:if="{{uploadSession}}"`；二维码 `wx:if="{{uploadSession.qr_code}}"`（`profilePage/index.wxml:L145-L154`） | `profile` / `pf_upload_modal` | `S2Modal` 受 `show_desktop_upload_modal` 控制，二维码带 SVG 兜底（`gtt_template.go:L240-L264`） | **一致**。 |

---

### 16. `loginPage`（绑定手机号/登录）→ SDUI `login`

| 页面 | 元素/要素 | 原版判断逻辑(含文件行号) | SDUI页面与节点ID | SDUI当前显隐/条件逻辑 | 一致性结论(一致/偏差/缺失)与风险说明 |
| :--- | :--- | :--- | :--- | :--- | :--- |
| `loginPage` | 绑定手机号按钮显隐与未同意禁用 | `wx:if="{{isBindPhoneMode}}"`；`class="... {{!isAgreed ? 'is-disabled' : ''}}"`；`disabled="{{!isAgreed}}"`（`loginPage/index.wxml:L14`） | `login` / `lg_auth`、`lg_bind` | 始终同时展示「微信一键登录」与「绑定手机号」，无 `bindPhone=1` 门禁，无协议勾选框与 `disabled` 拦截（`gtt_template.go:L3123-L3143`） | **偏差（合规风险）**：缺少协议勾选前置校验与未勾选禁用态，存在微信小程序合规审核风险。 |

---

### 17. `serviceAgreement`（用户服务协议）→ SDUI `service_agreement`

| 页面 | 元素/要素 | 原版判断逻辑(含文件行号) | SDUI页面与节点ID | SDUI当前显隐/条件逻辑 | 一致性结论(一致/偏差/缺失)与风险说明 |
| :--- | :--- | :--- | :--- | :--- | :--- |
| `serviceAgreement` | 纯静态法律文本 | 无任何条件判断（`serviceAgreement/index.wxml:L1-L85`） | `service_agreement` / `sa_card` | 纯静态 `S2Text` 渲染（`gtt_template.go:L3149-L3163`） | **一致**。 |

---

### 18. `privacyPolicy`（隐私政策）→ SDUI `privacy_policy`

| 页面 | 元素/要素 | 原版判断逻辑(含文件行号) | SDUI页面与节点ID | SDUI当前显隐/条件逻辑 | 一致性结论(一致/偏差/缺失)与风险说明 |
| :--- | :--- | :--- | :--- | :--- | :--- |
| `privacyPolicy` | 纯静态法律文本 | 无任何条件判断（`privacyPolicy/index.wxml:L1-L57`） | `privacy_policy` / `pp_card` | 纯静态 `S2Text` 渲染（`gtt_template.go:L3167-L3180`） | **一致**。 |
