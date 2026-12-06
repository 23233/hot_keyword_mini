// Package services gtt_subscribe_msg.go
package services

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"hot_keyword/db"
	"hot_keyword/models"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var (
	// wechatSubscribeSendEndpoint 微信订阅消息官方发送地址（单元测试可覆盖）。
	wechatSubscribeSendEndpoint = "https://api.weixin.qq.com/cgi-bin/message/subscribe/send"
)

const (
	// 微信小程序真实存在的 SDUI 动态承载页跳转路径（与 minifront/src/app.config.ts 严格对齐）。
	gttPageDailyReport                = "pages/dynamic/index?page_id=daily_report"
	gttPageArtistShield               = "pages/dynamic/index?page_id=artist_shield"
	gttPageSongTraceDetailPrefix      = "pages/dynamic/index?page_id=song_trace_report_detail&report_id="
	gttPagePlaylistExportDetailPrefix = "pages/dynamic/index?page_id=playlist_export_detail&report_id="
)

// GTTSubscribeMsgService 统一微信订阅消息管理、授权累次池与幂等下发服务。
type GTTSubscribeMsgService struct{}

// IsAllowedGTTTemplateID 校验微信订阅消息模板 ID 是否在歌推推官方 3 大模板白名单内，防止客户端伪造任意模板刷爆授权表。
func IsAllowedGTTTemplateID(templateID string) bool {
	switch strings.TrimSpace(templateID) {
	case gttDailyReportTmplID, gttAlertTmplID, gttTmplTaskComplete:
		return true
	default:
		return false
	}
}

// NewGTTSubscribeMsgService 创建微信订阅消息服务实例。
func NewGTTSubscribeMsgService() *GTTSubscribeMsgService {
	return &GTTSubscribeMsgService{}
}

// AddAuth 为指定用户与模板累加一次微信订阅消息授权次数。
func (s *GTTSubscribeMsgService) AddAuth(appID string, userID int64, templateID string) (int64, error) {
	if db.DB == nil {
		return 0, errors.New("数据库未初始化")
	}
	appID = strings.TrimSpace(appID)
	templateID = strings.TrimSpace(templateID)
	if appID == "" || userID <= 0 || templateID == "" {
		return 0, domainError("INVALID_ARGUMENT", "app_id、user_id 与 template_id 不能为空")
	}
	now := time.Now()
	row := models.GTTSubscriptionAuth{
		AppID:      appID,
		UserID:     userID,
		TemplateID: templateID,
		IsUsed:     false,
		AuthTime:   now.Unix(),
		CreatedAt:  now,
	}
	if err := db.DB.Create(&row).Error; err != nil {
		return 0, fmt.Errorf("记录订阅消息授权次数失败: %w", err)
	}
	return s.GetAvailableAuthCount(appID, userID, templateID)
}

// GetAvailableAuthCount 查询指定用户与模板当前可用的订阅授权次数。
func (s *GTTSubscribeMsgService) GetAvailableAuthCount(appID string, userID int64, templateID string) (int64, error) {
	if db.DB == nil || strings.TrimSpace(appID) == "" || userID <= 0 || strings.TrimSpace(templateID) == "" {
		return 0, nil
	}
	var count int64
	err := db.DB.Model(&models.GTTSubscriptionAuth{}).
		Where("app_id = ? AND user_id = ? AND template_id = ? AND is_used = false", strings.TrimSpace(appID), userID, strings.TrimSpace(templateID)).
		Count(&count).Error
	return count, err
}

// GetAuthCountsMap 批量统计指定用户多个模板的可用授权次数。
func (s *GTTSubscribeMsgService) GetAuthCountsMap(appID string, userID int64, templateIDs []string) map[string]int64 {
	res := make(map[string]int64, len(templateIDs))
	for _, tid := range templateIDs {
		res[tid] = 0
	}
	if db.DB == nil || strings.TrimSpace(appID) == "" || userID <= 0 || len(templateIDs) == 0 {
		return res
	}
	type row struct {
		TemplateID string `gorm:"column:template_id"`
		Cnt        int64  `gorm:"column:cnt"`
	}
	var rows []row
	_ = db.DB.Model(&models.GTTSubscriptionAuth{}).
		Select("template_id, COUNT(*) AS cnt").
		Where("app_id = ? AND user_id = ? AND template_id IN ? AND is_used = false", strings.TrimSpace(appID), userID, templateIDs).
		Group("template_id").
		Scan(&rows).Error
	for _, r := range rows {
		res[r.TemplateID] = r.Cnt
	}
	return res
}

