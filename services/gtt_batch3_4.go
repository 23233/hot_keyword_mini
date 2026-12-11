// Package services gtt_batch3_4.go
package services

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"hot_keyword/db"
	"hot_keyword/models"
	"log"
	"net/http"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	// gttMetricsBatchCacheTTL 收藏/日报批量指标短缓存有效期，降低高频读穿透到下游外部接口的限流风险。
	gttMetricsBatchCacheTTL = 30 * time.Second
	// gttMetricsBatchCacheMaxEntries 内存短缓存最大条目数，避免无界内存增长。
	gttMetricsBatchCacheMaxEntries = 2048
)

type gttMetricsBatchCacheEntry struct {
	expiresAt time.Time
	itemsByID map[string]map[string]interface{}
}

var (
	gttMetricsBatchCacheMu sync.RWMutex
	gttMetricsBatchCache   = make(map[string]gttMetricsBatchCacheEntry)
)

// buildGTTMetricsBatchCacheKey 为 /internal/v1/metrics/batch 生成稳定缓存键（与 ID 顺序无关）。
func buildGTTMetricsBatchCacheKey(baseURL, favType, dateStr string, ids []string) string {
	sorted := make([]string, len(ids))
	copy(sorted, ids)
	sort.Strings(sorted)
	h := sha256.New()
	h.Write([]byte(strings.TrimRight(strings.TrimSpace(baseURL), "/")))
	h.Write([]byte("|"))
	h.Write([]byte(favType))
	h.Write([]byte("|"))
	h.Write([]byte(strings.TrimSpace(dateStr)))
	h.Write([]byte("|"))
	h.Write([]byte(strings.Join(sorted, ",")))
	return hex.EncodeToString(h.Sum(nil))
}

// cloneGTTMetricsMap 拷贝指标 map，避免缓存条目被调用方就地修改产生状态污染。
func cloneGTTMetricsMap(src map[string]map[string]interface{}) map[string]map[string]interface{} {
	out := make(map[string]map[string]interface{}, len(src))
	for k, item := range src {
		copied := make(map[string]interface{}, len(item))
		for fk, fv := range item {
			copied[fk] = fv
		}
		out[k] = copied
	}
	return out
}

// fetchGTTMetricsBatchCached 带 30s 短 TTL 内存缓存调用 /internal/v1/metrics/batch。
func fetchGTTMetricsBatchCached(ctx context.Context, client *GTTInternalClient, favType, sectionKey, dateStr string, chunk []string, reqBody map[string]interface{}) (map[string]map[string]interface{}, error) {
	baseURL := ""
	if client != nil {
		baseURL = client.BaseURL
	}
	cacheKey := buildGTTMetricsBatchCacheKey(baseURL, favType, dateStr, chunk)
	now := time.Now()

	gttMetricsBatchCacheMu.RLock()
	if entry, ok := gttMetricsBatchCache[cacheKey]; ok && now.Before(entry.expiresAt) {
		cloned := cloneGTTMetricsMap(entry.itemsByID)
		gttMetricsBatchCacheMu.RUnlock()
		return cloned, nil
	}
	gttMetricsBatchCacheMu.RUnlock()

	resp, err := client.DoJSON(ctx, http.MethodPost, "/internal/v1/metrics/batch", reqBody, nil)
	if err != nil {
		return nil, err
	}
	parsed := make(map[string]map[string]interface{}, len(chunk))
	if rootObj, ok := resp.Data.(map[string]interface{}); ok && rootObj != nil {
		if arr, okArr := rootObj[sectionKey].([]interface{}); okArr {
			for _, raw := range arr {
				if m, okM := raw.(map[string]interface{}); okM && m != nil {
					tid := gttIDString(m, "target_id", "song_id", "playlist_id", "play_list_id", "artist_id", "user_id", "netease_user_id", "id")
					if tid != "" {
						parsed[tid] = m
					}
				}
			}
		}
	}

	gttMetricsBatchCacheMu.Lock()
	if len(gttMetricsBatchCache) >= gttMetricsBatchCacheMaxEntries {
		// 达到容量上限时先清理过期项；若仍满则清空重建保持有界
		for k, v := range gttMetricsBatchCache {
			if !now.Before(v.expiresAt) {
				delete(gttMetricsBatchCache, k)
			}
		}
		if len(gttMetricsBatchCache) >= gttMetricsBatchCacheMaxEntries {
			gttMetricsBatchCache = make(map[string]gttMetricsBatchCacheEntry)
		}
	}
	gttMetricsBatchCache[cacheKey] = gttMetricsBatchCacheEntry{
		expiresAt: now.Add(gttMetricsBatchCacheTTL),
		itemsByID: cloneGTTMetricsMap(parsed),
	}
	gttMetricsBatchCacheMu.Unlock()

	return parsed, nil
}

// buildGTTFavoriteListPayload 组装收藏列表切流响应。
// 注意：严禁在响应里额外输出 data 字段。前端 request 动作在落库前会按
// 「code 为数字且存在 data」判定为未解包的业务信封并二次解包，若此处把 items
// 同时塞进 data，$data.favorites 会被替换成裸数组，导致 songs/playlists/artists
// 全部丢失、切换收藏 Tab 后列表全空。
func buildGTTFavoriteListPayload(items []interface{}) map[string]interface{} {
	if items == nil {
		items = []interface{}{}
	}
	return map[string]interface{}{
		"code":  0,
		"items": items,
	}
}

