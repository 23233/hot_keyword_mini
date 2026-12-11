// Package services gtt_adapter.go
package services

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"
)

// defaultGTTRankDate 按北京时间（UTC+8）计算歌推推默认榜单日期：每日 10:00 前取前一天，否则取当天。
func defaultGTTRankDate() string {
	cst := time.FixedZone("CST", 8*3600)
	now := time.Now().In(cst)
	if now.Hour() < 10 {
		now = now.AddDate(0, 0, -1)
	}
	return now.Format("2006-01-02")
}

// parseGTTTime 宽容解析上游返回的 RFC3339 / ISO8601 / 常规时间字符串或 Unix 时间戳。
func parseGTTTime(raw interface{}) (time.Time, bool) {
	switch v := raw.(type) {
	case string:
		s := strings.TrimSpace(v)
		if s == "" {
			return time.Time{}, false
		}
		layouts := []string{
			time.RFC3339Nano,
			time.RFC3339,
			"2006-01-02T15:04:05",
			"2006-01-02 15:04:05",
			"2006-01-02",
		}
		for _, layout := range layouts {
			if t, err := time.Parse(layout, s); err == nil {
				return t, true
			}
		}
		return time.Time{}, false
	case float64, int, int64:
		n, ok := gttToFloat64(v)
		if !ok || n <= 0 {
			return time.Time{}, false
		}
		if n > 1e12 {
			return time.UnixMilli(int64(n)), true
		}
		return time.Unix(int64(n), 0), true
	default:
		return time.Time{}, false
	}
}

// formatGTTBeijingTime 将上游时间统一格式化为北京时间 "2006-01-02 15:04:05"。
func formatGTTBeijingTime(raw interface{}) string {
	t, ok := parseGTTTime(raw)
	if !ok {
		if s, okStr := raw.(string); okStr {
			return strings.TrimSpace(s)
		}
		return ""
	}
	cst := time.FixedZone("CST", 8*3600)
	return t.In(cst).Format("2006-01-02 15:04:05")
}

const (
	// gttDailyReportTmplID 歌推推每日报告订阅消息模板 ID。
	gttDailyReportTmplID = "EzjsLtsyQKZomO9QW-l0rRaTuAI8Wa4XLwrrB-3TTVE"
	// gttAlertTmplID 歌推推歌手盾异常告警订阅消息模板 ID。
	gttAlertTmplID = "k0-K86qgQD0zEm72EvI73cdydnadQbPCX5xFK8U6CTI"
)

// AdaptGTTAnalyticsResponse 对歌推推 gtt_analytics 上游响应执行无状态、无损 BFF 规整适配。
// 保留全部原始字段，仅按路径补充规整视图字段，100% 兼容真实 gtt_bk 响应格式。
func AdaptGTTAnalyticsResponse(reqPath string, raw interface{}) interface{} {
	if raw == nil {
		return nil
	}
	p := strings.TrimRight(strings.TrimSpace(reqPath), "/")
	if p == "" {
		return raw
	}

	// 显式支持顶层 JSON 数组（例如 /mini_analysis/u/playlist/analyze_advanced 直接返回 []PlayListSnapshot）。
	if arr, ok := raw.([]interface{}); ok {
		if arr == nil {
			return raw
		}
		if p == "/mini_analysis/u/playlist/analyze_advanced" || strings.HasSuffix(p, "/playlist/analyze_advanced") {
			return adaptGTTPlaylistAnalyzeAdvancedSlice(arr)
		}
		return raw
	}

	// 防 typed nil map panic。
	root, ok := raw.(map[string]interface{})
	if !ok || root == nil {
		return raw
	}

	// 若上游返回非 0 业务错误码，原样透传不污染错误响应。
	if codeVal, exists := root["code"]; exists {
		if codeNum, ok := gttToFloat64(codeVal); ok && codeNum != 0 {
			return root
		}
	}

	switch {
	case p == "/mini_analysis/rank_list":
		adaptGTTRankList(root)
	case p == "/mini_analysis/playlist/top_increment":
		adaptGTTPlaylistTopIncrement(root)
	case p == "/mini_analysis/u/custom_playlist_ranks":
		adaptGTTCustomPlaylistRanks(root)
	case p == "/mini_analysis/u/custom_playlist_ranks/data":
		adaptGTTCustomPlaylistRanksData(root)
	case p == "/mini_analysis/u/artist_shield/subscription_status":
		adaptGTTArtistShieldSubscriptionStatus(root)
	case p == "/mini_analysis/u/artist_shield/summary_report" || strings.HasSuffix(p, "/artist_shield/summary_report"):
		adaptGTTArtistShieldSummaryReport(root)
	case p == "/mini_analysis/u/daily_report/status":
		adaptGTTDailyReportStatus(root)
	case p == "/mini_analysis/u/daily_report/data":
		adaptGTTDailyReportData(root)
	case p == "/mini_analysis/u/favorite/list":
		adaptGTTFavoriteList(root)
	case p == "/mini/promotion/config":
		adaptGTTPromotionConfig(root)
	case p == "/mini/u/info":
		adaptGTTUserInfo(root)
	case p == "/mini/u/music/favorites":
		adaptGTTMusicListAlias(root, "works")
	case p == "/mini/u/music/works/list" || strings.HasSuffix(p, "/music/works/list"):
		adaptGTTMusicWorksList(root)
	case p == "/mini/u/music/playlists/list" || strings.HasSuffix(p, "/playlists/list"):
		adaptGTTMusicListAlias(root, "playlists")
	case p == "/mini/u/music/work/rights":
		adaptGTTMusicListAlias(root, "items")
	case p == "/mini/u/music/credits":
		adaptGTTMusicCredits(root)
	case p == "/mini_analysis/u/analyze_song":
		adaptGTTAnalyzeSong(root)
	case p == "/mini_analysis/u/song_detail" || p == "/mini_analysis/song_detail" || strings.HasSuffix(p, "/song_detail"):
		adaptGTTSongDetail(root)
	case p == "/mini_analysis/u/playlist/detail_analyze" || p == "/mini_analysis/playlist/detail_analyze" || strings.HasSuffix(p, "/playlist/detail_analyze"):
		adaptGTTPlaylistDetailAnalyze(root)
	case p == "/mini_analysis/u/playlist/analyze_advanced" || p == "/mini_analysis/playlist/analyze_advanced" || strings.HasSuffix(p, "/playlist/analyze_advanced"):
		adaptGTTPlaylistAnalyzeAdvanced(root)
	case p == "/mini_analysis/u/artist/songs_data" || p == "/mini_analysis/artist/songs_data" || strings.HasSuffix(p, "/artist/songs_data"):
		adaptGTTArtistSongsData(root)
	case p == "/mini_analysis/u/user/playlists_data" || p == "/mini_analysis/user/playlists_data" || strings.HasSuffix(p, "/user/playlists_data"):
		adaptGTTUserPlaylistsData(root)
	case p == "/mini_analysis/u/song_trace_report/status" || strings.HasSuffix(p, "/song_trace_report/status"):
		adaptGTTSongTraceReportStatus(root)
	case p == "/mini_analysis/u/song_trace_report/detail" || p == "/mini_analysis/song_trace_report/detail" || strings.HasSuffix(p, "/song_trace_report/detail"):
		adaptGTTSongTraceReportDetail(root)
	case p == "/mini_analysis/u/playlist_export/status" || strings.HasSuffix(p, "/playlist_export/status"):
		adaptGTTPlaylistExportStatus(root)
	case p == "/mini_analysis/u/playlist_export/detail" || p == "/mini_analysis/playlist_export/detail" || strings.HasSuffix(p, "/playlist_export/detail"):
		adaptGTTPlaylistExportDetail(root)
	case p == "/mini_analysis/u/artist_shield/artist_report" || strings.HasSuffix(p, "/artist_shield/artist_report") || p == "/mini_analysis/artist_shield/artist" || strings.HasSuffix(p, "/artist_shield/artist"):
		adaptGTTArtistShieldArtistReport(root)
	case p == "/mini/kf_info":
		adaptGTTKFInfo(root)
	case p == "/mini/u/music/upload/session":
		adaptGTTUploadSession(root)
	}
	return root
}

// gttDataObj 返回响应中的 data 对象（若存在且非 nil）；否则返回 root 自身。
func gttDataObj(root map[string]interface{}) map[string]interface{} {
	if d, ok := root["data"].(map[string]interface{}); ok && d != nil {
		return d
	}
	return root
}

// setIfAbsent 仅在目标键不存在时写入，避免覆盖上游已有字段。
func setIfAbsent(m map[string]interface{}, key string, val interface{}) {
	if m == nil {
		return
	}
	if _, exists := m[key]; !exists {
		m[key] = val
	}
}

// gttIsEmptyValue 判断值是否为 nil 或纯空白字符串。
func gttIsEmptyValue(v interface{}) bool {
	if v == nil {
		return true
	}
	if s, ok := v.(string); ok {
		return strings.TrimSpace(s) == ""
	}
	return false
}

// isOfficialPlaylist 1:1 对齐原版 util.js isPlatformOwnedPlaylistName：仅匹配平台自营歌单创建者。
func isOfficialPlaylist(createUserName string) bool {
	name := strings.TrimSpace(createUserName)
	if name == "" {
		return false
	}
	keywords := []string{"网易云音乐", "网易云", "云音乐"}
	for _, kw := range keywords {
		if strings.Contains(name, kw) {
			return true
		}
	}
	return false
}

// sanitizeGTTPlatformText 1:1 对齐原版 sanitizeExternalPlatformName：将外部平台名称替换为通用词。
func sanitizeGTTPlatformText(value, replacement string) string {
	text := strings.TrimSpace(value)
	if text == "" {
		return ""
	}
	if isOfficialPlaylist(text) {
		if replacement == "平台歌单" {
			return "平台歌单"
		}
		text = strings.ReplaceAll(text, "网易云音乐", replacement)
		text = strings.ReplaceAll(text, "网易云", replacement)
		text = strings.ReplaceAll(text, "云音乐", replacement)
	}
	return text
}

// formatGTTMetric 将数值指标格式化为中文易读单位（万/亿）。
func formatGTTMetric(val interface{}) string {
	num, ok := gttToFloat64(val)
	if !ok {
		return "0"
	}
	abs := math.Abs(num)
	switch {
	case abs >= 1e8:
		return fmt.Sprintf("%.2f亿", num/1e8)
	case abs >= 1e4:
		return fmt.Sprintf("%.1f万", num/1e4)
	default:
		if num == math.Trunc(num) {
			return strconv.FormatInt(int64(num), 10)
		}
		return strconv.FormatFloat(num, 'f', 1, 64)
	}
}

// gttToFloat64 宽容转换任意数字或数字字符串为 float64，过滤 NaN 与 Inf。
func gttToFloat64(v interface{}) (float64, bool) {
	var f float64
	switch n := v.(type) {
	case float64:
		f = n
	case float32:
		f = float64(n)
	case int:
		f = float64(n)
	case int64:
		f = float64(n)
	case int32:
		f = float64(n)
	case string:
		parsed, err := strconv.ParseFloat(strings.TrimSpace(n), 64)
		if err != nil {
			return 0, false
		}
		f = parsed
	default:
		return 0, false
	}
	if math.IsNaN(f) || math.IsInf(f, 0) {
		return 0, false
	}
	return f, true
}

// gttToInt 宽容转换任意数字或字符串为 int。
func gttToInt(v interface{}) (int, bool) {
	f, ok := gttToFloat64(v)
	if !ok {
		return 0, false
	}
	return int(f), true
}

// gttFirstFloat 按候选键顺序提取首个合法数值（保留合法 0 值）。
func gttFirstFloat(m map[string]interface{}, keys ...string) (float64, bool) {
	for _, k := range keys {
		if raw, exists := m[k]; exists {
			if f, ok := gttToFloat64(raw); ok {
				return f, true
			}
		}
	}
	return 0, false
}

// gttString 从 map 中按候选键顺序提取首个非空字符串。
func gttString(m map[string]interface{}, keys ...string) string {
	for _, k := range keys {
		if s, ok := m[k].(string); ok && strings.TrimSpace(s) != "" {
			return strings.TrimSpace(s)
		}
	}
	return ""
}

// gttIDString 从 map 中按候选键顺序提取首个有效实体 ID（同时兼容字符串与 JSON 解码后的数字类型）。
func gttIDString(m map[string]interface{}, keys ...string) string {
	if m == nil {
		return ""
	}
	for _, k := range keys {
		raw, exists := m[k]
		if !exists || raw == nil {
			continue
		}
		switch v := raw.(type) {
		case string:
			if trimmed := strings.TrimSpace(v); trimmed != "" && trimmed != "0" {
				return trimmed
			}
		case int:
			if v > 0 {
				return strconv.Itoa(v)
			}
		case int64:
			if v > 0 {
				return strconv.FormatInt(v, 10)
			}
		case int32:
			if v > 0 {
				return strconv.FormatInt(int64(v), 10)
			}
		case float64:
			if !math.IsNaN(v) && !math.IsInf(v, 0) && v > 0 {
				return strconv.FormatInt(int64(math.Round(v)), 10)
			}
		case float32:
			f := float64(v)
			if !math.IsNaN(f) && !math.IsInf(f, 0) && f > 0 {
				return strconv.FormatInt(int64(math.Round(f)), 10)
			}
		}
	}
	return ""
}

// extractGTTArtistItems 将上游歌手列表（支持 [{id, name}]、[]string 等形态）规范化为可供 SDUI 多歌手芯片渲染的统一数组。
func extractGTTArtistItems(raw interface{}) []interface{} {
	items := make([]interface{}, 0)
	seen := make(map[string]struct{})
	appendItem := func(id, name string) {
		name = strings.TrimSpace(name)
		id = strings.TrimSpace(id)
		if name == "" && id == "" {
			return
		}
		if name == "" {
			name = id
		}
		dedupKey := id + "|" + name
		if _, dup := seen[dedupKey]; dup {
			return
		}
		seen[dedupKey] = struct{}{}
		items = append(items, map[string]interface{}{
			"id":        id,
			"artist_id": id,
			"name":      name,
			"has_id":    id != "",
		})
	}

	switch t := raw.(type) {
	case []interface{}:
		for _, elem := range t {
			switch e := elem.(type) {
			case map[string]interface{}:
				if e == nil {
					continue
				}
				appendItem(gttIDString(e, "id", "artist_id"), gttString(e, "name", "artist_name"))
			case string:
				for _, part := range strings.Split(e, "/") {
					appendItem("", part)
				}
			}
		}
	case []map[string]interface{}:
		for _, e := range t {
			if e == nil {
				continue
			}
			appendItem(gttIDString(e, "id", "artist_id"), gttString(e, "name", "artist_name"))
		}
	case []string:
		for _, s := range t {
			for _, part := range strings.Split(s, "/") {
				appendItem("", part)
			}
		}
	}
	return items
}

// extractFirstGTTArtistID 从规整后的 artist_items 中提取首个具备有效 ID 的歌手标识。
func extractFirstGTTArtistID(items []interface{}) string {
	for _, raw := range items {
		if obj, ok := raw.(map[string]interface{}); ok && obj != nil {
			if aid := gttIDString(obj, "id", "artist_id"); aid != "" {
				return aid
			}
		}
	}
	return ""
}

// gttFirstSlice 从 map 中按候选键顺序提取首个 []interface{} 切片。
func gttFirstSlice(m map[string]interface{}, keys ...string) []interface{} {
	for _, k := range keys {
		if arr, ok := m[k].([]interface{}); ok {
			return arr
		}
	}
	return nil
}

// joinStringSlice 将字符串、[]string、[]interface{} 或 []map[string]interface{} 拼接为 " / " 分隔文本。
func joinStringSlice(raw interface{}) string {
	switch t := raw.(type) {
	case string:
		return strings.TrimSpace(t)
	case []string:
		parts := make([]string, 0, len(t))
		for _, s := range t {
			if trimmed := strings.TrimSpace(s); trimmed != "" {
				parts = append(parts, trimmed)
			}
		}
		return strings.Join(parts, " / ")
	case []map[string]interface{}:
		parts := make([]string, 0, len(t))
		for _, m := range t {
			if name := gttString(m, "name", "artist_name", "label", "title"); name != "" {
				parts = append(parts, name)
			}
		}
		return strings.Join(parts, " / ")
	case []interface{}:
		parts := make([]string, 0, len(t))
		for _, item := range t {
			switch elem := item.(type) {
			case string:
				if trimmed := strings.TrimSpace(elem); trimmed != "" {
					parts = append(parts, trimmed)
				}
			case map[string]interface{}:
				if name := gttString(elem, "name", "artist_name", "label", "title"); name != "" {
					parts = append(parts, name)
				}
			}
		}
		return strings.Join(parts, " / ")
	default:
		return ""
	}
}

// syncBoolPair 双向同步两个布尔字段（若一方存在而另一方缺失，则补齐另一方）。
func syncBoolPair(m map[string]interface{}, keyA, keyB string) {
	valA, okA := m[keyA]
	valB, okB := m[keyB]
	if okA && !okB {
		m[keyB] = valA
	} else if okB && !okA {
		m[keyA] = valB
	}
}

// syncFieldPair 双向同步两个任意字段（不拿空串或 nil 覆写，仅在目标缺失或为空时补齐）。
func syncFieldPair(m map[string]interface{}, keyA, keyB string) {
	valA, okA := m[keyA]
	valB, okB := m[keyB]
	if okA && !gttIsEmptyValue(valA) && (!okB || gttIsEmptyValue(valB)) {
		m[keyB] = valA
	} else if okB && !gttIsEmptyValue(valB) && (!okA || gttIsEmptyValue(valA)) {
		m[keyA] = valB
	}
}

