// Package services gtt_batch5_6.go
package services

import (
	"context"
	"errors"
	"fmt"
	"hot_keyword/config"
	"hot_keyword/db"
	"hot_keyword/models"
	"log"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// gttWebhookCallbackURL 返回显式配置的 S2S 内网 Webhook 回调覆盖地址；
// 未显式配置 GTT_WEBHOOK_CALLBACK_URL 时返回空串，由下游 gtt_bk 使用其内网默认 internal_api.webhook_url，
// 严禁从对外公网 PUBLIC_BASE_URL 隐式拼接 /internal/* 地址。
func gttWebhookCallbackURL() string {
	if config.Cfg == nil {
		return ""
	}
	return strings.TrimSpace(config.Cfg.GTTWebhookCallbackURL)
}

// bindGTTPreConsumeLedgerRefID 将预扣配额账本行的 ref_id 从临时请求 ID 回写为真实 job_id，保证按任务 ID 对账可追溯。
func bindGTTPreConsumeLedgerRefID(appID, reqID, jobID string) {
	if db.DB == nil || strings.TrimSpace(appID) == "" || strings.TrimSpace(reqID) == "" || strings.TrimSpace(jobID) == "" {
		return
	}
	if err := db.DB.Model(&models.GTTQuotaLedger{}).
		Where("app_id = ? AND idempotency_key = ?", appID, "consume:pre:"+reqID).
		Update("ref_id", jobID).Error; err != nil {
		log.Printf("[GTTQuota] 回写预扣账本 ref_id 失败: app=%s req_id=%s job_id=%s err=%v", appID, reqID, jobID, err)
	}
}

// normalizeGTTJobDates 解析并去重单次长任务日期入参（支持 date / dates / start_date+end_date，最多 31 天，且须早于北京时间今天）。
func normalizeGTTJobDates(params map[string]interface{}) ([]string, error) {
	return normalizeGTTJobDatesAt(params, time.Now())
}

// normalizeGTTJobDatesAt 在指定时刻解析并校验单次长任务日期入参，前置拦截今日及未来日期，避免无效请求产生先扣后退流水。
func normalizeGTTJobDatesAt(params map[string]interface{}, now time.Time) ([]string, error) {
	cst := time.FixedZone("CST", 8*3600)
	todayCST := now.In(cst).Format("2006-01-02")

	seen := make(map[string]struct{})
	out := make([]string, 0)
	addDate := func(raw string) error {
		d := strings.TrimSpace(raw)
		if d == "" {
			return nil
		}
		if _, err := time.Parse("2006-01-02", d); err != nil {
			return fmt.Errorf("日期格式错误（需 YYYY-MM-DD）: %s", d)
		}
		if d >= todayCST {
			return fmt.Errorf("仅支持查询历史日期（须早于今天 %s）: %s", todayCST, d)
		}
		if _, dup := seen[d]; !dup {
			seen[d] = struct{}{}
			out = append(out, d)
		}
		return nil
	}

	if list := reqParamStringSlice(params, "dates"); len(list) > 0 {
		for _, item := range list {
			if err := addDate(item); err != nil {
				return nil, err
			}
		}
	} else if single := reqParamString(params, "date"); single != "" {
		if err := addDate(single); err != nil {
			return nil, err
		}
	} else {
		startStr := reqParamString(params, "start_date")
		endStr := reqParamString(params, "end_date")
		if startStr != "" || endStr != "" {
			if startStr == "" {
				startStr = endStr
			}
			if endStr == "" {
				endStr = startStr
			}
			st, err1 := time.Parse("2006-01-02", startStr)
			et, err2 := time.Parse("2006-01-02", endStr)
			if err1 != nil || err2 != nil || et.Before(st) {
				return nil, errors.New("start_date 或 end_date 日期区间非法")
			}
			for cur := st; !cur.After(et); cur = cur.AddDate(0, 0, 1) {
				if err := addDate(cur.Format("2006-01-02")); err != nil {
					return nil, err
				}
				if len(out) > 31 {
					return nil, errors.New("单次选择日期不能超过 31 天")
				}
			}
		}
	}

	if len(out) == 0 {
		out = append(out, now.In(cst).AddDate(0, 0, -1).Format("2006-01-02"))
	}
	if len(out) > 31 {
		return nil, errors.New("单次选择日期不能超过 31 天")
	}
	sort.Strings(out)
	return out, nil
}

// handleGTTBatch5 执行 Batch 5（单次配额账本 + 溯源报告/歌单导出长任务 + 任务完成授权累次）切流逻辑。
func handleGTTBatch5(ctx context.Context, client *GTTInternalClient, auth UpstreamAuthContext, path string, params map[string]interface{}) (interface{}, int, error) {
	// 公开分享详情路由不强要求登录，但同样校验报告能力类型与当前路由一致（防跨类型混查）
	if path == "/mini_analysis/song_trace_report/detail" || path == "/mini_analysis/playlist_export/detail" {
		jobID, idErr := sanitizeGTTPathSegment(reqParamString(params, "report_id", "job_id", "id"), "report_id")
		if idErr != nil {
			return nil, http.StatusBadRequest, idErr
		}
		expectedAbility := models.GTTAbilitySongTraceReport
		if path == "/mini_analysis/playlist_export/detail" {
			expectedAbility = models.GTTAbilityPlaylistExport
		}
		resp, err := client.DoJSON(ctx, http.MethodGet, "/internal/v1/jobs/"+jobID+"/result", nil, nil)
		if err != nil {
			return nil, http.StatusBadGateway, err
		}
		if err := verifyGTTJobResponseAbility(resp.Data, expectedAbility); err != nil {
			return nil, http.StatusForbidden, err
		}
		return resp.Data, resp.StatusCode, nil
	}

	if err := requireGTTLogin(auth); err != nil {
		return nil, http.StatusUnauthorized, err
	}
	actorID, _ := EnsureGTTActorID(auth.AppID, auth.UserID, auth.OpenID)
	quotaSvc := NewGTTQuotaService()

	switch path {
	case "/mini_analysis/u/task_complete/add_auth":
		tmplID := reqParamString(params, "tmpl_id", "template_id")
		if tmplID == "" {
			tmplID = gttTmplTaskComplete
		} else if tmplID != gttTmplTaskComplete {
			return nil, http.StatusBadRequest, domainError("INVALID_ARGUMENT", "任务完成通知授权仅支持任务完成模板 ID")
		}
		cnt, err := NewGTTSubscribeMsgService().AddAuth(auth.AppID, auth.UserID, tmplID)
		if err != nil {
			return nil, http.StatusInternalServerError, err
		}
		return map[string]interface{}{
			"code":       0,
			"msg":        "任务完成通知授权已记录",
			"auth_count": cnt,
		}, http.StatusOK, nil

	case "/mini_analysis/u/song_trace_report/status":
		balance, err := quotaSvc.GetBalance(auth.AppID, auth.UserID, models.GTTAbilitySongTraceReport)
		if err != nil {
			return nil, http.StatusInternalServerError, err
		}
		resp, err := client.DoJSON(ctx, http.MethodGet, "/internal/v1/jobs", nil, &GTTInternalClientOptions{
			ActorID: actorID,
			Query: map[string]string{
				"actor_id": actorID,
				"ability":  models.GTTAbilitySongTraceReport,
				"limit":    "50",
			},
		})
		if err != nil {
			return nil, http.StatusBadGateway, err
		}
		reports := extractJobListItems(resp.Data)
		return map[string]interface{}{
			"code":                   0,
			"available_report_count": balance,
			"quota_balance":          balance,
			"reports":                reports,
		}, http.StatusOK, nil

	case "/mini_analysis/u/song_trace_report/create", "/mini_analysis/u/song/trace_source":
		// 严格对齐原 gtt_bk：旧兼容路由 /song/trace_source 需校验 song_source_analysis 权限点
		if path == "/mini_analysis/u/song/trace_source" {
			if _, err := RequireGTTAccess(auth.AppID, auth.UserID, models.GTTAccessSongSourceAnalysis, "歌曲溯源"); err != nil {
				return nil, http.StatusForbidden, err
			}
		}
		songID := reqParamString(params, "song_id", "id", "query")
		if songID == "" {
			return nil, http.StatusBadRequest, domainError("INVALID_ARGUMENT", "song_id 不能为空")
		}
		// 若输入包含分享链接/短链，提前通过统一解析器提取纯数字 song_id，无效文本直接 400 避免产生先扣后退流水
		if !gttPureDigitsPattern.MatchString(songID) {
			resolvedID, resolveErr := resolveGTTNetEaseNumericID(ctx, client, songID, "song_id")
			if resolveErr != nil {
				return nil, http.StatusBadRequest, resolveErr
			}
			songID = resolvedID
		}
		dates, dateErr := normalizeGTTJobDates(params)
		if dateErr != nil {
			return nil, http.StatusBadRequest, domainError("INVALID_ARGUMENT", dateErr.Error())
		}
		cost := int64(len(dates))
		reqID := "trace_" + uuid.NewString()

		// Step 1：在同一数据库事务中原子执行「行锁预扣配额 + 预登记 GTTAsyncJob」，
		// 彻底消除“已扣额但任务登记失败”导致的 Webhook 孤儿丢弃与永久漏退额风险。
		nowPre := time.Now()
		preJob := &models.GTTAsyncJob{
			JobID:     reqID,
			AppID:     auth.AppID,
			UserID:    auth.UserID,
			ActorID:   actorID,
			Ability:   models.GTTAbilitySongTraceReport,
			TargetID:  songID,
			Dates:     marshalJSONString(dates, "[]"),
			CostQuota: cost,
			Status:    models.GTTJobStatusRunning,
			CreatedAt: nowPre,
			UpdatedAt: nowPre,
		}
		balanceAfter, consumeErr := quotaSvc.ConsumeQuotaWithJobTx(
			auth.AppID, auth.UserID, models.GTTAbilitySongTraceReport, cost,
			reqID, "consume:pre:"+reqID, fmt.Sprintf("歌曲溯源报告 song_id=%s (%d天)", songID, cost), preJob,
		)
		if consumeErr != nil {
			return nil, http.StatusBadRequest, consumeErr
		}

		// Step 2：调用 gtt_bk 提交无配额异步任务（透传确定性 job_id=reqID 以便网络超时后精准查单对账）
		reqBody := map[string]interface{}{
			"job_id":   reqID,
			"actor_id": actorID,
			"song_id":  songID,
			"dates":    dates,
		}
		if cb := gttWebhookCallbackURL(); cb != "" {
			reqBody["callback_url"] = cb
		}
		resp, callErr := client.DoJSON(ctx, http.MethodPost, "/internal/v1/jobs/song-trace-reports", reqBody, &GTTInternalClientOptions{
			RequestID: reqID,
			ActorID:   actorID,
		})
		// Step 3：失败分诊 —— 明确业务拒绝走统一 RefundQuotaByJobID 退额；若为网络传输/超时不确定态，先按确定 job_id 查单防误退额
		if callErr != nil || resp.StatusCode != http.StatusAccepted {
			confirmedAccepted := false
			uncertainPending := false
			if callErr != nil && isGTTUncertainTransportErr(callErr) {
				probeCtx, cancelProbe := context.WithTimeout(context.Background(), 5*time.Second)
				probeResp, probeErr := client.DoJSON(probeCtx, http.MethodGet, "/internal/v1/jobs/"+reqID, nil, &GTTInternalClientOptions{
					ActorID: actorID,
					Timeout: 5 * time.Second,
				})
				cancelProbe()
				if probeErr == nil && probeResp != nil && probeResp.StatusCode == http.StatusOK {
					// 严格校验探查返回的任务终态：仅 queued/running/ready 视为下游已成功承接；
					// 若下游已快速失败（failed），则不得误判建单成功，应立即触发退额并返回明确失败提示。
					remoteStatus := ""
					if metaObj, okM := probeResp.Data.(map[string]interface{}); okM && metaObj != nil {
						remoteStatus = strings.ToLower(strings.TrimSpace(gttString(metaObj, "status")))
					}
					switch remoteStatus {
					case models.GTTJobStatusQueued, models.GTTJobStatusRunning, models.GTTJobStatusReady:
						resp = probeResp
						callErr = nil
						confirmedAccepted = true
					case models.GTTJobStatusFailed:
						callErr = domainError("UPSTREAM_ERROR", "歌曲溯源任务生成失败，配额已自动退还")
					default:
						uncertainPending = true
					}
				} else if probeErr != nil && !isGTTDomainErrorCode(probeErr, "NOT_FOUND") {
					// 二次探查仍不可达，本地 GTTAsyncJob 已在 Step 1 原子入库，交由 PollPendingGTTAsyncJobs 延迟确认终态与退额
					uncertainPending = true
				}
			}

			if uncertainPending {
				return nil, http.StatusBadGateway, domainError("UPSTREAM_ERROR", "提交溯源任务超时，系统正在自动核对状态，如未创建成功配额将自动退还")
			}

			if !confirmedAccepted {
				_, _ = quotaSvc.RefundQuotaByJobID(reqID, "提交歌曲溯源任务失败自动退额")
				if callErr != nil {
					return nil, http.StatusBadGateway, callErr
				}
				return nil, http.StatusBadGateway, domainError("UPSTREAM_ERROR", fmt.Sprintf("溯源任务未返回 202（HTTP %d），配额已自动退还", resp.StatusCode))
			}
		}

		// Step 4：更新本地任务元数据（target_name 等），并兼容返回 meta/message 字段
		jobID := reqID
		targetName := ""
		var respOut map[string]interface{}
		if obj, ok := resp.Data.(map[string]interface{}); ok && obj != nil {
			if remoteID := gttString(obj, "job_id", "report_id"); remoteID != "" {
				jobID = remoteID
			}
			targetName = gttString(obj, "target_name")
			metaCopy := make(map[string]interface{}, len(obj))
			for k, v := range obj {
				metaCopy[k] = v
			}
			obj["available_report_count"] = balanceAfter
			if _, hasMeta := obj["meta"]; !hasMeta {
				obj["meta"] = metaCopy
			}
			if _, hasMsg := obj["message"]; !hasMsg {
				obj["message"] = "歌曲溯源任务已提交，生成完成后将自动通知"
			}
			respOut = obj
		}
		if db.DB != nil && jobID != "" {
			if jobID != reqID {
				bindGTTPreConsumeLedgerRefID(auth.AppID, reqID, jobID)
			}
			updates := map[string]interface{}{
				"updated_at": time.Now(),
			}
			if jobID != reqID {
				updates["job_id"] = jobID
			}
			if targetName != "" {
				updates["target_name"] = targetName
			}
			_ = db.DB.Model(&models.GTTAsyncJob{}).Where("job_id = ?", reqID).Updates(updates).Error
		}
		if respOut != nil {
			return respOut, http.StatusOK, nil
		}
		return resp.Data, http.StatusOK, nil

	case "/mini_analysis/u/song_trace_report/detail", "/mini_analysis/u/playlist_export/detail":
		jobID, idErr := sanitizeGTTPathSegment(reqParamString(params, "report_id", "job_id", "id"), "report_id")
		if idErr != nil {
			return nil, http.StatusBadRequest, idErr
		}
		expectedAbility := models.GTTAbilitySongTraceReport
		if path == "/mini_analysis/u/playlist_export/detail" {
			expectedAbility = models.GTTAbilityPlaylistExport
		}
		localOwned, err := verifyGTTUserJobOwnership(auth.AppID, auth.UserID, jobID, expectedAbility)
		if err != nil {
			return nil, http.StatusForbidden, err
		}
		// 对切流前历史旧报告（本地 gtt_async_jobs 无记录），先查下游任务元数据（保留真实 actor_id 与 ability）执行 Fail-Closed 归属校验，防 IDOR 越权
		if !localOwned {
			metaResp, metaErr := client.DoJSON(ctx, http.MethodGet, "/internal/v1/jobs/"+jobID, nil, &GTTInternalClientOptions{
				ActorID: actorID,
			})
			if metaErr != nil {
				return nil, http.StatusBadGateway, metaErr
			}
			if err := verifyGTTJobResponseAbility(metaResp.Data, expectedAbility); err != nil {
				return nil, http.StatusForbidden, err
			}
			if err := verifyGTTLegacyReportActorOwnership(metaResp.Data, actorID); err != nil {
				return nil, http.StatusForbidden, err
			}
		}
		resp, err := client.DoJSON(ctx, http.MethodGet, "/internal/v1/jobs/"+jobID+"/result", nil, &GTTInternalClientOptions{
			ActorID: actorID,
		})
		if err != nil {
			return nil, http.StatusBadGateway, err
		}
		if err := verifyGTTJobResponseAbility(resp.Data, expectedAbility); err != nil {
			return nil, http.StatusForbidden, err
		}
		return resp.Data, resp.StatusCode, nil

	case "/mini_analysis/u/playlist_export/status":
		balance, err := quotaSvc.GetBalance(auth.AppID, auth.UserID, models.GTTAbilityPlaylistExport)
		if err != nil {
			return nil, http.StatusInternalServerError, err
		}
		resp, err := client.DoJSON(ctx, http.MethodGet, "/internal/v1/jobs", nil, &GTTInternalClientOptions{
			ActorID: actorID,
			Query: map[string]string{
				"actor_id": actorID,
				"ability":  models.GTTAbilityPlaylistExport,
				"limit":    "50",
			},
		})
		if err != nil {
			return nil, http.StatusBadGateway, err
		}
		reports := extractJobListItems(resp.Data)
		return map[string]interface{}{
			"code":                   0,
			"available_export_count": balance,
			"quota_balance":          balance,
			"reports":                reports,
		}, http.StatusOK, nil

	case "/mini_analysis/u/playlist_export/create":
		playlistID := reqParamString(params, "playlist_id", "id", "query")
		if playlistID == "" {
			return nil, http.StatusBadRequest, domainError("INVALID_ARGUMENT", "playlist_id 不能为空")
		}
		// 若输入包含分享链接/短链，在预扣配额前统一提取纯数字 playlist_id，无效文本直接 400 避免产生冗余扣退流水
		if !gttPureDigitsPattern.MatchString(playlistID) {
			resolvedID, resolveErr := resolveGTTNetEaseNumericID(ctx, client, playlistID, "playlist_id")
			if resolveErr != nil {
				return nil, http.StatusBadRequest, resolveErr
			}
			playlistID = resolvedID
		}
		dates, dateErr := normalizeGTTJobDates(params)
		if dateErr != nil {
			return nil, http.StatusBadRequest, domainError("INVALID_ARGUMENT", dateErr.Error())
		}
		cost := int64(len(dates))
		reqID := "export_" + uuid.NewString()

		// Step 1：在同一数据库事务中原子预扣配额 + 预登记 GTTAsyncJob（支持超时对账与防误退额）
		nowPre := time.Now()
		preJob := &models.GTTAsyncJob{
			JobID:     reqID,
			AppID:     auth.AppID,
			UserID:    auth.UserID,
			ActorID:   actorID,
			Ability:   models.GTTAbilityPlaylistExport,
			TargetID:  playlistID,
			Dates:     marshalJSONString(dates, "[]"),
			CostQuota: cost,
			Status:    models.GTTJobStatusRunning,
			CreatedAt: nowPre,
			UpdatedAt: nowPre,
		}
		balanceAfter, consumeErr := quotaSvc.ConsumeQuotaWithJobTx(
			auth.AppID, auth.UserID, models.GTTAbilityPlaylistExport, cost,
			reqID, "consume:pre:"+reqID, fmt.Sprintf("歌单数据导出 playlist_id=%s (%d天)", playlistID, cost), preJob,
		)
		if consumeErr != nil {
			return nil, http.StatusBadRequest, consumeErr
		}

		// Step 2：同步调用 gtt_bk 生成并缓存 30 天导出报告（透传确定性 job_id=reqID 以便超时精准查单）
		resp, callErr := client.DoJSON(ctx, http.MethodPost, "/internal/v1/jobs/playlist-exports", map[string]interface{}{
			"job_id":      reqID,
			"actor_id":    actorID,
			"playlist_id": playlistID,
			"dates":       dates,
		}, &GTTInternalClientOptions{
			RequestID: reqID,
			ActorID:   actorID,
			Timeout:   gttInternalLongTimeout,
		})
		if callErr != nil || resp.StatusCode != http.StatusOK {
			confirmedReady := false
			uncertainPending := false
			if callErr != nil && isGTTUncertainTransportErr(callErr) {
				probeCtx, cancelProbe := context.WithTimeout(context.Background(), 5*time.Second)
				probeResp, probeErr := client.DoJSON(probeCtx, http.MethodGet, "/internal/v1/jobs/"+reqID, nil, &GTTInternalClientOptions{
					ActorID: actorID,
					Timeout: 5 * time.Second,
				})
				cancelProbe()
				if probeErr == nil && probeResp != nil && probeResp.StatusCode == http.StatusOK {
					if metaObj, okM := probeResp.Data.(map[string]interface{}); okM && metaObj != nil {
						remoteStatus := gttString(metaObj, "status")
						switch remoteStatus {
						case models.GTTJobStatusReady:
							// 下游实际已完成生成：严禁误退额，构造与正常成功一致的响应结构
							resp = &GTTInternalResponse{
								StatusCode: http.StatusOK,
								Data: map[string]interface{}{
									"meta": metaObj,
								},
							}
							callErr = nil
							confirmedReady = true
						case models.GTTJobStatusRunning:
							// 下游仍在生成中：交给 PollPendingGTTAsyncJobs 延迟确认终态与退额
							uncertainPending = true
						}
					}
				} else if probeErr != nil && !isGTTDomainErrorCode(probeErr, "NOT_FOUND") {
					// 二次探查仍不可达：保留 running 任务交由后台轮询核对，避免白嫖套利
					uncertainPending = true
				}
			}

			if uncertainPending {
				return nil, http.StatusBadGateway, domainError("UPSTREAM_ERROR", "歌单导出耗时较长，系统正在后台自动核对结果，如未生成成功配额将自动退还")
			}

			if !confirmedReady {
				_, _ = quotaSvc.RefundQuotaByJobID(reqID, "歌单导出失败自动退额")
				if callErr != nil {
					return nil, http.StatusBadGateway, callErr
				}
				return nil, http.StatusBadGateway, domainError("UPSTREAM_ERROR", "歌单导出失败，配额已自动退还")
			}
		}

		jobID := reqID
		targetName := ""
		itemCount := 0
		if obj, ok := resp.Data.(map[string]interface{}); ok && obj != nil {
			if metaObj, okM := obj["meta"].(map[string]interface{}); okM && metaObj != nil {
				if remoteID := gttString(metaObj, "job_id", "report_id"); remoteID != "" {
					jobID = remoteID
				}
				targetName = gttString(metaObj, "target_name")
				itemCount, _ = gttToInt(metaObj["item_count"])
			}
			obj["available_export_count"] = balanceAfter
		}
		if db.DB != nil && jobID != "" {
			if jobID != reqID {
				bindGTTPreConsumeLedgerRefID(auth.AppID, reqID, jobID)
			}
			updates := map[string]interface{}{
				"status":      models.GTTJobStatusReady,
				"target_name": targetName,
				"item_count":  itemCount,
				"updated_at":  time.Now(),
			}
			if jobID != reqID {
				updates["job_id"] = jobID
			}
			_ = db.DB.Model(&models.GTTAsyncJob{}).Where("job_id = ?", reqID).Updates(updates).Error
		}
		// 异步按需发送完成通知
		if jobID != "" {
			go func(appID string, uid int64, oid, jid, tname string, cnt int) {
				bgCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
				defer cancel()
				_ = NewGTTSubscribeMsgService().SendTaskCompleteNotification(
					bgCtx, appID, uid, oid, "歌单数据导出",
					fmt.Sprintf("已导出 %d 条记录", cnt),
					gttPagePlaylistExportDetailPrefix+jid,
					"playlist_export:"+jid,
				)
			}(auth.AppID, auth.UserID, auth.OpenID, jobID, targetName, itemCount)
		}
		return resp.Data, resp.StatusCode, nil

	default:
		return nil, http.StatusNotFound, domainError("NOT_FOUND", "未知 Batch 5 路径: "+path)
	}
}

func extractJobListItems(raw interface{}) []interface{} {
	var items []interface{}
	if obj, ok := raw.(map[string]interface{}); ok && obj != nil {
		if arr, okArr := obj["items"].([]interface{}); okArr {
			items = arr
		}
	} else if arr, ok := raw.([]interface{}); ok {
		items = arr
	}
	if len(items) == 0 {
		return []interface{}{}
	}
	// 对下游通用 JobMeta 字段同步补齐旧版专用别名，确保无论是否经过 SDUI 适配器都能直接读取歌名/歌单名/命中数。
	formatGTTReportItemFields(items)
	return items
}

// verifyGTTUserJobOwnership 校验登录态 /u/ 报告接口访问归属与能力类型一致性：
// 若本地 gtt_async_jobs 已登记该任务，返回 localOwned=true 并严格校验同租户归属（app_id + user_id）及 ability 一致；
// 对于切流前已在旧链路生成的历史报告（本地无记录），返回 localOwned=false，由调用方进一步核验下游报告中的 user_uid/actor_id 归属。
func verifyGTTUserJobOwnership(appID string, userID int64, jobID, expectedAbility string) (bool, error) {
	if db.DB == nil || strings.TrimSpace(jobID) == "" {
		return false, nil
	}
	var job models.GTTAsyncJob
	err := db.DB.Where("job_id = ?", strings.TrimSpace(jobID)).First(&job).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return false, nil
		}
		return false, err
	}
	if strings.TrimSpace(job.AppID) != strings.TrimSpace(appID) || job.UserID != userID {
		return true, domainError("FORBIDDEN", "无权访问他人生成的报告")
	}
	if expectedAbility != "" && job.Ability != "" && job.Ability != expectedAbility {
		return true, domainError("FORBIDDEN", "报告类型与当前接口不匹配")
	}
	return true, nil
}

