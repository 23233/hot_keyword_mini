// Package services gtt_entitlement.go
package services

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"hot_keyword/db"
	"hot_keyword/models"
	"log"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	// gttNormalAnalysisDailyLimit 非 VIP 用户每日歌曲/歌单基础分析次数上限。
	gttNormalAnalysisDailyLimit int64 = 5
	// gttVIPAnalysisDailyLimit VIP 用户每日歌曲/歌单基础分析次数上限。
	gttVIPAnalysisDailyLimit int64 = 500
	// gttAccessFeatureDailyLimit 权限点功能每日分析次数上限。
	gttAccessFeatureDailyLimit int64 = 500
)

// GTTUserEntitlementSnapshot 封装指定用户在歌推推数据中心的完整权益快照。
type GTTUserEntitlementSnapshot struct {
	// 是否为当前有效 VIP。
	IsVIP bool `json:"is_vip"`
	// VIP 开始时间。
	VIPStartTime *time.Time `json:"vip_start_time,omitempty"`
	// VIP 到期时间。
	VIPExpireTime *time.Time `json:"vip_expire_time,omitempty"`
	// 全部权限点配置列表（含已过期，供个人中心展示）。
	AccessList []models.GTTUserAccessGrant `json:"access_list"`
	// 当前有效权限点集合（便于 O(1) 门控判定）。
	ActiveAccess map[string]bool `json:"active_access"`
}

// GetGTTUserEntitlementSnapshot 读取用户在歌推推数据中心的权威 VIP 与 5 大权限点状态。
// 若 gtt_user_vips 尚未建档，自动只读兜底参考 upstream_user_links 以保证平滑过渡。
func GetGTTUserEntitlementSnapshot(appID string, userID int64) (*GTTUserEntitlementSnapshot, error) {
	now := time.Now()
	snap := &GTTUserEntitlementSnapshot{
		AccessList:   []models.GTTUserAccessGrant{},
		ActiveAccess: map[string]bool{},
	}
	if db.DB == nil || strings.TrimSpace(appID) == "" || userID <= 0 {
		return snap, nil
	}

	var vipRow models.GTTUserVIP
	err := db.DB.Where("app_id = ? AND user_id = ?", appID, userID).First(&vipRow).Error
	if err == nil {
		snap.IsVIP = vipRow.IsActiveAt(now)
		snap.VIPStartTime = vipRow.VIPStartTime
		snap.VIPExpireTime = vipRow.VIPExpireTime
	} else if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, fmt.Errorf("查询用户 VIP 状态失败: %w", err)
	} else {
		// 迁移过渡期兜底：尚未落入 gtt_user_vips 时参考 upstream_user_links（严格要求存在未过期的 VIPExpireAt，杜绝零值永久 VIP）
		var link models.UpstreamUserLink
		if linkErr := db.DB.Where("app_id = ? AND upstream = ? AND user_id = ?", appID, "gtt_analytics", userID).First(&link).Error; linkErr == nil {
			active := link.IsVIP && link.VIPExpireAt != nil && !link.VIPExpireAt.IsZero() && !now.After(*link.VIPExpireAt)
			snap.IsVIP = active
			snap.VIPExpireTime = link.VIPExpireAt
		}
	}

	var grants []models.GTTUserAccessGrant
	if err := db.DB.Where("app_id = ? AND user_id = ? AND status <> ?", appID, userID, "revoked").
		Order("id ASC").Find(&grants).Error; err != nil {
		return nil, fmt.Errorf("查询用户权限点失败: %w", err)
	}
	snap.AccessList = grants
	for _, g := range grants {
		if g.IsActiveAt(now) {
			snap.ActiveAccess[strings.TrimSpace(g.AccessName)] = true
		}
	}
	return snap, nil
}