// adaptGTTRankList 适配 /mini_analysis/rank_list：
// 解析 rank_list（map[榜名][]item）生成 rankings / top20_rankings / has_more_by_board，补齐日期与表头口径；
// 并将 traffic_distribution 转为按榜索引的 x_axis / series（严格对齐原版“主动”标签与 >0 过滤）。
func adaptGTTRankList(root map[string]interface{}) {
	d := gttDataObj(root)

	// 补齐默认日期、最大可选日期与表头文案（1:1 对齐原版 isToday ? "预估昨日播放量" : "预估整天播放量"）。
	cst := time.FixedZone("CST", 8*3600)
	todayStr := time.Now().In(cst).Format("2006-01-02")
	maxDate := defaultGTTRankDate()
	effectiveDate := gttString(d, "date", "data_date")
	if effectiveDate == "" {
		effectiveDate = gttString(root, "date", "data_date")
	}
	if effectiveDate == "" {
		effectiveDate = maxDate
	}
	d["date"] = effectiveDate
	d["data_date"] = effectiveDate
	root["date"] = effectiveDate
	root["data_date"] = effectiveDate
	d["max_date"] = maxDate
	root["max_date"] = maxDate
	isToday := effectiveDate == todayStr
	d["is_today"] = isToday
	root["is_today"] = isToday
	playHeader := "预估整天播放量"
	if isToday {
		playHeader = "预估昨日播放量"
	}
	d["play_count_header"] = playHeader
	root["play_count_header"] = playHeader

	if gttString(d, "update_time") == "" {
		setIfAbsent(d, "update_time", "每日10点")
		setIfAbsent(root, "update_time", "每日10点")
	}

	// 1. 优先解析真实 gtt_bk 结构：rank_list 为 map[榜名][]item。
	// 为避免 10 榜 × 100 首携带庞大 data.trend 对象导致响应体膨胀至 1.7MB+（触发小程序 1024KB setData 上限），
	// 对每首歌曲构造精简投影，并移除冗余巨型原始键 rank_list。
	rawRankList, ok := d["rank_list"].(map[string]interface{})
	if !ok || rawRankList == nil {
		rawRankList, _ = root["rank_list"].(map[string]interface{})
	}
	if rawRankList != nil {
		rankingsMap := make(map[string]interface{}, len(rawRankList))
		top20Map := make(map[string]interface{}, len(rawRankList))
		hasMoreMap := make(map[string]interface{}, len(rawRankList))
		boardNames := make([]string, 0, len(rawRankList))
		for boardName, rawItems := range rawRankList {
			items, ok := rawItems.([]interface{})
			if !ok {
				continue
			}
			boardNames = append(boardNames, boardName)
			compactItems := make([]interface{}, 0, len(items))
			for idx, rawItem := range items {
				obj, ok := rawItem.(map[string]interface{})
				if !ok || obj == nil {
					continue
				}
				rankNum := idx + 1
				if r, okR := gttToInt(obj["rank"]); okR && r > 0 {
					rankNum = r
				}
				artistsText := joinStringSlice(obj["artist_names"])
				if artistsText == "" {
					artistsText = gttString(obj, "artists", "formattedArtists", "artist_formats")
				}
				playText := "N/A"
				if innerData, ok := obj["data"].(map[string]interface{}); ok && innerData != nil {
					if total, ok := gttFirstFloat(innerData, "total", "yesterday_play_count", "play_count"); ok && total > 0 {
						playText = formatGTTMetric(total)
					}
				} else if total, ok := gttFirstFloat(obj, "yesterday_play_count", "yesterday_play", "total"); ok && total > 0 {
					playText = formatGTTMetric(total)
				} else if existing := gttString(obj, "yesterday_play_count", "total_format"); existing != "" {
					playText = existing
				}
				compact := map[string]interface{}{
					"rank":                 rankNum,
					"song_id":              obj["song_id"],
					"song_name":            obj["song_name"],
					"artists":              artistsText,
					"formattedArtists":     artistsText,
					"artist_formats":       artistsText,
					"yesterday_play_count": playText,
					"total_format":         playText,
				}
				compactItems = append(compactItems, compact)
			}
			rankingsMap[boardName] = compactItems
			if len(compactItems) > 20 {
				top20Map[boardName] = compactItems[:20]
				hasMoreMap[boardName] = true
			} else {
				top20Map[boardName] = compactItems
				hasMoreMap[boardName] = false
			}
		}
		// 生成有序榜单 Tab 列表（核心榜优先排前，其余按字典序排后）
		priorityOrder := map[string]int{
			"飙升榜": 1, "黑胶VIP新歌榜": 2, "黑胶VIP热歌榜": 3, "黑胶VIP爱搜榜": 4, "黑胶VIP限免榜": 5,
			"新歌榜": 6, "热歌榜": 7, "原创榜": 8, "实时热度榜": 9, "赏音榜": 10, "AI歌曲榜": 11,
		}
		sort.Slice(boardNames, func(i, j int) bool {
			pi, oki := priorityOrder[boardNames[i]]
			pj, okj := priorityOrder[boardNames[j]]
			if oki && okj {
				return pi < pj
			}
			if oki != okj {
				return oki
			}
			return boardNames[i] < boardNames[j]
		})
		rankingTabs := make([]map[string]interface{}, 0, len(boardNames))
		for _, name := range boardNames {
			rankingTabs = append(rankingTabs, map[string]interface{}{
				"name":  name,
				"value": name,
			})
		}
		d["rankings"] = rankingsMap
		root["rankings"] = rankingsMap
		d["top20_rankings"] = top20Map
		root["top20_rankings"] = top20Map
		d["has_more_by_board"] = hasMoreMap
		root["has_more_by_board"] = hasMoreMap
		d["ranking_tabs"] = rankingTabs
		root["ranking_tabs"] = rankingTabs
		// 提供纯 ASCII 键 default_items / default_top20（默认指向飙升榜或首个榜单）。
		if len(boardNames) > 0 {
			defaultBoard := boardNames[0]
			if _, hasSoaring := rankingsMap["飙升榜"]; hasSoaring {
				defaultBoard = "飙升榜"
			}
			d["default_board"] = defaultBoard
			root["default_board"] = defaultBoard
			d["default_items"] = rankingsMap[defaultBoard]
			root["default_items"] = rankingsMap[defaultBoard]
			d["default_top20"] = top20Map[defaultBoard]
			root["default_top20"] = top20Map[defaultBoard]
			d["default_has_more"] = hasMoreMap[defaultBoard]
			root["default_has_more"] = hasMoreMap[defaultBoard]
		}
		delete(d, "rank_list")
		delete(root, "rank_list")
	} else {
		// 兼容切片形式 rankings / list / items。
		rankings := gttFirstSlice(d, "rankings", "list", "items")
		if rankings == nil {
			if arr, ok := root["data"].([]interface{}); ok {
				rankings = arr
			}
		}
		if rankings != nil {
			setIfAbsent(d, "rankings", rankings)
			setIfAbsent(root, "rankings", rankings)
		}
	}

	// 2. 解析 traffic_distribution -> 按榜输出过滤 >0 后的 x_axis / series 与汇总视图。
	rawDist, hasDist := d["traffic_distribution"]
	if !hasDist {
		rawDist, hasDist = root["traffic_distribution"]
	}
	if hasDist && rawDist != nil {
		xAxis, trafficSeries, flatSeries, byBoard, xAxisByBoard := buildTrafficDistributionChart(rawDist)
		setIfAbsent(d, "traffic_x_axis", xAxis)
		setIfAbsent(d, "traffic_series", trafficSeries)
		setIfAbsent(d, "traffic_series_by_board", byBoard)
		setIfAbsent(d, "traffic_x_axis_by_board", xAxisByBoard)
		setIfAbsent(d, "chart_x_axis", xAxis)
		setIfAbsent(d, "chart_series", flatSeries)
		setIfAbsent(root, "traffic_x_axis", xAxis)
		setIfAbsent(root, "traffic_series", trafficSeries)
		setIfAbsent(root, "traffic_series_by_board", byBoard)
		setIfAbsent(root, "traffic_x_axis_by_board", xAxisByBoard)
		setIfAbsent(root, "chart_x_axis", xAxis)
		setIfAbsent(root, "chart_series", flatSeries)
		defaultBoard := gttString(d, "default_board")
		if defaultBoard == "" {
			defaultBoard = "飙升榜"
		}
		if defSeries, okDef := byBoard[defaultBoard]; okDef {
			d["default_traffic_series"] = defSeries
			root["default_traffic_series"] = defSeries
		}
		if defXAxis, okX := xAxisByBoard[defaultBoard]; okX {
			d["default_traffic_x_axis"] = defXAxis
			root["default_traffic_x_axis"] = defXAxis
		}
		delete(d, "traffic_distribution")
		delete(root, "traffic_distribution")
	}
}

// buildTrafficDistributionChart 将 traffic_distribution 规整为来源维度 xAxis、多榜 traffic_series、一维 series 与按榜索引的 series/xAxis。
func buildTrafficDistributionChart(raw interface{}) ([]string, []map[string]interface{}, []float64, map[string]interface{}, map[string]interface{}) {
	// 严格 1:1 对齐原版 index.js:644-662 标签顺序与用词（第 4 项为“主动”）
	sourceLabels := []string{"榜单", "搜索", "算法", "主动", "歌单", "其他"}
	sourceKeys := [][]string{
		{"top_list", "toplist", "rank", "chart"},
		{"search"},
		{"algorithm", "alg", "algo", "recommend"},
		{"auto", "autoplay", "auto_play"},
		{"playlist", "play_list"},
		{"other", "others"},
	}

	switch v := raw.(type) {
	case []interface{}:
		xAxis := make([]string, 0, len(v))
		flatSeries := make([]float64, 0, len(v))
		for _, item := range v {
			obj, ok := item.(map[string]interface{})
			if !ok || obj == nil {
				continue
			}
			label := gttString(obj, "label", "name", "date", "bucket", "range")
			val, _ := gttFirstFloat(obj, "value", "count", "ratio", "top_list", "total")
			xAxis = append(xAxis, label)
			flatSeries = append(flatSeries, val)
		}
		trafficSeries := []map[string]interface{}{{"name": "流量来源", "data": flatSeries, "color": "#5470c6"}}
		return xAxis, trafficSeries, flatSeries, map[string]interface{}{}, map[string]interface{}{}
	case map[string]interface{}:
		keys := make([]string, 0, len(v))
		for k := range v {
			keys = append(keys, k)
		}
		sort.Strings(keys)

		// 判断是否为真实 gtt_bk 形态：map[榜名] -> {top_list, search, alg/algorithm, auto, playlist, other}。
		hasNestedBoard := false
		for _, k := range keys {
			if nested, ok := v[k].(map[string]interface{}); ok && nested != nil {
				hasNestedBoard = true
				break
			}
		}
		if hasNestedBoard {
			trafficSeries := make([]map[string]interface{}, 0, len(keys))
			flatSeries := make([]float64, len(sourceLabels))
			byBoard := make(map[string]interface{}, len(keys))
			xAxisByBoard := make(map[string]interface{}, len(keys))
			for _, boardName := range keys {
				nested, ok := v[boardName].(map[string]interface{})
				if !ok || nested == nil {
					continue
				}
				row := make([]float64, len(sourceLabels))
				filteredLabels := make([]string, 0, len(sourceLabels))
				filteredVals := make([]float64, 0, len(sourceLabels))
				for i, candidates := range sourceKeys {
					val, _ := gttFirstFloat(nested, candidates...)
					row[i] = val
					flatSeries[i] += val
					if val > 0 {
						filteredLabels = append(filteredLabels, sourceLabels[i])
						filteredVals = append(filteredVals, val)
					}
				}
				if len(filteredLabels) == 0 {
					filteredLabels = sourceLabels
					filteredVals = row
				}
				trafficSeries = append(trafficSeries, map[string]interface{}{
					"name":  boardName,
					"data":  row,
					"color": "#5470c6",
				})
				byBoard[boardName] = []map[string]interface{}{
					{"name": "流量来源", "data": filteredVals, "color": "#5470c6"},
				}
				xAxisByBoard[boardName] = filteredLabels
			}
			return sourceLabels, trafficSeries, flatSeries, byBoard, xAxisByBoard
		}

		xAxis := make([]string, 0, len(keys))
		flatSeries := make([]float64, 0, len(keys))
		for _, k := range keys {
			val, _ := gttToFloat64(v[k])
			xAxis = append(xAxis, k)
			flatSeries = append(flatSeries, val)
		}
		trafficSeries := []map[string]interface{}{{"name": "流量来源", "data": flatSeries, "color": "#5470c6"}}
		return xAxis, trafficSeries, flatSeries, map[string]interface{}{}, map[string]interface{}{}
	default:
		return []string{}, []map[string]interface{}{}, []float64{}, map[string]interface{}{}, map[string]interface{}{}
	}
}

// adaptGTTPlaylistTopIncrement 适配 /mini_analysis/playlist/top_increment：
// 从 data[] 补 playlists[]，官方标注 "official"、达人标注 "unofficial"，补 avatar->cover_img_url / 脱敏创建者 / 前3标签 / metricFormatted。
func adaptGTTPlaylistTopIncrement(root map[string]interface{}) {
	d := gttDataObj(root)
	playlists := gttFirstSlice(d, "playlists", "list", "items")
	if playlists == nil {
		if arr, ok := root["data"].([]interface{}); ok {
			playlists = arr
		}
	}
	if playlists == nil {
		return
	}
	unofficialList := make([]interface{}, 0, len(playlists))
	officialList := make([]interface{}, 0)
	for _, item := range playlists {
		obj, ok := item.(map[string]interface{})
		if !ok || obj == nil {
			continue
		}
		rawCreator := gttString(obj, "create_user_name", "createUserName", "creator_name")
		official := isOfficialPlaylist(rawCreator)
		if rawCreator != "" {
			if official {
				obj["createUserName"] = "平台歌单"
			} else {
				obj["createUserName"] = sanitizeGTTPlatformText(rawCreator, "平台")
			}
		}
		// 1:1 映射上游 avatar 字段到 cover_img_url，杜绝歌单封面缺失
		if cover := gttString(obj, "avatar", "cover_img_url", "play_list_avatar", "cover_url", "coverImgUrl"); cover != "" {
			setIfAbsent(obj, "cover_img_url", cover)
			setIfAbsent(obj, "avatar", cover)
		}
		if name := gttString(obj, "name", "play_list_name", "playlist_name"); name != "" {
			setIfAbsent(obj, "name", name)
		}
		if _, exists := obj["rank_type"]; !exists {
			if official {
				obj["rank_type"] = "official"
			} else {
				obj["rank_type"] = "unofficial"
			}
		}
		// 1:1 对齐原版 tags.slice(0, 3).join(' / ')
		if rawTags, okT := obj["tags"].([]interface{}); okT {
			limit := len(rawTags)
			if limit > 3 {
				limit = 3
			}
			obj["tagsText"] = joinStringSlice(rawTags[:limit])
		} else {
			setIfAbsent(obj, "tagsText", joinStringSlice(obj["tags"]))
		}
		if _, exists := obj["metricFormatted"]; !exists {
			if val, ok := gttFirstFloat(obj, "increment", "play_count_increment", "metric_value", "play_count"); ok {
				obj["metricFormatted"] = formatGTTMetric(val)
			} else {
				obj["metricFormatted"] = "0"
			}
		}
		if gttString(obj, "rank_type") == "official" {
			officialList = append(officialList, obj)
		} else {
			unofficialList = append(unofficialList, obj)
		}
	}
	setIfAbsent(d, "playlists", playlists)
	setIfAbsent(root, "playlists", playlists)
	d["unofficial_playlists"] = unofficialList
	root["unofficial_playlists"] = unofficialList
	d["official_playlists"] = officialList
	root["official_playlists"] = officialList
	d["unofficial_count"] = len(unofficialList)
	root["unofficial_count"] = len(unofficialList)
	d["official_count"] = len(officialList)
	root["official_count"] = len(officialList)
}

// adaptGTTCustomPlaylistRanks 适配 /mini_analysis/u/custom_playlist_ranks：
// 补齐每条定制榜的 status_text（有效/未生效/已过期/已停用）、is_valid、脱敏 condition_summary 与 active_count。
func adaptGTTCustomPlaylistRanks(root map[string]interface{}) {
	d := gttDataObj(root)
	ranks := gttFirstSlice(d, "ranks")
	if ranks == nil {
		ranks = gttFirstSlice(root, "ranks")
	}
	statusMap := map[string]string{
		"valid":       "有效",
		"not_started": "未生效",
		"expired":     "已过期",
		"disabled":    "已停用",
	}
	activeCount := 0
	for _, raw := range ranks {
		obj, ok := raw.(map[string]interface{})
		if !ok || obj == nil {
			continue
		}
		isValid, _ := obj["is_valid"].(bool)
		status := gttString(obj, "status")
		if status == "" {
			if isValid {
				status = "valid"
			} else {
				status = "expired"
			}
		}
		if status == "valid" {
			isValid = true
		}
		if isValid {
			activeCount++
		}
		obj["is_valid"] = isValid
		obj["is_expired"] = !isValid
		if txt, okS := statusMap[status]; okS {
			obj["status_text"] = txt
		} else {
			obj["status_text"] = status
		}
		summary := sanitizeGTTPlatformText(gttString(obj, "condition_summary", "description"), "平台")
		obj["safe_summary"] = summary
		if gttString(obj, "start_time") == "" {
			obj["start_time"] = "-"
		}
		if gttString(obj, "expire_time") == "" {
			obj["expire_time"] = "-"
		}
	}
	if ranks != nil {
		d["ranks"] = ranks
		root["ranks"] = ranks
	}
	if _, exists := d["active_count"]; !exists {
		d["active_count"] = activeCount
		root["active_count"] = activeCount
	}
}