// verifyGTTLegacyReportActorOwnership 对切流前旧链路生成的历史报告执行 Fail-Closed 归属核验：
// 必须能从任务元数据中提取出非空 user_uid/actor_id 且与当前用户 actorID 严格一致，空值一律拒绝防 IDOR 越权。
func verifyGTTLegacyReportActorOwnership(raw interface{}, actorID string) error {
	actorID = strings.TrimSpace(actorID)
	if actorID == "" {
		return domainError("FORBIDDEN", "无法验证当前用户身份，拒绝访问该报告")
	}
	obj, ok := raw.(map[string]interface{})
	if !ok || obj == nil {
		return domainError("FORBIDDEN", "报告元数据缺失归属信息，拒绝访问")
	}
	ownerUID := strings.TrimSpace(gttString(obj, "user_uid", "actor_id"))
	if ownerUID == "" {
		if meta, okM := obj["meta"].(map[string]interface{}); okM && meta != nil {
			ownerUID = strings.TrimSpace(gttString(meta, "user_uid", "actor_id"))
		}
	}
	if ownerUID == "" || ownerUID != actorID {
		return domainError("FORBIDDEN", "无权访问他人生成的报告")
	}
	return nil
}

// verifyGTTJobResponseAbility 核验下游返回的报告元信息 ability（及无元信息报告的真实结构特征）是否与当前请求路由一致。
// 注意：gtt_bk /internal/v1/jobs/{job_id}/result 直接返回 SongTraceReport 或 PlaylistExportReport，
// 两类报告顶层均可能含 days 字段，且 SongTraceReport 的 song_id 嵌套在 song_info.song_id 中，
// 因此严禁仅以 hasDays 判定为歌单导出报告。
func verifyGTTJobResponseAbility(raw interface{}, expectedAbility string) error {
	if expectedAbility == "" {
		return nil
	}
	obj, ok := raw.(map[string]interface{})
	if !ok || obj == nil {
		return nil
	}
	actual := strings.TrimSpace(gttString(obj, "ability"))
	if actual == "" {
		if meta, okM := obj["meta"].(map[string]interface{}); okM && meta != nil {
			actual = strings.TrimSpace(gttString(meta, "ability"))
		}
	}
	if actual != "" {
		if actual != expectedAbility {
			return domainError("FORBIDDEN", "报告类型与当前接口不匹配")
		}
		return nil
	}
	// 无 ability 元信息时，基于 gtt_bk 真实响应结构特征严格区分两类报告：
	// - SongTraceReport：含 song_info 对象（内含 song_id）或 playlist_sources，兼容顶层 song_id；
	// - PlaylistExportReport：顶层含非空 playlist_id 且不含 song_info / playlist_sources。
	hasTopSongID := strings.TrimSpace(gttString(obj, "song_id")) != ""
	hasSongInfo := false
	if songInfo, okS := obj["song_info"].(map[string]interface{}); okS && len(songInfo) > 0 {
		hasSongInfo = true
	}
	_, hasPlaylistSources := obj["playlist_sources"]
	isTraceShape := hasTopSongID || hasSongInfo || hasPlaylistSources

	hasPlaylistID := strings.TrimSpace(gttString(obj, "playlist_id")) != ""
	isExportShape := hasPlaylistID && !hasSongInfo && !hasPlaylistSources

	switch expectedAbility {
	case models.GTTAbilitySongTraceReport:
		if isExportShape && !isTraceShape {
			return domainError("FORBIDDEN", "报告类型与当前接口不匹配")
		}
	case models.GTTAbilityPlaylistExport:
		if isTraceShape && !isExportShape {
			return domainError("FORBIDDEN", "报告类型与当前接口不匹配")
		}
	}
	return nil
}

