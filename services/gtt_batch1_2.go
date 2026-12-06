// Package services gtt_batch1_2.go
package services

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"hot_keyword/db"
	"hot_keyword/models"
	"log"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"gorm.io/gorm"
)

var (
	gttKFMissingImgWarned sync.Map
	// gttAsyncAggFastWait 聚合分析接口在同步响应窗口内的最长等待时间；超出则切为后台继续抓取并返回 processing 状态。
	gttAsyncAggFastWait = 12 * time.Second
	// gttAsyncAggBgTimeout 后台延续抓取的最长超时时间，确保冷门或大曲库歌手能完整落入下游缓存。
	gttAsyncAggBgTimeout = 120 * time.Second
)

// gttAsyncAggFetchSpec 描述一次可能耗时较长的聚合分析（歌手/用户歌单）请求参数与通知元数据。
type gttAsyncAggFetchSpec struct {
	AppID           string
	UserID          int64
	OpenID          string
	ActorID         string
	LimitScene      string
	InternalPath    string
	IDField         string
	TargetID        string
	StartDate       string
	EndDate         string
	EntityLabel     string
	NotifyTaskName  string
	NotifyPage      string
	NotifyKeyPrefix string
}

// isGTTLockBusyError 判断下游错误是否为“正在后台获取数据”锁占用冲突（HTTP 409 / 40901 CONFLICT）。
func isGTTLockBusyError(err error) bool {
	if err == nil {
		return false
	}
	var dErr *DomainError
	if errors.As(err, &dErr) && strings.EqualFold(strings.TrimSpace(dErr.Code), "CONFLICT") {
		return true
	}
	msg := err.Error()
	return strings.Contains(msg, "正在后台获取") || strings.Contains(msg, "LOCK_BUSY")
}

// buildGTTProcessingResponse 构造前端可识别的「后台抓取进行中」标准 HTTP 200 业务响应体。
func buildGTTProcessingResponse(spec gttAsyncAggFetchSpec, detailMsg string) map[string]interface{} {
	cleanMsg := strings.TrimSpace(detailMsg)
	if cleanMsg == "" {
		cleanMsg = fmt.Sprintf("系统正在后台实时采集该%s数据，通常需要 15～60 秒，完成后将自动缓存；您可稍后点击「立即刷新结果」，或留意微信任务完成提醒。", spec.EntityLabel)
	}
	resp := map[string]interface{}{
		"code":               0,
		"status":             "processing",
		"is_processing":      true,
		"has_data":           false,
		"start_date":         spec.StartDate,
		"end_date":           spec.EndDate,
		"processing_title":   fmt.Sprintf("%s数据正在后台获取中", spec.EntityLabel),
		"processing_message": cleanMsg,
	}
	if spec.IDField != "" && spec.TargetID != "" {
		resp[spec.IDField] = spec.TargetID
	}
	return resp
}