// adaptGTTCustomPlaylistRanksData 适配 /mini_analysis/u/custom_playlist_ranks/data：
// 提升 rank 元信息与 data_date 至顶层，规整行字段并补齐真分页展示字段（page/page_size/total_pages/has_prev/prev_page/next_page/range_text/loaded_count）。
func adaptGTTCustomPlaylistRanksData(root map[string]interface{}) {
	d := gttDataObj(root)

	// 提升 rank.name / rank.description / rank.expire_time / rank.allow_date_switch / data_date。
	if rankObj, ok := d["rank"].(map[string]interface{}); ok && rankObj != nil {
		if name := gttString(rankObj, "name"); name != "" {
			setIfAbsent(d, "rank_name", name)
			setIfAbsent(root, "rank_name", name)
		}
		if desc := gttString(rankObj, "description"); desc != "" {
			setIfAbsent(d, "description", desc)
			setIfAbsent(root, "description", desc)
		}
		if exp, exists := rankObj["expire_time"]; exists && !gttIsEmptyValue(exp) {
			setIfAbsent(d, "expire_time", exp)
			setIfAbsent(root, "expire_time", exp)
		}
		if allowSwitch, exists := rankObj["allow_date_switch"]; exists {
			if _, okTop := d["allow_date_switch"]; !okTop {
				d["allow_date_switch"] = allowSwitch
			}
			if _, okRoot := root["allow_date_switch"]; !okRoot {
				root["allow_date_switch"] = allowSwitch
			}
		}
	}
	if dataDate := gttString(d, "data_date", "date"); dataDate != "" {
		setIfAbsent(d, "date", dataDate)
		setIfAbsent(root, "date", dataDate)
	}

	items := gttFirstSlice(d, "items", "list", "records", "rows")
	if items == nil {
		if arr, ok := root["data"].([]interface{}); ok {
			items = arr
		}
	}
	if items == nil {
		items = []interface{}{}
	}
	for _, rawItem := range items {
		obj, ok := rawItem.(map[string]interface{})
		if !ok || obj == nil {
			continue
		}
		syncFieldPair(obj, "playlist_name", "name")
		syncFieldPair(obj, "create_user_name", "createUserName")
		setIfAbsent(obj, "tagsText", joinStringSlice(obj["tags"]))
		if _, exists := obj["metricFormatted"]; !exists {
			if val, ok := gttFirstFloat(obj, "metric_value", "increment", "play_count_increment", "play_count"); ok {
				obj["metricFormatted"] = formatGTTMetric(val)
			}
		}
	}
	setIfAbsent(d, "items", items)
	setIfAbsent(d, "loaded_count", len(items))

	page, okPage := gttToInt(d["page"])
	if !okPage || page <= 0 {
		page = 1
	}
	d["page"] = page

	pageSize, okSize := gttToInt(d["page_size"])
	if !okSize || pageSize <= 0 {
		pageSize = 50
	}
	d["page_size"] = pageSize

	total, okTotal := gttToInt(d["total"])
	if !okTotal || total < 0 {
		total = len(items)
	}
	d["total"] = total

	totalPages := 0
	if total > 0 {
		totalPages = (total + pageSize - 1) / pageSize
	} else if len(items) > 0 {
		totalPages = page
	}
	if totalPages < page && len(items) > 0 {
		totalPages = page
	}
	d["total_pages"] = totalPages

	hasPrev := page > 1
	d["has_prev"] = hasPrev
	if hasPrev {
		d["prev_page"] = page - 1
	} else {
		d["prev_page"] = 0
	}

	hasMore, _ := d["has_more"].(bool)
	if _, exists := d["next_page"]; !exists {
		if hasMore {
			d["next_page"] = page + 1
		} else {
			d["next_page"] = 0
		}
	}

	// 计算当前页展示排名区间（优先采用首尾项真实 rank，兜底按页码与页大小推导）。
	rangeStart, rangeEnd := 0, 0
	if len(items) > 0 {
		firstRank, okFirst := 0, false
		if firstObj, ok := items[0].(map[string]interface{}); ok && firstObj != nil {
			firstRank, okFirst = gttToInt(firstObj["rank"])
		}
		lastRank, okLast := 0, false
		if lastObj, ok := items[len(items)-1].(map[string]interface{}); ok && lastObj != nil {
			lastRank, okLast = gttToInt(lastObj["rank"])
		}
		if okFirst && firstRank > 0 && okLast && lastRank >= firstRank {
			rangeStart = firstRank
			rangeEnd = lastRank
		} else {
			rangeStart = (page-1)*pageSize + 1
			rangeEnd = rangeStart + len(items) - 1
		}
	}
	d["range_start"] = rangeStart
	d["range_end"] = rangeEnd
	if rangeStart > 0 && rangeEnd >= rangeStart {
		d["range_text"] = fmt.Sprintf("%d-%d", rangeStart, rangeEnd)
	} else {
		d["range_text"] = "-"
	}
	d["show_pager"] = hasPrev || hasMore
}

// adaptGTTArtistShieldSubscriptionStatus 适配 /mini_analysis/u/artist_shield/subscription_status：
// 按真实 2 个模板 ID 及 template_ids 从 auth_counts 精准提取 daily_report_auth_count 与 alert_auth_count。
func adaptGTTArtistShieldSubscriptionStatus(root map[string]interface{}) {
	d := gttDataObj(root)
	authCounts, ok := d["auth_counts"].(map[string]interface{})
	if !ok || authCounts == nil {
		return
	}

	tmplIDs, _ := d["template_ids"].(map[string]interface{})
	dailyCandidates := []string{
		gttString(d, "daily_report_tmpl_id", "daily_tmpl_id"),
		gttString(tmplIDs, "daily_report", "daily"),
		gttDailyReportTmplID,
		"daily_report",
	}
	alertCandidates := []string{
		gttString(d, "alert_tmpl_id", "shield_alert_tmpl_id"),
		gttString(tmplIDs, "alert", "shield_alert"),
		gttAlertTmplID,
		"alert",
	}

	if _, exists := d["daily_report_auth_count"]; !exists {
		for _, key := range dailyCandidates {
			if key == "" {
				continue
			}
			if raw, ok := authCounts[key]; ok {
				if v, ok := gttToInt(raw); ok {
					d["daily_report_auth_count"] = v
					break
				}
			}
		}
	}
	if _, exists := d["alert_auth_count"]; !exists {
		for _, key := range alertCandidates {
			if key == "" {
				continue
			}
			if raw, ok := authCounts[key]; ok {
				if v, ok := gttToInt(raw); ok {
					d["alert_auth_count"] = v
					break
				}
			}
		}
	}
}

// adaptGTTArtistShieldSummaryReport 适配 /mini_analysis/u/artist_shield/summary_report：
// 根据 is_abnormal 输出 status（abnormal/normal），并展平 5 项概览指标与歌手列表字段。
func adaptGTTArtistShieldSummaryReport(root map[string]interface{}) {
	d := gttDataObj(root)
	isAbnormal, _ := d["is_abnormal"].(bool)
	if !isAbnormal {
		if rootAb, ok := root["is_abnormal"].(bool); ok {
			isAbnormal = rootAb
		}
	}
	status := "normal"
	if isAbnormal {
		status = "abnormal"
	}
	setIfAbsent(d, "status", status)
	setIfAbsent(root, "status", status)
	setIfAbsent(d, "is_abnormal", isAbnormal)
	setIfAbsent(root, "is_abnormal", isAbnormal)

	// 展平 5 项核心概览指标：今日总开播 / 保护歌手 / 总歌曲数 / 上个小时 / 异常歌曲（同步提供万/亿可读格式）。
	if v, ok := gttFirstFloat(d, "today_total_play", "total_daily_play", "daily_play", "today_play"); ok {
		setIfAbsent(d, "today_total_play", v)
		setIfAbsent(root, "today_total_play", v)
		formatted := formatGTTMetric(v)
		d["today_total_play_formatted"] = formatted
		root["today_total_play_formatted"] = formatted
	}
	if v, ok := gttFirstFloat(d, "last_hour_play", "total_hourly_play", "hourly_play", "last_hour_total_play"); ok {
		setIfAbsent(d, "last_hour_play", v)
		setIfAbsent(root, "last_hour_play", v)
		formatted := formatGTTMetric(v)
		d["last_hour_play_formatted"] = formatted
		root["last_hour_play_formatted"] = formatted
	}
	if v, ok := gttFirstFloat(d, "total_songs", "total_song_count", "song_count", "songs_count"); ok {
		setIfAbsent(d, "total_songs", int(v))
		setIfAbsent(root, "total_songs", int(v))
	}
	if v, ok := gttFirstFloat(d, "abnormal_songs_count", "abnormal_count", "abnormal_song_count"); ok {
		setIfAbsent(d, "abnormal_songs_count", int(v))
		setIfAbsent(root, "abnormal_songs_count", int(v))
	}

	if artists := gttFirstSlice(d, "artists", "artist_reports", "list", "items"); artists != nil {
		for _, raw := range artists {
			obj, ok := raw.(map[string]interface{})
			if !ok || obj == nil {
				continue
			}
			syncFieldPair(obj, "artist_name", "name")
			if sc, ok := gttFirstFloat(obj, "songs_count", "song_count", "total_songs"); ok {
				setIfAbsent(obj, "songs_count", int(sc))
			}
			if _, exists := obj["status_text"]; !exists {
				if ab, ok := obj["is_abnormal"].(bool); ok && ab {
					obj["status_text"] = "异常"
				} else {
					obj["status_text"] = "正常"
				}
			}
		}
		setIfAbsent(d, "artists", artists)
		setIfAbsent(root, "artists", artists)
		setIfAbsent(d, "artist_count", len(artists))
		setIfAbsent(root, "artist_count", len(artists))
	}
}

// adaptGTTDailyReportStatus 适配 /mini_analysis/u/daily_report/status：双向同步 is_enabled <-> is_subscribed。
func adaptGTTDailyReportStatus(root map[string]interface{}) {
	d := gttDataObj(root)
	syncBoolPair(d, "is_enabled", "is_subscribed")
	if _, hasData := root["data"].(map[string]interface{}); hasData {
		syncBoolPair(root, "is_enabled", "is_subscribed")
	}
}

// adaptGTTDailyReportData 适配 /mini_analysis/u/daily_report/data：
// 展平 summary（含 total_favorites / total_yesterday_play / song_total_play / playlist_total_increment -> total_increment），
// 并合并 songs / playlists / artists / user_playlists 生成 rows / dates / series。
func adaptGTTDailyReportData(root map[string]interface{}) {
	d := gttDataObj(root)
	if summary, ok := d["summary"].(map[string]interface{}); ok && summary != nil {
		for k, v := range summary {
			setIfAbsent(d, k, v)
			setIfAbsent(root, k, v)
		}
		if typ, exists := summary["total_yesterday_play"]; exists {
			setIfAbsent(d, "yesterday_play", typ)
			setIfAbsent(root, "yesterday_play", typ)
		}
		if inc, exists := summary["playlist_total_increment"]; exists {
			setIfAbsent(d, "total_increment", inc)
			setIfAbsent(root, "total_increment", inc)
		}
		if artInc, exists := summary["artist_total_increment"]; exists {
			setIfAbsent(d, "artist_total_play", artInc)
			setIfAbsent(root, "artist_total_play", artInc)
		} else if artPlay, exists := summary["artist_total_play"]; exists {
			setIfAbsent(d, "artist_total_increment", artPlay)
			setIfAbsent(root, "artist_total_increment", artPlay)
		}
		if uplInc, exists := summary["user_playlist_total_increment"]; exists {
			setIfAbsent(d, "user_playlist_total_incr", uplInc)
			setIfAbsent(root, "user_playlist_total_incr", uplInc)
		} else if uplShort, exists := summary["user_playlist_total_incr"]; exists {
			setIfAbsent(d, "user_playlist_total_increment", uplShort)
			setIfAbsent(root, "user_playlist_total_increment", uplShort)
		}
	}
	if typ, exists := d["total_yesterday_play"]; exists {
		setIfAbsent(d, "yesterday_play", typ)
		setIfAbsent(root, "yesterday_play", typ)
		formatted := formatGTTMetric(typ)
		d["total_yesterday_play_formatted"] = formatted
		root["total_yesterday_play_formatted"] = formatted
	}
	if inc, exists := d["playlist_total_increment"]; exists {
		setIfAbsent(d, "total_increment", inc)
		setIfAbsent(root, "total_increment", inc)
		formatted := formatGTTMetric(inc)
		d["playlist_total_increment_formatted"] = formatted
		root["playlist_total_increment_formatted"] = formatted
	}
	if sp, exists := d["song_total_play"]; exists {
		formatted := formatGTTMetric(sp)
		d["song_total_play_formatted"] = formatted
		root["song_total_play_formatted"] = formatted
	}
	if ap, exists := d["artist_total_play"]; exists {
		formatted := formatGTTMetric(ap)
		d["artist_total_play_formatted"] = formatted
		root["artist_total_play_formatted"] = formatted
	}
	if up, exists := d["user_playlist_total_increment"]; exists {
		formatted := formatGTTMetric(up)
		d["user_playlist_total_increment_formatted"] = formatted
		root["user_playlist_total_increment_formatted"] = formatted
	}

	// 提升并规整 4 分类明细字段（songs / playlists / artists / user_playlists）与各分类计数
	countKeys := map[string]string{
		"songs":          "song_count",
		"playlists":      "playlist_count",
		"artists":        "artist_count",
		"user_playlists": "user_playlist_count",
	}
	for _, sectionKey := range []string{"songs", "playlists", "artists", "user_playlists"} {
		if arr, ok := d[sectionKey].([]interface{}); ok {
			for _, item := range arr {
				obj, ok := item.(map[string]interface{})
				if !ok || obj == nil {
					continue
				}
				setIfAbsent(obj, "category", sectionKey)
				tid := gttIDString(obj, "target_id", "song_id", "playlist_id", "play_list_id", "artist_id", "user_id", "id")
				if tid != "" {
					setIfAbsent(obj, "target_id", tid)
					switch sectionKey {
					case "songs":
						setIfAbsent(obj, "song_id", tid)
					case "playlists":
						setIfAbsent(obj, "playlist_id", tid)
					case "artists":
						setIfAbsent(obj, "artist_id", tid)
					case "user_playlists":
						setIfAbsent(obj, "user_id", tid)
					}
				}
				if name := gttString(obj, "name", "song_name", "playlist_name", "play_list_name", "artist_name", "user_name", "nickname"); name != "" {
					setIfAbsent(obj, "name", name)
				}
				if artistsText := joinStringSlice(obj["artist_names"]); artistsText != "" {
					setIfAbsent(obj, "artist_name", artistsText)
				}
				if yp, ok := gttFirstFloat(obj, "yesterday_play", "yesterday_play_count", "total", "play_count"); ok {
					setIfAbsent(obj, "yesterday_play", yp)
					obj["yesterday_play_text"] = "+" + formatGTTMetric(yp)
				} else if innerData, okD := obj["data"].(map[string]interface{}); okD && innerData != nil {
					if yp, okT := gttFirstFloat(innerData, "total", "yesterday_play", "yesterday_play_count", "play_count"); okT {
						obj["yesterday_play"] = yp
						obj["yesterday_play_text"] = "+" + formatGTTMetric(yp)
					}
				}
				if inc, ok := gttFirstFloat(obj, "increment", "play_count_increment", "total_increment", "total_play_incr", "yesterday_playlist_increment", "yesterday_increment"); ok {
					setIfAbsent(obj, "increment", inc)
					obj["increment_text"] = "+" + formatGTTMetric(inc)
				}
				if cover := gttString(obj, "cover_img_url", "avatar", "cover_url", "artist_avatar", "user_avatar"); cover != "" {
					setIfAbsent(obj, "cover_img_url", cover)
				}
				if creator := gttString(obj, "creator_name", "create_user_name"); creator != "" {
					setIfAbsent(obj, "creator_name", creator)
				}
			}
			setIfAbsent(root, sectionKey, arr)
			d[countKeys[sectionKey]] = len(arr)
			root[countKeys[sectionKey]] = len(arr)
		} else {
			d[countKeys[sectionKey]] = 0
			root[countKeys[sectionKey]] = 0
		}
	}

	rows := gttFirstSlice(d, "rows", "list", "items", "records")
	if rows == nil {
		if arr, ok := root["data"].([]interface{}); ok {
			rows = arr
		}
	}
	if rows == nil {
		merged := make([]interface{}, 0)
		for _, sectionKey := range []string{"songs", "playlists", "artists", "user_playlists"} {
			if arr, ok := d[sectionKey].([]interface{}); ok && len(arr) > 0 {
				merged = append(merged, arr...)
			}
		}
		if len(merged) > 0 {
			rows = merged
		}
	}
	if rows != nil {
		setIfAbsent(d, "rows", rows)
		setIfAbsent(root, "rows", rows)
		dates, values := extractDateSeries(
			rows,
			[]string{"date", "dt", "data_date", "day", "name", "song_name", "playlist_name", "play_list_name", "artist_name", "nickname"},
			[]string{"total", "yesterday_play", "yesterday_play_count", "total_increment", "increment", "play_count", "value"},
		)
		setIfAbsent(d, "dates", dates)
		setIfAbsent(d, "series", []map[string]interface{}{{"name": "日报趋势", "data": values}})
		setIfAbsent(root, "dates", dates)
		setIfAbsent(root, "series", []map[string]interface{}{{"name": "日报趋势", "data": values}})
	}
}

