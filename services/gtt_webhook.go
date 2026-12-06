// Package services gtt_webhook.go
package services

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"hot_keyword/config"
	"hot_keyword/db"
	"hot_keyword/models"
	"log"
	"math"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"gorm.io/gorm/clause"
)

const (
	// gttWebhookMaxSkewSeconds Webhook 时间戳允许的最大时钟偏差（±300 秒）。
	gttWebhookMaxSkewSeconds = 300
	// gttWebhookProcessingLease 同一 event_id 处于 processing 状态时的并发互斥租约时长。
	gttWebhookProcessingLease = 60 * time.Second
	// gttWebhookOrphanGraceWindow job.failed 找不到本地异步任务记录时的重试宽限窗口（覆盖建单瞬时乱序，超过后按孤儿事件幂等忽略）。
	gttWebhookOrphanGraceWindow = 5 * time.Minute

	GTTWebhookEventJobCompleted              = "job.completed"
	GTTWebhookEventJobFailed                 = "job.failed"
	GTTWebhookEventUserPlaylistMonitorDone   = "user_playlist_monitor.completed"
	GTTWebhookEventArtistShieldHourlySummary = "artist_shield.hourly_summary"
	GTTWebhookEventArtistShieldAnomalyAlert  = "artist_shield.anomaly_alert"
	GTTWebhookEventArtistShieldCookieExpired = "artist_shield.cookie_expired"
)

// GTTWebhookEnvelope 对应 gtt_bk 出站 Webhook 载荷信封。
type GTTWebhookEnvelope struct {
	// 事件全局唯一 ID。
	EventID string `json:"event_id"`
	// 事件类型。
	EventType string `json:"event_type"`
	// Unix 秒级时间戳。
	Timestamp int64 `json:"timestamp"`
	// 归属操作人标识。
	ActorID string `json:"actor_id,omitempty"`
	// 原始业务事件载荷。
	Payload json.RawMessage `json:"payload"`
}

// ComputeGTTWebhookSignature 严格按 gtt_bk 契约计算 Webhook 签名：
// hex(HMAC-SHA256(secret, timestamp + "\n" + sha256_hex(rawBody)))。
func ComputeGTTWebhookSignature(secret string, timestamp int64, rawBody []byte) string {
	bodySum := sha256.Sum256(rawBody)
	msg := fmt.Sprintf("%d\n%s", timestamp, hex.EncodeToString(bodySum[:]))
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte(msg))
	return hex.EncodeToString(mac.Sum(nil))
}

// VerifyGTTWebhookRequest 校验 Webhook 时间戳防重放（±300s）与 HMAC-SHA256 签名。
func VerifyGTTWebhookRequest(tsHeader, sigHeader string, rawBody []byte, secret string, now time.Time) (int64, error) {
	tsStr := strings.TrimSpace(tsHeader)
	ts, err := strconv.ParseInt(tsStr, 10, 64)
	if err != nil || ts <= 0 {
		return 0, domainError("UNAUTHORIZED", "缺少或非法的 X-GTT-Timestamp 请求头")
	}
	if math.Abs(float64(now.Unix()-ts)) > gttWebhookMaxSkewSeconds {
		return 0, domainError("UNAUTHORIZED", "Webhook 时间戳超出 ±300 秒防重放窗口")
	}
	cleanSecret := strings.TrimSpace(secret)
	if cleanSecret != "" {
		provided := strings.TrimSpace(sigHeader)
		if provided == "" {
			return 0, domainError("UNAUTHORIZED", "缺少 X-GTT-Signature 签名头")
		}
		expected := ComputeGTTWebhookSignature(cleanSecret, ts, rawBody)
		if subtle.ConstantTimeCompare([]byte(strings.ToLower(provided)), []byte(strings.ToLower(expected))) != 1 {
			return 0, domainError("UNAUTHORIZED", "Webhook HMAC-SHA256 签名校验失败")
		}
	}
	return ts, nil
}

// ResolveGTTWebhookSecret 读取 Webhook 验签密钥（优先环境变量 GTT_WEBHOOK_SECRET）。
func ResolveGTTWebhookSecret() string {
	if v := strings.TrimSpace(os.Getenv("GTT_WEBHOOK_SECRET")); v != "" {
		return v
	}
	if config.Cfg != nil {
		return strings.TrimSpace(config.Cfg.GTTWebhookSecret)
	}
	return ""
}