// PollPendingGTTAsyncJobs 定时兜底轮询超过 2 分钟仍在 running 状态的溯源与歌单导出长任务，防止 Webhook 丢失或超时挂起导致不退额或不通知。
// 按 updated_at ASC 轮转扫描并刷新探查时间戳消除队头阻塞，并对超过 24 小时的僵尸任务自动超时收口。
func PollPendingGTTAsyncJobs(ctx context.Context) {
	if db.DB == nil {
		return
	}
	now := time.Now()
	bucket := now.UTC().Format("2006010215") + fmt.Sprintf(":%02d", now.UTC().Minute()/2)
	if !acquireGTTCronLock(ctx, "gtt:cron:poll_jobs:"+bucket, 90*time.Second) {
		return
	}
	// 先回收超过 24 小时仍未收到 Webhook 的用户歌单批量监听僵尸任务（无付费配额）
	staleCutoff := now.Add(-24 * time.Hour)
	_ = db.DB.Model(&models.GTTAsyncJob{}).
		Where("status = ? AND ability = ? AND created_at < ?",
			models.GTTJobStatusRunning, models.GTTAbilityPlaylistMonitor, staleCutoff).
		Updates(map[string]interface{}{
			"status":     models.GTTJobStatusFailed,
			"error_msg":  "批量监听任务超时未收到回调，已自动关闭",
			"updated_at": now,
		}).Error

	cutoff := now.Add(-2 * time.Minute)
	var jobs []models.GTTAsyncJob
	if err := db.DB.Where("status = ? AND ability IN ? AND created_at < ?",
		models.GTTJobStatusRunning,
		[]string{models.GTTAbilitySongTraceReport, models.GTTAbilityPlaylistExport},
		cutoff,
	).Order("updated_at ASC").Limit(30).Find(&jobs).Error; err != nil || len(jobs) == 0 {
		return
	}
	quotaSvc := NewGTTQuotaService()
	subSvc := NewGTTSubscribeMsgService()

	for _, job := range jobs {
		client, err := NewGTTInternalClientForTenant(job.AppID)
		if err != nil {
			_ = db.DB.Model(&job).Update("updated_at", time.Now()).Error
			continue
		}
		resp, callErr := client.DoJSON(ctx, http.MethodGet, "/internal/v1/jobs/"+job.JobID, nil, &GTTInternalClientOptions{
			ActorID: job.ActorID,
		})
		if callErr != nil {
			// 若超时登记的任务经下游明确确认不存在（404），执行幂等退额并关闭任务，杜绝配额悬挂
			if isGTTDomainErrorCode(callErr, "NOT_FOUND") {
				_, _ = quotaSvc.RefundQuotaByJobID(job.JobID, "后台轮询确认下游未创建对应任务，已自动退额")
				continue
			}
			// 超过 24 小时仍无法获取结果的异常任务执行超时退额收口；未超时则刷新 updated_at 移至队尾防止队头阻塞
			if job.CreatedAt.Before(staleCutoff) {
				_, _ = quotaSvc.RefundQuotaByJobID(job.JobID, "异步任务超过 24 小时未完成，已超时自动退额")
			} else {
				_ = db.DB.Model(&job).Update("updated_at", time.Now()).Error
			}
			continue
		}
		obj, ok := resp.Data.(map[string]interface{})
		if !ok || obj == nil {
			_ = db.DB.Model(&job).Update("updated_at", time.Now()).Error
			continue
		}
		remoteStatus := gttString(obj, "status")
		switch remoteStatus {
		case models.GTTJobStatusReady:
			itemCount, _ := gttToInt(obj["item_count"])
			doneNow := time.Now()
			updates := map[string]interface{}{
				"status":     models.GTTJobStatusReady,
				"item_count": itemCount,
				"updated_at": doneNow,
			}
			displayName := strings.TrimSpace(job.TargetName)
			if remoteName := strings.TrimSpace(gttString(obj, "target_name")); remoteName != "" {
				updates["target_name"] = remoteName
				displayName = remoteName
			}
			if expT, ok := parseGTTTime(gttString(obj, "expire_time")); ok {
				updates["expire_time"] = expT
			}
			_ = db.DB.Model(&job).Updates(updates).Error
			if job.NotifiedAt == nil {
				taskName := "歌曲溯源报告"
				pagePrefix := gttPageSongTraceDetailPrefix
				deliveryKey := "job_completed:" + job.JobID
				if job.Ability == models.GTTAbilityPlaylistExport {
					taskName = "歌单数据导出"
					pagePrefix = gttPagePlaylistExportDetailPrefix
					deliveryKey = "playlist_export:" + job.JobID
				}
				summary := fmt.Sprintf("「%s」已完成，共 %d 条", truncateWechatThing(displayName, 10), itemCount)
				if sendErr := subSvc.SendTaskCompleteNotification(ctx, job.AppID, job.UserID, "", taskName, summary, pagePrefix+job.JobID, deliveryKey); sendErr == nil {
					_ = db.DB.Model(&job).Update("notified_at", doneNow).Error
				}
			}
		case models.GTTJobStatusFailed:
			errMsg := gttString(obj, "error_msg")
			if errMsg == "" {
				errMsg = "后台轮询检测到任务失败，已自动退额"
			}
			_, _ = quotaSvc.RefundQuotaByJobID(job.JobID, errMsg)
		default:
			// 下游仍报告 running：若已超过 24 小时视为僵尸任务自动退额收口，否则刷新 updated_at 轮转至队尾
			if job.CreatedAt.Before(staleCutoff) {
				_, _ = quotaSvc.RefundQuotaByJobID(job.JobID, "异步任务超过 24 小时仍处于运行态，已超时自动退额")
			} else {
				_ = db.DB.Model(&job).Update("updated_at", time.Now()).Error
			}
		}
	}
}

