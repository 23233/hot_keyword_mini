// Package services gtt_adapter_test.go
package services

import (
	"encoding/json"
	"math"
	"testing"
)

func mustUnmarshalJSON(t *testing.T, raw string) map[string]interface{} {
	t.Helper()
	var m map[string]interface{}
	if err := json.Unmarshal([]byte(raw), &m); err != nil {
		t.Fatalf("解析测试 JSON 失败: %v", err)
	}
	return m
}

func mustUnmarshalSliceJSON(t *testing.T, raw string) []interface{} {
	t.Helper()
	var s []interface{}
	if err := json.Unmarshal([]byte(raw), &s); err != nil {
		t.Fatalf("解析测试数组 JSON 失败: %v", err)
	}
	return s
}

func TestGTTAdapter_Robustness(t *testing.T) {
	// 1. typed nil map 不 panic。
	var nilMap map[string]interface{}
	if got := AdaptGTTAnalyticsResponse("/mini_analysis/rank_list", nilMap); got == nil {
		// typed nil 透传不 panic 即可。
	}

	// 2. 非 0 错误码原样返回，不注入任何规整字段。
	errResp := mustUnmarshalJSON(t, `{"code": 403, "msg": "无权限", "img": "https://a/kf.jpg"}`)
	res := AdaptGTTAnalyticsResponse("/mini/kf_info", errResp).(map[string]interface{})
	if _, exists := res["qr_code"]; exists {
		t.Fatalf("非 0 错误码响应不应被污染: %#v", res)
	}

	// 3. NaN / Inf 过滤。
	if _, ok := gttToFloat64(math.NaN()); ok {
		t.Fatalf("NaN 应被过滤")
	}
	if _, ok := gttToFloat64(math.Inf(1)); ok {
		t.Fatalf("+Inf 应被过滤")
	}
	if _, ok := gttToFloat64("NaN"); ok {
		t.Fatalf("字符串 NaN 应被过滤")
	}

	// 4. 合法 0 值不被覆盖。
	zeroMap := map[string]interface{}{"metric_value": float64(0), "increment": float64(999)}
	if val, ok := gttFirstFloat(zeroMap, "metric_value", "increment"); !ok || val != 0 {
		t.Fatalf("合法 0 值不应被后续候选值覆盖，实际: val=%v ok=%v", val, ok)
	}

	// 5. syncFieldPair 不拿空串覆写。
	pairMap := map[string]interface{}{"name": "歌单A", "playlist_name": "   "}
	syncFieldPair(pairMap, "playlist_name", "name")
	if pairMap["name"] != "歌单A" || pairMap["playlist_name"] != "歌单A" {
		t.Fatalf("空串不应覆写有效值: %#v", pairMap)
	}
}

func TestGTTAdapter_RankListAndTrafficDistribution(t *testing.T) {
	raw := mustUnmarshalJSON(t, `{
		"code": 0,
		"rank_list": {
			"飙升榜": [
				{
					"song_id": "101",
					"song_name": "星辰大海",
					"artist_names": ["黄霄雲", "合作歌手"],
					"data": {"total": 256000}
				}
			]
		},
		"traffic_distribution": {
			"新歌榜": {"top_list": 30},
			"飙升榜": {"top_list": 45}
		}
	}`)
	res := AdaptGTTAnalyticsResponse("/mini_analysis/rank_list", raw).(map[string]interface{})
	rankings, ok := res["rankings"].(map[string]interface{})
	if !ok {
		t.Fatalf("期望 rankings 为 map[榜名][]item，实际: %#v", res["rankings"])
	}
	items := rankings["飙升榜"].([]interface{})
	first := items[0].(map[string]interface{})
	if first["artists"] != "黄霄雲 / 合作歌手" || first["yesterday_play_count"] != "25.6万" {
		t.Fatalf("榜单歌曲规整字段不匹配: %#v", first)
	}
	if res["date"] == nil || res["date"] == "" {
		t.Fatalf("rank_list 应自动补齐默认 date 字段")
	}
	xAxis := res["traffic_x_axis"].([]string)
	trafficSeries := res["traffic_series"].([]map[string]interface{})
	if len(xAxis) != 6 || xAxis[0] != "榜单" || xAxis[1] != "搜索" || xAxis[5] != "其他" {
		t.Fatalf("traffic_x_axis 应为 6 维来源轴，实际: %#v", xAxis)
	}
	if len(trafficSeries) != 2 || trafficSeries[0]["name"] != "新歌榜" || trafficSeries[1]["name"] != "飙升榜" {
		t.Fatalf("traffic_series 应包含各榜序列，实际: %#v", trafficSeries)
	}
	s0 := trafficSeries[0]["data"].([]float64)
	s1 := trafficSeries[1]["data"].([]float64)
	if s0[0] != 30 || s1[0] != 45 {
		t.Fatalf("traffic_series 榜单维度数值异常: s0=%#v s1=%#v", s0, s1)
	}
}

func TestGTTAdapter_PlaylistTopIncrement(t *testing.T) {
	raw := mustUnmarshalJSON(t, `{
		"code": 0,
		"data": [
			{"id": 1, "name": "官方热歌", "create_user_name": "网易云音乐官方", "tags": ["流行", "华语"], "increment": 125000},
			{"id": 2, "name": "达人精选", "create_user_name": "独立乐迷", "tags": ["民谣"], "increment": 0}
		]
	}`)
	res := AdaptGTTAnalyticsResponse("/mini_analysis/playlist/top_increment", raw).(map[string]interface{})
	playlists := res["playlists"].([]interface{})
	first := playlists[0].(map[string]interface{})
	second := playlists[1].(map[string]interface{})

	if first["rank_type"] != "official" || first["createUserName"] != "平台歌单" || first["tagsText"] != "流行 / 华语" || first["metricFormatted"] != "12.5万" {
		t.Fatalf("官方歌单规整字段不匹配: %#v", first)
	}
	if second["rank_type"] != "unofficial" || second["metricFormatted"] != "0" {
		t.Fatalf("达人歌单应标注 unofficial 且保留 0 值，实际: %#v", second)
	}
}