// ProcessGTTWebhookEvent 执行 event_id 幂等去重并分发 6 类业务事件。
// 返回 idempotent=true 表示该事件已被成功处理过，接收端可直接返回 200。
func ProcessGTTWebhookEvent(ctx context.Context, env GTTWebhookEnvelope) (bool, error) {
	eventID := strings.TrimSpace(env.EventID)
	eventType := strings.TrimSpace(env.EventType)
	if eventID == "" || eventType == "" {
		return false, domainError("INVALID_ARGUMENT", "event_id 与 event_type 不能为空")
	}
	firstReceivedAt := time.Now()
	if db.DB != nil {
		now := time.Now()
		record := models.GTTWebhookEvent{
			EventID:    eventID,
			EventType:  eventType,
			ActorID:    strings.TrimSpace(env.ActorID),
			Payload:    string(env.Payload),
			Status:     "processing",
			ReceivedAt: now,
			UpdatedAt:  now,
		}
		res := db.DB.Clauses(clause.OnConflict{DoNothing: true}).Create(&record)
		if res.Error != nil {
			return false, fmt.Errorf("写入 Webhook 幂等记录失败: %w", res.Error)
		}
		if res.RowsAffected == 0 {
			// 已存在：检查是否已处理完成或仍在并发租约期内；仅对 failed 或租约超时的僵尸 processing 记录执行原子抢占
			var existing models.GTTWebhookEvent
			if err := db.DB.Where("event_id = ?", eventID).First(&existing).Error; err == nil {
				if existing.Status == "processed" {
					return true, nil
				}
				if !existing.ReceivedAt.IsZero() {
					firstReceivedAt = existing.ReceivedAt
				}
				if existing.Status == "processing" {
					leaseRef := existing.UpdatedAt
					if leaseRef.IsZero() {
						leaseRef = existing.ReceivedAt
					}
					if now.Sub(leaseRef) < gttWebhookProcessingLease {
						// 另一协程正在处理同一 event_id：直接返回 503 拒绝并发重入，切勿覆写其 processing 状态
						return false, domainError("UNAVAILABLE", "Webhook 事件正在处理中，请稍后重试")
					}
				}
				// 原子 CAS 抢占重试执行权，避免多个并发重试同时进入业务处理器
				claimRes := db.DB.Model(&models.GTTWebhookEvent{}).
					Where("event_id = ? AND status = ? AND updated_at = ?", eventID, existing.Status, existing.UpdatedAt).
					Updates(map[string]interface{}{
						"status":     "processing",
						"error_msg":  "",
						"updated_at": now,
					})
				if claimRes.Error != nil {
					return false, fmt.Errorf("抢占 Webhook 重试执行权失败: %w", claimRes.Error)
				}
				if claimRes.RowsAffected == 0 {
					return false, domainError("UNAVAILABLE", "Webhook 事件状态已变更，请稍后重试")
				}
			} else {
				// 二次查询去重记录发生数据库异常时，必须返回错误触发 HTTP 5xx，让下游按退避策略重试，严禁误判重复吞掉事件
				return false, fmt.Errorf("查询 Webhook 幂等去重记录失败: %w", err)
			}
		}
	}

	var handleErr error
	switch eventType {
	case GTTWebhookEventJobCompleted:
		handleErr = handleWebhookJobCompleted(ctx, env)
	case GTTWebhookEventJobFailed:
		handleErr = handleWebhookJobFailed(ctx, env, firstReceivedAt)
	case GTTWebhookEventUserPlaylistMonitorDone:
		handleErr = handleWebhookUserPlaylistMonitorDone(ctx, env)
	case GTTWebhookEventArtistShieldHourlySummary:
		handleErr = handleWebhookArtistShieldSummary(ctx, env)
	case GTTWebhookEventArtistShieldAnomalyAlert:
		handleErr = handleWebhookArtistShieldAnomaly(ctx, env)
	case GTTWebhookEventArtistShieldCookieExpired:
		handleErr = handleWebhookArtistShieldCookieExpired(ctx, env)
	default:
		log.Printf("[GTTWebhook] 忽略未知事件类型: event_type=%s event_id=%s", eventType, eventID)
	}

	if db.DB != nil {
		now := time.Now()
		if handleErr != nil {
			_ = db.DB.Model(&models.GTTWebhookEvent{}).Where("event_id = ?", eventID).Updates(map[string]interface{}{
				"status":     "failed",
				"error_msg":  handleErr.Error(),
				"updated_at": now,
			}).Error
		} else {
			_ = db.DB.Model(&models.GTTWebhookEvent{}).Where("event_id = ?", eventID).Updates(map[string]interface{}{
				"status":       "processed",
				"error_msg":    "",
				"updated_at":   now,
				"processed_at": now,
			}).Error
		}
	}
	return false, handleErr
}