// UpsertGTTUserVIP 管理员设置或续期指定用户的歌推推数据中心 VIP。
func UpsertGTTUserVIP(appID string, userID int64, isVIP bool, startTime, expireTime *time.Time, operator, remark string) (*models.GTTUserVIP, error) {
	if db.DB == nil {
		return nil, errors.New("数据库未初始化")
	}
	appID = strings.TrimSpace(appID)
	if appID == "" || userID <= 0 {
		return nil, errors.New("app_id 与 user_id 不能为空")
	}
	now := time.Now()
	var existing models.GTTUserVIP
	err := db.DB.Where("app_id = ? AND user_id = ?", appID, userID).First(&existing).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		row := models.GTTUserVIP{
			AppID:         appID,
			UserID:        userID,
			IsVIP:         isVIP,
			VIPStartTime:  startTime,
			VIPExpireTime: expireTime,
			UpdatedBy:     strings.TrimSpace(operator),
			Remark:        strings.TrimSpace(remark),
			CreatedAt:     now,
			UpdatedAt:     now,
		}
		if err := db.DB.Create(&row).Error; err != nil {
			return nil, fmt.Errorf("创建用户 VIP 记录失败: %w", err)
		}
		return &row, nil
	}
	if err != nil {
		return nil, fmt.Errorf("查询用户 VIP 记录失败: %w", err)
	}
	existing.IsVIP = isVIP
	existing.VIPStartTime = startTime
	existing.VIPExpireTime = expireTime
	existing.UpdatedBy = strings.TrimSpace(operator)
	if strings.TrimSpace(remark) != "" {
		existing.Remark = strings.TrimSpace(remark)
	}
	existing.UpdatedAt = now
	if err := db.DB.Save(&existing).Error; err != nil {
		return nil, fmt.Errorf("更新用户 VIP 记录失败: %w", err)
	}
	return &existing, nil
}

// UpsertGTTUserAccessGrant 管理员开通、延期或撤销用户的 5 大功能权限点。
func UpsertGTTUserAccessGrant(appID string, userID int64, accessName string, startTime, expireTime *time.Time, status, operator, remark string) (*models.GTTUserAccessGrant, error) {
	if db.DB == nil {
		return nil, errors.New("数据库未初始化")
	}
	appID = strings.TrimSpace(appID)
	accessName = strings.TrimSpace(accessName)
	if appID == "" || userID <= 0 || accessName == "" {
		return nil, errors.New("app_id、user_id 与 access_name 不能为空")
	}
	if status == "" {
		status = "active"
	}
	now := time.Now()
	var existing models.GTTUserAccessGrant
	err := db.DB.Where("app_id = ? AND user_id = ? AND access_name = ?", appID, userID, accessName).First(&existing).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		row := models.GTTUserAccessGrant{
			AppID:      appID,
			UserID:     userID,
			AccessName: accessName,
			StartTime:  startTime,
			ExpireTime: expireTime,
			Status:     status,
			UpdatedBy:  strings.TrimSpace(operator),
			Remark:     strings.TrimSpace(remark),
			CreatedAt:  now,
			UpdatedAt:  now,
		}
		if err := db.DB.Create(&row).Error; err != nil {
			return nil, fmt.Errorf("创建权限点失败: %w", err)
		}
		return &row, nil
	}
	if err != nil {
		return nil, fmt.Errorf("查询权限点失败: %w", err)
	}
	existing.StartTime = startTime
	existing.ExpireTime = expireTime
	existing.Status = status
	existing.UpdatedBy = strings.TrimSpace(operator)
	if strings.TrimSpace(remark) != "" {
		existing.Remark = strings.TrimSpace(remark)
	}
	existing.UpdatedAt = now
	if err := db.DB.Save(&existing).Error; err != nil {
		return nil, fmt.Errorf("更新权限点失败: %w", err)
	}
	return &existing, nil
}