// adaptGTTFavoriteList 适配 /mini_analysis/u/favorite/list：
// 1:1 对齐原版 pages/myFavorites/index.js 规整歌曲歌手名/昨日播放、歌单封面/昨日增量、歌手与用户歌单及收藏时间。
func adaptGTTFavoriteList(root map[string]interface{}) {
	d := gttDataObj(root)
	items := gttFirstSlice(d, "items", "list")
	if items == nil {
		if arr, ok := root["data"].([]interface{}); ok {
			items = arr
		}
	}
	if items == nil {
		return
	}
	for idx, rawItem := range items {
		obj, ok := rawItem.(map[string]interface{})
		if !ok || obj == nil {
			continue
		}
		setIfAbsent(obj, "rank", idx+1)
		// 0. 强制补齐各收藏类型的规范跳转 ID（兜底回落 target_id，防止点击跳转丢参）
		favType := strings.ToLower(strings.TrimSpace(gttString(obj, "type", "fav_type")))
		targetID := gttIDString(obj, "target_id", "song_id", "playlist_id", "play_list_id", "artist_id", "user_id", "id")
		if targetID != "" {
			setIfAbsent(obj, "target_id", targetID)
			switch favType {
			case "song":
				setIfAbsent(obj, "song_id", targetID)
			case "playlist":
				setIfAbsent(obj, "playlist_id", targetID)
			case "artist":
				setIfAbsent(obj, "artist_id", targetID)
			case "user_playlist":
				setIfAbsent(obj, "user_id", targetID)
			default:
				if sid := gttIDString(obj, "song_id"); sid != "" {
					obj["song_id"] = sid
				}
				if pid := gttIDString(obj, "playlist_id", "play_list_id"); pid != "" {
					setIfAbsent(obj, "playlist_id", pid)
				}
				if aid := gttIDString(obj, "artist_id"); aid != "" {
					obj["artist_id"] = aid
				}
				if uid := gttIDString(obj, "user_id"); uid != "" {
					obj["user_id"] = uid
				}
			}
		}
		if favType == "artist" {
			if aName := gttString(obj, "artist_name", "name"); aName != "" {
				setIfAbsent(obj, "artist_name", aName)
				setIfAbsent(obj, "name", aName)
			}
		}
		if favType == "user_playlist" {
			if uName := gttString(obj, "nickname", "user_name", "name"); uName != "" {
				setIfAbsent(obj, "nickname", uName)
				setIfAbsent(obj, "user_name", uName)
				setIfAbsent(obj, "name", uName)
			}
		}
		// 1. 歌曲歌手名（artist_names: [{id, name}] -> "A / B"）
		if artistsText := joinStringSlice(obj["artist_names"]); artistsText != "" {
			obj["artist_formats"] = artistsText
			obj["artists"] = artistsText
			obj["artist"] = artistsText
		}
		// 2. 歌曲昨日播放（优先 data.total，统一复用 formatGTTMetric 万/亿可读格式化）
		if innerData, ok := obj["data"].(map[string]interface{}); ok && innerData != nil {
			if total, ok := gttFirstFloat(innerData, "total", "yesterday_play_count", "yesterday_play"); ok {
				formatted := formatGTTMetric(total)
				obj["total_format"] = formatted
				setIfAbsent(obj, "yesterday_play_count", formatted)
				setIfAbsent(obj, "yesterday_play", formatted)
			}
		} else if total, ok := gttFirstFloat(obj, "total", "yesterday_play_count", "yesterday_play"); ok {
			formatted := formatGTTMetric(total)
			obj["total_format"] = formatted
			setIfAbsent(obj, "yesterday_play_count", formatted)
		}
		// 3. 歌单/歌手/用户歌单封面图（原版字段 cover_img_url / artist_avatar / user_avatar）
		if cover := gttString(obj, "cover_img_url", "avatar", "cover_url", "artist_avatar", "user_avatar", "picUrl", "cover"); cover != "" {
			setIfAbsent(obj, "cover_img_url", cover)
			setIfAbsent(obj, "avatar", cover)
			setIfAbsent(obj, "cover_url", cover)
		}
		// 4. 歌单/歌手/用户歌单昨日增量（统一复用 formatGTTMetric 万/亿可读格式化）
		if inc, ok := gttFirstFloat(obj, "increment", "yesterday_increment", "yesterday_playlist_increment", "play_count_increment"); ok {
			formatted := formatGTTMetric(inc)
			obj["increment_format"] = formatted
			obj["incrementFormatted"] = formatted
			obj["metricFormatted"] = formatted
		} else if incStr := gttString(obj, "increment", "increment_format", "incrementFormatted"); incStr != "" {
			if num, okNum := gttToFloat64(incStr); okNum {
				incStr = formatGTTMetric(num)
			}
			setIfAbsent(obj, "increment_format", incStr)
			setIfAbsent(obj, "incrementFormatted", incStr)
			setIfAbsent(obj, "metricFormatted", incStr)
		} else if innerData, ok := obj["data"].(map[string]interface{}); ok && innerData != nil {
			if inc, ok := gttFirstFloat(innerData, "increment", "yesterday_increment", "play_count_increment"); ok {
				formatted := formatGTTMetric(inc)
				obj["increment"] = formatted
				obj["increment_format"] = formatted
				obj["incrementFormatted"] = formatted
				obj["metricFormatted"] = formatted
			}
		}
		// 5. 收藏时间格式化（北京时间 YYYY-MM-DD HH:mm:ss）
		if ft := formatGTTBeijingTime(obj["favorite_time"]); ft != "" {
			setIfAbsent(obj, "favorite_time_format", ft)
		}
	}
	for _, key := range []string{"items", "songs", "playlists", "artists", "user_playlists"} {
		setIfAbsent(root, key, items)
		if d != nil {
			setIfAbsent(d, key, items)
		}
	}
}

// adaptGTTPromotionConfig 适配 /mini/promotion/config：解包 data.tabs 至顶层 tabs，
// 1:1 对齐原版 tab_name（短标签）、title（正文大标题）与 content_items 图文混排数组。
func adaptGTTPromotionConfig(root map[string]interface{}) {
	d := gttDataObj(root)
	if tabs, exists := d["tabs"]; exists && tabs != nil {
		setIfAbsent(root, "tabs", tabs)
		if tabSlice, ok := tabs.([]interface{}); ok && len(tabSlice) > 0 {
			tabsByKey := make(map[string]interface{}, len(tabSlice))
			for idx, rawTab := range tabSlice {
				obj, ok := rawTab.(map[string]interface{})
				if !ok || obj == nil {
					continue
				}
				// 1:1 对齐原版：优先使用 tab_name 作为 Tab 短标签（抖音/快手/音乐平台/QQ音乐/汽水音乐）
				tabLabel := gttString(obj, "tab_name", "name", "label", "title", "key")
				key := gttString(obj, "key", "id", "tab_name", "name", "title")
				if key == "" {
					key = strconv.Itoa(idx)
				}
				obj["key"] = key
				obj["label"] = tabLabel
				// 标准化 content_items（支持原版 [{type:'text',content},{type:'image',url}] 混排）
				rawItems := gttFirstSlice(obj, "content_items")
				if len(rawItems) == 0 {
					fallbackDesc := gttString(obj, "desc", "description", "content")
					if fallbackDesc != "" {
						rawItems = []interface{}{
							map[string]interface{}{"type": "text", "content": fallbackDesc},
						}
					}
					if fallbackImg := gttString(obj, "image", "img", "url"); fallbackImg != "" {
						rawItems = append(rawItems, map[string]interface{}{"type": "image", "url": fallbackImg})
					}
				}
				obj["content_items"] = rawItems
				tabsByKey[key] = obj
			}
			d["tabs_by_key"] = tabsByKey
			root["tabs_by_key"] = tabsByKey
			d["default_tab"] = tabSlice[0]
			root["default_tab"] = tabSlice[0]
		}
	}
}

// gttAccessDisplayName 1:1 对齐原版 pages/analysisProfile/index.js:7-12 权限中文映射。
func gttAccessDisplayName(rawName string) string {
	switch strings.TrimSpace(rawName) {
	case "artist_data_analysis":
		return "歌手数据分析"
	case "user_playlist_data_analysis":
		return "用户歌单数据分析"
	case "song_source_analysis":
		return "歌曲溯源"
	case "song_trend_detail":
		return "歌曲趋势详情"
	case "artist_shield":
		return "歌手盾"
	case "high_quality_playlist":
		return "优质歌单"
	case "clue_analysis":
		return "线索分析"
	default:
		return strings.TrimSpace(rawName)
	}
}

// adaptGTTUserInfo 适配 /mini/u/info：
// 双向同步 nick_name / display_name <-> nickname，计算 VIP/权限有效态、动态搜索类型列表，
// 并格式化 VIP 与 access_list 的中文权限名与北京时间，杜绝英文枚举和 UTC ISO 字符串直出。
func adaptGTTUserInfo(root map[string]interface{}) {
	d := gttDataObj(root)
	name := gttString(d, "display_name", "nick_name", "nickname", "tel_phone")
	if name != "" {
		if gttString(d, "nickname") == "" {
			d["nickname"] = name
		}
		if gttString(d, "nick_name") == "" {
			d["nick_name"] = name
		}
		if gttString(d, "display_name") == "" {
			d["display_name"] = name
		}
	}

	now := time.Now()
	cst := time.FixedZone("CST", 8*3600)

	// 规整 access_list：为每项补充 display_name / is_valid / status_text / start_time_formatted / expire_time_formatted。
	accessList := gttFirstSlice(d, "access_list")
	if accessList == nil {
		accessList = gttFirstSlice(root, "access_list")
	}
	validAccess := map[string]bool{}
	for _, item := range accessList {
		obj, ok := item.(map[string]interface{})
		if !ok || obj == nil {
			continue
		}
		rawName := gttString(obj, "name")
		obj["display_name"] = gttAccessDisplayName(rawName)
		startT, okStart := parseGTTTime(obj["start_time"])
		expT, okExp := parseGTTTime(obj["expire_time"])
		isValid := false
		// 与后端 GTTUserAccessGrant.IsActiveAt 保持严格一致：必须具备未过期的 expire_time（且若配置了 start_time 则须已生效）
		if okExp && !now.After(expT) && (!okStart || !now.Before(startT)) {
			isValid = true
		}
		obj["is_valid"] = isValid
		if isValid {
			obj["status_text"] = "有效"
			if rawName != "" {
				validAccess[rawName] = true
			}
		} else {
			obj["status_text"] = "已过期"
		}
		if okStart {
			obj["start_time_formatted"] = startT.In(cst).Format("2006-01-02 15:04:05")
		} else {
			obj["start_time_formatted"] = "-"
		}
		if okExp {
			obj["expire_time_formatted"] = expT.In(cst).Format("2006-01-02 15:04:05")
		} else {
			obj["expire_time_formatted"] = "-"
		}
	}

	hasShield := validAccess["artist_shield"]
	hasArtist := validAccess["artist_data_analysis"]
	hasUserPlaylist := validAccess["user_playlist_data_analysis"]

	d["has_artist_shield"] = hasShield
	d["has_artist_permission"] = hasArtist
	d["has_user_playlist_permission"] = hasUserPlaylist
	root["has_artist_shield"] = hasShield
	root["has_artist_permission"] = hasArtist
	root["has_user_playlist_permission"] = hasUserPlaylist

	// 1:1 对齐原版 index.js:22,982-995：动态构造当前用户可用的搜索类型下拉选项（默认仅 歌曲/歌单）。
	searchOptions := []interface{}{
		map[string]interface{}{"label": "歌曲", "value": "song"},
		map[string]interface{}{"label": "歌单", "value": "playlist"},
	}
	if hasArtist {
		searchOptions = append(searchOptions, map[string]interface{}{"label": "歌手", "value": "artist"})
	}
	if hasUserPlaylist {
		searchOptions = append(searchOptions, map[string]interface{}{"label": "用户歌单", "value": "user"})
	}
	d["search_type_options"] = searchOptions
	root["search_type_options"] = searchOptions

	// 严格与后端 GTTUserVIP.IsActiveAt 对齐：要求存在未过期 vip_expire_time 且若配置了 vip_start_time 则已生效。
	rawVIPFlag, hasVIPFlag := d["is_vip"].(bool)
	expTime, okVIPExp := parseGTTTime(d["vip_expire_time"])
	startTime, okVIPStart := parseGTTTime(d["vip_start_time"])
	vipTimeValid := okVIPExp && expTime.After(now) && (!okVIPStart || !now.Before(startTime))
	isVIPValid := false
	if hasVIPFlag {
		isVIPValid = rawVIPFlag && vipTimeValid
	} else {
		isVIPValid = vipTimeValid
	}
	d["is_vip"] = isVIPValid
	root["is_vip"] = isVIPValid

	if okVIPStart {
		sFull := startTime.In(cst).Format("2006-01-02 15:04:05")
		d["vip_start_time_formatted"] = sFull
		root["vip_start_time_formatted"] = sFull
	} else {
		setIfAbsent(d, "vip_start_time_formatted", "-")
		setIfAbsent(root, "vip_start_time_formatted", "-")
	}
	if okVIPExp {
		eFull := expTime.In(cst).Format("2006-01-02 15:04:05")
		eDate := expTime.In(cst).Format("2006-01-02")
		d["vip_expire_time_formatted"] = eFull
		root["vip_expire_time_formatted"] = eFull
		d["vip_expire_time"] = eDate
		d["vip_expire_date"] = eDate
		root["vip_expire_time"] = eDate
	} else {
		setIfAbsent(d, "vip_expire_time_formatted", "-")
		setIfAbsent(root, "vip_expire_time_formatted", "-")
	}
}

// adaptGTTMusicWorksList 适配 /mini/u/music/works/list：将 data[] 同步为 works 并补 total: len(arr)。
func adaptGTTMusicWorksList(root map[string]interface{}) {
	if arr, ok := root["data"].([]interface{}); ok {
		setIfAbsent(root, "works", arr)
		setIfAbsent(root, "total", len(arr))
		return
	}
	if arr, ok := root["works"].([]interface{}); ok {
		setIfAbsent(root, "data", arr)
		setIfAbsent(root, "total", len(arr))
		return
	}
	if d, ok := root["data"].(map[string]interface{}); ok && d != nil {
		if arr := gttFirstSlice(d, "works", "list", "items"); arr != nil {
			setIfAbsent(d, "works", arr)
			setIfAbsent(root, "works", arr)
			setIfAbsent(d, "total", len(arr))
			setIfAbsent(root, "total", len(arr))
		}
	}
}

// adaptGTTMusicListAlias 适配 /mini/u/music/favorites、/playlists/list、/work/rights：双向同步 data <-> aliasKey。
func adaptGTTMusicListAlias(root map[string]interface{}, aliasKey string) {
	if arr, ok := root["data"].([]interface{}); ok {
		setIfAbsent(root, aliasKey, arr)
		return
	}
	if arr, ok := root[aliasKey].([]interface{}); ok {
		setIfAbsent(root, "data", arr)
		return
	}
	if d, ok := root["data"].(map[string]interface{}); ok && d != nil {
		if arr := gttFirstSlice(d, aliasKey, "list", "items", "rights"); arr != nil {
			setIfAbsent(d, aliasKey, arr)
			setIfAbsent(root, aliasKey, arr)
		}
	}
}

// adaptGTTMusicCredits 适配 /mini/u/music/credits：双向同步 ledgers <-> records、change_amount <-> delta。
func adaptGTTMusicCredits(root map[string]interface{}) {
	d := gttDataObj(root)
	syncFieldPair(d, "ledgers", "records")
	if items := gttFirstSlice(d, "ledgers", "records"); items != nil {
		for _, item := range items {
			if obj, ok := item.(map[string]interface{}); ok && obj != nil {
				syncFieldPair(obj, "change_amount", "delta")
			}
		}
	}
}

// adaptGTTAnalyzeSong 适配 /mini_analysis/u/analyze_song：
// 保留外层 song_name/artist_names，从内层 data.total 补 yesterday_play / total_play / artist_name / songs。
func adaptGTTAnalyzeSong(root map[string]interface{}) {
	d := gttDataObj(root)
	songName := gttString(root, "song_name", "name")
	if songName == "" {
		songName = gttString(d, "song_name", "name")
	}
	if songName != "" {
		setIfAbsent(root, "song_name", songName)
		setIfAbsent(d, "song_name", songName)
		setIfAbsent(d, "name", songName)
	}

	artistName := joinStringSlice(root["artist_names"])
	if artistName == "" {
		artistName = joinStringSlice(d["artist_names"])
	}
	if artistName == "" {
		artistName = gttString(root, "artist_name", "artists")
	}
	if artistName == "" {
		artistName = gttString(d, "artist_name", "artists")
	}
	if artistName != "" {
		setIfAbsent(root, "artist_name", artistName)
		setIfAbsent(d, "artist_name", artistName)
	}
	// 提取规整多歌手列表（支持单/多歌手逐一点击聚合，兼容数字型 models.Ar.ID）与首个歌手 ID
	artistItems := extractGTTArtistItems(root["artist_names"])
	if len(artistItems) == 0 {
		artistItems = extractGTTArtistItems(d["artist_names"])
	}
	if len(artistItems) == 0 {
		artistItems = extractGTTArtistItems(root["ars"])
	}
	if len(artistItems) == 0 {
		artistItems = extractGTTArtistItems(d["ars"])
	}
	if len(artistItems) == 0 && artistName != "" {
		artistItems = extractGTTArtistItems([]string{artistName})
	}
	root["artist_items"] = artistItems
	d["artist_items"] = artistItems
	if aid := extractFirstGTTArtistID(artistItems); aid != "" {
		root["primary_artist_id"] = aid
		d["primary_artist_id"] = aid
	}

	// 1:1 对齐原版 checkDate：根据数据日期判断 今日/昨日/上次
	dayLabel := "昨日"
	if dt := gttString(d, "dt", "date"); dt != "" {
		cst := time.FixedZone("CST", 8*3600)
		nowCST := time.Now().In(cst)
		todayStr := nowCST.Format("2006-01-02")
		yesterdayStr := nowCST.AddDate(0, 0, -1).Format("2006-01-02")
		if len(dt) >= 10 {
			dtDay := dt[:10]
			switch dtDay {
			case todayStr:
				dayLabel = "今日"
			case yesterdayStr:
				dayLabel = "昨日"
			default:
				dayLabel = "上次"
			}
		}
	}
	setIfAbsent(d, "day_label", dayLabel)
	setIfAbsent(root, "day_label", dayLabel)

	if total, ok := gttFirstFloat(d, "total", "yesterday_play", "play_count"); ok {
		setIfAbsent(root, "yesterday_play", total)
		setIfAbsent(root, "total_play", total)
		setIfAbsent(d, "yesterday_play", total)
		setIfAbsent(d, "total_play", total)
		formatted := formatGTTMetric(total)
		setIfAbsent(d, "play_count_formatted", formatted)
		setIfAbsent(root, "play_count_formatted", formatted)
		exactStr := strconv.FormatFloat(math.Round(total*10)/10, 'f', -1, 64)
		d["total_exact"] = exactStr
		root["total_exact"] = exactStr
	}

	// 补齐 6 大数据来源明细（榜单/搜索/算法/主动/歌单/其他）。
	sourceDefs := []struct {
		outKey string
		keys   []string
	}{
		{"source_top_list", []string{"top_list", "toplist", "rank"}},
		{"source_search", []string{"search"}},
		{"source_alg", []string{"alg", "algorithm", "recommend"}},
		{"source_auto", []string{"auto", "autoplay", "active"}},
		{"source_playlist", []string{"playlist", "play_list"}},
		{"source_other", []string{"other", "others"}},
	}
	for _, sd := range sourceDefs {
		if val, ok := gttFirstFloat(d, sd.keys...); ok {
			formatted := formatGTTMetric(val)
			setIfAbsent(d, sd.outKey, formatted)
			setIfAbsent(root, sd.outKey, formatted)
		} else {
			setIfAbsent(d, sd.outKey, "0")
			setIfAbsent(root, sd.outKey, "0")
		}
	}

	if _, exists := root["songs"]; !exists {
		songItem := map[string]interface{}{
			"song_name":   songName,
			"artist_name": artistName,
		}
		if v, ok := root["song_id"]; ok {
			songItem["song_id"] = v
		}
		if v, ok := root["yesterday_play"]; ok {
			songItem["yesterday_play"] = v
		}
		root["songs"] = []interface{}{songItem}
	}
}