// UpsertSubscriptionConfig 创建或更新用户对特定事件的订阅配置（开关、持续订阅标志、通知时段等）。
func (s *GTTSubscribeMsgService) UpsertSubscriptionConfig(appID string, userID int64, openID, eventType, templateID string, isEnabled, checkFlag bool, extraConfig map[string]interface{}) (*models.GTTSubscriptionConfig, error) {
	if db.DB == nil {
		return nil, errors.New("数据库未初始化")
	}
	appID = strings.TrimSpace(appID)
	eventType = strings.TrimSpace(eventType)
	templateID = strings.TrimSpace(templateID)
	if appID == "" || userID <= 0 || eventType == "" {
		return nil, domainError("INVALID_ARGUMENT", "订阅配置参数不完整")
	}
	now := time.Now()
	var existing models.GTTSubscriptionConfig
	err := db.DB.Where("app_id = ? AND user_id = ? AND event_type = ?", appID, userID, eventType).First(&existing).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		row := models.GTTSubscriptionConfig{
			AppID:      appID,
			UserID:     userID,
			OpenID:     strings.TrimSpace(openID),
			EventType:  eventType,
			TemplateID: templateID,
			IsEnabled:  isEnabled,
			CheckFlag:  checkFlag,
			Config:     marshalJSONString(extraConfig, "{}"),
			CreatedAt:  now,
			UpdatedAt:  now,
		}
		if err := db.DB.Create(&row).Error; err != nil {
			return nil, fmt.Errorf("创建订阅配置失败: %w", err)
		}
		return &row, nil
	}
	if err != nil {
		return nil, fmt.Errorf("查询订阅配置失败: %w", err)
	}
	if strings.TrimSpace(openID) != "" {
		existing.OpenID = strings.TrimSpace(openID)
	}
	if templateID != "" {
		existing.TemplateID = templateID
	}
	existing.IsEnabled = isEnabled
	existing.CheckFlag = checkFlag
	if extraConfig != nil {
		merged := map[string]interface{}{}
		_ = json.Unmarshal([]byte(existing.Config), &merged)
		for k, v := range extraConfig {
			merged[k] = v
		}
		existing.Config = marshalJSONString(merged, "{}")
	}
	existing.UpdatedAt = now
	if err := db.DB.Save(&existing).Error; err != nil {
		return nil, fmt.Errorf("更新订阅配置失败: %w", err)
	}
	return &existing, nil
}

// GetSubscriptionConfig 查询指定用户的单类事件订阅配置。
func (s *GTTSubscribeMsgService) GetSubscriptionConfig(appID string, userID int64, eventType string) (*models.GTTSubscriptionConfig, error) {
	if db.DB == nil {
		return nil, nil
	}
	var cfg models.GTTSubscriptionConfig
	err := db.DB.Where("app_id = ? AND user_id = ? AND event_type = ?", strings.TrimSpace(appID), userID, strings.TrimSpace(eventType)).First(&cfg).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &cfg, nil
}