// OverlayGTTUserInfoWithLocalEntitlements 在过渡期保持 /mini/u/info 透传 gtt_bk 音乐信息的同时，
// 强制以 hot_keyword_mini 本库权威 VIP 与 5 大权限点快照全量覆盖合并，杜绝本地撤销/清空后残留 gtt_bk 旧权限。
func OverlayGTTUserInfoWithLocalEntitlements(appID string, userID int64, raw interface{}) interface{} {
	if db.DB == nil || strings.TrimSpace(appID) == "" || userID <= 0 {
		return raw
	}
	root, ok := raw.(map[string]interface{})
	if !ok || root == nil {
		return raw
	}

	snap, err := GetGTTUserEntitlementSnapshot(appID, userID)
	if err != nil || snap == nil {
		if err != nil {
			log.Printf("[GTTEntitlement][WARN] 读取本地权威权益快照失败，临时降级透传上游响应: app=%s uid=%d err=%v", appID, userID, err)
		}
		return raw
	}
	target := gttDataObj(root)

	// 1. 全量权威覆盖 VIP 状态与起止时间（本地无记录或已撤销时，主动清除上游残留的旧时间字段）
	target["is_vip"] = snap.IsVIP
	root["is_vip"] = snap.IsVIP
	if snap.VIPStartTime != nil {
		target["vip_start_time"] = snap.VIPStartTime.Format(time.RFC3339)
		root["vip_start_time"] = snap.VIPStartTime.Format(time.RFC3339)
	} else {
		delete(target, "vip_start_time")
		delete(root, "vip_start_time")
	}
	if snap.VIPExpireTime != nil {
		target["vip_expire_time"] = snap.VIPExpireTime.Format(time.RFC3339)
		root["vip_expire_time"] = snap.VIPExpireTime.Format(time.RFC3339)
	} else {
		delete(target, "vip_expire_time")
		delete(root, "vip_expire_time")
	}

	// 2. 全量权威覆盖 5 大功能权限点列表（本地无记录或全量撤销时覆盖为空切片，绝不透传 gtt_bk 旧 access_list）
	accessItems := make([]interface{}, 0, len(snap.AccessList))
	for _, g := range snap.AccessList {
		item := map[string]interface{}{
			"name": g.AccessName,
		}
		if g.StartTime != nil {
			item["start_time"] = g.StartTime.Format(time.RFC3339)
		}
		if g.ExpireTime != nil {
			item["expire_time"] = g.ExpireTime.Format(time.RFC3339)
		}
		accessItems = append(accessItems, item)
	}
	target["access_list"] = accessItems
	root["access_list"] = accessItems
	return root
}