// adaptGTTSongDetail 适配 /mini_analysis/u/song_detail：
// 识别真实日期键 "dt" 并按日期正序重排后再取末尾为 yesterday_play，生成 dates[] / series / artist_name。
func adaptGTTSongDetail(root map[string]interface{}) {
	artistName := joinStringSlice(root["artist_names"])
	if artistName == "" {
		artistName = gttString(root, "artist_name", "artists")
	}

	if arr, ok := root["data"].([]interface{}); ok {
		dateKeys := []string{"dt", "date", "data_date", "day"}
		sortedArr := make([]interface{}, len(arr))
		copy(sortedArr, arr)
		sort.SliceStable(sortedArr, func(i, j int) bool {
			objI, okI := sortedArr[i].(map[string]interface{})
			objJ, okJ := sortedArr[j].(map[string]interface{})
			if !okI || !okJ {
				return false
			}
			return gttString(objI, dateKeys...) < gttString(objJ, dateKeys...)
		})
		dates, values := extractDateSeries(sortedArr, dateKeys, []string{"total", "play_count", "value", "count"})
		shortDates := make([]string, 0, len(dates))
		for _, dt := range dates {
			if len(dt) >= 10 && dt[4] == '-' && dt[7] == '-' {
				shortDates = append(shortDates, dt[5:])
			} else {
				shortDates = append(shortDates, dt)
			}
		}
		setIfAbsent(root, "dates", dates)
		root["short_dates"] = shortDates
		if len(dates) > 0 {
			setIfAbsent(root, "start_date", dates[0])
			setIfAbsent(root, "end_date", dates[len(dates)-1])
		}
		setIfAbsent(root, "series", []map[string]interface{}{{"name": "播放量", "data": values, "color": "#07c160"}})
		if len(values) > 0 {
			setIfAbsent(root, "yesterday_play", values[len(values)-1])
		}
		// 提取规整多歌手列表（兼容数字型 models.Ar.ID）与首个歌手 ID
		artistItems := extractGTTArtistItems(root["artist_names"])
		if len(artistItems) == 0 {
			artistItems = extractGTTArtistItems(root["ars"])
		}
		if len(artistItems) == 0 && len(arr) > 0 {
			if first, okF := arr[0].(map[string]interface{}); okF && first != nil {
				artistItems = extractGTTArtistItems(first["artist_names"])
				if len(artistItems) == 0 {
					artistItems = extractGTTArtistItems(first["ars"])
				}
			}
		}
		if len(artistItems) == 0 && artistName != "" {
			artistItems = extractGTTArtistItems([]string{artistName})
		}
		root["artist_items"] = artistItems
		if aid := extractFirstGTTArtistID(artistItems); aid != "" {
			root["primary_artist_id"] = aid
		}

		// 1:1 对齐原版 pages/searchChartPage/index.js:145-164 计算 5 项统计（读取真实 total_eff 字段，2 位小数到账率）及 6 大来源与歌曲趋势列表。
		var sumPlay, sumSettled, sumRate float64
		dayCount := len(sortedArr)
		sourceSums := make([]float64, 6)
		sourceKeys := [][]string{
			{"top_list", "toplist", "rank"},
			{"search"},
			{"alg", "algorithm", "recommend"},
			{"auto", "autoplay", "active"},
			{"playlist", "play_list"},
			{"other", "others"},
		}
		formatTrendPct := func(raw interface{}) string {
			v, ok := gttToFloat64(raw)
			if !ok {
				return "-"
			}
			if v <= 1 {
				return fmt.Sprintf("%.1f%%", v*100)
			}
			return fmt.Sprintf("%.1f%%", v)
		}
		trendList := make([]map[string]interface{}, 0)
		for _, rawItem := range sortedArr {
			obj, ok := rawItem.(map[string]interface{})
			if !ok || obj == nil {
				continue
			}
			dayPlay, _ := gttFirstFloat(obj, "total", "play_count", "value", "count")
			daySettled, _ := gttFirstFloat(obj, "total_eff", "settled", "income_play", "effective_play", "account_play")
			sumPlay += dayPlay
			sumSettled += daySettled
			if dayPlay > 0 {
				sumRate += (daySettled / dayPlay) * 100
			}
			for si, keys := range sourceKeys {
				if sv, ok := gttFirstFloat(obj, keys...); ok {
					sourceSums[si] += sv
				}
			}
			if trendObj, okT := obj["trend"].(map[string]interface{}); okT && trendObj != nil {
				playCnt, _ := gttFirstFloat(trendObj, "play_cnt")
				collectCnt, _ := gttFirstFloat(trendObj, "collect_cnt")
				shareCnt, _ := gttFirstFloat(trendObj, "share_cnt")
				fansPlayCnt, _ := gttFirstFloat(trendObj, "fans_play_cnt")
				trendList = append(trendList, map[string]interface{}{
					"dt":                   gttString(obj, "dt", "date"),
					"health_score":         gttString(trendObj, "health_score"),
					"health_score_level":   gttString(trendObj, "health_score_level"),
					"play_cnt":             formatGTTMetric(playCnt),
					"collect_cnt":          formatGTTMetric(collectCnt),
					"share_cnt":            formatGTTMetric(shareCnt),
					"fans_play_cnt":        formatGTTMetric(fansPlayCnt),
					"full_play_cnt_rate":   formatTrendPct(trendObj["full_play_cnt_rate"]),
					"repeat_play_unt_rate": formatTrendPct(trendObj["repeat_play_unt_rate"]),
					"tags_text":            joinStringSlice(trendObj["tags"]),
					"interpret":            gttString(trendObj, "interpret"),
				})
			}
		}
		// 歌曲趋势卡片按原版展示（最新日期在前）
		for i, j := 0, len(trendList)-1; i < j; i, j = i+1, j-1 {
			trendList[i], trendList[j] = trendList[j], trendList[i]
		}
		root["trend_list"] = trendList

		root["total_play"] = sumPlay
		root["total_play_formatted"] = formatGTTMetric(sumPlay)
		root["total_settled"] = sumSettled
		root["total_settled_formatted"] = formatGTTMetric(sumSettled)
		if sumPlay > 0 {
			root["settled_rate"] = fmt.Sprintf("%.2f%%", (sumSettled/sumPlay)*100)
		} else {
			root["settled_rate"] = "0.00%"
		}
		var avgPlay float64
		if dayCount > 0 {
			avgPlay = math.Round(sumPlay / float64(dayCount))
			root["avg_settled_rate"] = fmt.Sprintf("%.2f%%", sumRate/float64(dayCount))
		} else {
			root["avg_settled_rate"] = "0.00%"
		}
		root["avg_play"] = avgPlay
		root["avg_play_formatted"] = formatGTTMetric(avgPlay)
		allSrcLabels := []string{"榜单", "搜索", "算法", "主动", "歌单", "其他"}
		filteredSrcX := make([]string, 0, 6)
		filteredSrcY := make([]float64, 0, 6)
		for i, lbl := range allSrcLabels {
			if sourceSums[i] > 0 {
				filteredSrcX = append(filteredSrcX, lbl)
				filteredSrcY = append(filteredSrcY, sourceSums[i])
			}
		}
		if len(filteredSrcX) == 0 {
			filteredSrcX = allSrcLabels
			filteredSrcY = sourceSums
		}
		setIfAbsent(root, "source_x_axis", filteredSrcX)
		setIfAbsent(root, "source_series", []map[string]interface{}{{"name": "来源分布", "data": filteredSrcY, "color": "#5470c6"}})

		if artistName == "" && len(arr) > 0 {
			if first, ok := arr[0].(map[string]interface{}); ok && first != nil {
				artistName = joinStringSlice(first["artist_names"])
				if artistName == "" {
					artistName = gttString(first, "artist_name", "artists")
				}
			}
		}
		if artistName != "" {
			setIfAbsent(root, "artist_name", artistName)
		}
		return
	}

	d := gttDataObj(root)
	syncFieldPair(d, "song_name", "name")
	syncFieldPair(d, "cover_url", "pic_url")
	if artistName != "" {
		setIfAbsent(d, "artist_name", artistName)
	}
	artistItems := extractGTTArtistItems(root["artist_names"])
	if len(artistItems) == 0 {
		artistItems = extractGTTArtistItems(d["artist_names"])
	}
	if len(artistItems) == 0 && artistName != "" {
		artistItems = extractGTTArtistItems([]string{artistName})
	}
	if len(artistItems) > 0 {
		d["artist_items"] = artistItems
		root["artist_items"] = artistItems
		if aid := extractFirstGTTArtistID(artistItems); aid != "" {
			d["primary_artist_id"] = aid
			root["primary_artist_id"] = aid
		}
	}
	if val, ok := gttFirstFloat(d, "play_count", "total", "yesterday_play"); ok {
		setIfAbsent(d, "play_count_formatted", formatGTTMetric(val))
	}
}

// adaptGTTPlaylistDetailAnalyze 适配 /mini_analysis/u/playlist/detail_analyze：
// 展平 real_info / snapshot / incr 补顶层 name / creator_name / play_count / increment / subscribed_count / track_count / tracks。
func adaptGTTPlaylistDetailAnalyze(root map[string]interface{}) {
	d := gttDataObj(root)
	realInfo, _ := d["real_info"].(map[string]interface{})
	snapshot, _ := d["snapshot"].(map[string]interface{})
	incr, _ := d["incr"].(map[string]interface{})

	name := gttString(d, "name", "playlist_name", "play_list_name")
	if name == "" && realInfo != nil {
		name = gttString(realInfo, "name", "playlist_name", "play_list_name")
	}
	if name == "" && snapshot != nil {
		name = gttString(snapshot, "name", "playlist_name", "play_list_name")
	}
	if name != "" {
		setIfAbsent(d, "name", name)
		setIfAbsent(d, "playlist_name", name)
		setIfAbsent(root, "name", name)
		setIfAbsent(root, "playlist_name", name)
	}

	creator := gttString(d, "creator_name", "create_user_name")
	if creator == "" && realInfo != nil {
		creator = gttString(realInfo, "creator_name", "create_user_name")
	}
	if creator == "" && snapshot != nil {
		creator = gttString(snapshot, "creator_name", "create_user_name")
	}
	if creator != "" {
		setIfAbsent(d, "creator_name", creator)
		setIfAbsent(root, "creator_name", creator)
	}

	if playCount, ok := gttFirstFloat(d, "play_count"); ok {
		setIfAbsent(root, "play_count", playCount)
		setIfAbsent(d, "play_count_formatted", formatGTTMetric(playCount))
	} else if realInfo != nil {
		if pc, ok := gttFirstFloat(realInfo, "play_count", "playCount"); ok {
			setIfAbsent(d, "play_count", pc)
			setIfAbsent(root, "play_count", pc)
			setIfAbsent(d, "play_count_formatted", formatGTTMetric(pc))
		}
	} else if snapshot != nil {
		if pc, ok := gttFirstFloat(snapshot, "play_count", "playCount"); ok {
			setIfAbsent(d, "play_count", pc)
			setIfAbsent(root, "play_count", pc)
			setIfAbsent(d, "play_count_formatted", formatGTTMetric(pc))
		}
	}

	if subCount, ok := gttFirstFloat(d, "subscribed_count", "subscribedCount"); ok {
		setIfAbsent(root, "subscribed_count", subCount)
	} else if realInfo != nil {
		if sc, ok := gttFirstFloat(realInfo, "subscribed_count", "subscribedCount"); ok {
			setIfAbsent(d, "subscribed_count", sc)
			setIfAbsent(root, "subscribed_count", sc)
		}
	} else if snapshot != nil {
		if sc, ok := gttFirstFloat(snapshot, "subscribed_count", "subscribedCount"); ok {
			setIfAbsent(d, "subscribed_count", sc)
			setIfAbsent(root, "subscribed_count", sc)
		}
	}

	if incVal, ok := gttFirstFloat(d, "increment", "play_count_increment"); ok {
		setIfAbsent(root, "increment", incVal)
	} else if incr != nil {
		if iv, ok := gttFirstFloat(incr, "increment", "play_count_increment", "play_count", "daily_increment", "total"); ok {
			setIfAbsent(d, "increment", iv)
			setIfAbsent(root, "increment", iv)
		}
	} else if snapshot != nil {
		if iv, ok := gttFirstFloat(snapshot, "increment", "play_count_increment"); ok {
			setIfAbsent(d, "increment", iv)
			setIfAbsent(root, "increment", iv)
		}
	}

	tracks := gttFirstSlice(d, "tracks", "track_items", "songs")
	if tracks == nil && realInfo != nil {
		tracks = gttFirstSlice(realInfo, "tracks", "track_items", "songs")
	}
	if tracks == nil && snapshot != nil {
		tracks = gttFirstSlice(snapshot, "tracks", "track_items", "songs")
	}
	if tracks != nil {
		for idx, rawTrack := range tracks {
			if tr, ok := rawTrack.(map[string]interface{}); ok && tr != nil {
				setIfAbsent(tr, "rank", idx+1)
				if sid := gttIDString(tr, "song_id", "id"); sid != "" {
					setIfAbsent(tr, "song_id", sid)
				}
				if sname := gttString(tr, "song_name", "name"); sname != "" {
					setIfAbsent(tr, "song_name", sname)
				}
				if art := joinStringSlice(tr["creates"]); art != "" {
					setIfAbsent(tr, "artists", art)
				} else if art := joinStringSlice(tr["artist_names"]); art != "" {
					setIfAbsent(tr, "artists", art)
				}
			}
		}
		setIfAbsent(d, "tracks", tracks)
		setIfAbsent(root, "tracks", tracks)
	}

	if trackCount, ok := gttFirstFloat(d, "track_count", "trackCount"); ok {
		setIfAbsent(root, "track_count", trackCount)
	} else if realInfo != nil {
		if tc, ok := gttFirstFloat(realInfo, "track_count", "trackCount"); ok {
			setIfAbsent(d, "track_count", tc)
			setIfAbsent(root, "track_count", tc)
		}
	} else if snapshot != nil {
		if tc, ok := gttFirstFloat(snapshot, "track_count", "trackCount"); ok {
			setIfAbsent(d, "track_count", tc)
			setIfAbsent(root, "track_count", tc)
		}
	}
	if tracks != nil {
		setIfAbsent(d, "track_count", len(tracks))
		setIfAbsent(root, "track_count", len(tracks))
	}

	syncFieldPair(d, "playlist_name", "name")
	syncFieldPair(d, "tracks", "songs")

	// 补齐封面、创建者头像、标签、简介、数据日期、监听状态、核心柱状图与较前一日 4 项带符号增量。
	pickInfoStr := func(keys ...string) string {
		if s := gttString(d, keys...); s != "" {
			return s
		}
		if snapshot != nil {
			if s := gttString(snapshot, keys...); s != "" {
				return s
			}
		}
		if realInfo != nil {
			if s := gttString(realInfo, keys...); s != "" {
				return s
			}
		}
		return ""
	}

	if cover := pickInfoStr("cover_img_url", "play_list_avatar", "coverImgUrl", "cover_url", "pic_url"); cover != "" {
		d["cover_img_url"] = cover
		root["cover_img_url"] = cover
	}
	if creatorAva := pickInfoStr("creator_avatar", "create_user_avatar"); creatorAva != "" {
		d["creator_avatar"] = creatorAva
		root["creator_avatar"] = creatorAva
	}
	pickInfoID := func(keys ...string) string {
		if s := gttIDString(d, keys...); s != "" {
			return s
		}
		if snapshot != nil {
			if s := gttIDString(snapshot, keys...); s != "" {
				return s
			}
		}
		if realInfo != nil {
			if s := gttIDString(realInfo, keys...); s != "" {
				return s
			}
		}
		return ""
	}
	if creatorID := pickInfoID("create_user_id", "creator_id", "user_id"); creatorID != "" {
		d["create_user_id"] = creatorID
		root["create_user_id"] = creatorID
	}
	if desc := pickInfoStr("description", "play_list_desc", "desc"); desc != "" {
		d["description"] = desc
		root["description"] = desc
	}
	if dataDate := pickInfoStr("data_date", "dt"); dataDate != "" {
		d["data_date"] = dataDate
		root["data_date"] = dataDate
	}

	tagsText := joinStringSlice(d["tags"])
	if tagsText == "" && snapshot != nil {
		tagsText = joinStringSlice(snapshot["tags"])
	}
	if tagsText == "" && realInfo != nil {
		tagsText = joinStringSlice(realInfo["tags"])
	}
	if tagsText != "" {
		d["tags_text"] = tagsText
		root["tags_text"] = tagsText
	}

	isMonitored, _ := d["is_monitored"].(bool)
	if !isMonitored {
		if m, ok := root["is_monitored"].(bool); ok {
			isMonitored = m
		}
	}
	if !isMonitored && snapshot != nil {
		isMonitored = true
	}
	monitorText := "未监听"
	if isMonitored {
		monitorText = "已监听"
	}
	d["is_monitored"] = isMonitored
	root["is_monitored"] = isMonitored
	d["monitor_status_text"] = monitorText
	root["monitor_status_text"] = monitorText

	// 核心数据柱状图（播放/订阅/分享/评论）
	pickInfoFloat := func(keys ...string) float64 {
		if v, ok := gttFirstFloat(d, keys...); ok {
			return v
		}
		if snapshot != nil {
			if v, ok := gttFirstFloat(snapshot, keys...); ok {
				return v
			}
		}
		if realInfo != nil {
			if v, ok := gttFirstFloat(realInfo, keys...); ok {
				return v
			}
		}
		return 0
	}
	pcVal := pickInfoFloat("play_count", "playCount")
	scVal := pickInfoFloat("subscribed_count", "subscribedCount")
	shVal := pickInfoFloat("share_count", "shareCount")
	cmVal := pickInfoFloat("comment_count", "commentCount")
	setIfAbsent(d, "share_count", shVal)
	setIfAbsent(root, "share_count", shVal)
	setIfAbsent(d, "comment_count", cmVal)
	setIfAbsent(root, "comment_count", cmVal)
	d["core_x_axis"] = []string{"总播放量", "订阅数", "分享数", "评论数"}
	root["core_x_axis"] = []string{"总播放量", "订阅数", "分享数", "评论数"}
	coreSeries := []map[string]interface{}{
		{"name": "核心数据", "data": []float64{pcVal, scVal, shVal, cmVal}, "color": "#188df0"},
	}
	d["core_series"] = coreSeries
	root["core_series"] = coreSeries

	formatSignedInt := func(v float64) string {
		iv := int64(math.Round(v))
		if iv >= 0 {
			return fmt.Sprintf("+%d", iv)
		}
		return strconv.FormatInt(iv, 10)
	}

	hasIncr := false
	if incr != nil {
		var pv, sv, shv, cmv float64
		if v, ok := gttFirstFloat(incr, "play_count", "play_count_increment", "increment", "daily_increment"); ok {
			pv = v
			setIfAbsent(d, "play_incr", v)
			setIfAbsent(root, "play_incr", v)
			d["play_incr_signed"] = formatSignedInt(v)
			root["play_incr_signed"] = formatSignedInt(v)
		}
		if v, ok := gttFirstFloat(incr, "subscribed_count", "subscribed_incr", "sub_incr"); ok {
			sv = v
			setIfAbsent(d, "subscribed_incr", v)
			setIfAbsent(root, "subscribed_incr", v)
			d["subscribed_incr_signed"] = formatSignedInt(v)
			root["subscribed_incr_signed"] = formatSignedInt(v)
		}
		if v, ok := gttFirstFloat(incr, "share_count", "share_incr"); ok {
			shv = v
			setIfAbsent(d, "share_incr", v)
			setIfAbsent(root, "share_incr", v)
			d["share_incr_signed"] = formatSignedInt(v)
			root["share_incr_signed"] = formatSignedInt(v)
		}
		if v, ok := gttFirstFloat(incr, "comment_count", "comment_incr"); ok {
			cmv = v
			setIfAbsent(d, "comment_incr", v)
			setIfAbsent(root, "comment_incr", v)
			d["comment_incr_signed"] = formatSignedInt(v)
			root["comment_incr_signed"] = formatSignedInt(v)
		}
		hasIncr = pv != 0 || sv != 0 || shv != 0 || cmv != 0
	}
	d["has_incr"] = hasIncr
	root["has_incr"] = hasIncr
}