// executeGTTAsyncAggregatedFetch 统一执行歌手/用户歌单聚合拉取：
// 1) 在独立后台 Context 中请求 gtt_bk，避免客户端断连中断采集；
// 2) 若在快返窗口内完成则同步返回结果；
// 3) 若命中下游分布式锁（正在后台获取）则立即退还本次日限额并返回 processing 状态；
// 4) 若超过快返窗口仍在抓取则先返回 processing 状态，后台继续写缓存并在完成后发送微信通知（若最终失败自动退额）。
func executeGTTAsyncAggregatedFetch(ctx context.Context, client *GTTInternalClient, spec gttAsyncAggFetchSpec) (interface{}, int, error) {
	type fetchOutcome struct {
		resp *GTTInternalResponse
		err  error
	}
	resultCh := make(chan fetchOutcome, 1)

	sendNotify := func(data interface{}) {
		if isGTTResponseFromCache(data) {
			return
		}
		go func() {
			bgCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			cst := time.FixedZone("CST", 8*3600)
			todayCST := time.Now().In(cst).Format("2006-01-02")
			_ = NewGTTSubscribeMsgService().SendTaskCompleteNotification(
				bgCtx, spec.AppID, spec.UserID, spec.OpenID,
				spec.NotifyTaskName, "分析数据已生成", spec.NotifyPage,
				fmt.Sprintf("%s:%d:%s:%s:%s:%s", spec.NotifyKeyPrefix, spec.UserID, spec.TargetID, spec.StartDate, spec.EndDate, todayCST),
			)
		}()
	}

	go func() {
		bgCtx, cancel := context.WithTimeout(context.Background(), gttAsyncAggBgTimeout)
		defer cancel()
		resp, err := client.DoJSON(bgCtx, http.MethodGet, spec.InternalPath, nil, &GTTInternalClientOptions{
			ActorID: spec.ActorID,
			Timeout: gttAsyncAggBgTimeout,
			Query: map[string]string{
				"start_date": spec.StartDate,
				"end_date":   spec.EndDate,
			},
		})
		resultCh <- fetchOutcome{resp: resp, err: err}
	}()

	fastTimer := time.NewTimer(gttAsyncAggFastWait)
	defer fastTimer.Stop()

	select {
	case out := <-resultCh:
		if out.err != nil {
			RefundGTTDailyAnalysisLimit(ctx, spec.AppID, spec.UserID, spec.LimitScene)
			if isGTTLockBusyError(out.err) {
				return buildGTTProcessingResponse(spec, ""), http.StatusOK, nil
			}
			return nil, http.StatusBadGateway, out.err
		}
		sendNotify(out.resp.Data)
		return out.resp.Data, out.resp.StatusCode, nil

	case <-fastTimer.C:
		// 超过快返窗口但后台抓取仍在进行中：继续在后台等待完成并触发通知（失败则自动退还日限额），前端立刻收到清晰的 processing 状态卡
		go func() {
			out := <-resultCh
			if out.err != nil {
				RefundGTTDailyAnalysisLimit(context.Background(), spec.AppID, spec.UserID, spec.LimitScene)
				return
			}
			sendNotify(out.resp.Data)
		}()
		return buildGTTProcessingResponse(spec, ""), http.StatusOK, nil

	case <-ctx.Done():
		// 客户端提前断开：后台任务继续完成以预热缓存，失败则自动退还日限额
		go func() {
			out := <-resultCh
			if out.err != nil {
				RefundGTTDailyAnalysisLimit(context.Background(), spec.AppID, spec.UserID, spec.LimitScene)
				return
			}
			sendNotify(out.resp.Data)
		}()
		return buildGTTProcessingResponse(spec, ""), http.StatusOK, nil
	}
}

// handleGTTBatch1 执行 Batch 1（静态运营配置 + 公开只读大盘/榜单/短链解析）切流逻辑。
func handleGTTBatch1(ctx context.Context, client *GTTInternalClient, auth UpstreamAuthContext, path string, params map[string]interface{}) (interface{}, int, error) {
	switch path {
	case "/mini/kf_info":
		data, err := GetGTTKFInfoLocal(auth.AppID)
		return data, http.StatusOK, err

	case "/mini/promotion/config":
		configName := reqParamString(params, "config_name", "name")
		data, err := GetGTTPromotionConfigLocal(auth.AppID, configName)
		return data, http.StatusOK, err

	case "/mini_analysis/rank_list":
		dateStr := reqParamString(params, "date")
		if dateStr == "" {
			dateStr = defaultGTTRankDate()
		}
		resp, err := client.DoJSON(ctx, http.MethodGet, "/internal/v1/ranks/daily", nil, &GTTInternalClientOptions{
			Query: map[string]string{"date": dateStr},
		})
		if err != nil {
			return nil, http.StatusBadGateway, err
		}
		if obj, ok := resp.Data.(map[string]interface{}); ok && obj != nil {
			if _, hasDate := obj["date"]; !hasDate {
				if rd := gttString(obj, "rank_date"); rd != "" {
					obj["date"] = rd
				} else {
					obj["date"] = dateStr
				}
			}
			return obj, resp.StatusCode, nil
		}
		return resp.Data, resp.StatusCode, nil

	case "/mini_analysis/playlist/top_increment":
		limit := reqParamInt(params, 100, "limit")
		if limit <= 0 || limit > 200 {
			limit = 100
		}
		resp, err := client.DoJSON(ctx, http.MethodGet, "/internal/v1/playlists/top-increment", nil, &GTTInternalClientOptions{
			Query: map[string]string{"limit": strconv.Itoa(limit)},
		})
		if err != nil {
			return nil, http.StatusBadGateway, err
		}
		return resp.Data, resp.StatusCode, nil

	case "/mini_analysis/resolve_short_url":
		input := reqParamString(params, "input", "short_url", "url", "query")
		if input == "" {
			return nil, http.StatusBadRequest, domainError("INVALID_ARGUMENT", "input 或 short_url 不能为空")
		}
		resp, err := client.DoJSON(ctx, http.MethodPost, "/internal/v1/utils/resolve-id", map[string]interface{}{
			"input":     input,
			"short_url": input,
		}, nil)
		if err != nil {
			return nil, http.StatusBadGateway, err
		}
		out := map[string]interface{}{
			"code": 0,
			"msg":  "ok",
			"data": resp.Data,
		}
		// 兼容旧版 /mini_analysis/resolve_short_url 顶层直接读取 real_url
		if obj, ok := resp.Data.(map[string]interface{}); ok && obj != nil {
			if realURL := gttString(obj, "real_url", "resolved_url", "url"); realURL != "" {
				out["real_url"] = realURL
			}
		}
		return out, resp.StatusCode, nil

	default:
		return nil, http.StatusNotFound, domainError("NOT_FOUND", "未知 Batch 1 路径: "+path)
	}
}

