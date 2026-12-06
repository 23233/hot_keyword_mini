// Package services gtt_cutover_router.go
package services

import (
	"context"
	"fmt"
	"hot_keyword/models"
	"log"
	"net/http"
	"regexp"
	"strings"
	"time"
)

var (
	// gttPureDigitsPattern 匹配合法的网易云纯数字 ID（1~24 位）。
	gttPureDigitsPattern = regexp.MustCompile(`^\d{1,24}$`)
	// gttNetEaseQueryIDPattern 从常规网易云分享 URL/文本中本地提取 id=<数字>。
	gttNetEaseQueryIDPattern = regexp.MustCompile(`(?i)(?:[?&#/]id=)(\d{1,24})`)
	// gttSafePathSegmentPattern 严格限制 Path 段只允许安全标识符字符（UUID / 数字 / 短横线 / 下划线），阻断路径注入。
	gttSafePathSegmentPattern = regexp.MustCompile(`^[a-zA-Z0-9._-]{1,128}$`)
)

// sanitizeGTTPathSegment 校验并清理拼入 /internal/v1/* 路径段的标识符，防止包含 /、..、? 或空白字符。
func sanitizeGTTPathSegment(raw, label string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", domainError("INVALID_ARGUMENT", label+"不能为空")
	}
	if strings.Contains(s, "..") || !gttSafePathSegmentPattern.MatchString(s) {
		return "", domainError("INVALID_ARGUMENT", label+"格式非法")
	}
	return s, nil
}

// resolveGTTNetEaseNumericID 将用户输入的纯数字 ID、网易云主页/分享链接或 163cn.tv 短链统一规范化为纯数字 ID，
// 避免原始 URL/分享文本直接拼入 /internal/v1/* Path 触发 ValidateUpstreamPath 拦截。
func resolveGTTNetEaseNumericID(ctx context.Context, client *GTTInternalClient, raw, label string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", domainError("INVALID_ARGUMENT", label+"不能为空")
	}
	if gttPureDigitsPattern.MatchString(s) {
		return s, nil
	}
	// 非短链场景优先零 RTT 本地提取 id=<digits>
	if !strings.Contains(strings.ToLower(s), "163cn.tv") {
		if m := gttNetEaseQueryIDPattern.FindStringSubmatch(s); len(m) == 2 && gttPureDigitsPattern.MatchString(m[1]) {
			return m[1], nil
		}
	}
	if client != nil {
		resp, err := client.DoJSON(ctx, http.MethodPost, "/internal/v1/utils/resolve-id", map[string]interface{}{
			"input":     s,
			"short_url": s,
		}, nil)
		if err == nil && resp != nil {
			if obj, ok := resp.Data.(map[string]interface{}); ok && obj != nil {
				if resolved := gttString(obj, "id"); gttPureDigitsPattern.MatchString(resolved) {
					return resolved, nil
				}
			}
		} else if err != nil {
			return "", err
		}
	}
	return "", domainError("INVALID_ARGUMENT", "无法从输入中提取有效的"+label)
}