// handleGTTBatch3 执行 Batch 3（收藏 CRUD + VIP 收藏日报）切流逻辑。
func handleGTTBatch3(ctx context.Context, client *GTTInternalClient, auth UpstreamAuthContext, path string, params map[string]interface{}) (interface{}, int, error) {
	if err := requireGTTLogin(auth); err != nil {
		return nil, http.StatusUnauthorized, err
	}
	// 前置触发老手机号占位账号认领合并，保证收藏与日报权益零遗漏
	_, _ = EnsureGTTActorID(auth.AppID, auth.UserID, auth.OpenID)
	subSvc := NewGTTSubscribeMsgService()

	switch path {
	case "/mini_analysis/u/favorite/add":
		favType := normalizeGTTFavoriteType(reqParamString(params, "type", "fav_type"))
		targetID := reqParamString(params, "target_id", "id")
		if favType == "" || targetID == "" {
			return nil, http.StatusBadRequest, domainError("INVALID_ARGUMENT", "type 与 target_id 不能为空")
		}
		if err := ensureFavoriteTypeAccess(auth.AppID, auth.UserID, favType); err != nil {
			return nil, http.StatusForbidden, err
		}
		if db.DB != nil {
			fav := models.GTTFavorite{
				AppID:     auth.AppID,
				UserID:    auth.UserID,
				FavType:   favType,
				TargetID:  targetID,
				CreatedAt: time.Now(),
			}
			if err := db.DB.Clauses(clause.OnConflict{DoNothing: true}).Create(&fav).Error; err != nil {
				return nil, http.StatusInternalServerError, fmt.Errorf("添加收藏失败: %w", err)
			}
		}
		return map[string]interface{}{"code": 0, "msg": "收藏成功", "is_favorite": true}, http.StatusOK, nil

	case "/mini_analysis/u/favorite/remove":
		favType := normalizeGTTFavoriteType(reqParamString(params, "type", "fav_type"))
		targetID := reqParamString(params, "target_id", "id")
		if favType == "" || targetID == "" {
			return nil, http.StatusBadRequest, domainError("INVALID_ARGUMENT", "type 与 target_id 不能为空")
		}
		if db.DB != nil {
			if err := db.DB.Where("app_id = ? AND user_id = ? AND fav_type = ? AND target_id = ?",
				auth.AppID, auth.UserID, favType, targetID).Delete(&models.GTTFavorite{}).Error; err != nil {
				return nil, http.StatusInternalServerError, fmt.Errorf("取消收藏失败: %w", err)
			}
		}
		return map[string]interface{}{"code": 0, "msg": "已取消收藏", "is_favorite": false}, http.StatusOK, nil

	case "/mini_analysis/u/favorite/is":
		favType := normalizeGTTFavoriteType(reqParamString(params, "type", "fav_type"))
		targetID := reqParamString(params, "target_id", "id")
		if favType == "" || targetID == "" {
			return nil, http.StatusBadRequest, domainError("INVALID_ARGUMENT", "type 与 target_id 不能为空")
		}
		var count int64
		if db.DB != nil {
			_ = db.DB.Model(&models.GTTFavorite{}).
				Where("app_id = ? AND user_id = ? AND fav_type = ? AND target_id = ?", auth.AppID, auth.UserID, favType, targetID).
				Count(&count).Error
		}
		return map[string]interface{}{
			"code":        0,
			"is_favorite": count > 0,
			"data":        map[string]interface{}{"is_favorite": count > 0},
		}, http.StatusOK, nil

	case "/mini_analysis/u/favorite/list":
		favType := normalizeGTTFavoriteType(reqParamString(params, "type", "fav_type"))
		if favType == "" {
			favType = models.GTTFavoriteTypeSong
		}
		dateStr := reqParamString(params, "date")
		items, err := ListGTTFavoritesWithMetrics(ctx, client, auth.AppID, auth.UserID, favType, dateStr)
		if err != nil {
			return nil, http.StatusBadGateway, err
		}
		return buildGTTFavoriteListPayload(items), http.StatusOK, nil

	case "/mini_analysis/u/daily_report/status":
		snap, _ := GetGTTUserEntitlementSnapshot(auth.AppID, auth.UserID)
		cfg, _ := subSvc.GetSubscriptionConfig(auth.AppID, auth.UserID, models.GTTSubEventFavoriteDailyReport)
		authCount, _ := subSvc.GetAvailableAuthCount(auth.AppID, auth.UserID, gttDailyReportTmplID)
		isEnabled := cfg != nil && cfg.IsEnabled
		checkFlag := cfg != nil && cfg.CheckFlag
		lastSentTime := ""
		if cfg != nil && cfg.LastSentAt != nil && !cfg.LastSentAt.IsZero() {
			lastSentTime = cfg.LastSentAt.Format(time.RFC3339)
		}
		return map[string]interface{}{
			"code":                 0,
			"is_enabled":           isEnabled,
			"is_subscribed":        isEnabled,
			"check_flag":           checkFlag,
			"auth_count":           authCount,
			"available_auth_count": authCount,
			"last_sent_time":       lastSentTime,
			"template_id":          gttDailyReportTmplID,
			"is_vip":               snap != nil && snap.IsVIP,
		}, http.StatusOK, nil

	case "/mini_analysis/u/daily_report/subscribe":
		if _, err := RequireGTTVIP(auth.AppID, auth.UserID); err != nil {
			return nil, http.StatusBadRequest, err
		}
		tmplID := reqParamString(params, "tmpl_id", "template_id")
		if tmplID == "" {
			tmplID = gttDailyReportTmplID
		} else if tmplID != gttDailyReportTmplID {
			return nil, http.StatusBadRequest, domainError("INVALID_ARGUMENT", "收藏日报订阅仅支持日报模板 ID")
		}
		checkFlag, _ := params["check_flag"].(bool)
		if _, err := subSvc.UpsertSubscriptionConfig(auth.AppID, auth.UserID, auth.OpenID, models.GTTSubEventFavoriteDailyReport, tmplID, true, checkFlag, nil); err != nil {
			return nil, http.StatusInternalServerError, err
		}
		cnt, _ := subSvc.AddAuth(auth.AppID, auth.UserID, tmplID)
		return map[string]interface{}{
			"code":          0,
			"msg":           "订阅成功",
			"is_enabled":    true,
			"is_subscribed": true,
			"auth_count":    cnt,
		}, http.StatusOK, nil

	case "/mini_analysis/u/daily_report/unsubscribe":
		if _, err := subSvc.UpsertSubscriptionConfig(auth.AppID, auth.UserID, auth.OpenID, models.GTTSubEventFavoriteDailyReport, gttDailyReportTmplID, false, false, nil); err != nil {
			return nil, http.StatusInternalServerError, err
		}
		return map[string]interface{}{
			"code":          0,
			"msg":           "已取消订阅",
			"is_enabled":    false,
			"is_subscribed": false,
		}, http.StatusOK, nil

	case "/mini_analysis/u/daily_report/add_auth":
		tmplID := reqParamString(params, "tmpl_id", "template_id")
		if tmplID == "" {
			tmplID = gttDailyReportTmplID
		} else if tmplID != gttDailyReportTmplID {
			return nil, http.StatusBadRequest, domainError("INVALID_ARGUMENT", "收藏日报授权仅支持日报模板 ID")
		}
		cnt, err := subSvc.AddAuth(auth.AppID, auth.UserID, tmplID)
		if err != nil {
			return nil, http.StatusInternalServerError, err
		}
		return map[string]interface{}{
			"code":       0,
			"msg":        "授权次数已累加",
			"auth_count": cnt,
		}, http.StatusOK, nil

	case "/mini_analysis/u/daily_report/data":
		if _, err := RequireGTTVIP(auth.AppID, auth.UserID); err != nil {
			return nil, http.StatusBadRequest, err
		}
		dateStr := reqParamString(params, "date")
		report, err := BuildGTTDailyReportData(ctx, client, auth.AppID, auth.UserID, dateStr)
		if err != nil {
			return nil, http.StatusBadGateway, err
		}
		return report, http.StatusOK, nil

	case "/mini_analysis/u/daily_report/send_now":
		if _, err := RequireGTTVIP(auth.AppID, auth.UserID); err != nil {
			return nil, http.StatusBadRequest, err
		}
		subCfg, _ := subSvc.GetSubscriptionConfig(auth.AppID, auth.UserID, models.GTTSubEventFavoriteDailyReport)
		if subCfg == nil || !subCfg.IsEnabled {
			return nil, http.StatusBadRequest, domainError("INVALID_STATE", "请先开启收藏日报订阅后再立即发送")
		}
		report, err := BuildGTTDailyReportData(ctx, client, auth.AppID, auth.UserID, "")
		if err != nil {
			return nil, http.StatusBadGateway, err
		}
		summary, _ := report["summary"].(map[string]interface{})
		totalFav, _ := gttToInt(summary["total_favorites"])
		if totalFav == 0 {
			return nil, http.StatusBadRequest, domainError("INVALID_STATE", "您还没有任何收藏，无法发送收藏日报")
		}
		cst := time.FixedZone("CST", 8*3600)
		msgData := map[string]interface{}{
			"thing1":  map[string]interface{}{"value": fmt.Sprintf("共%d个收藏", totalFav)},
			"time2":   map[string]interface{}{"value": time.Now().In(cst).Format("2006年01月02日 15:04")},
			"thing3":  map[string]interface{}{"value": "点击查看详细数据"},
			"thing29": map[string]interface{}{"value": "收藏日报"},
			"thing26": map[string]interface{}{"value": "日播数据"},
		}
		deliveryKey := fmt.Sprintf("daily_report_now:%d:%d", auth.UserID, time.Now().Unix())
		if err := subSvc.SendSubscribeMessage(ctx, auth.AppID, auth.UserID, auth.OpenID, models.GTTSubEventFavoriteDailyReport, gttDailyReportTmplID, gttPageDailyReport, msgData, deliveryKey); err != nil {
			return nil, http.StatusBadRequest, domainError("INVALID_STATE", err.Error())
		}
		return map[string]interface{}{"code": 0, "msg": "收藏日报已发送"}, http.StatusOK, nil

	default:
		return nil, http.StatusNotFound, domainError("NOT_FOUND", "未知 Batch 3 路径: "+path)
	}
}