// resolveUserByGTTActorID 将 X-Actor-Id（旧 gtt_user.uid 或 hkm:<app_id>:<user_id>）还原为本地 (appID, userID, openID)。
func resolveUserByGTTActorID(actorID string) (appID string, userID int64, openID string, err error) {
	actor := strings.TrimSpace(actorID)
	if actor == "" || db.DB == nil {
		return "", 0, "", errors.New("actor_id 为空或数据库未初始化")
	}
	// 1. 解析 hkm:<app_id>:<user_id>
	if strings.HasPrefix(actor, "hkm:") {
		parts := strings.SplitN(strings.TrimPrefix(actor, "hkm:"), ":", 2)
		if len(parts) == 2 {
			parsedID, parseErr := strconv.ParseInt(parts[1], 10, 64)
			if parseErr == nil && parsedID > 0 {
				var u models.User
				if findErr := db.DB.Where("app_id = ? AND id = ?", parts[0], parsedID).First(&u).Error; findErr == nil {
					return u.AppID, u.ID, u.WechatOpenID, nil
				}
			}
		}
	}
	// 2. 通过 upstream_user_links 反查旧 uid
	var link models.UpstreamUserLink
	if findErr := db.DB.Where("upstream = ? AND upstream_uid = ?", "gtt_analytics", actor).First(&link).Error; findErr == nil {
		oid := link.WechatOpenID
		if strings.HasPrefix(oid, "phone:") {
			oid = ""
		}
		if link.UserID > 0 && oid == "" {
			var u models.User
			if db.DB.Where("id = ?", link.UserID).First(&u).Error == nil {
				oid = u.WechatOpenID
			}
		}
		return link.AppID, link.UserID, oid, nil
	}
	// 3. 兜底查 gtt_user_vips.legacy_uid
	var vip models.GTTUserVIP
	if findErr := db.DB.Where("legacy_uid = ?", actor).First(&vip).Error; findErr == nil {
		var u models.User
		_ = db.DB.Where("app_id = ? AND id = ?", vip.AppID, vip.UserID).First(&u).Error
		return vip.AppID, vip.UserID, u.WechatOpenID, nil
	}
	return "", 0, "", fmt.Errorf("未找到 actor_id=%s 对应的本地用户", actor)
}

