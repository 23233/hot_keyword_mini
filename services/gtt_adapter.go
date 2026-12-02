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

// isOfficialPlaylist 根据歌单创建者名称判断是否为平台官方歌单。
func isOfficialPlaylist(createUserName string) bool {
	name := strings.ToLower(strings.TrimSpace(createUserName))
	if name == "" {
		return false
	}
	keywords := []string{"官方", "网易云", "云音乐", "qq音乐", "酷狗", "酷我", "汽水", "official"}
	for _, kw := range keywords {
		if strings.Contains(name, kw) {
			return true
		}
	}
	return false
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
// 解析 rank_list（map[榜名][]item）生成 rankings，每项补 artists 与 yesterday_play_count；
// 并将 traffic_distribution 转为 traffic_x_axis + chart_x_axis + chart_series。
func adaptGTTRankList(root map[string]interface{}) {
	d := gttDataObj(root)

	// 补齐默认日期与更新时间，确保前端日期选择器始终显示真实日期（如 2026-12-01）。
	if gttString(d, "date", "data_date") == "" {
		defDate := defaultGTTRankDate()
		setIfAbsent(d, "date", defDate)
		setIfAbsent(root, "date", defDate)
	} else {
		syncFieldPair(d, "date", "data_date")
		setIfAbsent(root, "date", d["date"])
	}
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
					if total, ok := gttFirstFloat(innerData, "total", "yesterday_play_count", "play_count"); ok {
						playText = formatGTTMetric(total)
					}
				} else if total, ok := gttFirstFloat(obj, "yesterday_play_count", "yesterday_play", "total"); ok {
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
		}
		// 生成有序榜单 Tab 列表（核心榜优先排前，其余按字典序排后）
		priorityOrder := map[string]int{
			"飙升榜": 1, "新歌榜": 2, "热歌榜": 3, "原创榜": 4,
			"实时热度榜": 5, "赏音榜": 6, "AI歌曲榜": 7,
			"黑胶VIP新歌榜": 8, "黑胶VIP热歌榜": 9, "黑胶VIP爱搜榜": 10, "黑胶VIP限免榜": 11,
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
		d["ranking_tabs"] = rankingTabs
		root["ranking_tabs"] = rankingTabs
		// 提供纯 ASCII 键 default_items（默认指向飙升榜或首个榜单），避免前端路径解析器不支持中文点路径。
		if len(boardNames) > 0 {
			defaultBoard := boardNames[0]
			if _, hasSoaring := rankingsMap["飙升榜"]; hasSoaring {
				defaultBoard = "飙升榜"
			}
			d["default_items"] = rankingsMap[defaultBoard]
			root["default_items"] = rankingsMap[defaultBoard]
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

	// 2. 解析 traffic_distribution -> traffic_x_axis / traffic_series / traffic_series_by_board / chart_x_axis / chart_series。
	rawDist, hasDist := d["traffic_distribution"]
	if !hasDist {
		rawDist, hasDist = root["traffic_distribution"]
	}
	if hasDist && rawDist != nil {
		xAxis, trafficSeries, flatSeries, byBoard := buildTrafficDistributionChart(rawDist)
		setIfAbsent(d, "traffic_x_axis", xAxis)
		setIfAbsent(d, "traffic_series", trafficSeries)
		setIfAbsent(d, "traffic_series_by_board", byBoard)
		setIfAbsent(d, "chart_x_axis", xAxis)
		setIfAbsent(d, "chart_series", flatSeries)
		setIfAbsent(root, "traffic_x_axis", xAxis)
		setIfAbsent(root, "traffic_series", trafficSeries)
		setIfAbsent(root, "traffic_series_by_board", byBoard)
		setIfAbsent(root, "chart_x_axis", xAxis)
		setIfAbsent(root, "chart_series", flatSeries)
		if defSeries, okDef := byBoard["飙升榜"]; okDef {
			d["default_traffic_series"] = defSeries
			root["default_traffic_series"] = defSeries
		}
		delete(d, "traffic_distribution")
		delete(root, "traffic_distribution")
	}
}

// buildTrafficDistributionChart 将 traffic_distribution 规整为来源维度 xAxis、多榜 traffic_series、一维 series 与按榜索引的 traffic_series_by_board。
func buildTrafficDistributionChart(raw interface{}) ([]string, []map[string]interface{}, []float64, map[string]interface{}) {
	sourceLabels := []string{"榜单", "搜索", "算法", "自动", "歌单", "其他"}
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
		trafficSeries := []map[string]interface{}{{"name": "流量分布", "data": flatSeries}}
		return xAxis, trafficSeries, flatSeries, map[string]interface{}{}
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
			for _, boardName := range keys {
				nested, ok := v[boardName].(map[string]interface{})
				if !ok || nested == nil {
					continue
				}
				row := make([]float64, len(sourceLabels))
				for i, candidates := range sourceKeys {
					val, _ := gttFirstFloat(nested, candidates...)
					row[i] = val
					flatSeries[i] += val
				}
				trafficSeries = append(trafficSeries, map[string]interface{}{
					"name": boardName,
					"data": row,
				})
				byBoard[boardName] = []map[string]interface{}{
					{"name": "流量分布", "data": row},
				}
			}
			return sourceLabels, trafficSeries, flatSeries, byBoard
		}

		xAxis := make([]string, 0, len(keys))
		flatSeries := make([]float64, 0, len(keys))
		for _, k := range keys {
			val, _ := gttToFloat64(v[k])
			xAxis = append(xAxis, k)
			flatSeries = append(flatSeries, val)
		}
		trafficSeries := []map[string]interface{}{{"name": "流量分布", "data": flatSeries}}
		return xAxis, trafficSeries, flatSeries, map[string]interface{}{}
	default:
		return []string{}, []map[string]interface{}{}, []float64{}, map[string]interface{}{}
	}
}