func normalizeGTTFavoriteType(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case models.GTTFavoriteTypeSong:
		return models.GTTFavoriteTypeSong
	case models.GTTFavoriteTypePlaylist:
		return models.GTTFavoriteTypePlaylist
	case models.GTTFavoriteTypeArtist:
		return models.GTTFavoriteTypeArtist
	case models.GTTFavoriteTypeUserPlaylist:
		return models.GTTFavoriteTypeUserPlaylist
	default:
		return ""
	}
}

func ensureFavoriteTypeAccess(appID string, userID int64, favType string) error {
	switch favType {
	case models.GTTFavoriteTypeArtist:
		_, err := RequireGTTAccess(appID, userID, models.GTTAccessArtistDataAnalysis, "歌手数据分析")
		return err
	case models.GTTFavoriteTypeUserPlaylist:
		_, err := RequireGTTAccess(appID, userID, models.GTTAccessUserPlaylistDataAnalysis, "用户歌单数据分析")
		return err
	default:
		return nil
	}
}

// ListGTTFavoritesWithMetrics 查询指定类型的收藏列表并调用 /internal/v1/metrics/batch 合并昨日指标。
func ListGTTFavoritesWithMetrics(ctx context.Context, client *GTTInternalClient, appID string, userID int64, favType, dateStr string) ([]interface{}, error) {
	if db.DB == nil {
		return []interface{}{}, nil
	}
	// 无权限点时按安全规则返回空列表，不泄露受保护类目
	if favType == models.GTTFavoriteTypeArtist || favType == models.GTTFavoriteTypeUserPlaylist {
		if err := ensureFavoriteTypeAccess(appID, userID, favType); err != nil {
			return []interface{}{}, nil
		}
	}
	var favs []models.GTTFavorite
	if err := db.DB.Where("app_id = ? AND user_id = ? AND fav_type = ?", appID, userID, favType).
		Order("created_at DESC, id DESC").Find(&favs).Error; err != nil {
		return nil, fmt.Errorf("查询收藏列表失败: %w", err)
	}
	if len(favs) == 0 {
		return []interface{}{}, nil
	}

	ids := make([]string, 0, len(favs))
	favTimeMap := make(map[string]time.Time, len(favs))
	for _, f := range favs {
		ids = append(ids, f.TargetID)
		favTimeMap[f.TargetID] = f.CreatedAt
	}

	batchSize := 200
	if favType == models.GTTFavoriteTypeArtist || favType == models.GTTFavoriteTypeUserPlaylist {
		batchSize = 100
	}

	metricsByID := make(map[string]map[string]interface{}, len(ids))
	for start := 0; start < len(ids); start += batchSize {
		end := start + batchSize
		if end > len(ids) {
			end = len(ids)
		}
		chunk := ids[start:end]
		reqBody := map[string]interface{}{}
		if strings.TrimSpace(dateStr) != "" {
			reqBody["date"] = strings.TrimSpace(dateStr)
		}
		var sectionKey string
		switch favType {
		case models.GTTFavoriteTypeSong:
			reqBody["song_ids"] = chunk
			sectionKey = "songs"
		case models.GTTFavoriteTypePlaylist:
			reqBody["playlist_ids"] = chunk
			sectionKey = "playlists"
		case models.GTTFavoriteTypeArtist:
			reqBody["artist_ids"] = chunk
			sectionKey = "artists"
		case models.GTTFavoriteTypeUserPlaylist:
			reqBody["netease_user_ids"] = chunk
			sectionKey = "user_playlists"
		}
		chunkMetrics, err := fetchGTTMetricsBatchCached(ctx, client, favType, sectionKey, dateStr, chunk, reqBody)
		if err != nil {
			return nil, err
		}
		for tid, m := range chunkMetrics {
			metricsByID[tid] = m
		}
	}

	// 按收藏时间倒序组装结果
	items := make([]interface{}, 0, len(favs))
	for _, f := range favs {
		entry := map[string]interface{}{
			"target_id":     f.TargetID,
			"type":          f.FavType,
			"favorite_time": f.CreatedAt.Format(time.RFC3339),
		}
		// 无论批量指标是否命中，都强制补齐对应实体主键字段，保障收藏列表与日报点击跳转零丢参
		switch favType {
		case models.GTTFavoriteTypeSong:
			entry["song_id"] = f.TargetID
		case models.GTTFavoriteTypePlaylist:
			entry["playlist_id"] = f.TargetID
		case models.GTTFavoriteTypeArtist:
			entry["artist_id"] = f.TargetID
		case models.GTTFavoriteTypeUserPlaylist:
			entry["user_id"] = f.TargetID
		}
		if m, ok := metricsByID[f.TargetID]; ok {
			for k, v := range m {
				entry[k] = v
			}
			// 对齐 gtt_adapter.go 与旧版前端期望的指标及名称/头像字段别名，避免 /internal/v1/metrics/batch 字段名差异导致展示为 0 或空白
			switch favType {
			case models.GTTFavoriteTypeArtist:
				if name := gttString(m, "artist_name", "name"); name != "" {
					setIfAbsent(entry, "artist_name", name)
					setIfAbsent(entry, "name", name)
				}
				if avatar := gttString(m, "artist_avatar", "cover_img_url", "avatar"); avatar != "" {
					setIfAbsent(entry, "cover_img_url", avatar)
				}
				if v, okV := gttFirstFloat(m, "yesterday_increment", "yesterday_play", "total", "increment"); okV {
					if _, exists := entry["yesterday_play"]; !exists {
						entry["yesterday_play"] = int64(v)
					}
					if _, exists := entry["increment"]; !exists {
						entry["increment"] = int64(v)
					}
				}
			case models.GTTFavoriteTypeUserPlaylist:
				if name := gttString(m, "user_name", "nickname", "name"); name != "" {
					setIfAbsent(entry, "name", name)
					setIfAbsent(entry, "nickname", name)
					setIfAbsent(entry, "user_name", name)
				}
				if avatar := gttString(m, "user_avatar", "cover_img_url", "avatar"); avatar != "" {
					setIfAbsent(entry, "cover_img_url", avatar)
				}
				if v, okV := gttFirstFloat(m, "yesterday_playlist_increment", "yesterday_increment", "increment"); okV {
					if _, exists := entry["increment"]; !exists {
						entry["increment"] = int64(v)
					}
				}
			}
			entry["favorite_time"] = f.CreatedAt.Format(time.RFC3339)
		}
		items = append(items, entry)
	}
	return items, nil
}