func handleWebhookJobCompleted(ctx context.Context, env GTTWebhookEnvelope) error {
	var p struct {
		JobID      string `json:"job_id"`
		ReportID   string `json:"report_id"`
		Ability    string `json:"ability"`
		TargetID   string `json:"target_id"`
		TargetName string `json:"target_name"`
		ItemCount  int    `json:"item_count"`
		ExpireTime string `json:"expire_time"`
	}
	if err := json.Unmarshal(env.Payload, &p); err != nil {
		return fmt.Errorf("解析 job.completed 载荷失败: %w", err)
	}
	jobID := strings.TrimSpace(p.JobID)
	if jobID == "" {
		jobID = strings.TrimSpace(p.ReportID)
	}
	if jobID == "" {
		return errors.New("job.completed 缺少 job_id")
	}
	now := time.Now()
	var job models.GTTAsyncJob
	hasJob := false
	if db.DB != nil {
		if err := db.DB.Where("job_id = ?", jobID).First(&job).Error; err == nil {
			hasJob = true
			updates := map[string]interface{}{
				"status":     models.GTTJobStatusReady,
				"item_count": p.ItemCount,
				"updated_at": now,
			}
			if strings.TrimSpace(p.TargetName) != "" {
				updates["target_name"] = strings.TrimSpace(p.TargetName)
			}
			if expT, ok := parseGTTTime(p.ExpireTime); ok {
				updates["expire_time"] = expT
			}
			_ = db.DB.Model(&job).Updates(updates).Error
		}
	}

	// 发送「任务完成提醒」微信订阅消息（若无授权次数不阻塞 Webhook 返回 200）
	var appID, openID string
	var userID int64
	if hasJob {
		appID = job.AppID
		userID = job.UserID
	} else if a, u, o, err := resolveUserByGTTActorID(env.ActorID); err == nil {
		appID, userID, openID = a, u, o
	}
	if appID != "" && userID > 0 {
		taskName := "歌曲溯源报告"
		page := gttPageSongTraceDetailPrefix + jobID
		if p.Ability == models.GTTAbilityPlaylistExport {
			taskName = "歌单数据导出"
			page = gttPagePlaylistExportDetailPrefix + jobID
		}
		summary := fmt.Sprintf("「%s」已完成，共 %d 条", truncateWechatThing(p.TargetName, 10), p.ItemCount)
		if sendErr := NewGTTSubscribeMsgService().SendTaskCompleteNotification(ctx, appID, userID, openID, taskName, summary, page, "job_completed:"+jobID); sendErr == nil && hasJob && db.DB != nil {
			_ = db.DB.Model(&job).Update("notified_at", now).Error
		}
	}
	return nil
}

func handleWebhookJobFailed(_ context.Context, env GTTWebhookEnvelope, firstReceivedAt time.Time) error {
	var p struct {
		JobID    string `json:"job_id"`
		ReportID string `json:"report_id"`
		ErrorMsg string `json:"error_msg"`
	}
	if err := json.Unmarshal(env.Payload, &p); err != nil {
		return fmt.Errorf("解析 job.failed 载荷失败: %w", err)
	}
	jobID := strings.TrimSpace(p.JobID)
	if jobID == "" {
		jobID = strings.TrimSpace(p.ReportID)
	}
	if jobID == "" {
		return errors.New("job.failed 缺少 job_id")
	}
	reason := strings.TrimSpace(p.ErrorMsg)
	if reason == "" {
		reason = "异步任务执行失败自动退额"
	}
	// 按 job_id 幂等退还预扣配额
	_, err := NewGTTQuotaService().RefundQuotaByJobID(jobID, reason)
	if err != nil {
		// 若本地持续超过宽限窗口（5 分钟）仍查无该任务，判定为提交超时已本地退额或历史孤儿任务，告警并幂等放行避免下游死循环重试
		var domErr *DomainError
		if errors.As(err, &domErr) && domErr.Code == "UNAVAILABLE" && shouldIgnoreOrphanJobFailed(firstReceivedAt, env.Timestamp, time.Now()) {
			log.Printf("[GTTWebhook][WARN] job.failed 超过宽限窗口仍未匹配到本地异步任务，按孤儿事件幂等忽略: event_id=%s job_id=%s actor_id=%s",
				env.EventID, jobID, env.ActorID)
			return nil
		}
		return err
	}
	return nil
}

// shouldIgnoreOrphanJobFailed 判断缺失本地任务的 job.failed 是否已超出建单瞬时乱序宽限窗口。
func shouldIgnoreOrphanJobFailed(firstReceivedAt time.Time, eventTimestamp int64, now time.Time) bool {
	if !firstReceivedAt.IsZero() && now.Sub(firstReceivedAt) >= gttWebhookOrphanGraceWindow {
		return true
	}
	if eventTimestamp > 0 && now.Sub(time.Unix(eventTimestamp, 0)) >= gttWebhookOrphanGraceWindow {
		return true
	}
	return false
}