// isGTTDomainErrorCode 判断错误是否为指定错误码的 DomainError。
func isGTTDomainErrorCode(err error, code string) bool {
	var dErr *DomainError
	return errors.As(err, &dErr) && dErr != nil && dErr.Code == code
}

// isGTTUncertainTransportErr 判断下游建单调用错误是否属于“结果不确定”态（采用确定性 4xx 业务拒单白名单）：
// 仅明确的 4xx 业务拒单（INVALID_ARGUMENT / FORBIDDEN / NOT_FOUND / QUOTA_EXCEEDED / UNAUTHORIZED）可确定下游未建单；
// 一切网络超时、网关 502/503/504 非 JSON 异常及下游 5xx（UPSTREAM_ERROR / UNAVAILABLE / RATE_LIMITED / 未知 error）
// 一律先按确定性 job_id 查单对账，彻底杜绝超时误退额造成的付费配额白嫖。
func isGTTUncertainTransportErr(err error) bool {
	if err == nil {
		return false
	}
	var dErr *DomainError
	if errors.As(err, &dErr) && dErr != nil {
		switch dErr.Code {
		case "INVALID_ARGUMENT", "FORBIDDEN", "NOT_FOUND", "QUOTA_EXCEEDED", "UNAUTHORIZED":
			return false
		default:
			return true
		}
	}
	return true
}