// BuildGTTDailyReportData 为指定 VIP 用户组装 4 类收藏的昨日指标与汇总统计（供 /daily_report/data 与 11:00 定时推送复用）。
func BuildGTTDailyReportData(ctx context.Context, client *GTTInternalClient, appID string, userID int64, dateStr string) (map[string]interface{}, error) {
	songs, err := ListGTTFavoritesWithMetrics(ctx, client, appID, userID, models.GTTFavoriteTypeSong, dateStr)
	if err != nil {
		return nil, err
	}
	playlists, err := ListGTTFavoritesWithMetrics(ctx, client, appID, userID, models.GTTFavoriteTypePlaylist, dateStr)
	if err != nil {
		return nil, err
	}
	artists, err := ListGTTFavoritesWithMetrics(ctx, client, appID, userID, models.GTTFavoriteTypeArtist, dateStr)
	if err != nil {
		return nil, err
	}
	userPlaylists, err := ListGTTFavoritesWithMetrics(ctx, client, appID, userID, models.GTTFavoriteTypeUserPlaylist, dateStr)
	if err != nil {
		return nil, err
	}

	var songTotalPlay, playlistTotalIncr, artistTotalPlay, userPlaylistTotalIncr float64
	for _, item := range songs {
		if m, ok := item.(map[string]interface{}); ok {
			if v, okV := gttFirstFloat(m, "yesterday_play", "yesterday_play_count", "total", "play_count"); okV {
				songTotalPlay += v
			} else if d, okD := m["data"].(map[string]interface{}); okD {
				if v, okV := gttFirstFloat(d, "total", "yesterday_play", "play_count"); okV {
					songTotalPlay += v
				}
			}
		}
	}
	for _, item := range playlists {
		if m, ok := item.(map[string]interface{}); ok {
			if v, okV := gttFirstFloat(m, "increment", "play_count_increment", "yesterday_increment"); okV {
				playlistTotalIncr += v
			}
		}
	}
	for _, item := range artists {
		if m, ok := item.(map[string]interface{}); ok {
			if v, okV := gttFirstFloat(m, "yesterday_increment", "yesterday_play", "total", "increment"); okV {
				artistTotalPlay += v
			}
		}
	}
	for _, item := range userPlaylists {
		if m, ok := item.(map[string]interface{}); ok {
			if v, okV := gttFirstFloat(m, "increment", "yesterday_increment", "yesterday_playlist_increment"); okV {
				userPlaylistTotalIncr += v
			}
		}
	}

	cst := time.FixedZone("CST", 8*3600)
	reportDate := strings.TrimSpace(dateStr)
	if reportDate == "" {
		reportDate = time.Now().In(cst).AddDate(0, 0, -1).Format("2006-01-02")
	}
	totalFavs := len(songs) + len(playlists) + len(artists) + len(userPlaylists)
	summary := map[string]interface{}{
		"total_favorites":               totalFavs,
		"song_count":                    len(songs),
		"playlist_count":                len(playlists),
		"artist_count":                  len(artists),
		"user_playlist_count":           len(userPlaylists),
		"song_total_play":               int64(songTotalPlay),
		"playlist_total_increment":      int64(playlistTotalIncr),
		"artist_total_play":             int64(artistTotalPlay),
		"artist_total_increment":        int64(artistTotalPlay),
		"user_playlist_total_increment": int64(userPlaylistTotalIncr),
		"user_playlist_total_incr":      int64(userPlaylistTotalIncr),
		"total_yesterday_play":          int64(songTotalPlay + playlistTotalIncr + artistTotalPlay + userPlaylistTotalIncr),
		"report_date":                   reportDate,
	}
	return map[string]interface{}{
		"code":           0,
		"date":           reportDate,
		"summary":        summary,
		"songs":          songs,
		"playlists":      playlists,
		"artists":        artists,
		"user_playlists": userPlaylists,
	}, nil
}