func handleWebhookUserPlaylistMonitorDone(ctx context.Context, env GTTWebhookEnvelope) error {
	var p struct {
		JobID          string `json:"job_id"`
		NeteaseUserID  string `json:"netease_user_id"`
		TargetName     string `json:"target_name"`
		TotalPlaylists int    `json:"total_playlists"`
		AddedCount     int    `json:"added_count"`
		SkippedCount   int    `json:"skipped_count"`
	}
	if err := json.Unmarshal(env.Payload, &p); err != nil {
		return fmt.Errorf("解析 user_playlist_monitor.completed 载荷失败: %w", err)
	}
	now := time.Now()
	if db.DB != nil && strings.TrimSpace(p.JobID) != "" {
		_ = db.DB.Model(&models.GTTAsyncJob{}).Where("job_id = ?", strings.TrimSpace(p.JobID)).Updates(map[string]interface{}{
			"status":     models.GTTJobStatusReady,
			"item_count": p.AddedCount,
			"updated_at": now,
		}).Error
	}
	if p.AddedCount <= 0 {
		return nil
	}
	appID, userID, openID, err := resolveUserByGTTActorID(env.ActorID)
	if err != nil || userID <= 0 {
		return nil
	}
	summary := fmt.Sprintf("新增监控 %d 个歌单", p.AddedCount)
	_ = NewGTTSubscribeMsgService().SendTaskCompleteNotification(
		ctx, appID, userID, openID, "批量监听歌单", summary, "pages/dynamic/index?page_id=user_search", "playlist_monitor:"+strings.TrimSpace(p.JobID),
	)
	return nil
}

// gttShieldAlertCooldownMem 无 Redis 时进程内按用户+歌曲维度的 1 小时告警冷却回退表。
var gttShieldAlertCooldownMem sync.Map

// isGTTSubscribeRetryableError 判断微信订阅消息发送失败是否属于可重试的临时网络/服务端故障。
func isGTTSubscribeRetryableError(err error) bool {
	if err == nil {
		return false
	}
	var domErr *DomainError
	if errors.As(err, &domErr) {
		return domErr.Code == "UPSTREAM_ERROR" || domErr.Code == "UNAVAILABLE" || domErr.Code == "INTERNAL_ERROR"
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "timeout") || strings.Contains(msg, "connection") || strings.Contains(msg, "eof") || strings.Contains(msg, "502") || strings.Contains(msg, "503")
}

// isGTTShieldSongInCooldown 检查某用户某歌曲是否仍在 1 小时异常告警冷却期内。
func isGTTShieldSongInCooldown(ctx context.Context, userID int64, songKey string) bool {
	k := fmt.Sprintf("gtt:shield_alert_cd:%d:%s", userID, songKey)
	if db.Redis != nil {
		n, err := db.Redis.Exists(ctx, k).Result()
		if err == nil {
			return n > 0
		}
	}
	if v, ok := gttShieldAlertCooldownMem.Load(k); ok {
		if exp, okT := v.(time.Time); okT && time.Now().Before(exp) {
			return true
		}
		gttShieldAlertCooldownMem.Delete(k)
	}
	return false
}

// markGTTShieldSongCooldown 写入某用户某歌曲 1 小时异常告警冷却标记。
func markGTTShieldSongCooldown(ctx context.Context, userID int64, songKey string) {
	k := fmt.Sprintf("gtt:shield_alert_cd:%d:%s", userID, songKey)
	if db.Redis != nil {
		_ = db.Redis.Set(ctx, k, "1", time.Hour).Err()
		return
	}
	gttShieldAlertCooldownMem.Store(k, time.Now().Add(time.Hour))
}