// toGTTAnyIntMap 将 map[string]int64 转为 map[string]interface{}，保证与适配器类型断言一致。
func toGTTAnyIntMap(src map[string]int64) map[string]interface{} {
	out := make(map[string]interface{}, len(src))
	for k, v := range src {
		out[k] = v
	}
	return out
}

// resolveArtistShieldSubscribeTargets 按用户实际同意的 template_ids（若提供）精确判定需要开启的歌手盾事件开关。
// 当 template_ids 非空时，仅开启实际同意模板对应的日报或告警开关；当 template_ids 为空时，回退按 subType 开启。
func resolveArtistShieldSubscribeTargets(subType string, templateIDs []string) (enableDaily bool, enableAlert bool, resolvedTmpls []string) {
	cleaned := make([]string, 0, len(templateIDs))
	seen := make(map[string]struct{}, len(templateIDs))
	for _, raw := range templateIDs {
		tid := strings.TrimSpace(raw)
		if tid == "" {
			continue
		}
		if _, ok := seen[tid]; ok {
			continue
		}
		seen[tid] = struct{}{}
		cleaned = append(cleaned, tid)
		switch tid {
		case gttDailyReportTmplID:
			enableDaily = true
		case gttAlertTmplID:
			enableAlert = true
		}
	}
	if len(cleaned) > 0 {
		return enableDaily, enableAlert, cleaned
	}
	if subType == "daily_report" || subType == "both" {
		enableDaily = true
		cleaned = append(cleaned, gttDailyReportTmplID)
	}
	if subType == "alert" || subType == "both" {
		enableAlert = true
		cleaned = append(cleaned, gttAlertTmplID)
	}
	return enableDaily, enableAlert, cleaned
}