// RunGTTDailyReportBroadcast 每日 11:00 CST 为有效 VIP 订阅用户汇总收藏指标并并发推送微信日报。
func RunGTTDailyReportBroadcast(ctx context.Context) {
	if db.DB == nil {
		return
	}
	cst := time.FixedZone("CST", 8*3600)
	today := time.Now().In(cst).Format("2006-01-02")
	if !acquireGTTCronLock(ctx, "gtt:cron:daily_report:"+today, 2*time.Hour) {
		return
	}

	var subs []models.GTTSubscriptionConfig
	if err := db.DB.Where("event_type = ? AND is_enabled = true", models.GTTSubEventFavoriteDailyReport).Find(&subs).Error; err != nil {
		log.Printf("[GTTDailyReport] 查询订阅用户失败: %v", err)
		return
	}
	if len(subs) == 0 {
		log.Printf("[GTTDailyReport] 每日 11:00 收藏日报推送完成: date=%s total_subs=0 sent=0", today)
		return
	}

	// 按 app_id 预先复用内部客户端，避免重复查询数据库构造客户端
	tenantClients := make(map[string]*GTTInternalClient)
	for _, sub := range subs {
		if _, ok := tenantClients[sub.AppID]; ok {
			continue
		}
		if cli, err := NewGTTInternalClientForTenant(sub.AppID); err == nil && cli != nil {
			tenantClients[sub.AppID] = cli
		}
	}

	subSvc := NewGTTSubscribeMsgService()
	const maxWorkers = 6
	workerCount := maxWorkers
	if len(subs) < workerCount {
		workerCount = len(subs)
	}

	jobs := make(chan models.GTTSubscriptionConfig, len(subs))
	for _, sub := range subs {
		jobs <- sub
	}
	close(jobs)

	var sentCount atomic.Int64
	var failedCount atomic.Int64
	var wg sync.WaitGroup
	wg.Add(workerCount)
	for i := 0; i < workerCount; i++ {
		go func() {
			defer wg.Done()
			for sub := range jobs {
				if ctx.Err() != nil {
					return
				}
				snap, err := GetGTTUserEntitlementSnapshot(sub.AppID, sub.UserID)
				if err != nil || !snap.IsVIP {
					continue
				}
				client := tenantClients[sub.AppID]
				if client == nil {
					continue
				}
				// 单用户组装与发送限制 20s，防止单个慢请求拖垮整个 worker 队列
				userCtx, cancelUser := context.WithTimeout(ctx, 20*time.Second)
				report, repErr := BuildGTTDailyReportData(userCtx, client, sub.AppID, sub.UserID, "")
				if repErr != nil {
					cancelUser()
					failedCount.Add(1)
					log.Printf("[GTTDailyReport] 组装日报失败 app=%s uid=%d err=%v", sub.AppID, sub.UserID, repErr)
					continue
				}
				summary, _ := report["summary"].(map[string]interface{})
				totalFav, _ := gttToInt(summary["total_favorites"])
				if totalFav <= 0 {
					cancelUser()
					continue
				}
				msgData := map[string]interface{}{
					"thing1":  map[string]interface{}{"value": fmt.Sprintf("共%d个收藏", totalFav)},
					"time2":   map[string]interface{}{"value": time.Now().In(cst).Format("2006年01月02日 15:04")},
					"thing3":  map[string]interface{}{"value": "点击查看详细数据"},
					"thing29": map[string]interface{}{"value": "收藏日报"},
					"thing26": map[string]interface{}{"value": "日播数据"},
				}
				deliveryKey := fmt.Sprintf("daily_report:%d:%s", sub.UserID, today)
				if sendErr := subSvc.SendSubscribeMessage(userCtx, sub.AppID, sub.UserID, sub.OpenID, models.GTTSubEventFavoriteDailyReport, gttDailyReportTmplID, gttPageDailyReport, msgData, deliveryKey); sendErr == nil {
					sentCount.Add(1)
				} else {
					failedCount.Add(1)
				}
				cancelUser()
			}
		}()
	}
	wg.Wait()
	log.Printf("[GTTDailyReport] 每日 11:00 收藏日报推送完成: date=%s total_subs=%d sent=%d failed=%d", today, len(subs), sentCount.Load(), failedCount.Load())
}