func handleWebhookArtistShieldSummary(ctx context.Context, env GTTWebhookEnvelope) error {
	var p struct {
		WindowTime string                 `json:"window_time"`
		Report     map[string]interface{} `json:"report"`
	}
	if err := json.Unmarshal(env.Payload, &p); err != nil {
		return fmt.Errorf("解析 artist_shield.hourly_summary 载荷失败: %w", err)
	}
	appID, userID, openID, err := resolveUserByGTTActorID(env.ActorID)
	if err != nil || userID <= 0 {
		return nil
	}
	// 二次校验本地权威 artist_shield 权限点，防止权限刚被撤销/过期仍发出日报通知
	if snap, snapErr := GetGTTUserEntitlementSnapshot(appID, userID); snapErr != nil || snap == nil || !snap.ActiveAccess[models.GTTAccessArtistShield] {
		return nil
	}
	subSvc := NewGTTSubscribeMsgService()
	cfg, err := subSvc.GetSubscriptionConfig(appID, userID, models.GTTSubEventArtistShieldReport)
	if err != nil || cfg == nil || !cfg.IsEnabled {
		return nil
	}
	// 检查通知时段（默认 9:00 ~ 23:00 CST）
	startHour, endHour := parseShieldNotifyWindow(cfg.Config)
	cst := time.FixedZone("CST", 8*3600)
	curHour := time.Now().In(cst).Hour()
	if !isHourInNotifyWindow(curHour, startHour, endHour) {
		return nil
	}
	todayPlay := "0"
	if p.Report != nil {
		if v, ok := gttFirstFloat(p.Report, "today_total_play", "total_daily_play"); ok {
			todayPlay = formatGTTMetric(v)
		}
	}
	msgData := map[string]interface{}{
		"thing1":  map[string]interface{}{"value": truncateWechatThing("今日累计播放 "+todayPlay, 20)},
		"time2":   map[string]interface{}{"value": time.Now().In(cst).Format("2006年01月02日 15:04")},
		"thing3":  map[string]interface{}{"value": "点击查看歌手盾明细"},
		"thing29": map[string]interface{}{"value": "歌手盾小时日报"},
		"thing26": map[string]interface{}{"value": "实时监测"},
	}
	deliveryKey := fmt.Sprintf("shield_summary:%d:%s:%s", userID, time.Now().In(cst).Format("2006-01-02"), strings.TrimSpace(p.WindowTime))
	if sendErr := subSvc.SendSubscribeMessage(ctx, appID, userID, openID, models.GTTSubEventArtistShieldReport, gttDailyReportTmplID, gttPageArtistShield, msgData, deliveryKey); sendErr != nil {
		if isGTTSubscribeRetryableError(sendErr) {
			return domainError("UNAVAILABLE", fmt.Sprintf("微信小时日报发送临时失败，等待重试: %v", sendErr))
		}
		log.Printf("[GTTWebhook] 歌手盾小时日报跳过（非重试类错误）: app=%s uid=%d err=%v", appID, userID, sendErr)
	}
	return nil
}

func handleWebhookArtistShieldAnomaly(ctx context.Context, env GTTWebhookEnvelope) error {
	var p struct {
		WindowTime    string                   `json:"window_time"`
		AbnormalSongs []map[string]interface{} `json:"abnormal_songs"`
	}
	if err := json.Unmarshal(env.Payload, &p); err != nil {
		return fmt.Errorf("解析 artist_shield.anomaly_alert 载荷失败: %w", err)
	}
	appID, userID, openID, err := resolveUserByGTTActorID(env.ActorID)
	if err != nil || userID <= 0 {
		return nil
	}
	// 二次校验本地权威 artist_shield 权限点，防止权限已撤销/过期仍发出告警通知
	if snap, snapErr := GetGTTUserEntitlementSnapshot(appID, userID); snapErr != nil || snap == nil || !snap.ActiveAccess[models.GTTAccessArtistShield] {
		return nil
	}
	subSvc := NewGTTSubscribeMsgService()
	cfg, err := subSvc.GetSubscriptionConfig(appID, userID, models.GTTSubEventArtistShieldAlert)
	if err != nil || cfg == nil || !cfg.IsEnabled {
		return nil
	}

	// 按 user_id + song 维度执行 1 小时冷却（对齐原版 artist_shield_notifier.go，避免歌曲 A 告警吞掉歌曲 B 告警）
	freshSongs := make([]map[string]interface{}, 0, len(p.AbnormalSongs))
	freshKeys := make([]string, 0, len(p.AbnormalSongs))
	if len(p.AbnormalSongs) > 0 {
		for _, song := range p.AbnormalSongs {
			songKey := strings.TrimSpace(gttString(song, "song_id", "id"))
			if songKey == "" {
				songKey = strings.TrimSpace(gttString(song, "artist_id")) + ":" + strings.TrimSpace(gttString(song, "song_name", "artist_name"))
			}
			if songKey == ":" || songKey == "" {
				songKey = "default"
			}
			if isGTTShieldSongInCooldown(ctx, userID, songKey) {
				continue
			}
			freshSongs = append(freshSongs, song)
			freshKeys = append(freshKeys, songKey)
		}
		if len(freshSongs) == 0 {
			return nil
		}
	} else if cfg.LastSentAt != nil && time.Since(*cfg.LastSentAt) < time.Hour {
		// 载荷未携带具体异常曲目明细时，回退用户级 1 小时防刷屏冷却
		return nil
	}

	cst := time.FixedZone("CST", 8*3600)
	var songNames []string
	for i, song := range freshSongs {
		if i >= 3 {
			break
		}
		if n := gttString(song, "song_name", "artist_name"); n != "" {
			songNames = append(songNames, n)
		}
	}
	dataStatus := "检测到歌曲流量异常"
	if len(songNames) > 0 {
		dataStatus = strings.Join(songNames, "、")
		if len(freshSongs) > 3 {
			dataStatus += fmt.Sprintf(" 等%d首", len(freshSongs))
		}
	}
	msgData := BuildGTTShieldAlertMsgData("歌曲流量异常", "风险", dataStatus, "请及时查看详情并联系客服", time.Now())
	deliveryKey := fmt.Sprintf("shield_alert:%d:%s:%s", userID, time.Now().In(cst).Format("2006-01-02"), strings.TrimSpace(p.WindowTime))
	if sendErr := subSvc.SendSubscribeMessage(ctx, appID, userID, openID, models.GTTSubEventArtistShieldAlert, gttAlertTmplID, gttPageArtistShield, msgData, deliveryKey); sendErr != nil {
		if isGTTSubscribeRetryableError(sendErr) {
			return domainError("UNAVAILABLE", fmt.Sprintf("微信歌手盾告警发送临时失败，等待重试: %v", sendErr))
		}
		log.Printf("[GTTWebhook] 歌手盾异常告警跳过（非重试类错误）: app=%s uid=%d err=%v", appID, userID, sendErr)
		return nil
	}
	for _, sk := range freshKeys {
		markGTTShieldSongCooldown(ctx, userID, sk)
	}
	return nil
}