// adaptGTTPlaylistAnalyzeAdvancedSlice 将顶层数组 []PlayListSnapshot 1:1 对齐原版 playlistAdvancedAnalysis 包装为
// 歌单头信息 + 核心汇总柱状图 + 4 指标趋势折线图 + 4 指标日增量柱状图 + 每日曲目排名变化（精简字段防超 setData 上限）。
func adaptGTTPlaylistAnalyzeAdvancedSlice(arr []interface{}) map[string]interface{} {
	dateKeys := []string{"data_date", "date", "snapshot_date", "created_at"}
	sorted := make([]map[string]interface{}, 0, len(arr))
	for _, raw := range arr {
		if obj, ok := raw.(map[string]interface{}); ok && obj != nil {
			sorted = append(sorted, obj)
		}
	}
	sort.SliceStable(sorted, func(i, j int) bool {
		return gttString(sorted[i], dateKeys...) < gttString(sorted[j], dateKeys...)
	})

	// 1. 提取最新快照作为歌单头部展示信息（1:1 对齐原版 latestInfo）
	var playlistName, coverURL, creatorID, creatorName, creatorAvatar, description string
	if len(sorted) > 0 {
		latest := sorted[len(sorted)-1]
		playlistName = gttString(latest, "play_list_name", "playlist_name", "name")
		coverURL = gttString(latest, "play_list_avatar", "cover_img_url", "avatar", "cover_url")
		creatorID = gttIDString(latest, "create_user_id", "creator_id", "user_id")
		creatorName = gttString(latest, "create_user_name", "creator_name")
		creatorAvatar = gttString(latest, "create_user_avatar", "creator_avatar")
		description = gttString(latest, "play_list_desc", "description", "desc")
	}

	// 2. 计算核心数据总览（区间累计）与 4 指标趋势序列
	dates := make([]string, 0, len(sorted))
	shortDates := make([]string, 0, len(sorted))
	playCounts := make([]float64, 0, len(sorted))
	subCounts := make([]float64, 0, len(sorted))
	shareCounts := make([]float64, 0, len(sorted))
	commentCounts := make([]float64, 0, len(sorted))
	var sumPlay, sumSub, sumShare, sumComment float64

	snapshotsSummary := make([]interface{}, 0, len(sorted))
	for idx, obj := range sorted {
		dt := gttString(obj, dateKeys...)
		shortDt := dt
		if len(dt) >= 10 && dt[4] == '-' && dt[7] == '-' {
			shortDt = dt[5:10]
		}
		pc, _ := gttFirstFloat(obj, "play_count", "playCount", "total")
		sc, _ := gttFirstFloat(obj, "subscribed_count", "subscribedCount")
		sh, _ := gttFirstFloat(obj, "share_count", "shareCount")
		cm, _ := gttFirstFloat(obj, "comment_count", "commentCount")
		dates = append(dates, dt)
		shortDates = append(shortDates, shortDt)
		playCounts = append(playCounts, pc)
		subCounts = append(subCounts, sc)
		shareCounts = append(shareCounts, sh)
		commentCounts = append(commentCounts, cm)
		sumPlay += pc
		sumSub += sc
		sumShare += sh
		sumComment += cm

		var playIncr float64
		if idx > 0 {
			playIncr = pc - playCounts[idx-1]
		}
		snapshotsSummary = append(snapshotsSummary, map[string]interface{}{
			"date":             dt,
			"play_count":       formatGTTMetric(pc),
			"subscribed_count": formatGTTMetric(sc),
			"increment":        formatGTTMetric(playIncr),
		})
	}

	// 3. 计算增量趋势（长度 >= 2 时展示）
	hasIncrementChart := len(sorted) >= 2
	incrDates := []string{}
	incrPlay := []float64{}
	incrSub := []float64{}
	incrShare := []float64{}
	incrComment := []float64{}
	if hasIncrementChart {
		for i := 1; i < len(sorted); i++ {
			incrDates = append(incrDates, shortDates[i])
			incrPlay = append(incrPlay, math.Max(0, playCounts[i]-playCounts[i-1]))
			incrSub = append(incrSub, math.Max(0, subCounts[i]-subCounts[i-1]))
			incrShare = append(incrShare, math.Max(0, shareCounts[i]-shareCounts[i-1]))
			incrComment = append(incrComment, math.Max(0, commentCounts[i]-commentCounts[i-1]))
		}
	}

	// 4. 1:1 复刻原版 processDailyTrackChanges（精简字段并截断单日上限 50 首，防止超小程序 1024KB 限制）
	type trackSnap struct {
		id      string
		name    string
		artists string
		rank    int
	}
	dayTrackMaps := make([]map[string]int, len(sorted))
	dayTrackLists := make([][]trackSnap, len(sorted))
	for i, obj := range sorted {
		m := make(map[string]int)
		rawTracks := gttFirstSlice(obj, "track_items", "tracks", "songs")
		list := make([]trackSnap, 0, len(rawTracks))
		for tIdx, rt := range rawTracks {
			tObj, ok := rt.(map[string]interface{})
			if !ok || tObj == nil {
				continue
			}
			tid := gttIDString(tObj, "id", "song_id")
			if tid == "" {
				continue
			}
			tName := gttString(tObj, "name", "song_name")
			tArt := joinStringSlice(tObj["creates"])
			if tArt == "" {
				tArt = joinStringSlice(tObj["artist_names"])
			}
			rank := tIdx + 1
			m[tid] = rank
			list = append(list, trackSnap{id: tid, name: tName, artists: tArt, rank: rank})
		}
		dayTrackMaps[i] = m
		dayTrackLists[i] = list
	}

	dailyChanges := make([]interface{}, 0, len(sorted))
	for i, obj := range sorted {
		dt := gttString(obj, dateKeys...)
		processed := make([]interface{}, 0, 50)
		for _, tr := range dayTrackLists[i] {
			changeType := "same"
			changeText := "保持"
			if i == 0 {
				changeType = "same"
				changeText = "初始"
			} else {
				prevRank, existed := dayTrackMaps[i-1][tr.id]
				if !existed {
					changeType = "new"
					changeText = "新增"
				} else {
					diff := prevRank - tr.rank
					if diff > 0 {
						changeType = "up"
						changeText = fmt.Sprintf("上升 %d", diff)
					} else if diff < 0 {
						changeType = "down"
						changeText = fmt.Sprintf("下降 %d", -diff)
					}
				}
			}
			if len(processed) < 50 {
				processed = append(processed, map[string]interface{}{
					"song_id":     tr.id,
					"name":        tr.name,
					"artists":     tr.artists,
					"rank":        strconv.Itoa(tr.rank),
					"change_type": changeType,
					"change_text": changeText,
				})
			}
		}
		// 追加前一日被移除的曲目（最多补充至 60 条防大包）
		if i > 0 {
			for _, prevTr := range dayTrackLists[i-1] {
				if _, existsNow := dayTrackMaps[i][prevTr.id]; !existsNow && len(processed) < 60 {
					processed = append(processed, map[string]interface{}{
						"song_id":     prevTr.id,
						"name":        prevTr.name,
						"artists":     prevTr.artists,
						"rank":        "-",
						"change_type": "removed",
						"change_text": "移除",
					})
				}
			}
		}
		dailyChanges = append(dailyChanges, map[string]interface{}{
			"date":        dt,
			"track_count": len(dayTrackLists[i]),
			"tracks":      processed,
		})
	}
	// 最新日期排在最前面方便首屏直接查看
	for i, j := 0, len(dailyChanges)-1; i < j; i, j = i+1, j-1 {
		dailyChanges[i], dailyChanges[j] = dailyChanges[j], dailyChanges[i]
	}

	return map[string]interface{}{
		"has_data":            len(sorted) > 0,
		"playlist_name":       playlistName,
		"cover_img_url":       coverURL,
		"create_user_id":      creatorID,
		"creator_name":        creatorName,
		"creator_avatar":      creatorAvatar,
		"description":         description,
		"snapshots":           snapshotsSummary,
		"items":               snapshotsSummary,
		"dates":               shortDates,
		"full_dates":          dates,
		"total_core_x_axis":   []string{"总播放量", "总订阅数", "总分享数", "总评论数"},
		"total_core_series":   []map[string]interface{}{{"name": "核心数据总览", "data": []float64{sumPlay, sumSub, sumShare, sumComment}, "color": "#5470c6"}},
		"series": []map[string]interface{}{
			{"name": "播放量", "data": playCounts, "color": "#5470c6"},
			{"name": "订阅数", "data": subCounts, "color": "#91cc75"},
			{"name": "分享数", "data": shareCounts, "color": "#fac858"},
			{"name": "评论数", "data": commentCounts, "color": "#ee6666"},
		},
		"has_increment_chart": hasIncrementChart,
		"incr_dates":          incrDates,
		"incr_series": []map[string]interface{}{
			{"name": "播放", "data": incrPlay, "color": "#5470c6"},
			{"name": "订阅", "data": incrSub, "color": "#91cc75"},
			{"name": "分享", "data": incrShare, "color": "#fac858"},
			{"name": "评论", "data": incrComment, "color": "#ee6666"},
		},
		"daily_track_changes": dailyChanges,
		"default_open_date": func() string {
			if len(dates) > 0 {
				return dates[len(dates)-1]
			}
			return ""
		}(),
	}
}

// adaptGTTPlaylistAnalyzeAdvanced 适配 /mini_analysis/u/playlist/analyze_advanced（map 形态）。
func adaptGTTPlaylistAnalyzeAdvanced(root map[string]interface{}) {
	if arr, ok := root["data"].([]interface{}); ok {
		wrapped := adaptGTTPlaylistAnalyzeAdvancedSlice(arr)
		for k, v := range wrapped {
			setIfAbsent(root, k, v)
		}
		return
	}
	d := gttDataObj(root)
	syncFieldPair(d, "playlist_name", "name")
	syncFieldPair(d, "trend", "history")
	if val, ok := gttFirstFloat(d, "play_count"); ok {
		setIfAbsent(d, "play_count_formatted", formatGTTMetric(val))
	}
}