func TestGTTAdapter_CustomPlaylistRanksData(t *testing.T) {
	raw := mustUnmarshalJSON(t, `{
		"code": 0,
		"data": {
			"rank": {
				"name": "华语潜力榜",
				"description": "每日更新",
				"expire_time": "2026-12-31"
			},
			"data_date": "2026-12-01",
			"page": 5,
			"page_size": 50,
			"total": 320,
			"has_more": true,
			"items": [
				{"rank": 201, "playlist_name": "深夜emo", "create_user_name": "小王", "tags": ["伤感", "华语"], "metric_value": 58000},
				{"rank": 250, "playlist_name": "夜晚治愈", "create_user_name": "小李", "tags": ["治愈"], "metric_value": 42000}
			]
		}
	}`)
	res := AdaptGTTAnalyticsResponse("/mini_analysis/u/custom_playlist_ranks/data", raw).(map[string]interface{})
	if res["rank_name"] != "华语潜力榜" || res["description"] != "每日更新" || res["expire_time"] != "2026-12-31" || res["date"] != "2026-12-01" {
		t.Fatalf("rank 元信息与 data_date 未提升至顶层: %#v", res)
	}
	data := res["data"].(map[string]interface{})
	if data["loaded_count"] != 2 || data["next_page"] != 6 || data["prev_page"] != 4 {
		t.Fatalf("期望 loaded_count=2 prev_page=4 next_page=6，实际: loaded=%v prev=%v next=%v", data["loaded_count"], data["prev_page"], data["next_page"])
	}
	if data["has_prev"] != true || data["show_pager"] != true || data["total_pages"] != 7 || data["range_text"] != "201-250" {
		t.Fatalf("分页元数据异常: has_prev=%v show_pager=%v total_pages=%v range_text=%v", data["has_prev"], data["show_pager"], data["total_pages"], data["range_text"])
	}
	row := data["items"].([]interface{})[0].(map[string]interface{})
	if row["name"] != "深夜emo" || row["createUserName"] != "小王" || row["tagsText"] != "伤感 / 华语" || row["metricFormatted"] != "5.8万" {
		t.Fatalf("自定义歌单行字段未规整: %#v", row)
	}
}

func TestGTTAdapter_ArtistShieldSubscriptionStatus(t *testing.T) {
	// 1. 按真实 2 个模板 ID 提取。
	sub := mustUnmarshalJSON(t, `{
		"code": 0,
		"data": {
			"auth_counts": {
				"EzjsLtsyQKZomO9QW-l0rRaTuAI8Wa4XLwrrB-3TTVE": 7,
				"k0-K86qgQD0zEm72EvI73cdydnadQbPCX5xFK8U6CTI": 0
			}
		}
	}`)
	AdaptGTTAnalyticsResponse("/mini_analysis/u/artist_shield/subscription_status", sub)
	subData := sub["data"].(map[string]interface{})
	if subData["daily_report_auth_count"] != 7 || subData["alert_auth_count"] != 0 {
		t.Fatalf("真实模板 ID 订阅次数提取失败: %#v", subData)
	}

	// 2. 按 template_ids 动态提取。
	sub2 := mustUnmarshalJSON(t, `{
		"code": 0,
		"data": {
			"template_ids": {"daily_report": "custom_daily", "alert": "custom_alert"},
			"auth_counts": {"custom_daily": 4, "custom_alert": 2}
		}
	}`)
	AdaptGTTAnalyticsResponse("/mini_analysis/u/artist_shield/subscription_status", sub2)
	subData2 := sub2["data"].(map[string]interface{})
	if subData2["daily_report_auth_count"] != 4 || subData2["alert_auth_count"] != 2 {
		t.Fatalf("template_ids 订阅次数提取失败: %#v", subData2)
	}
}