// GetGTTKFInfoLocal 从本地 PostgreSQL 读取租户客服与榜单更新文案配置（无记录时返回默认配置）。
func GetGTTKFInfoLocal(appID string) (map[string]interface{}, error) {
	wx := "l1ll03"
	img := ""
	updateText := "每日10点"
	updateHour := 10
	if db.DB != nil && strings.TrimSpace(appID) != "" {
		var cfg models.GTTKFConfig
		if err := db.DB.Where("app_id = ?", strings.TrimSpace(appID)).First(&cfg).Error; err == nil {
			if strings.TrimSpace(cfg.WechatID) != "" {
				wx = strings.TrimSpace(cfg.WechatID)
			}
			img = strings.TrimSpace(cfg.QRImage)
			if strings.TrimSpace(cfg.RankingUpdateTimeText) != "" {
				updateText = strings.TrimSpace(cfg.RankingUpdateTimeText)
			}
			if cfg.RankingUpdateHour > 0 {
				updateHour = cfg.RankingUpdateHour
			}
		}
	}
	if img == "" && strings.TrimSpace(appID) != "" {
		if _, alreadyWarned := gttKFMissingImgWarned.LoadOrStore(strings.TrimSpace(appID), true); !alreadyWarned {
			log.Printf("[GTTKF][WARN] 租户 app_id=%s 尚未配置真实客服二维码图片，切流 Batch 1 前请调用后台 POST /api/v1/admin/gtt/kf-config 初始化", strings.TrimSpace(appID))
		}
	}
	return map[string]interface{}{
		"wx":                       wx,
		"img":                      img,
		"ranking_update_time_text": updateText,
		"ranking_update_hour":      updateHour,
	}, nil
}

// SaveGTTKFConfigLocal 创建或更新租户客服配置。
func SaveGTTKFConfigLocal(appID, wechatID, qrImage, updateText string, updateHour int, operator string) (*models.GTTKFConfig, error) {
	if db.DB == nil {
		return nil, errors.New("数据库未初始化")
	}
	appID = strings.TrimSpace(appID)
	if appID == "" {
		return nil, errors.New("app_id 不能为空")
	}
	if strings.TrimSpace(wechatID) == "" {
		wechatID = "l1ll03"
	}
	if strings.TrimSpace(updateText) == "" {
		updateText = "每日10点"
	}
	if updateHour <= 0 || updateHour > 23 {
		updateHour = 10
	}
	now := time.Now()
	var existing models.GTTKFConfig
	err := db.DB.Where("app_id = ?", appID).First(&existing).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		row := models.GTTKFConfig{
			AppID:                 appID,
			WechatID:              strings.TrimSpace(wechatID),
			QRImage:               strings.TrimSpace(qrImage),
			RankingUpdateTimeText: strings.TrimSpace(updateText),
			RankingUpdateHour:     updateHour,
			UpdatedBy:             strings.TrimSpace(operator),
			CreatedAt:             now,
			UpdatedAt:             now,
		}
		if err := db.DB.Create(&row).Error; err != nil {
			return nil, err
		}
		return &row, nil
	}
	if err != nil {
		return nil, err
	}
	existing.WechatID = strings.TrimSpace(wechatID)
	if strings.TrimSpace(qrImage) != "" {
		existing.QRImage = strings.TrimSpace(qrImage)
	}
	existing.RankingUpdateTimeText = strings.TrimSpace(updateText)
	existing.RankingUpdateHour = updateHour
	existing.UpdatedBy = strings.TrimSpace(operator)
	existing.UpdatedAt = now
	if err := db.DB.Save(&existing).Error; err != nil {
		return nil, err
	}
	return &existing, nil
}