// SendSubscribeMessage 事务幂等消耗 1 条授权次数并向微信官方接口发送订阅消息，同时写入审计日志。
func (s *GTTSubscribeMsgService) SendSubscribeMessage(
	ctx context.Context,
	appID string,
	userID int64,
	openID string,
	eventType string,
	templateID string,
	page string,
	data map[string]interface{},
	deliveryKey string,
) error {
	if db.DB == nil {
		return errors.New("数据库未初始化")
	}
	appID = strings.TrimSpace(appID)
	openID = strings.TrimSpace(openID)
	templateID = strings.TrimSpace(templateID)
	deliveryKey = strings.TrimSpace(deliveryKey)
	if appID == "" || userID <= 0 || templateID == "" {
		return errors.New("发送订阅消息参数不完整")
	}
	// 补全用户 OpenID
	if openID == "" {
		var u models.User
		if err := db.DB.Where("app_id = ? AND id = ?", appID, userID).First(&u).Error; err == nil {
			openID = strings.TrimSpace(u.WechatOpenID)
		}
	}
	if openID == "" || strings.HasPrefix(openID, "guest_") {
		return errors.New("用户缺少有效的微信 OpenID，无法发送订阅消息")
	}

	// 1. 幂等校验与原子扣减 1 条未使用的授权记录
	var consumedAuthID int64
	alreadyDelivered := false
	err := db.DB.Transaction(func(tx *gorm.DB) error {
		if deliveryKey != "" {
			var existing models.GTTSubscriptionAuth
			if findErr := tx.Where("app_id = ? AND user_id = ? AND template_id = ? AND delivery_key = ?", appID, userID, templateID, deliveryKey).First(&existing).Error; findErr == nil {
				alreadyDelivered = true
				return nil
			}
		}
		var auth models.GTTSubscriptionAuth
		findErr := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("app_id = ? AND user_id = ? AND template_id = ? AND is_used = false", appID, userID, templateID).
			Order("auth_time ASC, id ASC").
			First(&auth).Error
		if errors.Is(findErr, gorm.ErrRecordNotFound) {
			return domainError("NO_AUTH", "用户暂无可用的订阅消息授权次数")
		}
		if findErr != nil {
			return findErr
		}
		nowUnix := time.Now().Unix()
		if err := tx.Model(&auth).Updates(map[string]interface{}{
			"is_used":      true,
			"used_time":    nowUnix,
			"used_by":      eventType,
			"delivery_key": deliveryKey,
		}).Error; err != nil {
			// 在高并发场景（如 Webhook 与兜底轮询同时抵达）下，若命中部分唯一索引 ux_gtt_sub_auth_delivery 冲突，
			// 说明另一事务已抢占该 delivery_key 并完成扣减发送，直接视作幂等已投递，严禁重发或扣减二次授权。
			if deliveryKey != "" && isGTTUniqueViolationErr(err) {
				alreadyDelivered = true
				return nil
			}
			return err
		}
		consumedAuthID = auth.ID
		return nil
	})
	if err != nil {
		s.writeSendLog(appID, userID, eventType, templateID, "skipped", err.Error(), data, deliveryKey)
		return err
	}
	if alreadyDelivered {
		return nil
	}

	// 2. 读取租户 AppSecret 获取微信稳定版 access_token
	var app models.MiniApp
	if err := db.DB.Where("app_id = ?", appID).First(&app).Error; err != nil {
		s.rollbackConsumedAuth(consumedAuthID)
		s.writeSendLog(appID, userID, eventType, templateID, "failed", "读取租户配置失败", data, deliveryKey)
		return fmt.Errorf("读取小程序配置失败: %w", err)
	}
	accessToken, tokenErr := GetWechatAccessToken(ctx, app.AppID, app.AppSecret)
	if tokenErr != nil {
		s.rollbackConsumedAuth(consumedAuthID)
		s.writeSendLog(appID, userID, eventType, templateID, "failed", tokenErr.Error(), data, deliveryKey)
		return tokenErr
	}

	// 3. 调用微信 subscribe/send API
	payload := map[string]interface{}{
		"touser":      openID,
		"template_id": templateID,
		"page":        page,
		"data":        data,
	}
	bodyBytes, _ := json.Marshal(payload)
	sendURL := wechatSubscribeSendEndpoint + "?access_token=" + url.QueryEscape(accessToken)
	req, reqErr := http.NewRequestWithContext(ctx, http.MethodPost, sendURL, bytes.NewReader(bodyBytes))
	if reqErr != nil {
		s.rollbackConsumedAuth(consumedAuthID)
		return fmt.Errorf("构造微信订阅消息请求失败: %s", SanitizeWechatError(reqErr))
	}
	req.Header.Set("Content-Type", "application/json")
	resp, doErr := sharedWechatHTTPClient.Do(req)
	if doErr != nil {
		s.rollbackConsumedAuth(consumedAuthID)
		msg := SanitizeWechatError(doErr)
		s.writeSendLog(appID, userID, eventType, templateID, "failed", msg, data, deliveryKey)
		return fmt.Errorf("调用微信订阅消息接口失败: %s", msg)
	}
	defer resp.Body.Close()

	rawResp, _ := io.ReadAll(io.LimitReader(resp.Body, maxWechatAPIResponseBytes))
	var wxResp struct {
		ErrCode int    `json:"errcode"`
		ErrMsg  string `json:"errmsg"`
	}
	if decErr := json.Unmarshal(rawResp, &wxResp); decErr != nil {
		s.rollbackConsumedAuth(consumedAuthID)
		s.writeSendLog(appID, userID, eventType, templateID, "failed", "解析微信响应失败", data, deliveryKey)
		return errors.New("解析微信订阅消息响应失败")
	}
	if wxResp.ErrCode != 0 {
		errText := fmt.Sprintf("微信订阅消息返回错误: %d %s", wxResp.ErrCode, wxResp.ErrMsg)
		// 43101 表示用户拒收或无授权，不退回本地授权记录以免死循环重试；其余临时错误退回授权次数
		if wxResp.ErrCode != 43101 {
			s.rollbackConsumedAuth(consumedAuthID)
		}
		s.writeSendLog(appID, userID, eventType, templateID, "failed", errText, data, deliveryKey)
		return errors.New(errText)
	}

	now := time.Now()
	_ = db.DB.Model(&models.GTTSubscriptionConfig{}).
		Where("app_id = ? AND user_id = ? AND event_type = ?", appID, userID, eventType).
		Updates(map[string]interface{}{"last_sent_at": now, "updated_at": now}).Error
	s.writeSendLog(appID, userID, eventType, templateID, "success", "", data, deliveryKey)
	return nil
}