// ============================================================================
// Batch 4：定制歌单排行榜
// ============================================================================

// handleGTTBatch4 执行 Batch 4（定制歌单排行榜配置查询 + 条件聚合查榜）切流逻辑。
func handleGTTBatch4(ctx context.Context, client *GTTInternalClient, auth UpstreamAuthContext, path string, params map[string]interface{}) (interface{}, int, error) {
	if err := requireGTTLogin(auth); err != nil {
		return nil, http.StatusUnauthorized, err
	}
	actorID, _ := EnsureGTTActorID(auth.AppID, auth.UserID, auth.OpenID)

	switch path {
	case "/mini_analysis/u/custom_playlist_ranks":
		includeAllRaw := strings.ToLower(reqParamString(params, "include_all"))
		includeAll := includeAllRaw == "1" || includeAllRaw == "true"
		list, activeCount, err := listUserGTTCustomPlaylistRanksWithFilter(auth.AppID, auth.UserID, includeAll)
		if err != nil {
			return nil, http.StatusInternalServerError, err
		}
		return map[string]interface{}{
			"code":         0,
			"ranks":        list,
			"active_count": activeCount,
			"latest_date":  latestGTTCustomRankDate(time.Now()),
		}, http.StatusOK, nil

	case "/mini_analysis/u/custom_playlist_ranks/data":
		rankID := reqParamString(params, "rank_id", "id")
		if rankID == "" {
			return nil, http.StatusBadRequest, domainError("INVALID_ARGUMENT", "rank_id 不能为空")
		}
		if db.DB == nil {
			return nil, http.StatusServiceUnavailable, domainError("UNAVAILABLE", "数据库未初始化")
		}
		var rank models.GTTCustomPlaylistRank
		if err := db.DB.Where("app_id = ? AND rank_id = ? AND user_id = ?", auth.AppID, rankID, auth.UserID).First(&rank).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return nil, http.StatusNotFound, domainError("NOT_FOUND", "未找到该定制歌单排行榜")
			}
			return nil, http.StatusInternalServerError, err
		}
		status, isValid := rank.StatusAt(time.Now())
		if !isValid {
			return nil, http.StatusForbidden, domainError("FORBIDDEN", fmt.Sprintf("该定制榜当前不可用（状态：%s）", status))
		}
		queryDate := reqParamString(params, "date")
		if !rank.AllowDateSwitch {
			// 未开放历史日期切换权限时，强制忽略自定义日期参数
			queryDate = ""
		}
		page := reqParamInt(params, 1, "page")
		if page <= 0 {
			page = 1
		}
		pageSize := reqParamInt(params, 50, "page_size")
		if pageSize <= 0 || pageSize > 100 {
			pageSize = 50
		}

		var condition map[string]interface{}
		if err := json.Unmarshal([]byte(rank.Condition), &condition); err != nil || condition == nil {
			condition = map[string]interface{}{}
		}
		reqBody := map[string]interface{}{
			"condition": condition,
			"page":      page,
			"page_size": pageSize,
		}
		if queryDate != "" {
			reqBody["date"] = queryDate
		}
		resp, err := client.DoJSON(ctx, http.MethodPost, "/internal/v1/playlists/custom-rank/query", reqBody, &GTTInternalClientOptions{
			ActorID: actorID,
		})
		if err != nil {
			return nil, http.StatusBadGateway, err
		}

		now := time.Now()
		out := map[string]interface{}{
			"code":              0,
			"rank":              formatCustomPlaylistRankItem(rank, now),
			"allow_date_switch": rank.AllowDateSwitch,
			"latest_date":       latestGTTCustomRankDate(now),
		}
		if obj, ok := resp.Data.(map[string]interface{}); ok && obj != nil {
			for k, v := range obj {
				out[k] = v
			}
			// 强制以本地权威配置覆盖顶层 allow_date_switch，防止下游未返回或被覆盖导致前端日期切换失效
			out["allow_date_switch"] = rank.AllowDateSwitch
			if pg, okPG := obj["pagination"].(map[string]interface{}); okPG && pg != nil {
				out["page"] = pg["page"]
				out["page_size"] = pg["page_size"]
				out["total"] = pg["total"]
				out["has_more"] = pg["has_more"]
			}
		}
		return out, resp.StatusCode, nil

	default:
		return nil, http.StatusNotFound, domainError("NOT_FOUND", "未知 Batch 4 路径: "+path)
	}
}