// defaultGTTPromotionTabs 返回与原版 gtt_bk 1:1 一致的默认推广配置兜底列表。
func defaultGTTPromotionTabs() []interface{} {
	return []interface{}{
		map[string]interface{}{
			"tab_name": "抖音",
			"title":    "抖音推广服务",
			"content_items": []map[string]interface{}{
				{"type": "text", "content": "平台自营上千个抖音账号，并自研自动化剪辑技术，提供多重音乐剪辑模板。"},
				{"type": "text", "content": "一键产出不重复且经过主流验证的推广视频，实现多城市、多维度的高效分发。"},
				{"type": "text", "content": "我们致力于实现爆发式的视频推广，已成功打造多款爆款音乐和BGM，话题播放量上千万。"},
				{"type": "text", "content": "提供私人一对一服务，根据歌曲特性进行定制化推广，简单高效。"},
			},
			"order":     1,
			"is_active": true,
		},
		map[string]interface{}{
			"tab_name": "快手",
			"title":    "快手推广服务",
			"content_items": []map[string]interface{}{
				{"type": "text", "content": "平台自营上千个快手账号，并自研自动化剪辑技术，提供多重音乐剪辑模板。"},
				{"type": "text", "content": "一键产出不重复且经过主流验证的推广视频，实现多城市、多维度的高效分发。"},
				{"type": "text", "content": "我们致力于实现爆发式的视频推广，已成功打造多款爆款音乐和BGM，话题播放量上千万。"},
				{"type": "text", "content": "提供私人一对一服务，根据歌曲特性进行定制化推广，简单高效。"},
			},
			"order":     2,
			"is_active": true,
		},
		map[string]interface{}{
			"tab_name": "音乐平台",
			"title":    "音乐平台推广",
			"content_items": []map[string]interface{}{
				{"type": "text", "content": "围绕音乐平台内容分发、歌单触达和用户互动提供推广服务。"},
			},
			"order":     3,
			"is_active": true,
		},
		map[string]interface{}{
			"tab_name": "QQ音乐",
			"title":    "QQ音乐推广",
			"content_items": []map[string]interface{}{
				{"type": "text", "content": "在QQ音乐平台内拥有海量推广资源，直接对接官方版权服务推广流程。"},
				{"type": "text", "content": "提供安全、可靠、稳定、高效的歌曲推广，包括口碑维护、粉丝维系等操作。"},
				{"type": "text", "content": "我们还提供多维度、多榜单的上榜服务，助您的音乐脱颖而出。"},
			},
			"order":     4,
			"is_active": true,
		},
		map[string]interface{}{
			"tab_name": "汽水音乐",
			"title":    "汽水音乐推广",
			"content_items": []map[string]interface{}{
				{"type": "text", "content": "在汽水音乐平台内拥有海量推广资源，直接对接官方版权服务推广流程。"},
				{"type": "text", "content": "提供安全、可靠、稳定、高效的歌曲推广，包括口碑维护、粉丝维系等操作。"},
				{"type": "text", "content": "我们还提供多维度、多榜单的上榜服务，助您的音乐脱颖而出。"},
			},
			"order":     5,
			"is_active": true,
		},
		map[string]interface{}{
			"tab_name": "酷狗音乐",
			"title":    "酷狗音乐推广",
			"content_items": []map[string]interface{}{
				{"type": "text", "content": "在酷狗音乐平台内拥有海量推广资源，直接对接官方版权服务推广流程。"},
				{"type": "text", "content": "提供安全、可靠、稳定、高效的歌曲推广，包括口碑维护、粉丝维系等操作。"},
				{"type": "text", "content": "我们还提供多维度、多榜单的上榜服务，助您的音乐脱颖而出。"},
			},
			"order":     6,
			"is_active": true,
		},
	}
}

// filterAndSortGTTPromotionTabs 过滤出 is_active 为 true（缺省视为 true）的推广 Tab 并按 order 升序排序，与原版 gtt_bk 保持一致。
func filterAndSortGTTPromotionTabs(rawTabs []interface{}) []interface{} {
	type orderedTab struct {
		tab   map[string]interface{}
		order int
		idx   int
	}
	active := make([]orderedTab, 0, len(rawTabs))
	for i, item := range rawTabs {
		obj, ok := item.(map[string]interface{})
		if !ok || obj == nil {
			continue
		}
		if rawActive, exists := obj["is_active"]; exists {
			if b, okB := rawActive.(bool); okB && !b {
				continue
			}
		}
		orderVal := 0
		if v, okV := gttToInt(obj["order"]); okV {
			orderVal = v
		}
		active = append(active, orderedTab{tab: obj, order: orderVal, idx: i})
	}
	sort.SliceStable(active, func(i, j int) bool {
		if active[i].order != active[j].order {
			return active[i].order < active[j].order
		}
		return active[i].idx < active[j].idx
	})
	out := make([]interface{}, 0, len(active))
	for _, item := range active {
		out = append(out, item.tab)
	}
	return out
}