// CheckAndConsumeGTTDailyAnalysisLimit 执行每日分析次数限流检查与原子计数（北京时间 0 点重置）：
// - bucket == "analysis"：非 VIP 5 次/天，VIP 500 次/天（超限返回 QUOTA_EXCEEDED，触发前端 VIP 引导窗）
// - 其他权限点 bucket：500 次/天。
func CheckAndConsumeGTTDailyAnalysisLimit(ctx context.Context, appID string, userID int64, bucket string, isVIP bool) error {
	if userID <= 0 {
		return domainError("UNAUTHORIZED", "请先登录后再进行分析")
	}
	limit := gttNormalAnalysisDailyLimit
	exceedMsg := fmt.Sprintf("今日免费分析次数已达上限（%d次），开通 VIP 享每日 %d 次额度", gttNormalAnalysisDailyLimit, gttVIPAnalysisDailyLimit)
	if bucket != "analysis" {
		limit = gttAccessFeatureDailyLimit
		exceedMsg = fmt.Sprintf("今日该高级分析次数已达上限（%d次），请明天再试", gttAccessFeatureDailyLimit)
	} else if isVIP {
		limit = gttVIPAnalysisDailyLimit
		exceedMsg = fmt.Sprintf("今日 VIP 分析次数已达上限（%d次），请明天再试", gttVIPAnalysisDailyLimit)
	}

	cst := time.FixedZone("CST", 8*3600)
	nowCST := time.Now().In(cst)
	dayKey := nowCST.Format("2006-01-02")
	nextMidnight := time.Date(nowCST.Year(), nowCST.Month(), nowCST.Day()+1, 0, 0, 0, 0, cst)
	ttl := time.Until(nextMidnight)
	if ttl < time.Minute {
		ttl = time.Hour
	}

	// 1. 优先使用 Redis 原子 Lua 脚本执行 INCR + 首次设 EXPIRE，并防止超限计数残留与键永不过期
	if db.Redis != nil {
		redisKey := fmt.Sprintf("gtt:limit:%s:%s:%d:%s", strings.TrimSpace(appID), bucket, userID, dayKey)
		ttlSeconds := int64(ttl.Seconds())
		if ttlSeconds < 60 {
			ttlSeconds = 3600
		}
		const consumeLimitLua = `
local cur = tonumber(redis.call("GET", KEYS[1]) or "0")
local limit = tonumber(ARGV[1])
if cur >= limit then
	return -1
end
local nextVal = redis.call("INCR", KEYS[1])
if nextVal == 1 or redis.call("TTL", KEYS[1]) < 0 then
	redis.call("EXPIRE", KEYS[1], tonumber(ARGV[2]))
end
return nextVal
`
		res, err := db.Redis.Eval(ctx, consumeLimitLua, []string{redisKey}, limit, ttlSeconds).Int64()
		if err == nil {
			if res < 0 {
				return domainError("QUOTA_EXCEEDED", exceedMsg)
			}
			return nil
		}
	}

	// 2. Redis 未启用或不可用时降级 PostgreSQL 行锁原子计数
	if db.DB == nil {
		return nil
	}
	return db.DB.Transaction(func(tx *gorm.DB) error {
		seed := models.GTTDailyLimitCounter{
			AppID:     appID,
			UserID:    userID,
			Bucket:    bucket,
			DayKey:    dayKey,
			UsedCount: 0,
			UpdatedAt: time.Now(),
		}
		if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&seed).Error; err != nil {
			return err
		}
		var counter models.GTTDailyLimitCounter
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("app_id = ? AND user_id = ? AND bucket = ? AND day_key = ?", appID, userID, bucket, dayKey).
			First(&counter).Error; err != nil {
			return err
		}
		if counter.UsedCount >= limit {
			return domainError("QUOTA_EXCEEDED", exceedMsg)
		}
		return tx.Model(&counter).Updates(map[string]interface{}{
			"used_count": gorm.Expr("used_count + 1"),
			"updated_at": time.Now(),
		}).Error
	})
}

// RefundGTTDailyAnalysisLimit 在上游数据引擎调用失败时退回 1 次当日分析计数，避免上游抖动或无效 ID 浪费用户额度。
func RefundGTTDailyAnalysisLimit(ctx context.Context, appID string, userID int64, bucket string) {
	if userID <= 0 || strings.TrimSpace(bucket) == "" {
		return
	}
	cst := time.FixedZone("CST", 8*3600)
	dayKey := time.Now().In(cst).Format("2006-01-02")

	if db.Redis != nil {
		redisKey := fmt.Sprintf("gtt:limit:%s:%s:%d:%s", strings.TrimSpace(appID), bucket, userID, dayKey)
		// 使用原子 Lua 脚本仅在当前计数 > 0 时递减，不产生负值，也不破坏原键至次日零点的 TTL
		const refundLimitLua = `
local cur = tonumber(redis.call("GET", KEYS[1]) or "0")
if cur > 0 then
	return redis.call("DECR", KEYS[1])
end
return 0
`
		if err := db.Redis.Eval(ctx, refundLimitLua, []string{redisKey}).Err(); err == nil {
			return
		}
	}
	if db.DB == nil {
		return
	}
	_ = db.DB.Model(&models.GTTDailyLimitCounter{}).
		Where("app_id = ? AND user_id = ? AND bucket = ? AND day_key = ? AND used_count > 0", appID, userID, bucket, dayKey).
		Updates(map[string]interface{}{
			"used_count": gorm.Expr("used_count - 1"),
			"updated_at": time.Now(),
		}).Error
}