// ============================================================================
// Batch 6：歌手盾监控、Cookie 加密托管与告警订阅
// ============================================================================

// handleGTTBatch6 执行 Batch 6（歌手盾订阅开关/时段/测试消息 + 汇总与单歌手明细报告）切流逻辑。
func handleGTTBatch6(ctx context.Context, client *GTTInternalClient, auth UpstreamAuthContext, path string, params map[string]interface{}) (interface{}, int, error) {
	if err := requireGTTLogin(auth); err != nil {
		return nil, http.StatusUnauthorized, err
	}
	// 先确保占位认领合并与 actor_id 映射就绪，避免刚绑手机号的存量歌手盾用户首跳误 403
	actorID, _ := EnsureGTTActorID(auth.AppID, auth.UserID, auth.OpenID)
	if _, err := RequireGTTAccess(auth.AppID, auth.UserID, models.GTTAccessArtistShield, "歌手盾"); err != nil {
		return nil, http.StatusForbidden, err
	}
	subSvc := NewGTTSubscribeMsgService()

	switch path {
	case "/mini_analysis/u/artist_shield/subscription_status":
		dailyCfg, _ := subSvc.GetSubscriptionConfig(auth.AppID, auth.UserID, models.GTTSubEventArtistShieldReport)
		alertCfg, _ := subSvc.GetSubscriptionConfig(auth.AppID, auth.UserID, models.GTTSubEventArtistShieldAlert)
		counts := subSvc.GetAuthCountsMap(auth.AppID, auth.UserID, []string{gttDailyReportTmplID, gttAlertTmplID})
		startHour, endHour := 9, 23
		if dailyCfg != nil {
			startHour, endHour = parseShieldNotifyWindow(dailyCfg.Config)
		}
		dailyEnabled := dailyCfg != nil && dailyCfg.IsEnabled
		alertEnabled := alertCfg != nil && alertCfg.IsEnabled
		return map[string]interface{}{
			"code":                    0,
			"is_subscribed":           dailyEnabled || alertEnabled,
			"daily_report_enabled":    dailyEnabled,
			"alert_enabled":           alertEnabled,
			"notify_start_hour":       startHour,
			"notify_end_hour":         endHour,
			"auth_counts":             toGTTAnyIntMap(counts),
			"daily_report_auth_count": counts[gttDailyReportTmplID],
			"alert_auth_count":        counts[gttAlertTmplID],
			"template_ids": map[string]interface{}{
				"daily_report": gttDailyReportTmplID,
				"alert":        gttAlertTmplID,
			},
		}, http.StatusOK, nil

	case "/mini_analysis/u/artist_shield/subscribe":
		subType := strings.ToLower(reqParamString(params, "type"))
		if subType == "" {
			subType = "both"
		}
		tmpls := reqParamStringSlice(params, "template_ids")
		for _, tid := range tmpls {
			if !IsAllowedGTTTemplateID(tid) {
				return nil, http.StatusBadRequest, domainError("INVALID_ARGUMENT", "包含不支持的订阅消息模板 ID")
			}
		}
		enableDaily, enableAlert, resolvedTmpls := resolveArtistShieldSubscribeTargets(subType, tmpls)
		// 若订阅时显式携带合法通知时段（notify_start_hour / notify_end_hour），同步持久化至配置
		var dailyCfgMap map[string]interface{}
		_, hasStart := params["notify_start_hour"]
		_, hasEnd := params["notify_end_hour"]
		if !hasStart {
			_, hasStart = params["start_hour"]
		}
		if !hasEnd {
			_, hasEnd = params["end_hour"]
		}
		if hasStart || hasEnd {
			startHour := reqParamInt(params, 9, "notify_start_hour", "start_hour")
			endHour := reqParamInt(params, 23, "notify_end_hour", "end_hour")
			if startHour >= 0 && startHour <= 23 && endHour >= 0 && endHour <= 23 {
				dailyCfgMap = map[string]interface{}{
					"notify_start_hour": startHour,
					"notify_end_hour":   endHour,
				}
			}
		}
		if enableDaily {
			_, _ = subSvc.UpsertSubscriptionConfig(auth.AppID, auth.UserID, auth.OpenID, models.GTTSubEventArtistShieldReport, gttDailyReportTmplID, true, true, dailyCfgMap)
		}
		if enableAlert {
			_, _ = subSvc.UpsertSubscriptionConfig(auth.AppID, auth.UserID, auth.OpenID, models.GTTSubEventArtistShieldAlert, gttAlertTmplID, true, true, nil)
		}
		for _, tid := range resolvedTmpls {
			_, _ = subSvc.AddAuth(auth.AppID, auth.UserID, tid)
		}
		dailyCfg, _ := subSvc.GetSubscriptionConfig(auth.AppID, auth.UserID, models.GTTSubEventArtistShieldReport)
		alertCfg, _ := subSvc.GetSubscriptionConfig(auth.AppID, auth.UserID, models.GTTSubEventArtistShieldAlert)
		dailyEnabled := dailyCfg != nil && dailyCfg.IsEnabled
		alertEnabled := alertCfg != nil && alertCfg.IsEnabled
		startHour, endHour := 9, 23
		if dailyCfg != nil {
			startHour, endHour = parseShieldNotifyWindow(dailyCfg.Config)
		}
		counts := subSvc.GetAuthCountsMap(auth.AppID, auth.UserID, []string{gttDailyReportTmplID, gttAlertTmplID})
		return map[string]interface{}{
			"code":                    0,
			"msg":                     "歌手盾订阅已更新",
			"is_subscribed":           dailyEnabled || alertEnabled,
			"daily_report_enabled":    dailyEnabled,
			"alert_enabled":           alertEnabled,
			"notify_start_hour":       startHour,
			"notify_end_hour":         endHour,
			"auth_counts":             toGTTAnyIntMap(counts),
			"daily_report_auth_count": counts[gttDailyReportTmplID],
			"alert_auth_count":        counts[gttAlertTmplID],
		}, http.StatusOK, nil

	case "/mini_analysis/u/artist_shield/unsubscribe":
		_, _ = subSvc.UpsertSubscriptionConfig(auth.AppID, auth.UserID, auth.OpenID, models.GTTSubEventArtistShieldReport, gttDailyReportTmplID, false, false, nil)
		_, _ = subSvc.UpsertSubscriptionConfig(auth.AppID, auth.UserID, auth.OpenID, models.GTTSubEventArtistShieldAlert, gttAlertTmplID, false, false, nil)
		return map[string]interface{}{"code": 0, "msg": "已取消歌手盾通知订阅", "is_subscribed": false}, http.StatusOK, nil

	case "/mini_analysis/u/artist_shield/update_notify_time":
		startHour := reqParamInt(params, 9, "notify_start_hour", "start_hour")
		endHour := reqParamInt(params, 23, "notify_end_hour", "end_hour")
		if startHour < 0 || startHour > 23 || endHour < 0 || endHour > 23 {
			return nil, http.StatusBadRequest, domainError("INVALID_ARGUMENT", "通知小时必须在 0~23 之间")
		}
		existing, _ := subSvc.GetSubscriptionConfig(auth.AppID, auth.UserID, models.GTTSubEventArtistShieldReport)
		// 仅保存用户偏好时段，用户未订阅时不得隐式开启未授权的通知开关
		enabled := false
		checkFlag := false
		if existing != nil {
			enabled = existing.IsEnabled
			checkFlag = existing.CheckFlag
		}
		if _, err := subSvc.UpsertSubscriptionConfig(auth.AppID, auth.UserID, auth.OpenID, models.GTTSubEventArtistShieldReport, gttDailyReportTmplID, enabled, checkFlag, map[string]interface{}{
			"notify_start_hour": startHour,
			"notify_end_hour":   endHour,
		}); err != nil {
			return nil, http.StatusInternalServerError, err
		}
		return map[string]interface{}{
			"code":              0,
			"msg":               "通知时段已保存",
			"notify_start_hour": startHour,
			"notify_end_hour":   endHour,
		}, http.StatusOK, nil

	case "/mini_analysis/u/artist_shield/send_test_alert":
		alertCfg, _ := subSvc.GetSubscriptionConfig(auth.AppID, auth.UserID, models.GTTSubEventArtistShieldAlert)
		if alertCfg == nil || !alertCfg.IsEnabled {
			return nil, http.StatusBadRequest, domainError("INVALID_STATE", "请先开启歌手盾告警通知订阅后再发送测试告警")
		}
		msgData := BuildGTTShieldAlertMsgData("歌手盾测试告警", "风险", "测试歌曲流量波动", "这是一条测试风险提醒", time.Now())
		if err := subSvc.SendSubscribeMessage(ctx, auth.AppID, auth.UserID, auth.OpenID, models.GTTSubEventArtistShieldAlert, gttAlertTmplID, gttPageArtistShield, msgData, fmt.Sprintf("test_alert:%d:%d", auth.UserID, time.Now().UnixNano())); err != nil {
			return nil, http.StatusBadRequest, domainError("INVALID_STATE", err.Error())
		}
		return map[string]interface{}{"code": 0, "msg": "测试告警消息已发送"}, http.StatusOK, nil

	case "/mini_analysis/u/artist_shield/send_test_daily_report":
		dailyCfg, _ := subSvc.GetSubscriptionConfig(auth.AppID, auth.UserID, models.GTTSubEventArtistShieldReport)
		if dailyCfg == nil || !dailyCfg.IsEnabled {
			return nil, http.StatusBadRequest, domainError("INVALID_STATE", "请先开启歌手盾小时日报订阅后再发送测试日报")
		}
		cst := time.FixedZone("CST", 8*3600)
		msgData := map[string]interface{}{
			"thing1":  map[string]interface{}{"value": "歌手盾测试小时日报"},
			"time2":   map[string]interface{}{"value": time.Now().In(cst).Format("2006年01月02日 15:04")},
			"thing3":  map[string]interface{}{"value": "点击查看歌手盾明细"},
			"thing29": map[string]interface{}{"value": "歌手盾日报"},
			"thing26": map[string]interface{}{"value": "测试推送"},
		}
		if err := subSvc.SendSubscribeMessage(ctx, auth.AppID, auth.UserID, auth.OpenID, models.GTTSubEventArtistShieldReport, gttDailyReportTmplID, gttPageArtistShield, msgData, fmt.Sprintf("test_daily:%d:%d", auth.UserID, time.Now().UnixNano())); err != nil {
			return nil, http.StatusBadRequest, domainError("INVALID_STATE", err.Error())
		}
		return map[string]interface{}{"code": 0, "msg": "测试日报消息已发送"}, http.StatusOK, nil

	case "/mini_analysis/u/artist_shield/summary_report":
		q := map[string]string{"actor_id": actorID}
		if wt := reqParamString(params, "window_time"); wt != "" {
			q["window_time"] = wt
		}
		resp, err := client.DoJSON(ctx, http.MethodGet, "/internal/v1/artist-shield/reports/summary", nil, &GTTInternalClientOptions{
			ActorID: actorID,
			Query:   q,
		})
		if err != nil {
			return nil, http.StatusBadGateway, err
		}
		return resp.Data, resp.StatusCode, nil

	case "/mini_analysis/u/artist_shield/artist_report", "/mini_analysis/artist_shield/artist":
		artistID := reqParamString(params, "artist_id", "id")
		if artistID == "" {
			return nil, http.StatusBadRequest, domainError("INVALID_ARGUMENT", "artist_id 不能为空")
		}
		// 严格校验该 artist_id 归属当前用户且处于启用状态的保护列表，杜绝 IDOR 越权或访问已停用目标
		if db.DB != nil {
			var owned int64
			_ = db.DB.Model(&models.GTTArtistShieldTarget{}).
				Where("app_id = ? AND user_id = ? AND artist_id = ? AND enabled = true", auth.AppID, auth.UserID, artistID).
				Count(&owned).Error
			if owned == 0 {
				return nil, http.StatusForbidden, domainError("FORBIDDEN", "该歌手不在您的有效歌手盾保护列表中")
			}
		}
		q := map[string]string{
			"actor_id":  actorID,
			"artist_id": artistID,
		}
		if wt := reqParamString(params, "window_time"); wt != "" {
			q["window_time"] = wt
		}
		resp, err := client.DoJSON(ctx, http.MethodGet, "/internal/v1/artist-shield/reports/artist", nil, &GTTInternalClientOptions{
			ActorID: actorID,
			Query:   q,
		})
		if err != nil {
			return nil, http.StatusBadGateway, err
		}
		return resp.Data, resp.StatusCode, nil

	default:
		return nil, http.StatusNotFound, domainError("NOT_FOUND", "未知 Batch 6 路径: "+path)
	}
}