// ResolveGTTCutoverBatch 根据上游旧路径返回其归属的灰度切流批次（batch1 ~ batch6）；
// 音乐平台域（/mini/music/*、/mini/u/music/*、/mini/u/info）返回空字符串，本轮保持走旧通道。
func ResolveGTTCutoverBatch(rawPath string) string {
	p := strings.TrimRight(strings.TrimSpace(rawPath), "/")
	switch p {
	// Batch 1：静态运营配置 + 公开只读
	case "/mini/kf_info",
		"/mini/promotion/config",
		"/mini_analysis/rank_list",
		"/mini_analysis/playlist/top_increment",
		"/mini_analysis/resolve_short_url":
		return models.GTTCutoverBatch1

	// Batch 2：核心无状态数据分析 + 每日限流/权限点门控 + 歌单联系工单
	case "/mini_analysis/u/analyze_song",
		"/mini_analysis/u/song_detail",
		"/mini_analysis/song_detail",
		"/mini_analysis/u/playlist/search",
		"/mini_analysis/u/playlist/detail_analyze",
		"/mini_analysis/playlist/detail_analyze",
		"/mini_analysis/u/playlist/analyze_advanced",
		"/mini_analysis/playlist/analyze_advanced",
		"/mini_analysis/u/playlist/check_monitored",
		"/mini_analysis/u/playlist/check_monitored_batch",
		"/mini_analysis/u/playlist/force_add_stable",
		"/mini_analysis/u/artist/songs_data",
		"/mini_analysis/artist/songs_data",
		"/mini_analysis/u/user/playlists_data",
		"/mini_analysis/user/playlists_data",
		"/mini_analysis/u/user/monitor_all_playlists",
		"/mini_analysis/u/playlist/contact":
		return models.GTTCutoverBatch2

	// Batch 3：收藏体系 + VIP 收藏日报
	case "/mini_analysis/u/favorite/add",
		"/mini_analysis/u/favorite/remove",
		"/mini_analysis/u/favorite/is",
		"/mini_analysis/u/favorite/list",
		"/mini_analysis/u/daily_report/status",
		"/mini_analysis/u/daily_report/data",
		"/mini_analysis/u/daily_report/subscribe",
		"/mini_analysis/u/daily_report/unsubscribe",
		"/mini_analysis/u/daily_report/add_auth",
		"/mini_analysis/u/daily_report/send_now":
		return models.GTTCutoverBatch3

	// Batch 4：定制歌单排行榜
	case "/mini_analysis/u/custom_playlist_ranks",
		"/mini_analysis/u/custom_playlist_ranks/data":
		return models.GTTCutoverBatch4

	// Batch 5：异步长任务 + 单次配额账本 + 任务完成授权累次
	case "/mini_analysis/u/song_trace_report/status",
		"/mini_analysis/u/song_trace_report/create",
		"/mini_analysis/u/song/trace_source",
		"/mini_analysis/u/song_trace_report/detail",
		"/mini_analysis/song_trace_report/detail",
		"/mini_analysis/u/song_trace_report/download",
		"/mini_analysis/song_trace_report/download",
		"/mini_analysis/u/playlist_export/status",
		"/mini_analysis/u/playlist_export/create",
		"/mini_analysis/u/playlist_export/detail",
		"/mini_analysis/playlist_export/detail",
		"/mini_analysis/u/playlist_export/download",
		"/mini_analysis/playlist_export/download",
		"/mini_analysis/u/task_complete/add_auth":
		return models.GTTCutoverBatch5

	// Batch 6：歌手盾监控与告警
	case "/mini_analysis/u/artist_shield/subscription_status",
		"/mini_analysis/u/artist_shield/subscribe",
		"/mini_analysis/u/artist_shield/unsubscribe",
		"/mini_analysis/u/artist_shield/update_notify_time",
		"/mini_analysis/u/artist_shield/send_test_alert",
		"/mini_analysis/u/artist_shield/send_test_daily_report",
		"/mini_analysis/u/artist_shield/summary_report",
		"/mini_analysis/u/artist_shield/artist_report",
		"/mini_analysis/artist_shield/artist":
		return models.GTTCutoverBatch6
	default:
		return ""
	}
}

// mergeReqParams 将 query 与 body 合并为统一参数视图（body 优先覆盖同名空值）。
func mergeReqParams(req UpstreamCallRequest) map[string]interface{} {
	merged := make(map[string]interface{}, len(req.Query)+len(req.Body))
	for k, v := range req.Query {
		if v != nil {
			merged[k] = v
		}
	}
	for k, v := range req.Body {
		if v != nil {
			merged[k] = v
		}
	}
	return merged
}

// reqParamString 从合并参数中按候选键名读取首个非空字符串。
func reqParamString(params map[string]interface{}, keys ...string) string {
	for _, k := range keys {
		if raw, exists := params[k]; exists && raw != nil {
			s := strings.TrimSpace(fmt.Sprint(raw))
			if s != "" && s != "<nil>" {
				return s
			}
		}
	}
	return ""
}

// reqParamInt 从合并参数中读取整数，不存在或非法时返回默认值。
func reqParamInt(params map[string]interface{}, def int, keys ...string) int {
	for _, k := range keys {
		if raw, exists := params[k]; exists && raw != nil {
			if n, ok := gttToInt(raw); ok {
				return n
			}
		}
	}
	return def
}