// RequireGTTAccess 校验指定用户是否拥有未过期的目标权限点。
func RequireGTTAccess(appID string, userID int64, accessName, cnLabel string) (*GTTUserEntitlementSnapshot, error) {
	if userID <= 0 {
		return nil, domainError("UNAUTHORIZED", "请先登录后再使用该功能")
	}
	snap, err := GetGTTUserEntitlementSnapshot(appID, userID)
	if err != nil {
		return nil, domainError("INTERNAL_ERROR", err.Error())
	}
	if !snap.ActiveAccess[accessName] {
		if cnLabel == "" {
			cnLabel = gttAccessDisplayName(accessName)
		}
		return nil, domainError("FORBIDDEN", fmt.Sprintf("您尚未开通「%s」权限或权限已过期，请联系客服开通", cnLabel))
	}
	return snap, nil
}

// RequireGTTVIP 校验指定用户是否为有效 VIP。
func RequireGTTVIP(appID string, userID int64) (*GTTUserEntitlementSnapshot, error) {
	if userID <= 0 {
		return nil, domainError("UNAUTHORIZED", "请先登录后再使用该功能")
	}
	snap, err := GetGTTUserEntitlementSnapshot(appID, userID)
	if err != nil {
		return nil, domainError("INTERNAL_ERROR", err.Error())
	}
	if !snap.IsVIP {
		return nil, domainError("QUOTA_EXCEEDED", "该高级功能仅限 VIP 会员使用，请联系客服开通 VIP")
	}
	return snap, nil
}

// loadLocalEntitlementSummary 供页面信封 viewer 与历史摘要同步（优先读取本地权威权益表）。
func loadLocalEntitlementSummary(appID string, userID int64) (hasLocal bool, isVIP bool, vipExpireAt string, accessNames []string) {
	if db.DB == nil || strings.TrimSpace(appID) == "" || userID <= 0 {
		return false, false, "", nil
	}
	var vip models.GTTUserVIP
	hasVIPRow := db.DB.Where("app_id = ? AND user_id = ?", appID, userID).First(&vip).Error == nil
	// 先统计包含 revoked 在内的全部本地授权记录，避免全部权限点被撤销后误判 hasLocal=false 而回退旧 upstream_user_links
	var totalGrantCount int64
	_ = db.DB.Model(&models.GTTUserAccessGrant{}).Where("app_id = ? AND user_id = ?", appID, userID).Count(&totalGrantCount).Error
	if !hasVIPRow && totalGrantCount == 0 {
		return false, false, "", nil
	}
	var grants []models.GTTUserAccessGrant
	if totalGrantCount > 0 {
		_ = db.DB.Where("app_id = ? AND user_id = ? AND status <> ?", appID, userID, "revoked").Find(&grants).Error
	}
	now := time.Now()
	if hasVIPRow {
		isVIP = vip.IsActiveAt(now)
		if vip.VIPExpireTime != nil {
			vipExpireAt = vip.VIPExpireTime.Format(time.RFC3339)
		}
	}
	names := make([]string, 0, len(grants))
	for _, g := range grants {
		if g.IsActiveAt(now) && strings.TrimSpace(g.AccessName) != "" {
			names = append(names, strings.TrimSpace(g.AccessName))
		}
	}
	return true, isVIP, vipExpireAt, names
}

// marshalJSONString 将任意结构安全序列化为 JSON 字符串。
func marshalJSONString(v interface{}, fallback string) string {
	if v == nil {
		return fallback
	}
	raw, err := json.Marshal(v)
	if err != nil || len(raw) == 0 {
		return fallback
	}
	return string(raw)
}