func TestGTTAdapter_KFAndUploadAndAnalyzeSongAndSongDetail(t *testing.T) {
	// 1. /mini/kf_info
	kf := mustUnmarshalJSON(t, `{"code": 0, "data": {"img": "https://cdn/qr.jpg", "wx": "gtt_kf_01"}}`)
	AdaptGTTAnalyticsResponse("/mini/kf_info", kf)
	if kf["qr_code"] != "https://cdn/qr.jpg" || kf["wechat_id"] != "gtt_kf_01" {
		t.Fatalf("kf_info 映射失败: %#v", kf)
	}

	// 2. /mini/u/music/upload/session
	up := mustUnmarshalJSON(t, `{"code": 0, "data": {"upload_id": "up_9", "upload_web_url": "https://gtt.example/upload/token123"}}`)
	AdaptGTTAnalyticsResponse("/mini/u/music/upload/session", up)
	upData := up["data"].(map[string]interface{})
	if upData["upload_url"] != "https://gtt.example/upload/token123" || upData["upload_web_url"] != "https://gtt.example/upload/token123" || upData["session_id"] != "up_9" {
		t.Fatalf("upload/session 映射失败: %#v", upData)
	}

	// 3. /mini_analysis/u/analyze_song
	as := mustUnmarshalJSON(t, `{
		"code": 0,
		"song_id": "3368801497",
		"song_name": "晴天",
		"artist_names": ["周杰伦"],
		"data": {"total": 200000}
	}`)
	AdaptGTTAnalyticsResponse("/mini_analysis/u/analyze_song", as)
	if as["yesterday_play"] != float64(200000) || as["total_play"] != float64(200000) || as["artist_name"] != "周杰伦" {
		t.Fatalf("analyze_song 适配失败: %#v", as)
	}
	if songs, ok := as["songs"].([]interface{}); !ok || len(songs) != 1 {
		t.Fatalf("analyze_song 应补 songs 数组: %#v", as["songs"])
	}

	// 4. /mini_analysis/u/song_detail
	sd := mustUnmarshalJSON(t, `{
		"code": 0,
		"artist_names": ["周杰伦", "方文山"],
		"data": [
			{"date": "2026-11-30", "total": 1000},
			{"date": "2026-12-01", "total": 1500}
		]
	}`)
	AdaptGTTAnalyticsResponse("/mini_analysis/u/song_detail", sd)
	dates := sd["dates"].([]string)
	series := sd["series"].([]map[string]interface{})
	if len(dates) != 2 || dates[1] != "2026-12-01" || sd["yesterday_play"] != float64(1500) || sd["artist_name"] != "周杰伦 / 方文山" || len(series) != 1 {
		t.Fatalf("song_detail 适配失败: %#v", sd)
	}
}

func TestGTTAdapter_PlaylistDetailAndAdvancedAndArtistUser(t *testing.T) {
	// 1. /mini_analysis/u/playlist/detail_analyze
	pda := mustUnmarshalJSON(t, `{
		"code": 0,
		"data": {
			"real_info": {"name": "华语精选", "creator_name": "云音乐官方", "play_count": 520000, "tracks": [{"id": 1}]},
			"snapshot": {"play_count": 500000},
			"incr": {"increment": 20000}
		}
	}`)
	AdaptGTTAnalyticsResponse("/mini_analysis/u/playlist/detail_analyze", pda)
	if pda["name"] != "华语精选" || pda["creator_name"] != "云音乐官方" || pda["play_count"] != float64(520000) || pda["increment"] != float64(20000) || len(pda["tracks"].([]interface{})) != 1 {
		t.Fatalf("playlist/detail_analyze 展平失败: %#v", pda)
	}

	// 2. /mini_analysis/u/playlist/analyze_advanced 顶层数组
	advSlice := mustUnmarshalSliceJSON(t, `[
		{"date": "2026-11-30", "play_count": 10000, "increment": 500},
		{"date": "2026-12-01", "play_count": 10800, "increment": 800}
	]`)
	advRes := AdaptGTTAnalyticsResponse("/mini_analysis/u/playlist/analyze_advanced", advSlice).(map[string]interface{})
	if len(advRes["snapshots"].([]interface{})) != 2 || len(advRes["items"].([]interface{})) != 2 || len(advRes["dates"].([]string)) != 2 || len(advRes["series"].([]map[string]interface{})) != 4 || len(advRes["incr_series"].([]map[string]interface{})) != 4 {
		t.Fatalf("playlist/analyze_advanced 顶层数组包装失败: %#v", advRes)
	}

	// 3. /mini_analysis/u/artist/songs_data
	artistSongs := mustUnmarshalJSON(t, `{
		"code": 0,
		"data": {
			"artist": {"name": "周杰伦"},
			"songs_data": [{"id": 1}, {"id": 2}]
		}
	}`)
	AdaptGTTAnalyticsResponse("/mini_analysis/u/artist/songs_data", artistSongs)
	if artistSongs["artist_name"] != "周杰伦" || artistSongs["total_songs"] != 2 || len(artistSongs["songs"].([]interface{})) != 2 {
		t.Fatalf("artist/songs_data 适配失败: %#v", artistSongs)
	}

	// 4. /mini_analysis/u/user/playlists_data
	userPL := mustUnmarshalJSON(t, `{
		"code": 0,
		"data": {
			"user": {"nickname": "歌单达人"},
			"playlists_data": [{"id": 11}]
		}
	}`)
	AdaptGTTAnalyticsResponse("/mini_analysis/u/user/playlists_data", userPL)
	if userPL["user_name"] != "歌单达人" || userPL["total_playlists"] != 1 || len(userPL["playlists"].([]interface{})) != 1 {
		t.Fatalf("user/playlists_data 适配失败: %#v", userPL)
	}
}