// latestGTTCustomRankDate 按北京时间 07:00 切日计算最新可用定制榜数据日期，与 gtt_bk 口径保持 1:1 一致。
func latestGTTCustomRankDate(now time.Time) string {
	cst := time.FixedZone("CST", 8*3600)
	local := now.In(cst)
	if local.Hour() >= 7 {
		return local.AddDate(0, 0, -1).Format("2006-01-02")
	}
	return local.AddDate(0, 0, -2).Format("2006-01-02")
}

// listUserGTTCustomPlaylistRanksWithFilter 列出用户在当前租户下的定制歌单榜并按 includeAll 决定是否包含已过期/停用榜单。
func listUserGTTCustomPlaylistRanksWithFilter(appID string, userID int64, includeAll bool) ([]interface{}, int, error) {
	if db.DB == nil {
		return []interface{}{}, 0, nil
	}
	var ranks []models.GTTCustomPlaylistRank
	if err := db.DB.Where("app_id = ? AND user_id = ?", strings.TrimSpace(appID), userID).
		Order("sort_weight ASC, id DESC").Find(&ranks).Error; err != nil {
		return nil, 0, err
	}
	now := time.Now()
	items := make([]interface{}, 0, len(ranks))
	activeCount := 0
	for _, r := range ranks {
		view := formatCustomPlaylistRankItem(r, now)
		isValid, _ := view["is_valid"].(bool)
		if isValid {
			activeCount++
		}
		if includeAll || isValid {
			items = append(items, view)
		}
	}
	return items, activeCount, nil
}

// ListUserGTTCustomPlaylistRanks 列出用户在当前租户下的全部定制歌单榜列表并计算有效状态。
func ListUserGTTCustomPlaylistRanks(appID string, userID int64) ([]interface{}, error) {
	items, _, err := listUserGTTCustomPlaylistRanksWithFilter(appID, userID, true)
	return items, err
}

// buildGTTCustomRankConditionSummary 根据定制歌单榜筛选条件自动生成中文摘要、主指标标签与上限，与原 gtt_bk 展示语义保持一致。
func buildGTTCustomRankConditionSummary(cond map[string]interface{}) (summary string, metricLabel string, maxLimit int) {
	maxLimit = 1000
	metricLabel = "昨日播放增量"
	if len(cond) == 0 {
		return "", metricLabel, maxLimit
	}
	if lim, ok := gttToInt(cond["limit"]); ok && lim > 0 {
		maxLimit = lim
	} else if lim, ok := gttToInt(cond["max_limit"]); ok && lim > 0 {
		maxLimit = lim
	}

	sortBy := strings.TrimSpace(gttString(cond, "sort_by"))
	switch sortBy {
	case "play_count_increment", "":
		metricLabel = "昨日播放增量"
	case "subscribed_increment":
		metricLabel = "昨日收藏增量"
	case "share_increment":
		metricLabel = "昨日分享增量"
	case "comment_increment":
		metricLabel = "昨日评论增量"
	case "play_count":
		metricLabel = "昨日总播放量"
	case "subscribed_count":
		metricLabel = "昨日总收藏数"
	default:
		metricLabel = sortBy
	}

	parts := make([]string, 0, 6)
	sortOrder := strings.ToLower(strings.TrimSpace(gttString(cond, "sort_order")))
	if sortOrder == "asc" {
		parts = append(parts, "按"+metricLabel+"升序")
	} else {
		parts = append(parts, "按"+metricLabel+"降序")
	}
	switch strings.ToLower(strings.TrimSpace(gttString(cond, "creator_type"))) {
	case "unofficial":
		parts = append(parts, "达人歌单")
	case "official":
		parts = append(parts, "官方歌单")
	}
	if tags := joinStringSlice(cond["tags"]); tags != "" {
		parts = append(parts, "标签:"+tags)
	}
	if minIncr, ok := gttToInt(cond["min_play_incr"]); ok && minIncr > 0 {
		parts = append(parts, fmt.Sprintf("播放增量≥%d", minIncr))
	}
	if minPlay, ok := gttToInt(cond["min_play_count"]); ok && minPlay > 0 {
		parts = append(parts, fmt.Sprintf("总播放≥%d", minPlay))
	}
	if minSub, ok := gttToInt(cond["min_subscribed_count"]); ok && minSub > 0 {
		parts = append(parts, fmt.Sprintf("总收藏≥%d", minSub))
	}
	return strings.Join(parts, " · "), metricLabel, maxLimit
}

func formatCustomPlaylistRankItem(r models.GTTCustomPlaylistRank, now time.Time) map[string]interface{} {
	cst := time.FixedZone("CST", 8*3600)
	status, isValid := r.StatusAt(now)
	var cond map[string]interface{}
	_ = json.Unmarshal([]byte(r.Condition), &cond)
	autoSummary, metricLabel, maxLimit := buildGTTCustomRankConditionSummary(cond)
	condSummary := autoSummary
	if condSummary == "" {
		condSummary = r.Description
	}
	startStr := ""
	if r.StartTime != nil && !r.StartTime.IsZero() {
		startStr = r.StartTime.In(cst).Format("2006-01-02 15:04:05")
	}
	expireStr := ""
	if r.ExpireTime != nil && !r.ExpireTime.IsZero() {
		expireStr = r.ExpireTime.In(cst).Format("2006-01-02 15:04:05")
	}
	return map[string]interface{}{
		"rank_id":           r.RankID,
		"name":              r.Name,
		"description":       r.Description,
		"condition":         cond,
		"condition_summary": condSummary,
		"metric_label":      metricLabel,
		"max_limit":         maxLimit,
		"allow_date_switch": r.AllowDateSwitch,
		"enabled":           r.Enabled,
		"sort_weight":       r.SortWeight,
		"status":            status,
		"is_valid":          isValid,
		"start_time":        startStr,
		"expire_time":       expireStr,
	}
}