// GetGTTPromotionConfigLocal 从本地 PostgreSQL 读取推广页 Tab 配置（兼容旧版响应结构，过滤未激活 Tab 并按 order 排序）。
func GetGTTPromotionConfigLocal(appID, configName string) (map[string]interface{}, error) {
	if db.DB == nil {
		return map[string]interface{}{"code": 0, "data": map[string]interface{}{"config_name": "default", "tabs": defaultGTTPromotionTabs()}}, nil
	}
	cleanAppID := strings.TrimSpace(appID)
	var cfg models.GTTPromotionConfig
	var err error
	if strings.TrimSpace(configName) != "" {
		err = db.DB.Where("app_id = ? AND config_name = ? AND is_active = true", cleanAppID, strings.TrimSpace(configName)).First(&cfg).Error
	} else {
		err = db.DB.Where("app_id = ? AND is_default = true AND is_active = true", cleanAppID).First(&cfg).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			err = db.DB.Where("app_id = ? AND is_active = true", cleanAppID).Order("id ASC").First(&cfg).Error
		}
	}
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return map[string]interface{}{
			"code": 0,
			"data": map[string]interface{}{
				"config_name": "default",
				"tabs":        defaultGTTPromotionTabs(),
			},
		}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("查询推广配置失败: %w", err)
	}
	var rawTabs []interface{}
	_ = json.Unmarshal([]byte(cfg.Tabs), &rawTabs)
	tabs := filterAndSortGTTPromotionTabs(rawTabs)
	return map[string]interface{}{
		"code": 0,
		"data": map[string]interface{}{
			"config_name": cfg.ConfigName,
			"description": cfg.Description,
			"tabs":        tabs,
			"is_default":  cfg.IsDefault,
			"is_active":   cfg.IsActive,
		},
	}, nil
}