func TestGTTAdapter_NewEndpoints(t *testing.T) {
	// 1. /mini_analysis/u/favorite/list
	fav := mustUnmarshalJSON(t, `{"code": 0, "data": [{"id": "f1"}]}`)
	AdaptGTTAnalyticsResponse("/mini_analysis/u/favorite/list", fav)
	for _, k := range []string{"items", "songs", "playlists", "artists", "user_playlists"} {
		if len(fav[k].([]interface{})) != 1 {
			t.Fatalf("favorite/list 缺少 %s: %#v", k, fav)
		}
	}

	// 2. /mini_analysis/u/daily_report/data
	dr := mustUnmarshalJSON(t, `{
		"code": 0,
		"data": {
			"summary": {"total_play": 88000},
			"list": [{"date": "2026-12-01", "total": 88000}]
		}
	}`)
	AdaptGTTAnalyticsResponse("/mini_analysis/u/daily_report/data", dr)
	drData := dr["data"].(map[string]interface{})
	if drData["total_play"] != float64(88000) || len(dr["rows"].([]interface{})) != 1 || len(dr["dates"].([]string)) != 1 || len(dr["series"].([]map[string]interface{})) != 1 {
		t.Fatalf("daily_report/data 适配失败: %#v", dr)
	}

	// 3. /mini/promotion/config
	promo := mustUnmarshalJSON(t, `{"code": 0, "data": {"tabs": [{"key": "hot", "title": "热门"}]}}`)
	AdaptGTTAnalyticsResponse("/mini/promotion/config", promo)
	if len(promo["tabs"].([]interface{})) != 1 {
		t.Fatalf("promotion/config 未解包 tabs: %#v", promo)
	}

	// 4. /mini_analysis/u/song_trace_report/detail
	trace := mustUnmarshalJSON(t, `{
		"code": 0,
		"data": {
			"id": "tr_1",
			"song_info": {"song_name": "稻香"},
			"playlist_sources": [{"playlist_id": "p1"}]
		}
	}`)
	AdaptGTTAnalyticsResponse("/mini_analysis/u/song_trace_report/detail", trace)
	if trace["song_name"] != "稻香" || len(trace["records"].([]interface{})) != 1 {
		t.Fatalf("song_trace_report/detail 适配失败: %#v", trace)
	}

	// 5. /mini_analysis/u/playlist_export/status & /detail
	expStatus := mustUnmarshalJSON(t, `{"code": 0, "data": {"reports": [{"report_id": "rep_99"}]}}`)
	AdaptGTTAnalyticsResponse("/mini_analysis/u/playlist_export/status", expStatus)
	if len(expStatus["tasks"].([]interface{})) != 1 || expStatus["latest_report_id"] != "rep_99" {
		t.Fatalf("playlist_export/status 适配失败: %#v", expStatus)
	}
	expDetail := mustUnmarshalJSON(t, `{"code": 0, "data": {"id": "e_1", "file_url": "https://dl/1.xlsx", "reports": [{"id": "rep_100"}]}}`)
	AdaptGTTAnalyticsResponse("/mini_analysis/u/playlist_export/detail", expDetail)
	expData := expDetail["data"].(map[string]interface{})
	if expData["export_id"] != "e_1" || expData["download_url"] != "https://dl/1.xlsx" || expDetail["latest_report_id"] != "rep_100" {
		t.Fatalf("playlist_export/detail 适配失败: %#v", expDetail)
	}

	// 6. /mini_analysis/u/artist_shield/artist_report
	ar := mustUnmarshalJSON(t, `{"code": 0, "data": {"name": "周杰伦", "enabled": true, "songs": [{"song_id": "s1"}]}}`)
	AdaptGTTAnalyticsResponse("/mini_analysis/u/artist_shield/artist_report", ar)
	arData := ar["data"].(map[string]interface{})
	if arData["artist_name"] != "周杰伦" || arData["is_monitored"] != true || len(ar["items"].([]interface{})) != 1 {
		t.Fatalf("artist_shield/artist_report 适配失败: %#v", ar)
	}

	// 7. /mini/u/music/work/rights
	rights := mustUnmarshalJSON(t, `{"code": 0, "data": [{"work_id": "w1"}]}`)
	AdaptGTTAnalyticsResponse("/mini/u/music/work/rights", rights)
	if len(rights["items"].([]interface{})) != 1 {
		t.Fatalf("music/work/rights 适配失败: %#v", rights)
	}
}