func handleWebhookArtistShieldCookieExpired(_ context.Context, env GTTWebhookEnvelope) error {
	var p struct {
		ArtistID   string `json:"artist_id"`
		ArtistName string `json:"artist_name"`
		WindowTime string `json:"window_time"`
		Error      string `json:"error"`
	}
	if err := json.Unmarshal(env.Payload, &p); err != nil {
		return fmt.Errorf("解析 artist_shield.cookie_expired 载荷失败: %w", err)
	}
	appID, userID, _, err := resolveUserByGTTActorID(env.ActorID)
	if err != nil || userID <= 0 || db.DB == nil {
		return nil
	}
	now := time.Now()
	_ = db.DB.Model(&models.GTTArtistShieldTarget{}).
		Where("app_id = ? AND user_id = ? AND artist_id = ?", appID, userID, strings.TrimSpace(p.ArtistID)).
		Updates(map[string]interface{}{
			"cookie_status":     "expired",
			"last_cookie_error": strings.TrimSpace(p.Error),
			"last_expired_at":   now,
			"updated_at":        now,
		}).Error
	log.Printf("[GTTWebhook] 歌手盾 Cookie 失效告警: app_id=%s user_id=%d artist_id=%s artist_name=%s err=%s",
		appID, userID, p.ArtistID, p.ArtistName, p.Error)
	return nil
}

func parseShieldNotifyWindow(rawConfig string) (int, int) {
	startHour, endHour := 9, 23
	if strings.TrimSpace(rawConfig) == "" {
		return startHour, endHour
	}
	var obj map[string]interface{}
	if json.Unmarshal([]byte(rawConfig), &obj) != nil {
		return startHour, endHour
	}
	if s, ok := gttToInt(obj["notify_start_hour"]); ok && s >= 0 && s <= 23 {
		startHour = s
	} else if s, ok := gttToInt(obj["start_hour"]); ok && s >= 0 && s <= 23 {
		startHour = s
	}
	if e, ok := gttToInt(obj["notify_end_hour"]); ok && e >= 0 && e <= 23 {
		endHour = e
	} else if e, ok := gttToInt(obj["end_hour"]); ok && e >= 0 && e <= 23 {
		endHour = e
	}
	return startHour, endHour
}

func isHourInNotifyWindow(curHour, startHour, endHour int) bool {
	if startHour <= endHour {
		return curHour >= startHour && curHour <= endHour
	}
	// 跨午夜时段（如 22:00 ~ 08:00）
	return curHour >= startHour || curHour <= endHour
}