// rollbackConsumedAuth 在微信网络或临时失败时回滚已预占的订阅授权次数。
func (s *GTTSubscribeMsgService) rollbackConsumedAuth(authID int64) {
	if db.DB == nil || authID <= 0 {
		return
	}
	_ = db.DB.Model(&models.GTTSubscriptionAuth{}).
		Where("id = ?", authID).
		Updates(map[string]interface{}{
			"is_used":      false,
			"used_time":    0,
			"used_by":      "",
			"delivery_key": "",
		}).Error
}

func (s *GTTSubscribeMsgService) writeSendLog(appID string, userID int64, eventType, templateID, status, errMsg string, data map[string]interface{}, deliveryKey string) {
	if db.DB == nil {
		return
	}
	_ = db.DB.Create(&models.GTTSubscriptionSendLog{
		AppID:       appID,
		UserID:      userID,
		EventType:   eventType,
		TemplateID:  templateID,
		SendStatus:  status,
		ErrorMsg:    errMsg,
		MessageData: marshalJSONString(data, "{}"),
		DeliveryKey: deliveryKey,
		SendTime:    time.Now(),
	}).Error
}

// truncateWechatThing 按微信订阅消息 thing 字段 20 字符上限安全截断。
func truncateWechatThing(raw string, maxRunes int) string {
	s := strings.TrimSpace(raw)
	if maxRunes <= 0 {
		maxRunes = 20
	}
	runes := []rune(s)
	if len(runes) <= maxRunes {
		return s
	}
	if maxRunes <= 3 {
		return string(runes[:maxRunes])
	}
	return string(runes[:maxRunes-1]) + "…"
}

// BuildGTTShieldAlertMsgData 构造歌手盾风险告警微信订阅消息模板数据（严格对齐 TemplateAlert 字段：thing5/phrase9/thing2/thing4/time3）。
func BuildGTTShieldAlertMsgData(category, statusPhrase, dataStatus, tip string, now time.Time) map[string]interface{} {
	cst := time.FixedZone("CST", 8*3600)
	if now.IsZero() {
		now = time.Now()
	}
	if strings.TrimSpace(category) == "" {
		category = "歌曲流量异常"
	}
	if strings.TrimSpace(statusPhrase) == "" {
		statusPhrase = "风险"
	}
	if strings.TrimSpace(dataStatus) == "" {
		dataStatus = "检测到异常波动"
	}
	if strings.TrimSpace(tip) == "" {
		tip = "请及时查看详情并联系客服"
	}
	return map[string]interface{}{
		"thing5":  map[string]interface{}{"value": truncateWechatThing(category, 20)},
		"phrase9": map[string]interface{}{"value": truncateWechatThing(statusPhrase, 5)},
		"thing2":  map[string]interface{}{"value": truncateWechatThing(dataStatus, 20)},
		"thing4":  map[string]interface{}{"value": truncateWechatThing(tip, 20)},
		"time3":   map[string]interface{}{"value": now.In(cst).Format("2006年01月02日 15:04")},
	}
}

// SendTaskCompleteNotification 向用户发送「任务完成提醒」微信订阅消息（严格对齐 TemplateTaskComplete 字段：thing3/thing12/thing11/time10）。
func (s *GTTSubscribeMsgService) SendTaskCompleteNotification(ctx context.Context, appID string, userID int64, openID, taskName, resultText, page, deliveryKey string) error {
	cst := time.FixedZone("CST", 8*3600)
	if strings.TrimSpace(page) == "" {
		page = "pages/index/index"
	}
	if strings.TrimSpace(resultText) == "" {
		resultText = "已完成"
	}
	msgData := map[string]interface{}{
		"thing3":  map[string]interface{}{"value": truncateWechatThing(taskName, 20)},
		"thing12": map[string]interface{}{"value": truncateWechatThing(resultText, 20)},
		"thing11": map[string]interface{}{"value": "可返回页面查看"},
		"time10":  map[string]interface{}{"value": time.Now().In(cst).Format("2006年01月02日 15:04")},
	}
	return s.SendSubscribeMessage(ctx, appID, userID, openID, models.GTTSubEventTaskComplete, gttTmplTaskComplete, page, msgData, deliveryKey)
}

// isGTTUniqueViolationErr 判断数据库写入错误是否为唯一约束冲突（兼容 PostgreSQL SQLSTATE 23505 与 GORM 错误）。
func isGTTUniqueViolationErr(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		return true
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "23505") ||
		strings.Contains(msg, "duplicate key") ||
		strings.Contains(msg, "unique constraint")
}