func TestGTTAdapter_RealGTTBKModels(t *testing.T) {
	// 1. /mini/u/music/works/list -> works + total
	worksList := mustUnmarshalJSON(t, `{"code": 0, "data": [{"work_id": "w1", "title": "作品A"}, {"work_id": "w2", "title": "作品B"}]}`)
	AdaptGTTAnalyticsResponse("/mini/u/music/works/list", worksList)
	if len(worksList["works"].([]interface{})) != 2 || worksList["total"] != 2 {
		t.Fatalf("music/works/list 适配失败: %#v", worksList)
	}

	// 2. joinStringSlice 兼容 []map[string]interface{}（ArtistNames: [{id, name}]）
	directSlice := []map[string]interface{}{{"id": 1, "name": "周杰伦"}, {"id": 2, "name": "方文山"}}
	if got := joinStringSlice(directSlice); got != "周杰伦 / 方文山" {
		t.Fatalf("joinStringSlice([]map) 失败: %q", got)
	}
	rankObj := mustUnmarshalJSON(t, `{
		"code": 0,
		"rank_list": {
			"热歌榜": [{
				"song_id": "s1",
				"song_name": "晴天",
				"artist_names": [{"id": 6452, "name": "周杰伦"}, {"id": 1001, "name": "嘉宾"}],
				"data": {"total": 88800}
			}]
		},
		"traffic_distribution": {
			"热歌榜": {"top_list": 42, "search": 18, "algorithm": 20, "auto": 5, "playlist": 10, "other": 5}
		}
	}`)
	AdaptGTTAnalyticsResponse("/mini_analysis/rank_list", rankObj)
	hotItems := rankObj["rankings"].(map[string]interface{})["热歌榜"].([]interface{})
	if hotItems[0].(map[string]interface{})["artists"] != "周杰伦 / 嘉宾" {
		t.Fatalf("rank_list ArtistNames 对象数组适配失败: %#v", hotItems[0])
	}
	ts := rankObj["traffic_series"].([]map[string]interface{})
	if len(ts) != 1 || ts[0]["data"].([]float64)[1] != 18 || ts[0]["data"].([]float64)[4] != 10 {
		t.Fatalf("rank_list traffic_series 适配失败: %#v", ts)
	}

	// 3. /mini_analysis/u/song_detail 识别真实日期键 "dt" 并按正序重排后再取末尾为 yesterday_play
	songDetail := mustUnmarshalJSON(t, `{
		"code": 0,
		"artist_names": [{"id": 1, "name": "林俊杰"}],
		"data": [
			{"dt": "2026-11-30", "total": 52000},
			{"dt": "2026-11-28", "total": 31000},
			{"dt": "2026-11-29", "total": 41000}
		]
	}`)
	AdaptGTTAnalyticsResponse("/mini_analysis/u/song_detail", songDetail)
	dates := songDetail["dates"].([]string)
	if len(dates) != 3 || dates[0] != "2026-11-28" || dates[2] != "2026-11-30" {
		t.Fatalf("song_detail 应按 dt 正序重排，实际: %#v", dates)
	}
	if songDetail["yesterday_play"] != float64(52000) || songDetail["artist_name"] != "林俊杰" {
		t.Fatalf("song_detail yesterday_play 或 artist_name 异常: %#v", songDetail)
	}

	// 4. /mini_analysis/u/playlist/detail_analyze 识别 play_list_name / track_items / subscribed_count / track_count / incr.play_count
	plDetail := mustUnmarshalJSON(t, `{
		"code": 0,
		"data": {
			"real_info": {
				"play_list_name": "深夜疗愈歌单",
				"create_user_name": "云音乐官方",
				"play_count": 960000,
				"subscribed_count": 12500,
				"track_count": 48,
				"track_items": [{"song_id": "t1"}, {"song_id": "t2"}]
			},
			"incr": {"play_count": 8300}
		}
	}`)
	AdaptGTTAnalyticsResponse("/mini_analysis/u/playlist/detail_analyze", plDetail)
	if plDetail["name"] != "深夜疗愈歌单" || plDetail["subscribed_count"] != float64(12500) || plDetail["track_count"] != float64(48) || plDetail["increment"] != float64(8300) || len(plDetail["tracks"].([]interface{})) != 2 {
		t.Fatalf("playlist/detail_analyze 真实字段适配失败: %#v", plDetail)
	}

	// 5. /mini_analysis/u/daily_report/data 展平 summary + 合并 songs/playlists/artists/user_playlists
	daily := mustUnmarshalJSON(t, `{
		"code": 0,
		"data": {
			"summary": {
				"total_favorites": 12,
				"total_yesterday_play": 180000,
				"song_total_play": 150000,
				"playlist_total_increment": 32000
			},
			"songs": [{"song_name": "歌A", "yesterday_play": 90000}],
			"playlists": [{"play_list_name": "单B", "increment": 32000}],
			"artists": [{"artist_name": "歌手C", "yesterday_play_count": 60000}],
			"user_playlists": [{"nickname": "达人D", "total_increment": 12000}]
		}
	}`)
	AdaptGTTAnalyticsResponse("/mini_analysis/u/daily_report/data", daily)
	if daily["total_favorites"] != float64(12) || daily["total_yesterday_play"] != float64(180000) || daily["song_total_play"] != float64(150000) || daily["total_increment"] != float64(32000) {
		t.Fatalf("daily_report summary 展平失败: %#v", daily)
	}
	if len(daily["rows"].([]interface{})) != 4 || len(daily["dates"].([]string)) != 4 {
		t.Fatalf("daily_report 合并 rows/dates 失败: rows=%#v dates=%#v", daily["rows"], daily["dates"])
	}

	// 6. /mini_analysis/u/artist/songs_data & /user/playlists_data
	artistSongs := mustUnmarshalJSON(t, `{
		"code": 0,
		"data": {
			"artist_name": "毛不易",
			"song_count": 35,
			"yesterday_play": 420000,
			"trend": [{"dt": "2026-11-29", "total": 400000}, {"dt": "2026-11-30", "total": 420000}],
			"songs": [{"song_id": "a1", "yesterday_play": 100000}]
		}
	}`)
	AdaptGTTAnalyticsResponse("/mini_analysis/u/artist/songs_data", artistSongs)
	if artistSongs["song_count"] != 35 || artistSongs["yesterday_play_count"] != float64(420000) || len(artistSongs["dates"].([]string)) != 2 || len(artistSongs["trend"].([]interface{})) != 2 {
		t.Fatalf("artist/songs_data 适配失败: %#v", artistSongs)
	}

	userPlaylists := mustUnmarshalJSON(t, `{
		"code": 0,
		"data": {
			"nickname": "精选歌单君",
			"playlist_count": 18,
			"total_increment": 65000,
			"playlists_data": [{"id": "p1", "increment": 65000}]
		}
	}`)
	AdaptGTTAnalyticsResponse("/mini_analysis/u/user/playlists_data", userPlaylists)
	if userPlaylists["nickname"] != "精选歌单君" || userPlaylists["user_name"] != "精选歌单君" || userPlaylists["playlist_count"] != 18 || userPlaylists["total_increment"] != float64(65000) {
		t.Fatalf("user/playlists_data 适配失败: %#v", userPlaylists)
	}
}