// reqParamStringSlice 从合并参数中读取字符串数组（兼容 []interface{}、[]string 与逗号分隔字符串）。
func reqParamStringSlice(params map[string]interface{}, keys ...string) []string {
	for _, k := range keys {
		raw, exists := params[k]
		if !exists || raw == nil {
			continue
		}
		switch v := raw.(type) {
		case []string:
			out := make([]string, 0, len(v))
			for _, item := range v {
				if t := strings.TrimSpace(item); t != "" {
					out = append(out, t)
				}
			}
			if len(out) > 0 {
				return out
			}
		case []interface{}:
			out := make([]string, 0, len(v))
			for _, item := range v {
				s := strings.TrimSpace(fmt.Sprint(item))
				if s != "" && s != "<nil>" {
					out = append(out, s)
				}
			}
			if len(out) > 0 {
				return out
			}
		case string:
			parts := strings.Split(v, ",")
			out := make([]string, 0, len(parts))
			for _, item := range parts {
				if t := strings.TrimSpace(item); t != "" {
					out = append(out, t)
				}
			}
			if len(out) > 0 {
				return out
			}
		}
	}
	return nil
}

// requireGTTLogin 校验用户必须已登录（非匿名访客）。
func requireGTTLogin(auth UpstreamAuthContext) error {
	if auth.UserID <= 0 || strings.TrimSpace(auth.OpenID) == "" || strings.HasPrefix(strings.TrimSpace(auth.OpenID), "guest_") {
		return domainError("UNAUTHORIZED", "请先完成微信登录后再操作")
	}
	return nil
}

// TryDispatchGTTCutoverCall 将 gtt_analytics 数据分析域请求全量路由至本地业务层 + /internal/v1/*。
// 音乐平台域（/mini/music/*、/mini/u/music/*、/mini/u/info）及紧急熔断（GTT_CUTOVER_FORCE_OFF=true）时返回 handled=false。
func TryDispatchGTTCutoverCall(ctx context.Context, cfg APIUpstreamConfig, auth UpstreamAuthContext, req UpstreamCallRequest) (bool, *UpstreamCallResult, error) {
	if !strings.EqualFold(strings.TrimSpace(req.Upstream), "gtt_analytics") {
		return false, nil, nil
	}
	if IsGTTCutoverForceOff() {
		return false, nil, nil
	}
	batch := ResolveGTTCutoverBatch(req.Path)
	if batch == "" {
		return false, nil, nil
	}

	start := time.Now()
	p := strings.TrimRight(strings.TrimSpace(req.Path), "/")
	params := mergeReqParams(req)
	client := NewGTTInternalClient(cfg.BaseURL)

	var (
		data       interface{}
		statusCode = http.StatusOK
		err        error
	)

	switch batch {
	case models.GTTCutoverBatch1:
		data, statusCode, err = handleGTTBatch1(ctx, client, auth, p, params)
	case models.GTTCutoverBatch2:
		data, statusCode, err = handleGTTBatch2(ctx, client, auth, p, params)
	case models.GTTCutoverBatch3:
		data, statusCode, err = handleGTTBatch3(ctx, client, auth, p, params)
	case models.GTTCutoverBatch4:
		data, statusCode, err = handleGTTBatch4(ctx, client, auth, p, params)
	case models.GTTCutoverBatch5:
		data, statusCode, err = handleGTTBatch5(ctx, client, auth, p, params)
	case models.GTTCutoverBatch6:
		data, statusCode, err = handleGTTBatch6(ctx, client, auth, p, params)
	default:
		return false, nil, nil
	}

	latencyMS := time.Since(start).Milliseconds()
	if err != nil {
		log.Printf("[GTTCutover] route=v1 batch=%s path=%s app=%s uid=%d latency_ms=%d err=%v",
			batch, p, auth.AppID, auth.UserID, latencyMS, err)
		return true, &UpstreamCallResult{
			StatusCode:      statusCode,
			LatencyMS:       latencyMS,
			UpstreamReached: true,
		}, err
	}

	// 保持 100% 兼容 34 个 SDUI 页面：沿用既有无损 BFF 规整适配层
	adapted := AdaptGTTAnalyticsResponse(req.Path, data)
	log.Printf("[GTTCutover] route=v1 batch=%s path=%s app=%s uid=%d status=%d latency_ms=%d",
		batch, p, auth.AppID, auth.UserID, statusCode, latencyMS)
	return true, &UpstreamCallResult{
		StatusCode:      statusCode,
		Data:            adapted,
		LatencyMS:       latencyMS,
		UpstreamReached: true,
	}, nil
}