// UpsertGTTArtistShieldTarget 加密保存歌手盾监控目标与网易云 Cookie，并幂等全量同步至 gtt_bk。
func UpsertGTTArtistShieldTarget(ctx context.Context, appID string, userID int64, artistID, artistName, plainCookie string, enabled bool) (*models.GTTArtistShieldTarget, error) {
	if db.DB == nil {
		return nil, errors.New("数据库未初始化")
	}
	appID = strings.TrimSpace(appID)
	artistID = strings.TrimSpace(artistID)
	if appID == "" || userID <= 0 || artistID == "" {
		return nil, domainError("INVALID_ARGUMENT", "app_id、user_id 与 artist_id 不能为空")
	}

	now := time.Now()
	var existing models.GTTArtistShieldTarget
	err := db.DB.Where("app_id = ? AND user_id = ? AND artist_id = ?", appID, userID, artistID).First(&existing).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		cipherCookie, encErr := EncryptGTTCookie(plainCookie)
		if encErr != nil {
			return nil, domainError("INVALID_ARGUMENT", encErr.Error())
		}
		row := models.GTTArtistShieldTarget{
			AppID:            appID,
			UserID:           userID,
			ArtistID:         artistID,
			ArtistName:       strings.TrimSpace(artistName),
			CookieCiphertext: cipherCookie,
			CookieStatus:     "active",
			Enabled:          enabled,
			CreatedAt:        now,
			UpdatedAt:        now,
		}
		if err := db.DB.Create(&row).Error; err != nil {
			return nil, err
		}
		existing = row
	} else if err != nil {
		return nil, err
	} else {
		if strings.TrimSpace(artistName) != "" {
			existing.ArtistName = strings.TrimSpace(artistName)
		}
		if strings.TrimSpace(plainCookie) != "" {
			cipherCookie, encErr := EncryptGTTCookie(plainCookie)
			if encErr != nil {
				return nil, domainError("INVALID_ARGUMENT", encErr.Error())
			}
			existing.CookieCiphertext = cipherCookie
			existing.CookieStatus = "active"
			existing.LastCookieError = ""
		}
		existing.Enabled = enabled
		existing.UpdatedAt = now
		if err := db.DB.Save(&existing).Error; err != nil {
			return nil, err
		}
	}

	if !IsGTTCutoverForceOff() {
		if syncErr := SyncUserArtistShieldTargetsToGTT(ctx, appID, userID); syncErr != nil {
			log.Printf("[GTTArtistShield] 目标保存成功但同步至 gtt_bk 失败: app=%s uid=%d err=%v", appID, userID, syncErr)
			return &existing, syncErr
		}
	}
	return &existing, nil
}