// TestGTTAdapterFinalContractClosure 验证 P1-4 最后 6 处契约收口适配。
func TestGTTAdapterFinalContractClosure(t *testing.T) {
	// 1. rank_list 识别 "alg" 键并生成 traffic_series_by_board[榜名] = [{"name":"流量分布","data":[...]}]
	rankResp := mustUnmarshalJSON(t, `{
		"code": 0,
		"data": {
			"traffic_distribution": {
				"飙升榜": {"top_list": 10, "search": 20, "alg": 35, "auto": 5, "playlist": 25, "other": 5}
			}
		}
	}`)
	AdaptGTTAnalyticsResponse("/mini_analysis/rank_list", rankResp)
	byBoard, ok := rankResp["traffic_series_by_board"].(map[string]interface{})
	if !ok {
		t.Fatalf("缺少 traffic_series_by_board: %#v", rankResp)
	}
	soarSeries, ok := byBoard["飙升榜"].([]map[string]interface{})
	if !ok || len(soarSeries) != 1 || soarSeries[0]["name"] != "流量来源" {
		t.Fatalf("traffic_series_by_board[飙升榜] 格式不符: %#v", byBoard["飙升榜"])
	}
	if xAxis, okX := rankResp["traffic_x_axis"].([]string); !okX || len(xAxis) != 6 || xAxis[3] != "主动" {
		t.Fatalf("traffic_x_axis 第4项应为“主动”，实际: %#v", rankResp["traffic_x_axis"])
	}
	soarData := soarSeries[0]["data"].([]float64)
	if len(soarData) != 6 || soarData[2] != 35 {
		t.Fatalf("alg 键未正确映射至索引 2（算法），实际: %#v", soarData)
	}

	// 2. artist/songs_data 适配 aggregated_data / total_play / ars
	artistResp := mustUnmarshalJSON(t, `{
		"code": 0,
		"data": {
			"ars": ["林深", "陆远"],
			"aggregated_data": {"total_play": 88000, "song_count": 12},
			"songs": [{"song_id": "s1", "total_play": 12000, "ars": ["林深"]}]
		}
	}`)
	AdaptGTTAnalyticsResponse("/mini_analysis/u/artist/songs_data", artistResp)
	if artistResp["artist_name"] != "林深 / 陆远" || artistResp["total_play"] != float64(88000) || artistResp["yesterday_play"] != float64(88000) || artistResp["song_count"] != 12 {
		t.Fatalf("artist/songs_data 适配失败: %#v", artistResp)
	}

	// 3. user/playlists_data 适配 total_play_incr / avg_daily_play_incr / cover_img_url
	userPlResp := mustUnmarshalJSON(t, `{
		"code": 0,
		"data": {
			"nickname": "歌单达人",
			"total_play_incr": 54000,
			"avg_daily_play_incr": 7714,
			"playlists": [{"id": "p1", "cover_img_url": "https://img.example.com/1.jpg", "total_play_incr": 54000}]
		}
	}`)
	AdaptGTTAnalyticsResponse("/mini_analysis/u/user/playlists_data", userPlResp)
	if userPlResp["total_increment"] != float64(54000) || userPlResp["avg_daily_play_incr"] != float64(7714) {
		t.Fatalf("user/playlists_data 顶层适配失败: %#v", userPlResp)
	}
	pl0 := userPlResp["playlists"].([]interface{})[0].(map[string]interface{})
	if pl0["cover_url"] != "https://img.example.com/1.jpg" || pl0["increment"] != float64(54000) {
		t.Fatalf("user/playlists_data 单项适配失败: %#v", pl0)
	}

	// 4. daily_report/data 适配 summary.total_yesterday_play 与 4 分类明细字段
	dailyResp := mustUnmarshalJSON(t, `{
		"code": 0,
		"data": {
			"summary": {"total_yesterday_play": 99000, "playlist_total_increment": 12000},
			"songs": [{"song_name": "星河", "yesterday_play": 50000}],
			"playlists": [{"playlist_name": "热歌榜", "total_play_incr": 12000}],
			"artists": [{"artist_name": "林深", "yesterday_play": 49000}],
			"user_playlists": [{"nickname": "达人A", "increment": 3000}]
		}
	}`)
	AdaptGTTAnalyticsResponse("/mini_analysis/u/daily_report/data", dailyResp)
	if dailyResp["total_yesterday_play"] != float64(99000) || dailyResp["yesterday_play"] != float64(99000) {
		t.Fatalf("daily_report/data summary 适配失败: %#v", dailyResp)
	}
	if len(dailyResp["songs"].([]interface{})) != 1 || len(dailyResp["user_playlists"].([]interface{})) != 1 {
		t.Fatalf("daily_report/data 4 分类明细未提升至顶层: %#v", dailyResp)
	}

	// 5. artist_shield / artist_shield_artist 适配 song_count / is_abnormal / daily_play / hourly_play / abnormal_score
	shieldResp := mustUnmarshalJSON(t, `{
		"code": 0,
		"data": {
			"artist_name": "林深",
			"is_abnormal": true,
			"daily_play": 120000,
			"hourly_play": 8500,
			"abnormal_score": 92.5,
			"songs": [{"song_id": "s1", "daily_play": 60000, "is_abnormal": true}]
		}
	}`)
	AdaptGTTAnalyticsResponse("/mini_analysis/u/artist_shield/artist_report", shieldResp)
	if shieldResp["song_count"] != 1 || shieldResp["is_abnormal"] != true || shieldResp["daily_play"] != float64(120000) || shieldResp["hourly_play"] != float64(8500) || shieldResp["abnormal_score"] != float64(92.5) {
		t.Fatalf("artist_shield 适配失败: %#v", shieldResp)
	}
}