// adaptGTTArtistSongsData 适配 /mini_analysis/u/artist/songs_data：
// 支持后台抓取中（status=processing）状态识别，以及常规数据展平与作品播放量人类可读格式化（万/亿）。
func adaptGTTArtistSongsData(root map[string]interface{}) {
	d := gttDataObj(root)
	// 若后端正在后台采集或命中分布式锁，保持清晰 processing 状态，不输出虚假 0 指标
	isProc, _ := d["is_processing"].(bool)
	if !isProc {
		if rootProc, ok := root["is_processing"].(bool); ok {
			isProc = rootProc
		}
	}
	if isProc || strings.EqualFold(gttString(d, "status"), "processing") || strings.EqualFold(gttString(root, "status"), "processing") {
		d["status"] = "processing"
		root["status"] = "processing"
		d["is_processing"] = true
		root["is_processing"] = true
		d["has_data"] = false
		root["has_data"] = false
		if aid := gttIDString(d, "artist_id", "id"); aid != "" {
			setIfAbsent(d, "artist_id", aid)
			setIfAbsent(root, "artist_id", aid)
		}
		if title := gttString(d, "processing_title"); title != "" {
			setIfAbsent(root, "processing_title", title)
		} else {
			setIfAbsent(d, "processing_title", "歌手数据正在后台获取中")
			setIfAbsent(root, "processing_title", "歌手数据正在后台获取中")
		}
		if msg := gttString(d, "processing_message"); msg != "" {
			setIfAbsent(root, "processing_message", msg)
		}
		return
	}
	// 兼容 aggregated_data（对象或切片形态）
	if aggObj, ok := d["aggregated_data"].(map[string]interface{}); ok && aggObj != nil {
		for k, v := range aggObj {
			setIfAbsent(d, k, v)
		}
	}
	songs := gttFirstSlice(d, "songs", "songs_data", "list", "items")
	if songs == nil {
		if arr, ok := root["data"].([]interface{}); ok {
			songs = arr
		}
	}
	if songs != nil {
		for _, item := range songs {
			obj, ok := item.(map[string]interface{})
			if !ok || obj == nil {
				continue
			}
			if arsText := joinStringSlice(obj["ars"]); arsText != "" {
				setIfAbsent(obj, "artist_name", arsText)
				setIfAbsent(obj, "artists", arsText)
			}
			if sid := gttIDString(obj, "song_id", "id"); sid != "" {
				setIfAbsent(obj, "song_id", sid)
			}
			if tp, ok := gttFirstFloat(obj, "total_play", "yesterday_play", "yesterday_play_count", "total", "play_count"); ok {
				setIfAbsent(obj, "yesterday_play", tp)
				setIfAbsent(obj, "total_play", tp)
				formatted := formatGTTMetric(tp)
				obj["total_format"] = formatted
				setIfAbsent(obj, "play_count_formatted", formatted)
			}
		}
		setIfAbsent(d, "songs", songs)
		setIfAbsent(root, "songs", songs)
		if sc, ok := gttFirstFloat(d, "song_count", "total_songs", "total_count"); ok {
			setIfAbsent(d, "song_count", int(sc))
			setIfAbsent(root, "song_count", int(sc))
			setIfAbsent(d, "total_songs", int(sc))
			setIfAbsent(root, "total_songs", int(sc))
			setIfAbsent(d, "total_count", int(sc))
		} else {
			setIfAbsent(d, "song_count", len(songs))
			setIfAbsent(root, "song_count", len(songs))
			setIfAbsent(d, "total_songs", len(songs))
			setIfAbsent(root, "total_songs", len(songs))
			setIfAbsent(d, "total_count", len(songs))
		}
	} else if sc, ok := gttFirstFloat(d, "song_count", "total_songs", "total_count"); ok {
		setIfAbsent(d, "song_count", int(sc))
		setIfAbsent(root, "song_count", int(sc))
		setIfAbsent(d, "total_songs", int(sc))
		setIfAbsent(root, "total_songs", int(sc))
		setIfAbsent(d, "total_count", int(sc))
	}

	if yp, ok := gttFirstFloat(d, "yesterday_play", "yesterday_play_count", "total_play"); ok {
		setIfAbsent(d, "yesterday_play", yp)
		setIfAbsent(root, "yesterday_play", yp)
		setIfAbsent(d, "yesterday_play_count", yp)
		setIfAbsent(root, "yesterday_play_count", yp)
		setIfAbsent(d, "total_play", yp)
		setIfAbsent(root, "total_play", yp)
	} else if songs != nil {
		var sum float64
		for _, item := range songs {
			if obj, ok := item.(map[string]interface{}); ok && obj != nil {
				if v, ok := gttFirstFloat(obj, "yesterday_play", "yesterday_play_count", "total_play", "total", "play_count"); ok {
					sum += v
				}
			}
		}
		setIfAbsent(d, "yesterday_play", sum)
		setIfAbsent(root, "yesterday_play", sum)
		setIfAbsent(d, "yesterday_play_count", sum)
		setIfAbsent(root, "yesterday_play_count", sum)
		setIfAbsent(d, "total_play", sum)
		setIfAbsent(root, "total_play", sum)
	}

	if trend := gttFirstSlice(d, "trend", "history", "aggregated_data"); trend != nil {
		setIfAbsent(d, "trend", trend)
		setIfAbsent(root, "trend", trend)
		dates := make([]string, 0, len(trend))
		playVals := make([]float64, 0, len(trend))
		effRates := make([]float64, 0, len(trend))
		var sumTotal, sumEff float64
		channelSums := make([]float64, 6)
		channelKeys := [][]string{
			{"top_list", "toplist", "rank"},
			{"search"},
			{"alg", "algorithm", "recommend"},
			{"auto", "autoplay", "active"},
			{"playlist", "play_list"},
			{"other", "others"},
		}
		for _, item := range trend {
			obj, ok := item.(map[string]interface{})
			if !ok || obj == nil {
				continue
			}
			dt := gttString(obj, "dt", "date", "data_date", "day")
			if len(dt) >= 10 && dt[4] == '-' && dt[7] == '-' {
				dt = dt[5:10]
			}
			tVal, _ := gttFirstFloat(obj, "total", "total_play", "play_count", "value")
			eVal, _ := gttFirstFloat(obj, "total_eff", "effective_play")
			sumTotal += tVal
			sumEff += eVal
			rate := 0.0
			if tVal > 0 {
				rate = math.Round((eVal/tVal)*1000) / 10
			}
			dates = append(dates, dt)
			playVals = append(playVals, tVal)
			effRates = append(effRates, rate)
			for ci, keys := range channelKeys {
				if cv, okC := gttFirstFloat(obj, keys...); okC {
					channelSums[ci] += cv
				}
			}
		}
		setIfAbsent(d, "dates", dates)
		setIfAbsent(root, "dates", dates)
		d["trend_series"] = []map[string]interface{}{{"name": "每日播放量", "data": playVals, "color": "#07c160"}}
		root["trend_series"] = d["trend_series"]
		d["eff_rate_series"] = []map[string]interface{}{{"name": "有效播放率(%)", "data": effRates, "color": "#1677ff"}}
		root["eff_rate_series"] = d["eff_rate_series"]
		d["channel_x_axis"] = []string{"榜单", "搜索", "算法", "主动", "歌单", "其他"}
		root["channel_x_axis"] = d["channel_x_axis"]
		d["channel_series"] = []map[string]interface{}{{"name": "渠道播放", "data": channelSums, "color": "#5470c6"}}
		root["channel_series"] = d["channel_series"]
		if sumTotal > 0 {
			d["total_play_formatted"] = formatGTTMetric(sumTotal)
			root["total_play_formatted"] = formatGTTMetric(sumTotal)
			d["total_eff_formatted"] = formatGTTMetric(sumEff)
			root["total_eff_formatted"] = formatGTTMetric(sumEff)
			d["efficiency_rate"] = fmt.Sprintf("%.1f%%", (sumEff/sumTotal)*100)
			root["efficiency_rate"] = d["efficiency_rate"]
		}
	}
	if _, exists := d["total_play_formatted"]; !exists {
		if yp, ok := gttFirstFloat(d, "total_play", "yesterday_play"); ok {
			d["total_play_formatted"] = formatGTTMetric(yp)
			root["total_play_formatted"] = formatGTTMetric(yp)
		}
	}
	if dates, exists := d["dates"]; exists {
		setIfAbsent(root, "dates", dates)
	}

	artistName := gttString(d, "artist_name", "name")
	if artistName == "" {
		artistName = joinStringSlice(d["ars"])
	}
	if artistName == "" {
		if artistObj, ok := d["artist"].(map[string]interface{}); ok && artistObj != nil {
			artistName = gttString(artistObj, "artist_name", "name")
		}
	}
	if artistName != "" {
		setIfAbsent(d, "artist_name", artistName)
		setIfAbsent(root, "artist_name", artistName)
	}
	if aid := gttIDString(d, "artist_id", "id"); aid != "" {
		setIfAbsent(d, "artist_id", aid)
		setIfAbsent(root, "artist_id", aid)
	}
	if avatar := gttString(d, "artist_avatar", "avatar", "cover_img_url"); avatar != "" {
		setIfAbsent(d, "artist_avatar", avatar)
		setIfAbsent(root, "artist_avatar", avatar)
	}
	hasData := artistName != "" || len(songs) > 0
	if !hasData {
		if datesSlice, okD := d["dates"].([]string); okD && len(datesSlice) > 0 {
			hasData = true
		}
	}
	d["is_processing"] = false
	root["is_processing"] = false
	d["has_data"] = hasData
	root["has_data"] = hasData
	if hasData {
		setIfAbsent(d, "status", "ready")
		setIfAbsent(root, "status", "ready")
	} else {
		setIfAbsent(d, "status", "empty")
		setIfAbsent(root, "status", "empty")
	}
}

// adaptGTTUserPlaylistsData 适配 /mini_analysis/u/user/playlists_data：
// 支持后台抓取中（status=processing）状态识别，以及歌单增量人类可读格式化（万/亿）。
func adaptGTTUserPlaylistsData(root map[string]interface{}) {
	d := gttDataObj(root)
	isProc, _ := d["is_processing"].(bool)
	if !isProc {
		if rootProc, ok := root["is_processing"].(bool); ok {
			isProc = rootProc
		}
	}
	if isProc || strings.EqualFold(gttString(d, "status"), "processing") || strings.EqualFold(gttString(root, "status"), "processing") {
		d["status"] = "processing"
		root["status"] = "processing"
		d["is_processing"] = true
		root["is_processing"] = true
		d["has_data"] = false
		root["has_data"] = false
		if uid := gttIDString(d, "user_id", "id"); uid != "" {
			setIfAbsent(d, "user_id", uid)
			setIfAbsent(root, "user_id", uid)
		}
		if title := gttString(d, "processing_title"); title != "" {
			setIfAbsent(root, "processing_title", title)
		} else {
			setIfAbsent(d, "processing_title", "用户歌单数据正在后台获取中")
			setIfAbsent(root, "processing_title", "用户歌单数据正在后台获取中")
		}
		if msg := gttString(d, "processing_message"); msg != "" {
			setIfAbsent(root, "processing_message", msg)
		}
		return
	}
	playlists := gttFirstSlice(d, "playlists", "playlists_data", "list", "items")
	if playlists == nil {
		if arr, ok := root["data"].([]interface{}); ok {
			playlists = arr
		}
	}
	if playlists != nil {
		for _, item := range playlists {
			obj, ok := item.(map[string]interface{})
			if !ok || obj == nil {
				continue
			}
			syncFieldPair(obj, "cover_img_url", "cover_url")
			syncFieldPair(obj, "cover_img_url", "pic_url")
			if pid := gttIDString(obj, "playlist_id", "play_list_id", "id"); pid != "" {
				setIfAbsent(obj, "playlist_id", pid)
			}
			if inc, ok := gttFirstFloat(obj, "total_play_incr", "increment", "play_count_increment", "avg_daily_play_incr", "daily_increment"); ok {
				setIfAbsent(obj, "increment", inc)
				setIfAbsent(obj, "total_play_incr", inc)
				formatted := formatGTTMetric(inc)
				obj["metricFormatted"] = formatted
				obj["incrementFormatted"] = formatted
				obj["increment_format"] = formatted
			}
		}
		setIfAbsent(d, "playlists", playlists)
		setIfAbsent(root, "playlists", playlists)
		if pc, ok := gttFirstFloat(d, "playlist_count", "total_playlists", "total_count"); ok {
			setIfAbsent(d, "playlist_count", int(pc))
			setIfAbsent(root, "playlist_count", int(pc))
			setIfAbsent(d, "total_playlists", int(pc))
			setIfAbsent(root, "total_playlists", int(pc))
			setIfAbsent(d, "total_count", int(pc))
		} else {
			setIfAbsent(d, "playlist_count", len(playlists))
			setIfAbsent(root, "playlist_count", len(playlists))
			setIfAbsent(d, "total_playlists", len(playlists))
			setIfAbsent(root, "total_playlists", len(playlists))
			setIfAbsent(d, "total_count", len(playlists))
		}
	} else if pc, ok := gttFirstFloat(d, "playlist_count", "total_playlists", "total_count"); ok {
		setIfAbsent(d, "playlist_count", int(pc))
		setIfAbsent(root, "playlist_count", int(pc))
		setIfAbsent(d, "total_playlists", int(pc))
		setIfAbsent(root, "total_playlists", int(pc))
		setIfAbsent(d, "total_count", int(pc))
	}

	if totalInc, ok := gttFirstFloat(d, "total_increment", "total_play_incr", "playlist_total_increment"); ok {
		setIfAbsent(d, "total_increment", totalInc)
		setIfAbsent(root, "total_increment", totalInc)
		setIfAbsent(d, "total_play_incr", totalInc)
		setIfAbsent(root, "total_play_incr", totalInc)
	} else if playlists != nil {
		var sum float64
		for _, item := range playlists {
			if obj, ok := item.(map[string]interface{}); ok && obj != nil {
				if v, ok := gttFirstFloat(obj, "total_play_incr", "increment", "play_count_increment", "avg_daily_play_incr", "daily_increment"); ok {
					sum += v
				}
			}
		}
		setIfAbsent(d, "total_increment", sum)
		setIfAbsent(root, "total_increment", sum)
		setIfAbsent(d, "total_play_incr", sum)
		setIfAbsent(root, "total_play_incr", sum)
	}
	if avgInc, ok := gttFirstFloat(d, "avg_daily_play_incr"); ok {
		setIfAbsent(root, "avg_daily_play_incr", avgInc)
	}
	// 汇总 8 项核心指标（总播放/订阅/分享/评论 + 4 项增量）供用户歌单分析页网格与柱状图使用
	var uPlay, uSub, uShare, uComment, uPlayIncr, uSubIncr, uShareIncr, uCommentIncr float64
	if playlists != nil {
		for _, item := range playlists {
			obj, ok := item.(map[string]interface{})
			if !ok || obj == nil {
				continue
			}
			if v, ok := gttFirstFloat(obj, "total_play", "play_count"); ok {
				uPlay += v
			}
			if v, ok := gttFirstFloat(obj, "total_subscribed", "subscribed_count"); ok {
				uSub += v
			}
			if v, ok := gttFirstFloat(obj, "total_share", "share_count"); ok {
				uShare += v
			}
			if v, ok := gttFirstFloat(obj, "total_comment", "comment_count"); ok {
				uComment += v
			}
			if v, ok := gttFirstFloat(obj, "total_play_incr", "increment"); ok {
				uPlayIncr += v
			}
			if v, ok := gttFirstFloat(obj, "total_subscribed_incr", "subscribed_incr"); ok {
				uSubIncr += v
			}
			if v, ok := gttFirstFloat(obj, "total_share_incr", "share_incr"); ok {
				uShareIncr += v
			}
			if v, ok := gttFirstFloat(obj, "total_comment_incr", "comment_incr"); ok {
				uCommentIncr += v
			}
		}
	}
	d["total_play_formatted"] = formatGTTMetric(uPlay)
	root["total_play_formatted"] = formatGTTMetric(uPlay)
	d["total_subscribed_formatted"] = formatGTTMetric(uSub)
	root["total_subscribed_formatted"] = formatGTTMetric(uSub)
	d["total_share_formatted"] = formatGTTMetric(uShare)
	root["total_share_formatted"] = formatGTTMetric(uShare)
	d["total_comment_formatted"] = formatGTTMetric(uComment)
	root["total_comment_formatted"] = formatGTTMetric(uComment)
	d["total_play_incr_formatted"] = formatGTTMetric(uPlayIncr)
	root["total_play_incr_formatted"] = formatGTTMetric(uPlayIncr)
	d["total_subscribed_incr_formatted"] = formatGTTMetric(uSubIncr)
	root["total_subscribed_incr_formatted"] = formatGTTMetric(uSubIncr)
	d["total_share_incr_formatted"] = formatGTTMetric(uShareIncr)
	root["total_share_incr_formatted"] = formatGTTMetric(uShareIncr)
	d["total_comment_incr_formatted"] = formatGTTMetric(uCommentIncr)
	root["total_comment_incr_formatted"] = formatGTTMetric(uCommentIncr)
	d["summary_x_axis"] = []string{"总播放量", "总收藏", "总分享", "总评论"}
	root["summary_x_axis"] = d["summary_x_axis"]
	d["summary_series"] = []map[string]interface{}{{"name": "歌单汇总", "data": []float64{uPlay, uSub, uShare, uComment}, "color": "#188df0"}}
	root["summary_series"] = d["summary_series"]

	userName := gttString(d, "user_name", "nickname", "nick_name", "name")
	if userName == "" {
		if userObj, ok := d["user"].(map[string]interface{}); ok && userObj != nil {
			userName = gttString(userObj, "user_name", "nickname", "nick_name", "name")
		}
	}
	if userName != "" {
		setIfAbsent(d, "user_name", userName)
		setIfAbsent(root, "user_name", userName)
		setIfAbsent(d, "nickname", userName)
		setIfAbsent(root, "nickname", userName)
	}
	if uid := gttIDString(d, "user_id", "id"); uid != "" {
		setIfAbsent(d, "user_id", uid)
		setIfAbsent(root, "user_id", uid)
	}
	if avatar := gttString(d, "user_avatar", "avatar", "cover_img_url"); avatar != "" {
		setIfAbsent(d, "user_avatar", avatar)
		setIfAbsent(root, "user_avatar", avatar)
	}
	hasData := userName != "" || len(playlists) > 0
	d["is_processing"] = false
	root["is_processing"] = false
	d["has_data"] = hasData
	root["has_data"] = hasData
	if hasData {
		setIfAbsent(d, "status", "ready")
		setIfAbsent(root, "status", "ready")
	} else {
		setIfAbsent(d, "status", "empty")
		setIfAbsent(root, "status", "empty")
	}
}

// formatGTTReportItemFields 1:1 对齐原版 analysisProfile/index.js 补齐报告状态中文、日期范围、通用任务字段投影与北京时间。
func formatGTTReportItemFields(reports []interface{}) {
	for _, raw := range reports {
		obj, ok := raw.(map[string]interface{})
		if !ok || obj == nil {
			continue
		}
		// 兼容下游 /internal/v1/jobs 通用 JobMeta 字段（target_name / target_id / item_count / start_date）
		// 投影到前端 SDUI 历史列表消费的专用别名字段，避免切流 Batch 5 后展示占位词或 0。
		if targetName := gttString(obj, "target_name"); targetName != "" {
			setIfAbsent(obj, "song_name", targetName)
			setIfAbsent(obj, "name", targetName)
			setIfAbsent(obj, "playlist_name", targetName)
		}
		if targetID := gttString(obj, "target_id"); targetID != "" {
			setIfAbsent(obj, "song_id", targetID)
			setIfAbsent(obj, "playlist_id", targetID)
		}
		if _, exists := obj["playlist_source_count"]; !exists {
			if itemCnt, okCnt := obj["item_count"]; okCnt {
				obj["playlist_source_count"] = itemCnt
			}
		}
		if gttString(obj, "date") == "" {
			if startDate := gttString(obj, "start_date"); startDate != "" {
				obj["date"] = startDate
			} else if dates, okD := obj["dates"].([]interface{}); okD && len(dates) > 0 {
				obj["date"] = fmt.Sprintf("%v", dates[0])
			}
		}
		status := gttString(obj, "status")
		switch status {
		case "ready":
			obj["status_text"] = "已生成"
			obj["can_download"] = true
		case "running":
			obj["status_text"] = "生成中"
			obj["can_download"] = false
		case "failed":
			obj["status_text"] = "生成失败"
			obj["can_download"] = false
		default:
			if status == "" {
				obj["status_text"] = "未知"
			} else {
				obj["status_text"] = status
			}
			obj["can_download"] = false
		}
		if dates, okD := obj["dates"].([]interface{}); okD && len(dates) > 0 {
			if len(dates) == 1 {
				obj["date_text"] = fmt.Sprintf("%v", dates[0])
			} else {
				obj["date_text"] = fmt.Sprintf("%v 至 %v（%d天）", dates[0], dates[len(dates)-1], len(dates))
			}
		} else {
			dt := gttString(obj, "date")
			if dt == "" {
				dt = "-"
			}
			obj["date_text"] = dt
		}
		if t := formatGTTBeijingTime(obj["created_at"]); t != "" {
			obj["created_at_text"] = t
		} else {
			obj["created_at_text"] = "-"
		}
		if t := formatGTTBeijingTime(obj["expire_time"]); t != "" {
			obj["expire_time_text"] = t
		} else {
			obj["expire_time_text"] = "-"
		}
	}
}