// adaptGTTPlaylistTopIncrement 适配 /mini_analysis/playlist/top_increment：
// 从 data[] 补 playlists[]，官方标注 "official"、达人标注 "unofficial"，补 createUserName / tagsText / metricFormatted。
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
		creator := gttString(obj, "create_user_name", "createUserName", "creator_name")
		if creator != "" {
			setIfAbsent(obj, "createUserName", creator)
		}
		if cover := gttString(obj, "cover_img_url", "play_list_avatar", "cover_url", "coverImgUrl"); cover != "" {
			setIfAbsent(obj, "cover_img_url", cover)
		}
		if name := gttString(obj, "name", "play_list_name", "playlist_name"); name != "" {
			setIfAbsent(obj, "name", name)
		}
		if _, exists := obj["rank_type"]; !exists {
			if isOfficialPlaylist(creator) {
				obj["rank_type"] = "official"
			} else {
				obj["rank_type"] = "unofficial"
			}
		}
		setIfAbsent(obj, "tagsText", joinStringSlice(obj["tags"]))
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

// adaptGTTCustomPlaylistRanksData 适配 /mini_analysis/u/custom_playlist_ranks/data：
// 提升 rank 元信息与 data_date 至顶层，规整行字段并补 loaded_count / next_page。
func adaptGTTCustomPlaylistRanksData(root map[string]interface{}) {
	d := gttDataObj(root)

	// 提升 rank.name / rank.description / rank.expire_time / data_date。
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
	if _, exists := d["next_page"]; !exists {
		page, ok := gttToInt(d["page"])
		if !ok || page <= 0 {
			page = 1
		}
		hasMore, _ := d["has_more"].(bool)
		if hasMore {
			d["next_page"] = page + 1
		} else {
			d["next_page"] = 0
		}
	}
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

	// 展平 5 项核心概览指标：今日总开播 / 保护歌手 / 总歌曲数 / 上个小时 / 异常歌曲。
	if v, ok := gttFirstFloat(d, "today_total_play", "total_daily_play", "daily_play", "today_play"); ok {
		setIfAbsent(d, "today_total_play", v)
		setIfAbsent(root, "today_total_play", v)
	}
	if v, ok := gttFirstFloat(d, "last_hour_play", "hourly_play", "last_hour_total_play"); ok {
		setIfAbsent(d, "last_hour_play", v)
		setIfAbsent(root, "last_hour_play", v)
	}
	if v, ok := gttFirstFloat(d, "total_songs", "song_count", "songs_count"); ok {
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
	}
	if typ, exists := d["total_yesterday_play"]; exists {
		setIfAbsent(d, "yesterday_play", typ)
		setIfAbsent(root, "yesterday_play", typ)
	}
	if inc, exists := d["playlist_total_increment"]; exists {
		setIfAbsent(d, "total_increment", inc)
		setIfAbsent(root, "total_increment", inc)
	}

	// 提升并规整 4 分类明细字段（songs / playlists / artists / user_playlists）
	for _, sectionKey := range []string{"songs", "playlists", "artists", "user_playlists"} {
		if arr, ok := d[sectionKey].([]interface{}); ok {
			for _, item := range arr {
				obj, ok := item.(map[string]interface{})
				if !ok || obj == nil {
					continue
				}
				setIfAbsent(obj, "category", sectionKey)
				if name := gttString(obj, "name", "song_name", "playlist_name", "play_list_name", "artist_name", "nickname"); name != "" {
					setIfAbsent(obj, "name", name)
				}
				if artistsText := joinStringSlice(obj["artist_names"]); artistsText != "" {
					setIfAbsent(obj, "artist_name", artistsText)
				}
				if yp, ok := gttFirstFloat(obj, "yesterday_play", "yesterday_play_count", "total", "play_count"); ok {
					setIfAbsent(obj, "yesterday_play", yp)
				}
				if inc, ok := gttFirstFloat(obj, "increment", "play_count_increment", "total_increment", "total_play_incr"); ok {
					setIfAbsent(obj, "increment", inc)
				}
			}
			setIfAbsent(root, sectionKey, arr)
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
		// 1. 歌曲歌手名（artist_names: [{id, name}] -> "A / B"）
		if artistsText := joinStringSlice(obj["artist_names"]); artistsText != "" {
			obj["artist_formats"] = artistsText
			obj["artists"] = artistsText
			obj["artist"] = artistsText
		}
		// 2. 歌曲昨日播放（优先 data.total，按原版 toFixed(0) 格式化）
		if innerData, ok := obj["data"].(map[string]interface{}); ok && innerData != nil {
			if total, ok := gttFirstFloat(innerData, "total", "yesterday_play_count", "yesterday_play"); ok {
				formatted := strconv.FormatInt(int64(math.Round(total)), 10)
				obj["total_format"] = formatted
				setIfAbsent(obj, "yesterday_play_count", formatted)
				setIfAbsent(obj, "yesterday_play", formatted)
			}
		} else if total, ok := gttFirstFloat(obj, "total", "yesterday_play_count", "yesterday_play"); ok {
			formatted := strconv.FormatInt(int64(math.Round(total)), 10)
			setIfAbsent(obj, "total_format", formatted)
			setIfAbsent(obj, "yesterday_play_count", formatted)
		}
		// 3. 歌单/歌手/用户歌单封面图（原版字段 cover_img_url / artist_avatar / user_avatar）
		if cover := gttString(obj, "cover_img_url", "avatar", "cover_url", "artist_avatar", "user_avatar", "picUrl", "cover"); cover != "" {
			setIfAbsent(obj, "cover_img_url", cover)
			setIfAbsent(obj, "avatar", cover)
			setIfAbsent(obj, "cover_url", cover)
		}
		// 4. 歌单/歌手/用户歌单昨日增量（保留真实非零值）
		if inc, ok := gttFirstFloat(obj, "increment", "yesterday_increment", "yesterday_playlist_increment", "play_count_increment"); ok {
			formatted := strconv.FormatInt(int64(math.Round(inc)), 10)
			setIfAbsent(obj, "increment_format", formatted)
			setIfAbsent(obj, "incrementFormatted", formatted)
			setIfAbsent(obj, "metricFormatted", formatted)
		} else if incStr := gttString(obj, "increment", "increment_format", "incrementFormatted"); incStr != "" {
			setIfAbsent(obj, "increment_format", incStr)
			setIfAbsent(obj, "incrementFormatted", incStr)
			setIfAbsent(obj, "metricFormatted", incStr)
		} else if innerData, ok := obj["data"].(map[string]interface{}); ok && innerData != nil {
			if inc, ok := gttFirstFloat(innerData, "increment", "yesterday_increment", "play_count_increment"); ok {
				formatted := strconv.FormatInt(int64(math.Round(inc)), 10)
				obj["increment"] = formatted
				setIfAbsent(obj, "increment_format", formatted)
				setIfAbsent(obj, "incrementFormatted", formatted)
				setIfAbsent(obj, "metricFormatted", formatted)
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

// adaptGTTPromotionConfig 适配 /mini/promotion/config：解包 data.tabs 至顶层 tabs，并补 default_tab 供首屏渲染。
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
				key := gttString(obj, "key", "id", "name", "title")
				if key == "" {
					key = strconv.Itoa(idx)
				}
				setIfAbsent(obj, "key", key)
				setIfAbsent(obj, "label", gttString(obj, "name", "title", "label", "key"))
				tabsByKey[key] = obj
			}
			setIfAbsent(d, "tabs_by_key", tabsByKey)
			setIfAbsent(root, "tabs_by_key", tabsByKey)
			setIfAbsent(d, "default_tab", tabSlice[0])
			setIfAbsent(root, "default_tab", tabSlice[0])
		}
	}
}

// adaptGTTUserInfo 适配 /mini/u/info：
// 双向同步 nick_name / display_name <-> nickname，并按原版 access_list 时间有效期计算歌手盾与高级分析权限。
func adaptGTTUserInfo(root map[string]interface{}) {
	d := gttDataObj(root)
	name := gttString(d, "nickname", "nick_name", "display_name")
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

	// 按原版 pages/index/index.js:982-995 & pages/myFavorites/index.js:130-143 判定 access_list 权限。
	now := time.Now()
	hasAccess := func(target string) bool {
		list := gttFirstSlice(d, "access_list")
		if list == nil {
			list = gttFirstSlice(root, "access_list")
		}
		for _, item := range list {
			obj, ok := item.(map[string]interface{})
			if !ok || obj == nil {
				continue
			}
			if gttString(obj, "name") != target {
				continue
			}
			if start, okStart := parseGTTTime(obj["start_time"]); okStart && start.After(now) {
				continue
			}
			if exp, okExp := parseGTTTime(obj["expire_time"]); okExp && exp.Before(now) {
				continue
			}
			return true
		}
		return false
	}

	hasShield := hasAccess("artist_shield")
	hasArtist := hasAccess("artist_data_analysis")
	hasUserPlaylist := hasAccess("user_playlist_data_analysis")

	d["has_artist_shield"] = hasShield
	d["has_artist_permission"] = hasArtist
	d["has_user_playlist_permission"] = hasUserPlaylist
	root["has_artist_shield"] = hasShield
	root["has_artist_permission"] = hasArtist
	root["has_user_playlist_permission"] = hasUserPlaylist

	if _, hasVIP := d["is_vip"]; !hasVIP {
		isVIP := false
		if exp, ok := parseGTTTime(d["vip_expire_time"]); ok && exp.After(now) {
			isVIP = true
		}
		d["is_vip"] = isVIP
		setIfAbsent(root, "is_vip", isVIP)
	}
	// 规整 VIP 到期时间为简洁北京时间日期（如 2026-11-08），避免前端直出 ISO8601 字符串。
	cst := time.FixedZone("CST", 8*3600)
	for _, k := range []string{"vip_expire_time", "vip_expire"} {
		if rawVal, exists := d[k]; exists && rawVal != nil {
			if exp, ok := parseGTTTime(rawVal); ok {
				dateStr := exp.In(cst).Format("2006-01-02")
				d[k] = dateStr
				setIfAbsent(d, "vip_expire_date", dateStr)
				setIfAbsent(root, k, dateStr)
			}
		}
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
		setIfAbsent(root, "dates", dates)
		setIfAbsent(root, "series", []map[string]interface{}{{"name": "播放量", "data": values}})
		if len(values) > 0 {
			setIfAbsent(root, "yesterday_play", values[len(values)-1])
		}

		// 计算 5 项统计（总播放/总到账/到账率/平均播放/平均到账率）及 6 大来源柱状图数据。
		var sumPlay, sumSettled, sumRate float64
		var rateCount int
		sourceSums := make([]float64, 6)
		sourceKeys := [][]string{
			{"top_list", "toplist", "rank"},
			{"search"},
			{"alg", "algorithm", "recommend"},
			{"auto", "autoplay", "active"},
			{"playlist", "play_list"},
			{"other", "others"},
		}
		for _, rawItem := range sortedArr {
			obj, ok := rawItem.(map[string]interface{})
			if !ok || obj == nil {
				continue
			}
			dayPlay, _ := gttFirstFloat(obj, "total", "play_count", "value", "count")
			daySettled, hasSettled := gttFirstFloat(obj, "settled", "income_play", "effective_play", "account_play")
			sumPlay += dayPlay
			if hasSettled {
				sumSettled += daySettled
				if dayPlay > 0 {
					sumRate += (daySettled / dayPlay) * 100
					rateCount++
				}
			}
			for si, keys := range sourceKeys {
				if sv, ok := gttFirstFloat(obj, keys...); ok {
					sourceSums[si] += sv
				}
			}
		}
		setIfAbsent(root, "total_play", sumPlay)
		setIfAbsent(root, "total_settled", sumSettled)
		if sumPlay > 0 && sumSettled > 0 {
			setIfAbsent(root, "settled_rate", fmt.Sprintf("%.1f%%", (sumSettled/sumPlay)*100))
		} else {
			setIfAbsent(root, "settled_rate", "0.0%")
		}
		if len(sortedArr) > 0 {
			setIfAbsent(root, "avg_play", sumPlay/float64(len(sortedArr)))
		} else {
			setIfAbsent(root, "avg_play", 0)
		}
		if rateCount > 0 {
			setIfAbsent(root, "avg_settled_rate", fmt.Sprintf("%.1f%%", sumRate/float64(rateCount)))
		} else {
			setIfAbsent(root, "avg_settled_rate", "0.0%")
		}
		setIfAbsent(root, "source_x_axis", []string{"榜单", "搜索", "算法", "主动", "歌单", "其他"})
		setIfAbsent(root, "source_series", []map[string]interface{}{{"name": "来源分布", "data": sourceSums}})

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
				if sid := tr["id"]; sid != nil {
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
	d["core_x_axis"] = []string{"播放", "订阅", "分享", "评论"}
	root["core_x_axis"] = []string{"播放", "订阅", "分享", "评论"}
	coreSeries := []map[string]interface{}{
		{"name": "核心数据", "data": []float64{pcVal, scVal, shVal, cmVal}},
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
		hasIncr = true
		if v, ok := gttFirstFloat(incr, "play_count", "play_count_increment", "increment", "daily_increment"); ok {
			setIfAbsent(d, "play_incr", v)
			setIfAbsent(root, "play_incr", v)
			d["play_incr_signed"] = formatSignedInt(v)
			root["play_incr_signed"] = formatSignedInt(v)
		}
		if v, ok := gttFirstFloat(incr, "subscribed_count", "subscribed_incr", "sub_incr"); ok {
			setIfAbsent(d, "subscribed_incr", v)
			setIfAbsent(root, "subscribed_incr", v)
			d["subscribed_incr_signed"] = formatSignedInt(v)
			root["subscribed_incr_signed"] = formatSignedInt(v)
		}
		if v, ok := gttFirstFloat(incr, "share_count", "share_incr"); ok {
			setIfAbsent(d, "share_incr", v)
			setIfAbsent(root, "share_incr", v)
			d["share_incr_signed"] = formatSignedInt(v)
			root["share_incr_signed"] = formatSignedInt(v)
		}
		if v, ok := gttFirstFloat(incr, "comment_count", "comment_incr"); ok {
			setIfAbsent(d, "comment_incr", v)
			setIfAbsent(root, "comment_incr", v)
			d["comment_incr_signed"] = formatSignedInt(v)
			root["comment_incr_signed"] = formatSignedInt(v)
		}
	}
	d["has_incr"] = hasIncr
	root["has_incr"] = hasIncr
}

// adaptGTTPlaylistAnalyzeAdvancedSlice 将顶层数组 []PlayListSnapshot 包装为含 snapshots / dates / series / items 的规整对象。
func adaptGTTPlaylistAnalyzeAdvancedSlice(arr []interface{}) map[string]interface{} {
	dates, playCounts := extractDateSeries(arr, []string{"date", "snapshot_date", "data_date", "created_at"}, []string{"play_count", "playCount", "total"})
	_, increments := extractDateSeries(arr, []string{"date", "snapshot_date", "data_date", "created_at"}, []string{"increment", "play_count_increment", "daily_increment"})
	return map[string]interface{}{
		"snapshots": arr,
		"items":     arr,
		"dates":     dates,
		"series": []map[string]interface{}{
			{"name": "播放量", "data": playCounts},
			{"name": "日增量", "data": increments},
		},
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
// 对齐 artist_name / song_count / total_songs / total_play / yesterday_play / yesterday_play_count / aggregated_data / ars / dates / trend / songs。
func adaptGTTArtistSongsData(root map[string]interface{}) {
	d := gttDataObj(root)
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
			if tp, ok := gttFirstFloat(obj, "total_play", "yesterday_play", "yesterday_play_count", "total", "play_count"); ok {
				setIfAbsent(obj, "yesterday_play", tp)
				setIfAbsent(obj, "total_play", tp)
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
		if _, hasDates := d["dates"]; !hasDates {
			dates, _ := extractDateSeries(trend, []string{"dt", "date", "data_date", "day"}, []string{"total_play", "total", "play_count", "value"})
			setIfAbsent(d, "dates", dates)
			setIfAbsent(root, "dates", dates)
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
}

// adaptGTTUserPlaylistsData 适配 /mini_analysis/u/user/playlists_data：
// 对齐 user_name / nickname / playlist_count / total_playlists / total_increment / total_play_incr / avg_daily_play_incr / cover_img_url / playlists。
func adaptGTTUserPlaylistsData(root map[string]interface{}) {
	d := gttDataObj(root)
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
			if inc, ok := gttFirstFloat(obj, "total_play_incr", "increment", "play_count_increment", "avg_daily_play_incr", "daily_increment"); ok {
				setIfAbsent(obj, "increment", inc)
				setIfAbsent(obj, "total_play_incr", inc)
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
}

// adaptGTTSongTraceReportStatus 适配 /mini_analysis/u/song_trace_report/status：展平 available_report_count 与 reports。
func adaptGTTSongTraceReportStatus(root map[string]interface{}) {
	d := gttDataObj(root)
	if cnt, ok := gttFirstFloat(d, "available_report_count", "remaining_count", "left_count"); ok {
		setIfAbsent(d, "available_report_count", int(cnt))
		setIfAbsent(root, "available_report_count", int(cnt))
	}
	if reports := gttFirstSlice(d, "reports", "list", "items"); reports != nil {
		setIfAbsent(d, "reports", reports)
		setIfAbsent(root, "reports", reports)
	}
}

// adaptGTTSongTraceReportDetail 适配 /mini_analysis/u/song_trace_report/detail：
// 提 song_info.song_name 与 playlist_sources -> records。
func adaptGTTSongTraceReportDetail(root map[string]interface{}) {
	d := gttDataObj(root)
	syncFieldPair(d, "report_id", "id")
	if songInfo, ok := d["song_info"].(map[string]interface{}); ok && songInfo != nil {
		if songName := gttString(songInfo, "song_name", "name"); songName != "" {
			setIfAbsent(d, "song_name", songName)
			setIfAbsent(root, "song_name", songName)
		}
	}
	if sources := gttFirstSlice(d, "playlist_sources"); sources != nil {
		setIfAbsent(d, "records", sources)
		setIfAbsent(root, "records", sources)
	}
	syncFieldPair(d, "timeline", "records")
}

// adaptGTTPlaylistExportStatus 适配 /mini_analysis/u/playlist_export/status：reports -> tasks + latest_report_id + available_export_count。
func adaptGTTPlaylistExportStatus(root map[string]interface{}) {
	d := gttDataObj(root)
	if cnt, ok := gttFirstFloat(d, "available_export_count", "remaining_count", "left_count"); ok {
		setIfAbsent(d, "available_export_count", int(cnt))
		setIfAbsent(root, "available_export_count", int(cnt))
	}
	reports := gttFirstSlice(d, "reports", "tasks", "list")
	if reports != nil {
		setIfAbsent(d, "tasks", reports)
		setIfAbsent(root, "tasks", reports)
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

// adaptGTTPlaylistExportDetail 适配 /mini_analysis/u/playlist_export/detail：reports -> tasks + latest_report_id + export_id/download_url。
func adaptGTTPlaylistExportDetail(root map[string]interface{}) {
	adaptGTTPlaylistExportStatus(root)
	d := gttDataObj(root)
	syncFieldPair(d, "export_id", "id")
	syncFieldPair(d, "download_url", "file_url")
}

// adaptGTTArtistShieldArtistReport 适配 artist_shield / artist_shield_artist：
// songs/artists/list -> items，同步 artist_name/is_monitored/song_count/is_abnormal/daily_play/hourly_play/abnormal_score。
func adaptGTTArtistShieldArtistReport(root map[string]interface{}) {
	d := gttDataObj(root)
	syncFieldPair(d, "artist_name", "name")
	syncBoolPair(d, "is_monitored", "enabled")
	for _, key := range []string{"song_count", "is_abnormal", "daily_play", "hourly_play", "abnormal_score", "artist_fans", "artist_fans_incr", "user_fans", "user_fans_incr", "today_total_play"} {
		if v, exists := d[key]; exists {
			setIfAbsent(root, key, v)
		}
	}
	if items := gttFirstSlice(d, "songs", "artists", "list", "items"); items != nil {
		for _, raw := range items {
			obj, ok := raw.(map[string]interface{})
			if !ok || obj == nil {
				continue
			}
			syncFieldPair(obj, "artist_name", "name")
			syncFieldPair(obj, "daily_play", "yesterday_play")
			syncFieldPair(obj, "today_play", "daily_play")
			syncFieldPair(obj, "last_hour_play", "hourly_play")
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

// adaptGTTKFInfo 适配 /mini/kf_info：映射 img -> qr_code、wx -> wechat_id。
func adaptGTTKFInfo(root map[string]interface{}) {
	d := gttDataObj(root)
	if img := gttString(d, "img"); img != "" {
		setIfAbsent(d, "qr_code", img)
		setIfAbsent(root, "qr_code", img)
	}
	if wx := gttString(d, "wx"); wx != "" {
		setIfAbsent(d, "wechat_id", wx)
		setIfAbsent(root, "wechat_id", wx)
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