// SyncUserArtistShieldTargetsToGTT 校验用户 artist_shield 权限有效期，解密 Cookie 并全量同步至 gtt_bk PUT /internal/v1/artist-shield/targets/sync。
func SyncUserArtistShieldTargetsToGTT(ctx context.Context, appID string, userID int64) error {
	if db.DB == nil {
		return errors.New("数据库未初始化")
	}
	client, err := NewGTTInternalClientForTenant(appID)
	if err != nil {
		return err
	}
	var user models.User
	_ = db.DB.Where("app_id = ? AND id = ?", appID, userID).First(&user).Error
	actorID, err := EnsureGTTActorID(appID, userID, user.WechatOpenID)
	if err != nil {
		return err
	}

	snap, _ := GetGTTUserEntitlementSnapshot(appID, userID)
	hasActiveShield := snap != nil && snap.ActiveAccess[models.GTTAccessArtistShield]

	var rows []models.GTTArtistShieldTarget
	if err := db.DB.Where("app_id = ? AND user_id = ?", appID, userID).Order("id ASC").Find(&rows).Error; err != nil {
		return err
	}

	targetsPayload := make([]map[string]interface{}, 0, len(rows))
	for _, r := range rows {
		plainCookie, decErr := DecryptGTTCookie(r.CookieCiphertext)
		if decErr != nil {
			log.Printf("[GTTArtistShield] 解密歌手 Cookie 失败跳过同步: app=%s uid=%d artist=%s err=%v", appID, userID, r.ArtistID, decErr)
			continue
		}
		targetsPayload = append(targetsPayload, map[string]interface{}{
			"artist_id":   r.ArtistID,
			"artist_name": r.ArtistName,
			"cookie":      plainCookie,
			"enabled":     r.Enabled && hasActiveShield,
		})
	}

	reqBody := map[string]interface{}{
		"actor_id": actorID,
		"targets":  targetsPayload,
	}
	if cb := gttWebhookCallbackURL(); cb != "" {
		reqBody["callback_url"] = cb
	}
	if _, err := client.DoJSON(ctx, http.MethodPut, "/internal/v1/artist-shield/targets/sync", reqBody, &GTTInternalClientOptions{
		ActorID: actorID,
	}); err != nil {
		return err
	}
	now := time.Now()
	_ = db.DB.Model(&models.GTTArtistShieldTarget{}).
		Where("app_id = ? AND user_id = ?", appID, userID).
		Update("last_synced_at", now).Error
	return nil
}

// ReconcileExpiredArtistShieldTargets 定时检查歌手盾权限已过期的用户，同步禁用其监控目标，避免 gtt_bk 无效采集。
func ReconcileExpiredArtistShieldTargets(ctx context.Context) {
	if db.DB == nil || IsGTTCutoverForceOff() {
		return
	}
	hourBucket := time.Now().In(time.FixedZone("CST", 8*3600)).Format("2006010215")
	if !acquireGTTCronLock(ctx, "gtt:cron:shield_expire_reconcile:"+hourBucket, 50*time.Minute) {
		return
	}
	type userKey struct {
		AppID  string `gorm:"column:app_id"`
		UserID int64  `gorm:"column:user_id"`
	}
	var owners []userKey
	if err := db.DB.Model(&models.GTTArtistShieldTarget{}).
		Select("DISTINCT app_id, user_id").
		Where("enabled = true").
		Scan(&owners).Error; err != nil {
		return
	}
	for _, o := range owners {
		snap, err := GetGTTUserEntitlementSnapshot(o.AppID, o.UserID)
		if err != nil {
			continue
		}
		if !snap.ActiveAccess[models.GTTAccessArtistShield] {
			if syncErr := SyncUserArtistShieldTargetsToGTT(ctx, o.AppID, o.UserID); syncErr == nil {
				// 同步停用成功后同步关闭本地启用态，避免每小时整点反复扫描解密历史过期用户
				_ = db.DB.Model(&models.GTTArtistShieldTarget{}).
					Where("app_id = ? AND user_id = ? AND enabled = true", o.AppID, o.UserID).
					Updates(map[string]interface{}{
						"enabled":    false,
						"updated_at": time.Now(),
					}).Error
			}
		}
	}
}