// adaptGTTSongTraceReportStatus 适配 /mini_analysis/u/song_trace_report/status：展平 available_report_count 与 reports（含最近 5 条与中文状态）。
func adaptGTTSongTraceReportStatus(root map[string]interface{}) {
	d := gttDataObj(root)
	if cnt, ok := gttFirstFloat(d, "available_report_count", "remaining_count", "left_count"); ok {
		setIfAbsent(d, "available_report_count", int(cnt))
		setIfAbsent(root, "available_report_count", int(cnt))
	}
	if reports := gttFirstSlice(d, "reports", "list", "items"); reports != nil {
		formatGTTReportItemFields(reports)
		setIfAbsent(d, "reports", reports)
		setIfAbsent(root, "reports", reports)
		recent := reports
		if len(recent) > 5 {
			recent = recent[:5]
		}
		d["recent_reports"] = recent
		root["recent_reports"] = recent
	}
}

// adaptGTTSongTraceReportDetail 适配 /mini_analysis/u/song_trace_report/detail：
// 1:1 复刻原版 songTraceReportDetail/index.js 规整歌曲信息、日期范围、统计指标与全部命中歌单来源。
func adaptGTTSongTraceReportDetail(root map[string]interface{}) {
	d := gttDataObj(root)
	syncFieldPair(d, "report_id", "id")

	// 日期范围文案
	dateText := "-"
	if dates, okD := d["dates"].([]interface{}); okD && len(dates) > 0 {
		if len(dates) == 1 {
			dateText = fmt.Sprintf("%v", dates[0])
		} else {
			dateText = fmt.Sprintf("%v 至 %v（%d天）", dates[0], dates[len(dates)-1], len(dates))
		}
	} else if dt := gttString(d, "date"); dt != "" {
		dateText = dt
	}
	d["date_text"] = dateText
	root["date_text"] = dateText

	// 歌曲基础信息与 6 大来源
	var confirmedPlay float64
	if sid := gttIDString(d, "song_id", "target_id"); sid != "" {
		setIfAbsent(d, "song_id", sid)
		setIfAbsent(root, "song_id", sid)
	}
	if songInfo, ok := d["song_info"].(map[string]interface{}); ok && songInfo != nil {
		if sid := gttIDString(songInfo, "song_id", "id"); sid != "" {
			setIfAbsent(d, "song_id", sid)
			setIfAbsent(root, "song_id", sid)
		}
		if songName := gttString(songInfo, "song_name", "name"); songName != "" {
			setIfAbsent(d, "song_name", songName)
			setIfAbsent(root, "song_name", songName)
		}
		if art := joinStringSlice(songInfo["ars"]); art != "" {
			setIfAbsent(d, "artist_name", art)
			setIfAbsent(root, "artist_name", art)
		} else if art := joinStringSlice(songInfo["artist_names"]); art != "" {
			setIfAbsent(d, "artist_name", art)
			setIfAbsent(root, "artist_name", art)
		}
		artistItems := extractGTTArtistItems(songInfo["ars"])
		if len(artistItems) == 0 {
			artistItems = extractGTTArtistItems(songInfo["artist_names"])
		}
		if len(artistItems) > 0 {
			d["artist_items"] = artistItems
			root["artist_items"] = artistItems
			if aid := extractFirstGTTArtistID(artistItems); aid != "" {
				d["primary_artist_id"] = aid
				root["primary_artist_id"] = aid
			}
		}
		if sData, okSD := songInfo["data"].(map[string]interface{}); okSD && sData != nil {
			if tot, okT := gttFirstFloat(sData, "total"); okT {
				d["total_play_text"] = strconv.FormatFloat(math.Round(tot*10)/10, 'f', 1, 64)
				root["total_play_text"] = d["total_play_text"]
			}
			if plPlay, okP := gttFirstFloat(sData, "playlist"); okP {
				confirmedPlay = plPlay
			}
		}
	}

	// 合并 days[].playlist_sources 或直接 playlist_sources，并汇总统计指标
	allSources := make([]interface{}, 0)
	if days := gttFirstSlice(d, "days", "Days"); len(days) > 0 {
		for _, rawDay := range days {
			dayObj, ok := rawDay.(map[string]interface{})
			if !ok || dayObj == nil {
				continue
			}
			dayDate := gttString(dayObj, "date", "Date")
			for _, rawSrc := range gttFirstSlice(dayObj, "playlist_sources", "PlaylistSources") {
				srcObj, okS := rawSrc.(map[string]interface{})
				if !okS || srcObj == nil {
					continue
				}
				cloned := make(map[string]interface{}, len(srcObj)+4)
				for k, v := range srcObj {
					cloned[k] = v
				}
				setIfAbsent(cloned, "report_date", dayDate)
				setIfAbsent(cloned, "date", dayDate)
				setIfAbsent(cloned, "source", gttString(cloned, "name", "Name"))
				incVal, _ := gttFirstFloat(cloned, "daily_increment", "increment")
				predVal, _ := gttFirstFloat(cloned, "predicted_traffic")
				cloned["plays"] = formatGTTMetric(incVal)
				cloned["daily_increment_text"] = formatGTTMetric(incVal)
				cloned["predicted_traffic_text"] = formatGTTMetric(predVal)
				cloned["tags_text"] = joinStringSlice(cloned["tags"])
				allSources = append(allSources, cloned)
			}
		}
	} else if sources := gttFirstSlice(d, "playlist_sources", "PlaylistSources"); len(sources) > 0 {
		for _, rawSrc := range sources {
			srcObj, okS := rawSrc.(map[string]interface{})
			if !okS || srcObj == nil {
				continue
			}
			setIfAbsent(srcObj, "report_date", gttString(d, "date"))
			setIfAbsent(srcObj, "date", gttString(d, "date"))
			setIfAbsent(srcObj, "source", gttString(srcObj, "name", "Name"))
			incVal, _ := gttFirstFloat(srcObj, "daily_increment", "increment")
			predVal, _ := gttFirstFloat(srcObj, "predicted_traffic")
			srcObj["plays"] = formatGTTMetric(incVal)
			srcObj["daily_increment_text"] = formatGTTMetric(incVal)
			srcObj["predicted_traffic_text"] = formatGTTMetric(predVal)
			srcObj["tags_text"] = joinStringSlice(srcObj["tags"])
			allSources = append(allSources, srcObj)
		}
	}

	var estTraffic, totalDailyIncr float64
	for _, rawSrc := range allSources {
		if obj, ok := rawSrc.(map[string]interface{}); ok && obj != nil {
			if pt, okP := gttFirstFloat(obj, "predicted_traffic"); okP {
				estTraffic += pt
			}
			if di, okD := gttFirstFloat(obj, "daily_increment"); okD {
				totalDailyIncr += di
			}
		}
	}
	d["confirmed_playlist_play"] = formatGTTMetric(confirmedPlay)
	root["confirmed_playlist_play"] = d["confirmed_playlist_play"]
	d["estimated_traffic"] = formatGTTMetric(estTraffic)
	root["estimated_traffic"] = d["estimated_traffic"]
	d["total_daily_increment"] = formatGTTMetric(totalDailyIncr)
	root["total_daily_increment"] = d["total_daily_increment"]
	d["source_count"] = len(allSources)
	root["source_count"] = len(allSources)

	if len(allSources) > 0 {
		if len(allSources) > 100 {
			allSources = allSources[:100]
		}
		setIfAbsent(d, "records", allSources)
		setIfAbsent(root, "records", allSources)
	}
	syncFieldPair(d, "timeline", "records")
}

// adaptGTTPlaylistExportStatus 适配 /mini_analysis/u/playlist_export/status：reports -> tasks + recent_tasks + latest_report_id + available_export_count。
func adaptGTTPlaylistExportStatus(root map[string]interface{}) {
	d := gttDataObj(root)
	if cnt, ok := gttFirstFloat(d, "available_export_count", "remaining_count", "left_count"); ok {
		setIfAbsent(d, "available_export_count", int(cnt))
		setIfAbsent(root, "available_export_count", int(cnt))
	}
	reports := gttFirstSlice(d, "reports", "tasks", "list")
	if reports != nil {
		formatGTTReportItemFields(reports)
		setIfAbsent(d, "tasks", reports)
		setIfAbsent(root, "tasks", reports)
		recent := reports
		if len(recent) > 5 {
			recent = recent[:5]
		}
		d["recent_tasks"] = recent
		root["recent_tasks"] = recent
		if len(reports) > 0 {
			if first, ok := reports[0].(map[string]interface{}); ok && first != nil {
				if rid, exists := first["report_id"]; exists && !gttIsEmptyValue(rid) {
					setIfAbsent(d, "latest_report_id", rid)
					setIfAbsent(root, "latest_report_id", rid)
				} else if id, exists := first["id"]; exists && !gttIsEmptyValue(id) {
					setIfAbsent(d, "latest_report_id", id)
					setIfAbsent(root, "latest_report_id", id)
				}
			}
		}
	}
}

// adaptGTTPlaylistExportDetail 适配 /mini_analysis/u/playlist_export/detail：
// 1:1 复刻原版 playlistExportDetail/index.js 规整歌单名、日期范围与每日快照/增量/歌曲列表。
func adaptGTTPlaylistExportDetail(root map[string]interface{}) {
	adaptGTTPlaylistExportStatus(root)
	d := gttDataObj(root)
	syncFieldPair(d, "export_id", "id")
	syncFieldPair(d, "download_url", "file_url")
	if pname := gttString(d, "playlist_name", "task_name", "name"); pname != "" {
		setIfAbsent(d, "playlist_name", pname)
		setIfAbsent(root, "playlist_name", pname)
		setIfAbsent(d, "task_name", pname)
		setIfAbsent(root, "task_name", pname)
	}
	dateText := "-"
	if dates, okD := d["dates"].([]interface{}); okD && len(dates) > 0 {
		if len(dates) == 1 {
			dateText = fmt.Sprintf("%v", dates[0])
		} else {
			dateText = fmt.Sprintf("%v 至 %v（%d天）", dates[0], dates[len(dates)-1], len(dates))
		}
	} else if dt := gttString(d, "date"); dt != "" {
		dateText = dt
	}
	d["date_text"] = dateText
	root["date_text"] = dateText

	if rawDays := gttFirstSlice(d, "days"); len(rawDays) > 0 {
		formattedDays := make([]interface{}, 0, len(rawDays))
		for _, rd := range rawDays {
			dayObj, ok := rd.(map[string]interface{})
			if !ok || dayObj == nil {
				continue
			}
			snap, _ := dayObj["snapshot"].(map[string]interface{})
			incr, _ := dayObj["increment"].(map[string]interface{})
			pc, _ := gttFirstFloat(snap, "play_count")
			sc, _ := gttFirstFloat(snap, "subscribed_count")
			sh, _ := gttFirstFloat(snap, "share_count")
			cm, _ := gttFirstFloat(snap, "comment_count")
			pi, _ := gttFirstFloat(incr, "play_count_increment")
			si, _ := gttFirstFloat(incr, "subscribed_increment")
			shi, _ := gttFirstFloat(incr, "share_increment")
			cmi, _ := gttFirstFloat(incr, "comment_increment")
			rawTracks := gttFirstSlice(dayObj, "track_items", "tracks")
			tracks := make([]interface{}, 0, 50)
			for tIdx, rt := range rawTracks {
				if tIdx >= 50 {
					break
				}
				tObj, okT := rt.(map[string]interface{})
				if !okT || tObj == nil {
					continue
				}
				tracks = append(tracks, map[string]interface{}{
					"index":   tIdx + 1,
					"song_id": gttIDString(tObj, "id", "song_id"),
					"name":    gttString(tObj, "name", "song_name"),
					"artists": joinStringSlice(tObj["creates"]),
				})
			}
			formattedDays = append(formattedDays, map[string]interface{}{
				"date":                 gttString(dayObj, "date"),
				"play_count_text":      formatGTTMetric(pc),
				"subscribed_text":      formatGTTMetric(sc),
				"share_text":           formatGTTMetric(sh),
				"comment_text":         formatGTTMetric(cm),
				"play_incr_text":       formatGTTMetric(pi),
				"subscribed_incr_text": formatGTTMetric(si),
				"share_incr_text":      formatGTTMetric(shi),
				"comment_incr_text":    formatGTTMetric(cmi),
				"track_count":          len(rawTracks),
				"tracks":               tracks,
			})
		}
		d["formatted_days"] = formattedDays
		root["formatted_days"] = formattedDays
	}
}

// adaptGTTArtistShieldArtistReport 适配 artist_shield / artist_shield_artist：
// songs/artists/list -> items，同步 artist_name/is_monitored/song_count/is_abnormal/daily_play/hourly_play/abnormal_score。
func adaptGTTArtistShieldArtistReport(root map[string]interface{}) {
	d := gttDataObj(root)
	syncFieldPair(d, "artist_name", "name")
	syncBoolPair(d, "is_monitored", "enabled")
	// 兼容 gtt_bk ArtistReport 字段名（total_daily_play / total_hourly_play / artist_fans_diff / user_fans_diff）
	if v, ok := gttFirstFloat(d, "today_total_play", "total_daily_play", "daily_play"); ok {
		setIfAbsent(d, "today_total_play", v)
		setIfAbsent(d, "daily_play", v)
		setIfAbsent(root, "today_total_play", v)
		setIfAbsent(root, "daily_play", v)
	}
	if v, ok := gttFirstFloat(d, "hourly_play", "total_hourly_play", "last_hour_play"); ok {
		setIfAbsent(d, "hourly_play", v)
		setIfAbsent(d, "last_hour_play", v)
		setIfAbsent(root, "hourly_play", v)
		setIfAbsent(root, "last_hour_play", v)
	}
	if v, ok := gttFirstFloat(d, "artist_fans_incr", "artist_fans_diff"); ok {
		setIfAbsent(d, "artist_fans_incr", int64(v))
		setIfAbsent(root, "artist_fans_incr", int64(v))
	}
	if v, ok := gttFirstFloat(d, "user_fans_incr", "user_fans_diff"); ok {
		setIfAbsent(d, "user_fans_incr", int64(v))
		setIfAbsent(root, "user_fans_incr", int64(v))
	}
	for _, key := range []string{"artist_id", "song_count", "is_abnormal", "daily_play", "hourly_play", "abnormal_score", "artist_fans", "artist_fans_incr", "user_fans", "user_fans_incr", "today_total_play"} {
		if v, exists := d[key]; exists {
			setIfAbsent(root, key, v)
		}
	}
	if aid := gttIDString(d, "artist_id", "id"); aid != "" {
		d["artist_id"] = aid
		root["artist_id"] = aid
	}
	if items := gttFirstSlice(d, "songs", "artists", "list", "items"); items != nil {
		for _, raw := range items {
			obj, ok := raw.(map[string]interface{})
			if !ok || obj == nil {
				continue
			}
			if sid := gttIDString(obj, "song_id", "id"); sid != "" {
				setIfAbsent(obj, "song_id", sid)
			}
			syncFieldPair(obj, "artist_name", "name")
			syncFieldPair(obj, "daily_play", "yesterday_play")
			syncFieldPair(obj, "today_play", "daily_play")
			syncFieldPair(obj, "last_hour_play", "hourly_play")
			if tp, ok := gttFirstFloat(obj, "today_play", "daily_play", "yesterday_play"); ok {
				obj["today_play_formatted"] = formatGTTMetric(tp)
			}
			if hp, ok := gttFirstFloat(obj, "last_hour_play", "hourly_play"); ok {
				obj["last_hour_play_formatted"] = formatGTTMetric(hp)
			}
			if _, exists := obj["status_text"]; !exists {
				if ab, ok := obj["is_abnormal"].(bool); ok && ab {
					obj["status_text"] = "异常"
					setIfAbsent(obj, "status", "abnormal")
				} else {
					obj["status_text"] = "正常"
					setIfAbsent(obj, "status", "normal")
				}
			}
			if _, exists := obj["song_count"]; !exists {
				if subSongs, ok := obj["songs"].([]interface{}); ok {
					obj["song_count"] = len(subSongs)
				}
			}
		}
		setIfAbsent(d, "items", items)
		setIfAbsent(root, "items", items)
		setIfAbsent(d, "song_count", len(items))
		setIfAbsent(root, "song_count", len(items))
	}
}

// adaptGTTKFInfo 适配 /mini/kf_info：映射 img -> qr_code（纯 base64 自动补 data URI 前缀）、wx -> wechat_id。
func adaptGTTKFInfo(root map[string]interface{}) {
	d := gttDataObj(root)
	if img := gttString(d, "img"); img != "" {
		if !strings.HasPrefix(img, "data:") && !strings.HasPrefix(img, "http://") && !strings.HasPrefix(img, "https://") && !strings.HasPrefix(img, "/") {
			img = "data:image/jpeg;base64," + img
		}
		d["qr_code"] = img
		root["qr_code"] = img
	}
	if wx := gttString(d, "wx"); wx != "" {
		d["wechat_id"] = wx
		root["wechat_id"] = wx
	}
	syncFieldPair(d, "kf_url", "url")
	syncFieldPair(d, "corp_id", "corpId")
}

// adaptGTTUploadSession 适配 /mini/u/music/upload/session：优先将完整 upload_web_url 映射到 upload_url（保留 upload_web_url）。
func adaptGTTUploadSession(root map[string]interface{}) {
	d := gttDataObj(root)
	if webURL := gttString(d, "upload_web_url"); webURL != "" {
		setIfAbsent(d, "upload_url", webURL)
		setIfAbsent(root, "upload_url", webURL)
	}
	syncFieldPair(d, "session_id", "upload_id")
	syncFieldPair(d, "upload_url", "url")
}

// extractDateSeries 从对象切片中提取日期轴与对应数值序列（保留合法 0 值）。
func extractDateSeries(items []interface{}, dateKeys []string, valKeys []string) ([]string, []float64) {
	dates := make([]string, 0, len(items))
	values := make([]float64, 0, len(items))
	for _, raw := range items {
		obj, ok := raw.(map[string]interface{})
		if !ok || obj == nil {
			continue
		}
		dates = append(dates, gttString(obj, dateKeys...))
		val, _ := gttFirstFloat(obj, valKeys...)
		values = append(values, val)
	}
	return dates, values
}