// TryDispatchGTTCutoverDownload 拦截报告文件下载代理，全量透明转发至 /internal/v1/jobs/{job_id}/download。
func TryDispatchGTTCutoverDownload(ctx context.Context, cfg APIUpstreamConfig, auth UpstreamAuthContext, req UpstreamCallRequest) (bool, *UpstreamDownloadResult, error) {
	if !strings.EqualFold(strings.TrimSpace(req.Upstream), "gtt_analytics") || IsGTTCutoverForceOff() {
		return false, nil, nil
	}
	p := strings.TrimRight(strings.TrimSpace(req.Path), "/")
	if p != "/mini_analysis/song_trace_report/download" &&
		p != "/mini_analysis/u/song_trace_report/download" &&
		p != "/mini_analysis/playlist_export/download" &&
		p != "/mini_analysis/u/playlist_export/download" {
		return false, nil, nil
	}

	params := mergeReqParams(req)
	jobID, idErr := sanitizeGTTPathSegment(reqParamString(params, "report_id", "job_id", "id"), "report_id")
	if idErr != nil {
		return true, nil, idErr
	}
	client := NewGTTInternalClient(cfg.BaseURL)
	actorID, _ := EnsureGTTActorID(auth.AppID, auth.UserID, auth.OpenID)
	// 登录态 /u/ 下载路由执行本地任务归属与类型校验（公开分享路由保持免登录访问）
	if p == "/mini_analysis/u/song_trace_report/download" || p == "/mini_analysis/u/playlist_export/download" {
		if err := requireGTTLogin(auth); err != nil {
			return true, nil, err
		}
		expectedAbility := models.GTTAbilitySongTraceReport
		if p == "/mini_analysis/u/playlist_export/download" {
			expectedAbility = models.GTTAbilityPlaylistExport
		}
		localOwned, err := verifyGTTUserJobOwnership(auth.AppID, auth.UserID, jobID, expectedAbility)
		if err != nil {
			return true, nil, err
		}
		// 对切流前历史旧报告（本地无记录），下载前额外查询下游任务元数据核验 actor_id 与 ability 归属，防 IDOR 越权
		if !localOwned {
			metaResp, metaErr := client.DoJSON(ctx, http.MethodGet, "/internal/v1/jobs/"+jobID, nil, &GTTInternalClientOptions{
				ActorID: actorID,
			})
			if metaErr != nil {
				return true, nil, metaErr
			}
			if err := verifyGTTJobResponseAbility(metaResp.Data, expectedAbility); err != nil {
				return true, nil, err
			}
			if err := verifyGTTLegacyReportActorOwnership(metaResp.Data, actorID); err != nil {
				return true, nil, err
			}
		}
	}
	res, err := client.DownloadStream(ctx, "/internal/v1/jobs/"+jobID+"/download", &GTTInternalClientOptions{
		ActorID: actorID,
	})
	return true, res, err
}

// defaultGTTSevenDayRange 按北京时间计算「截止昨天的近 7 天」默认区间，与旧通道口径 1:1 一致。
func defaultGTTSevenDayRange(startDate, endDate string) (string, string) {
	cst := time.FixedZone("CST", 8*3600)
	yesterday := time.Now().In(cst).AddDate(0, 0, -1)
	sevenDaysAgo := yesterday.AddDate(0, 0, -6)
	if strings.TrimSpace(endDate) == "" {
		endDate = yesterday.Format("2006-01-02")
	}
	if strings.TrimSpace(startDate) == "" {
		startDate = sevenDaysAgo.Format("2006-01-02")
	}
	return startDate, endDate
}