// handleGTTBatch2 执行 Batch 2（无状态核心分析 + 每日限流/权限点门控 + 歌单工单）切流逻辑。
func handleGTTBatch2(ctx context.Context, client *GTTInternalClient, auth UpstreamAuthContext, path string, params map[string]interface{}) (interface{}, int, error) {
	if err := requireGTTLogin(auth); err != nil {
		return nil, http.StatusUnauthorized, err
	}
	actorID, _ := EnsureGTTActorID(auth.AppID, auth.UserID, auth.OpenID)

	switch path {
	case "/mini_analysis/u/analyze_song":
		query := reqParamString(params, "query", "song_id", "id")
		if query == "" {
			return nil, http.StatusBadRequest, domainError("INVALID_ARGUMENT", "歌曲查询参数 query 不能为空")
		}
		snap, err := GetGTTUserEntitlementSnapshot(auth.AppID, auth.UserID)
		if err != nil {
			return nil, http.StatusInternalServerError, err
		}
		if err := CheckAndConsumeGTTDailyAnalysisLimit(ctx, auth.AppID, auth.UserID, "analysis", snap.IsVIP); err != nil {
			return nil, http.StatusBadRequest, err
		}
		resp, err := client.DoJSON(ctx, http.MethodPost, "/internal/v1/songs/analyze", map[string]interface{}{
			"query": query,
		}, &GTTInternalClientOptions{ActorID: actorID})
		if err != nil {
			RefundGTTDailyAnalysisLimit(ctx, auth.AppID, auth.UserID, "analysis")
			return nil, http.StatusBadGateway, err
		}
		return resp.Data, resp.StatusCode, nil

	case "/mini_analysis/u/song_detail", "/mini_analysis/song_detail":
		songID, idErr := resolveGTTNetEaseNumericID(ctx, client, reqParamString(params, "song_id", "id", "q"), "歌曲ID")
		if idErr != nil {
			return nil, http.StatusBadRequest, idErr
		}
		snap, err := GetGTTUserEntitlementSnapshot(auth.AppID, auth.UserID)
		if err != nil {
			return nil, http.StatusInternalServerError, err
		}
		startDate, endDate := defaultGTTSevenDayRange(reqParamString(params, "start_date"), reqParamString(params, "end_date"))
		includeTrend := "false"
		if snap.ActiveAccess[models.GTTAccessSongTrendDetail] {
			includeTrend = "true"
		}
		resp, err := client.DoJSON(ctx, http.MethodGet, "/internal/v1/songs/"+songID+"/metrics", nil, &GTTInternalClientOptions{
			ActorID: actorID,
			Query: map[string]string{
				"start_date":           startDate,
				"end_date":             endDate,
				"include_trend_detail": includeTrend,
			},
		})
		if err != nil {
			return nil, http.StatusBadGateway, err
		}
		return resp.Data, resp.StatusCode, nil

	case "/mini_analysis/u/playlist/search":
		query := reqParamString(params, "query", "keyword", "playlist_id")
		if query == "" {
			return nil, http.StatusBadRequest, domainError("INVALID_ARGUMENT", "搜索关键词 query 不能为空")
		}
		autoEnqueue := reqParamString(params, "auto_enqueue")
		if autoEnqueue == "" {
			autoEnqueue = "true"
		}
		resp, err := client.DoJSON(ctx, http.MethodGet, "/internal/v1/playlists/search", nil, &GTTInternalClientOptions{
			ActorID: actorID,
			Query: map[string]string{
				"query":        query,
				"auto_enqueue": autoEnqueue,
			},
		})
		if err != nil {
			return nil, http.StatusBadGateway, err
		}
		return resp.Data, resp.StatusCode, nil

	case "/mini_analysis/u/playlist/detail_analyze", "/mini_analysis/playlist/detail_analyze":
		playlistID, idErr := resolveGTTNetEaseNumericID(ctx, client, reqParamString(params, "playlist_id", "id", "query", "q"), "歌单ID")
		if idErr != nil {
			return nil, http.StatusBadRequest, idErr
		}
		snap, err := GetGTTUserEntitlementSnapshot(auth.AppID, auth.UserID)
		if err != nil {
			return nil, http.StatusInternalServerError, err
		}
		if err := CheckAndConsumeGTTDailyAnalysisLimit(ctx, auth.AppID, auth.UserID, "analysis", snap.IsVIP); err != nil {
			return nil, http.StatusBadRequest, err
		}
		q := map[string]string{}
		if d := reqParamString(params, "date"); d != "" {
			q["date"] = d
		}
		resp, err := client.DoJSON(ctx, http.MethodGet, "/internal/v1/playlists/"+playlistID+"/detail", nil, &GTTInternalClientOptions{
			ActorID: actorID,
			Query:   q,
		})
		if err != nil {
			RefundGTTDailyAnalysisLimit(ctx, auth.AppID, auth.UserID, "analysis")
			return nil, http.StatusBadGateway, err
		}
		return resp.Data, resp.StatusCode, nil

	case "/mini_analysis/u/playlist/analyze_advanced", "/mini_analysis/playlist/analyze_advanced":
		// 前置强校验 VIP 会员资格
		if _, err := RequireGTTVIP(auth.AppID, auth.UserID); err != nil {
			return nil, http.StatusBadRequest, err
		}
		playlistID, idErr := resolveGTTNetEaseNumericID(ctx, client, reqParamString(params, "playlist_id", "id", "q"), "歌单ID")
		if idErr != nil {
			return nil, http.StatusBadRequest, idErr
		}
		startDate, endDate := defaultGTTSevenDayRange(reqParamString(params, "start_date"), reqParamString(params, "end_date"))
		resp, err := client.DoJSON(ctx, http.MethodGet, "/internal/v1/playlists/"+playlistID+"/history", nil, &GTTInternalClientOptions{
			ActorID: actorID,
			Query: map[string]string{
				"start_date": startDate,
				"end_date":   endDate,
			},
		})
		if err != nil {
			return nil, http.StatusBadGateway, err
		}
		// 兼容旧版：直接返回 items 数组或含 items 的 map，交由 adaptGTTPlaylistAnalyzeAdvanced 处理
		if obj, ok := resp.Data.(map[string]interface{}); ok && obj != nil {
			if items, okArr := obj["items"].([]interface{}); okArr {
				return items, resp.StatusCode, nil
			}
		}
		return resp.Data, resp.StatusCode, nil

	case "/mini_analysis/u/playlist/check_monitored", "/mini_analysis/u/playlist/check_monitored_batch":
		singleID := reqParamString(params, "playlist_id", "id")
		ids := reqParamStringSlice(params, "playlist_ids", "ids")
		if len(ids) == 0 && singleID != "" {
			ids = []string{singleID}
		}
		if len(ids) == 0 {
			return nil, http.StatusBadRequest, domainError("INVALID_ARGUMENT", "playlist_id 或 playlist_ids 不能为空")
		}
		resp, err := client.DoJSON(ctx, http.MethodPost, "/internal/v1/playlists/monitor/check", map[string]interface{}{
			"playlist_ids": ids,
		}, &GTTInternalClientOptions{ActorID: actorID})
		if err != nil {
			return nil, http.StatusBadGateway, err
		}
		// 单查路由兼容旧字段 is_monitored；批量路由同时补齐 data 与 items 兼容旧版调用方
		if obj, ok := resp.Data.(map[string]interface{}); ok && obj != nil {
			if path == "/mini_analysis/u/playlist/check_monitored" {
				if items, okArr := obj["items"].([]interface{}); okArr && len(items) > 0 {
					if first, okFirst := items[0].(map[string]interface{}); okFirst {
						return first, resp.StatusCode, nil
					}
				}
			}
			if items, okArr := obj["items"].([]interface{}); okArr {
				if _, hasData := obj["data"]; !hasData {
					obj["data"] = items
				}
			}
		}
		return resp.Data, resp.StatusCode, nil

	case "/mini_analysis/u/playlist/force_add_stable":
		if _, err := RequireGTTAccess(auth.AppID, auth.UserID, models.GTTAccessUserPlaylistDataAnalysis, "用户歌单数据分析"); err != nil {
			return nil, http.StatusForbidden, err
		}
		playlistID, idErr := resolveGTTNetEaseNumericID(ctx, client, reqParamString(params, "playlist_id", "id", "q"), "歌单ID")
		if idErr != nil {
			return nil, http.StatusBadRequest, idErr
		}
		if err := CheckAndConsumeGTTDailyAnalysisLimit(ctx, auth.AppID, auth.UserID, "access_user_playlist", true); err != nil {
			return nil, http.StatusBadRequest, err
		}
		resp, err := client.DoJSON(ctx, http.MethodPost, "/internal/v1/playlists/"+playlistID+"/monitor/force", map[string]interface{}{
			"actor_id": actorID,
		}, &GTTInternalClientOptions{ActorID: actorID})
		if err != nil {
			RefundGTTDailyAnalysisLimit(ctx, auth.AppID, auth.UserID, "access_user_playlist")
			return nil, http.StatusBadGateway, err
		}
		return resp.Data, resp.StatusCode, nil

	case "/mini_analysis/u/artist/songs_data", "/mini_analysis/artist/songs_data":
		if _, err := RequireGTTAccess(auth.AppID, auth.UserID, models.GTTAccessArtistDataAnalysis, "歌手数据分析"); err != nil {
			return nil, http.StatusForbidden, err
		}
		artistID, idErr := resolveGTTNetEaseNumericID(ctx, client, reqParamString(params, "artist_id", "id", "q", "query"), "歌手ID")
		if idErr != nil {
			return nil, http.StatusBadRequest, idErr
		}
		if err := CheckAndConsumeGTTDailyAnalysisLimit(ctx, auth.AppID, auth.UserID, "access_artist", true); err != nil {
			return nil, http.StatusBadRequest, err
		}
		startDate, endDate := defaultGTTSevenDayRange(reqParamString(params, "start_date"), reqParamString(params, "end_date"))
		return executeGTTAsyncAggregatedFetch(ctx, client, gttAsyncAggFetchSpec{
			AppID:           auth.AppID,
			UserID:          auth.UserID,
			OpenID:          auth.OpenID,
			ActorID:         actorID,
			LimitScene:      "access_artist",
			InternalPath:    "/internal/v1/artists/" + artistID + "/songs-metrics",
			IDField:         "artist_id",
			TargetID:        artistID,
			StartDate:       startDate,
			EndDate:         endDate,
			EntityLabel:     "歌手",
			NotifyTaskName:  "歌手数据分析",
			NotifyPage:      fmt.Sprintf("pages/dynamic/index?page_id=artist_search&artist_id=%s&start_date=%s&end_date=%s", artistID, startDate, endDate),
			NotifyKeyPrefix: "artist_data",
		})

	case "/mini_analysis/u/user/playlists_data", "/mini_analysis/user/playlists_data":
		if _, err := RequireGTTAccess(auth.AppID, auth.UserID, models.GTTAccessUserPlaylistDataAnalysis, "用户歌单数据分析"); err != nil {
			return nil, http.StatusForbidden, err
		}
		neteaseUID, idErr := resolveGTTNetEaseNumericID(ctx, client, reqParamString(params, "user_id", "netease_user_id", "id", "q", "query"), "网易云用户ID")
		if idErr != nil {
			return nil, http.StatusBadRequest, idErr
		}
		if err := CheckAndConsumeGTTDailyAnalysisLimit(ctx, auth.AppID, auth.UserID, "access_user_playlist", true); err != nil {
			return nil, http.StatusBadRequest, err
		}
		startDate, endDate := defaultGTTSevenDayRange(reqParamString(params, "start_date"), reqParamString(params, "end_date"))
		return executeGTTAsyncAggregatedFetch(ctx, client, gttAsyncAggFetchSpec{
			AppID:           auth.AppID,
			UserID:          auth.UserID,
			OpenID:          auth.OpenID,
			ActorID:         actorID,
			LimitScene:      "access_user_playlist",
			InternalPath:    "/internal/v1/netease-users/" + neteaseUID + "/playlists-metrics",
			IDField:         "user_id",
			TargetID:        neteaseUID,
			StartDate:       startDate,
			EndDate:         endDate,
			EntityLabel:     "用户歌单",
			NotifyTaskName:  "用户歌单分析",
			NotifyPage:      fmt.Sprintf("pages/dynamic/index?page_id=user_search&user_id=%s&start_date=%s&end_date=%s", neteaseUID, startDate, endDate),
			NotifyKeyPrefix: "user_playlist_data",
		})

	case "/mini_analysis/u/user/monitor_all_playlists":
		if _, err := RequireGTTAccess(auth.AppID, auth.UserID, models.GTTAccessUserPlaylistDataAnalysis, "用户歌单数据分析"); err != nil {
			return nil, http.StatusForbidden, err
		}
		neteaseUID, idErr := resolveGTTNetEaseNumericID(ctx, client, reqParamString(params, "user_id", "netease_user_id", "id", "q", "query"), "网易云用户ID")
		if idErr != nil {
			return nil, http.StatusBadRequest, idErr
		}
		if err := CheckAndConsumeGTTDailyAnalysisLimit(ctx, auth.AppID, auth.UserID, "access_user_playlist", true); err != nil {
			return nil, http.StatusBadRequest, err
		}
		minPlay := int64(reqParamInt(params, 1000, "min_play_count"))
		monitorBody := map[string]interface{}{
			"actor_id":       actorID,
			"min_play_count": minPlay,
		}
		if cb := gttWebhookCallbackURL(); cb != "" {
			monitorBody["callback_url"] = cb
		}
		resp, err := client.DoJSON(ctx, http.MethodPost, "/internal/v1/netease-users/"+neteaseUID+"/playlists/monitor-all", monitorBody, &GTTInternalClientOptions{ActorID: actorID})
		if err != nil {
			RefundGTTDailyAnalysisLimit(ctx, auth.AppID, auth.UserID, "access_user_playlist")
			return nil, http.StatusBadGateway, err
		}
		// 登记异步任务，供 Webhook 回调更新状态
		if obj, ok := resp.Data.(map[string]interface{}); ok && db.DB != nil {
			if jobID := gttString(obj, "job_id"); jobID != "" {
				now := time.Now()
				_ = db.DB.Create(&models.GTTAsyncJob{
					JobID:     jobID,
					AppID:     auth.AppID,
					UserID:    auth.UserID,
					ActorID:   actorID,
					Ability:   models.GTTAbilityPlaylistMonitor,
					TargetID:  neteaseUID,
					Status:    models.GTTJobStatusRunning,
					CreatedAt: now,
					UpdatedAt: now,
				}).Error
			}
		}
		return resp.Data, resp.StatusCode, nil

	case "/mini_analysis/u/playlist/contact":
		playlistID := reqParamString(params, "play_list_id", "playlist_id", "id")
		if playlistID == "" {
			return nil, http.StatusBadRequest, domainError("INVALID_ARGUMENT", "play_list_id 不能为空")
		}
		if db.DB != nil {
			now := time.Now()
			ticket := models.GTTPlaylistContactTicket{
				AppID:      auth.AppID,
				UserID:     auth.UserID,
				LegacyUID:  actorID,
				PlaylistID: playlistID,
				Status:     "pending",
				Remark:     reqParamString(params, "remark", "note"),
				CreatedAt:  now,
				UpdatedAt:  now,
			}
			if err := db.DB.Create(&ticket).Error; err != nil {
				return nil, http.StatusInternalServerError, fmt.Errorf("提交歌单联系工单失败: %w", err)
			}
			return map[string]interface{}{
				"code":      0,
				"msg":       "提交成功，客服将尽快跟进",
				"ticket_id": ticket.ID,
			}, http.StatusOK, nil
		}
		return map[string]interface{}{"code": 0, "msg": "提交成功"}, http.StatusOK, nil

	default:
		return nil, http.StatusNotFound, domainError("NOT_FOUND", "未知 Batch 2 路径: "+path)
	}
}

// isGTTResponseFromCache 从 gtt_bk /internal/v1 响应数据中解析 from_cache 布尔标志。
func isGTTResponseFromCache(raw interface{}) bool {
	obj, ok := raw.(map[string]interface{})
	if !ok || obj == nil {
		return false
	}
	if v, ok := obj["from_cache"].(bool); ok {
		return v
	}
	return false
}