// TestGTTMultiArtistAndFavoriteNavigationAdaptation 验证数字型歌手 ID、多歌手芯片数组、收藏与歌单跳转 ID 的完整适配。
func TestGTTMultiArtistAndFavoriteNavigationAdaptation(t *testing.T) {
	// 1. analyze_song：多歌手数字型 models.Ar.ID 正确转为字符串并输出 artist_items
	songResp := mustUnmarshalJSON(t, `{
		"song_id": "18888",
		"song_name": "合作单曲",
		"artist_names": [
			{"id": 6452, "name": "周杰伦"},
			{"id": 3684, "name": "林俊杰"}
		],
		"data": {"dt": "2026-12-04", "total": 123456}
	}`)
	AdaptGTTAnalyticsResponse("/mini_analysis/u/analyze_song", songResp)
	if songResp["primary_artist_id"] != "6452" {
		t.Fatalf("analyze_song 数字型 primary_artist_id 提取失败，实际: %#v", songResp["primary_artist_id"])
	}
	items, ok := songResp["artist_items"].([]interface{})
	if !ok || len(items) != 2 {
		t.Fatalf("analyze_song artist_items 期望 2 位歌手，实际: %#v", songResp["artist_items"])
	}
	art1 := items[1].(map[string]interface{})
	if art1["id"] != "3684" || art1["name"] != "林俊杰" || art1["has_id"] != true {
		t.Fatalf("analyze_song 第 2 位歌手规整异常: %#v", art1)
	}

	// 2. song_detail：多歌手数字 ID 同步输出 artist_items 与 primary_artist_id
	detailResp := mustUnmarshalJSON(t, `{
		"song_id": "18888",
		"song_name": "合作单曲",
		"artist_names": [
			{"id": 6452, "name": "周杰伦"},
			{"id": 3684, "name": "林俊杰"}
		],
		"data": [{"dt": "2026-12-04", "total": 10000, "total_eff": 8000}]
	}`)
	AdaptGTTAnalyticsResponse("/mini_analysis/u/song_detail", detailResp)
	if detailResp["primary_artist_id"] != "6452" {
		t.Fatalf("song_detail 数字型 primary_artist_id 提取失败: %#v", detailResp["primary_artist_id"])
	}
	detailArts, ok := detailResp["artist_items"].([]interface{})
	if !ok || len(detailArts) != 2 {
		t.Fatalf("song_detail artist_items 期望 2 位歌手，实际: %#v", detailResp["artist_items"])
	}

	// 3. favorite/list：歌手与用户歌单均保证具备 artist_id / user_id（兜底 target_id）
	favArtistResp := mustUnmarshalJSON(t, `{
		"code": 0,
		"items": [{"target_id": "6452", "type": "artist", "artist_name": "周杰伦", "yesterday_increment": 52000}]
	}`)
	AdaptGTTAnalyticsResponse("/mini_analysis/u/favorite/list", favArtistResp)
	favArt0 := favArtistResp["artists"].([]interface{})[0].(map[string]interface{})
	if favArt0["artist_id"] != "6452" || favArt0["incrementFormatted"] != "5.2万" {
		t.Fatalf("favorite/list 歌手收藏适配失败: %#v", favArt0)
	}

	favUserResp := mustUnmarshalJSON(t, `{
		"code": 0,
		"items": [{"target_id": "998877", "type": "user_playlist", "user_name": "热门达人", "yesterday_playlist_increment": 8800}]
	}`)
	AdaptGTTAnalyticsResponse("/mini_analysis/u/favorite/list", favUserResp)
	favUser0 := favUserResp["user_playlists"].([]interface{})[0].(map[string]interface{})
	if favUser0["user_id"] != "998877" || favUser0["nickname"] != "热门达人" {
		t.Fatalf("favorite/list 用户歌单收藏适配失败: %#v", favUser0)
	}

	// 4. playlist/detail_analyze 与 playlist/analyze_advanced 数字型 create_user_id 兼容
	plDetail := mustUnmarshalJSON(t, `{
		"code": 0,
		"data": {
			"real_info": {"name": "热歌榜", "create_user_id": 12345678, "create_user_name": "达人甲", "track_items": [{"id": 999001, "name": "测试曲"}]}
		}
	}`)
	AdaptGTTAnalyticsResponse("/mini_analysis/u/playlist/detail_analyze", plDetail)
	if plDetail["create_user_id"] != "12345678" {
		t.Fatalf("playlist/detail_analyze 数字 create_user_id 提取失败: %#v", plDetail["create_user_id"])
	}
	tracks := plDetail["tracks"].([]interface{})
	if tracks[0].(map[string]interface{})["song_id"] != "999001" {
		t.Fatalf("playlist/detail_analyze 数字 song_id 提取失败: %#v", tracks[0])
	}

	advRaw := []interface{}{
		map[string]interface{}{
			"date":             "2026-12-04",
			"play_list_name":   "高级歌单",
			"create_user_id":   float64(87654321),
			"create_user_name": "达人乙",
			"play_count":       float64(10000),
			"track_items":      []interface{}{map[string]interface{}{"id": float64(556677), "name": "热门曲"}},
		},
	}
	advRes := AdaptGTTAnalyticsResponse("/mini_analysis/u/playlist/analyze_advanced", advRaw).(map[string]interface{})
	if advRes["create_user_id"] != "87654321" {
		t.Fatalf("playlist/analyze_advanced 数字 create_user_id 提取失败: %#v", advRes["create_user_id"])
	}
	day0 := advRes["daily_track_changes"].([]interface{})[0].(map[string]interface{})
	day0Tracks := day0["tracks"].([]interface{})
	if len(day0Tracks) != 1 || day0Tracks[0].(map[string]interface{})["song_id"] != "556677" {
		t.Fatalf("playlist/analyze_advanced 数字 track.id 丢失: %#v", day0Tracks)
	}

	// 5. song_trace_report/detail 提取 song_id 与多歌手 artist_items
	traceDetail := mustUnmarshalJSON(t, `{
		"code": 0,
		"data": {
			"report_id": "rep_1",
			"song_info": {
				"song_id": 778899,
				"song_name": "爆款单曲",
				"ars": [{"id": 111, "name": "歌手A"}, {"id": 222, "name": "歌手B"}]
			}
		}
	}`)
	AdaptGTTAnalyticsResponse("/mini_analysis/u/song_trace_report/detail", traceDetail)
	if traceDetail["song_id"] != "778899" || traceDetail["primary_artist_id"] != "111" {
		t.Fatalf("song_trace_report/detail song_id/primary_artist_id 适配失败: %#v", traceDetail)
	}
	if arts, okA := traceDetail["artist_items"].([]interface{}); !okA || len(arts) != 2 {
		t.Fatalf("song_trace_report/detail artist_items 期望 2 位歌手，实际: %#v", traceDetail["artist_items"])
	}
}