// WarmGTTActiveCustomRanks 收集活跃定制歌单榜筛选条件并调用 gtt_bk 预热缓存（供定时任务使用）。
func WarmGTTActiveCustomRanks(ctx context.Context, appID string) (int, error) {
	return WarmGTTActiveCustomRanksWithOptions(ctx, appID, true)
}

// WarmGTTActiveCustomRanksWithOptions 收集活跃定制歌单榜筛选条件并调用 gtt_bk /internal/v1/playlists/custom-rank/warm 预热缓存。
// 当 respectForceOff 为 true 且开启 GTT_CUTOVER_FORCE_OFF 时跳过预热；迁移/手工预热可传 false。
func WarmGTTActiveCustomRanksWithOptions(ctx context.Context, appID string, respectForceOff bool) (int, error) {
	if db.DB == nil || (respectForceOff && IsGTTCutoverForceOff()) {
		return 0, nil
	}
	query := db.DB.Where("enabled = true")
	if strings.TrimSpace(appID) != "" {
		query = query.Where("app_id = ?", strings.TrimSpace(appID))
	}
	var ranks []models.GTTCustomPlaylistRank
	if err := query.Find(&ranks).Error; err != nil {
		return 0, err
	}
	now := time.Now()
	conditionsByApp := make(map[string][]map[string]interface{})
	seenByApp := make(map[string]map[string]struct{})
	for _, r := range ranks {
		if _, valid := r.StatusAt(now); !valid {
			continue
		}
		rawCond := strings.TrimSpace(r.Condition)
		if rawCond == "" || rawCond == "{}" {
			continue
		}
		if seenByApp[r.AppID] == nil {
			seenByApp[r.AppID] = make(map[string]struct{})
		}
		if _, dup := seenByApp[r.AppID][rawCond]; dup {
			continue
		}
		var cond map[string]interface{}
		if json.Unmarshal([]byte(rawCond), &cond) == nil && cond != nil {
			seenByApp[r.AppID][rawCond] = struct{}{}
			conditionsByApp[r.AppID] = append(conditionsByApp[r.AppID], cond)
		}
	}

	warmed := 0
	for tenantAppID, conds := range conditionsByApp {
		if len(conds) == 0 {
			continue
		}
		client, err := NewGTTInternalClientForTenant(tenantAppID)
		if err != nil {
			continue
		}
		if _, err := client.DoJSON(ctx, http.MethodPost, "/internal/v1/playlists/custom-rank/warm", map[string]interface{}{
			"conditions": conds,
		}, &GTTInternalClientOptions{Timeout: gttInternalLongTimeout}); err != nil {
			log.Printf("[GTTCustomRankWarm] 预热失败 app=%s count=%d err=%v", tenantAppID, len(conds), err)
			continue
		}
		warmed += len(conds)
	}
	return warmed, nil
}

// acquireGTTCronLock 使用 Redis SET NX EX 获取分布式定时任务互斥锁；
// 生产 PostgreSQL 未启用 Redis 时，回退写入 gtt_webhook_events 主键冲突抢占锁，杜绝多副本重复推送。
func acquireGTTCronLock(ctx context.Context, key string, ttl time.Duration) bool {
	if db.Redis != nil {
		ok, err := db.Redis.SetNX(ctx, key, fmt.Sprintf("%d", time.Now().Unix()), ttl).Result()
		if err != nil {
			log.Printf("[GTTCronLock] 获取 Redis 分布式锁失败 key=%s err=%v", key, err)
			return false
		}
		return ok
	}
	// 无 Redis 时：若为生产 PostgreSQL，使用唯一键抢占实现跨副本窗口互斥（带窗口桶前缀避免永久锁死）
	if db.DB != nil && db.DB.Dialector.Name() == "postgres" {
		now := time.Now()
		lockID := "cron_lock:" + key
		if len(lockID) > 120 {
			h := sha256.Sum256([]byte(key))
			lockID = "cron_lock:" + hex.EncodeToString(h[:16])
		}
		rec := models.GTTWebhookEvent{
			EventID:     lockID,
			EventType:   "cron_lock",
			Payload:     "{}",
			Status:      "processed",
			ReceivedAt:  now,
			UpdatedAt:   now,
			ProcessedAt: &now,
		}
		tx := db.DB.WithContext(ctx).Clauses(clause.OnConflict{DoNothing: true}).Create(&rec)
		if tx.Error != nil {
			log.Printf("[GTTCronLock] 获取 PG 兜底互斥锁失败 key=%s err=%v", key, tx.Error)
			return false
		}
		return tx.RowsAffected == 1
	}
	return true
}

// CleanupExpiredGTTCronLocks 清理无 Redis 降级模式下写入 gtt_webhook_events 的过期 cron_lock 锁记录，防止审计表无限膨胀。
func CleanupExpiredGTTCronLocks(ctx context.Context, retention time.Duration) int64 {
	if db.DB == nil {
		return 0
	}
	if retention <= 0 {
		retention = 7 * 24 * time.Hour
	}
	cutoff := time.Now().Add(-retention)
	res := db.DB.WithContext(ctx).
		Where("event_type = ? AND received_at < ?", "cron_lock", cutoff).
		Delete(&models.GTTWebhookEvent{})
	if res.Error != nil {
		log.Printf("[GTTCronLock] 清理过期 PG 兜底锁记录失败: %v", res.Error)
		return 0
	}
	return res.RowsAffected
}