// TestGTTProcessingStateAndMetricFormatting 验证后台采集中状态识别与全站播放量万/亿格式化。
func TestGTTProcessingStateAndMetricFormatting(t *testing.T) {
	// 1. 歌手作品列表播放量按万/亿格式化（4705687 -> 470.6万，14589 -> 1.5万，2014 -> 2014）
	artistResp := mustUnmarshalJSON(t, `{
		"artist_id": "6452",
		"artist_name": "测试歌手",
		"songs": [
			{"song_id": "1", "song_name": "譬如我", "total_play": 4705687},
			{"song_id": "2", "song_name": "伴奏", "total_play": 14589},
			{"song_id": "3", "song_name": "小众", "total_play": 2014}
		]
	}`)
	AdaptGTTAnalyticsResponse("/mini_analysis/u/artist/songs_data", artistResp)
	if artistResp["has_data"] != true || artistResp["is_processing"] != false {
		t.Fatalf("artist/songs_data 就绪状态标记异常: %#v", artistResp)
	}
	songs := artistResp["songs"].([]interface{})
	if songs[0].(map[string]interface{})["total_format"] != "470.6万" ||
		songs[1].(map[string]interface{})["total_format"] != "1.5万" ||
		songs[2].(map[string]interface{})["total_format"] != "2014" {
		t.Fatalf("artist/songs_data 作品播放量格式化异常: %#v", songs)
	}

	// 2. 歌手与用户歌单后台获取中（is_processing=true）保持清晰 processing 态，不输出 has_data=true
	procArtist := mustUnmarshalJSON(t, `{"code": 0, "status": "processing", "is_processing": true, "artist_id": "6452"}`)
	AdaptGTTAnalyticsResponse("/mini_analysis/u/artist/songs_data", procArtist)
	if procArtist["is_processing"] != true || procArtist["has_data"] != false {
		t.Fatalf("artist/songs_data processing 态适配失败: %#v", procArtist)
	}

	procUser := mustUnmarshalJSON(t, `{"code": 0, "status": "processing", "is_processing": true, "user_id": "9988"}`)
	AdaptGTTAnalyticsResponse("/mini_analysis/u/user/playlists_data", procUser)
	if procUser["is_processing"] != true || procUser["has_data"] != false {
		t.Fatalf("user/playlists_data processing 态适配失败: %#v", procUser)
	}

	// 3. 用户歌单增量格式化
	userPl := mustUnmarshalJSON(t, `{
		"user_id": "9988",
		"user_name": "达人",
		"playlists": [{"playlist_id": "p1", "name": "热歌", "total_play_incr": 4705687}]
	}`)
	AdaptGTTAnalyticsResponse("/mini_analysis/u/user/playlists_data", userPl)
	pl0 := userPl["playlists"].([]interface{})[0].(map[string]interface{})
	if pl0["metricFormatted"] != "470.6万" || userPl["has_data"] != true {
		t.Fatalf("user/playlists_data 歌单增量格式化失败: %#v", pl0)
	}

	// 4. 收藏日报汇总与歌手盾指标格式化
	dr := mustUnmarshalJSON(t, `{"summary": {"total_yesterday_play": 4705687, "song_total_play": 250000, "playlist_total_increment": 120000}}`)
	AdaptGTTAnalyticsResponse("/mini_analysis/u/daily_report/data", dr)
	if dr["total_yesterday_play_formatted"] != "470.6万" || dr["song_total_play_formatted"] != "25.0万" {
		t.Fatalf("daily_report/data 汇总格式化失败: %#v", dr)
	}
	sh := mustUnmarshalJSON(t, `{"today_total_play": 4705687, "last_hour_play": 18500, "songs": [{"song_id": "1", "daily_play": 4705687, "hourly_play": 12345}]}`)
	AdaptGTTAnalyticsResponse("/mini_analysis/u/artist_shield/summary_report", sh)
	AdaptGTTAnalyticsResponse("/mini_analysis/u/artist_shield/artist_report", sh)
	if sh["today_total_play_formatted"] != "470.6万" || sh["last_hour_play_formatted"] != "1.9万" {
		t.Fatalf("artist_shield 概览格式化失败: %#v", sh)
	}
	shSong0 := sh["items"].([]interface{})[0].(map[string]interface{})
	if shSong0["today_play_formatted"] != "470.6万" || shSong0["last_hour_play_formatted"] != "1.2万" {
		t.Fatalf("artist_shield_artist 曲目表格式化失败: %#v", shSong0)
	}
}
