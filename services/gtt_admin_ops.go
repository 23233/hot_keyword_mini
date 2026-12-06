// Package services gtt_admin_ops.go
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
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// GTTAdminUserSearchItem 运营后台用户搜索列表项。
type GTTAdminUserSearchItem struct {
	// 本地用户 ID。
	UserID int64 `json:"user_id"`
	// 所属小程序 AppID。
	AppID string `json:"app_id"`
	// 用户昵称。
	NickName string `json:"nick_name"`
	// 绑定手机号。
	PhoneNumber string `json:"phone_number"`
	// 微信 OpenID。
	WechatOpenID string `json:"wechat_open_id"`
	// 历史歌推推分析 UID（若存在）。
	LegacyUID string `json:"legacy_uid,omitempty"`
	// 当前 VIP 是否有效。
	IsVIP bool `json:"is_vip"`
	// VIP 到期时间。
	VIPExpireTime *time.Time `json:"vip_expire_time,omitempty"`
	// 当前生效的权限点名称列表。
	ActiveAccess []string `json:"active_access"`
	// 单曲溯源剩余次数。
	SongTraceBalance int64 `json:"song_trace_balance"`
	// 歌单导出剩余次数。
	PlaylistExportBalance int64 `json:"playlist_export_balance"`
	// 注册时间。
	CreatedAt time.Time `json:"created_at"`
}

// GTTAdminUserBasic 运营后台用户基础资料。
type GTTAdminUserBasic struct {
	// 本地用户 ID。
	UserID int64 `json:"user_id"`
	// 所属小程序 AppID。
	AppID string `json:"app_id"`
	// 用户昵称。
	NickName string `json:"nick_name"`
	// 绑定手机号。
	PhoneNumber string `json:"phone_number"`
	// 微信 OpenID。
	WechatOpenID string `json:"wechat_open_id"`
	// 微信 UnionID。
	WechatUnionID string `json:"wechat_union_id,omitempty"`
	// 注册时间。
	CreatedAt time.Time `json:"created_at"`
}

// GTTAdminUserProfile 运营后台单用户一站式完整画像（1:1 承接原 vip_admin/query）。
type GTTAdminUserProfile struct {
	// 用户基础资料。
	User GTTAdminUserBasic `json:"user"`
	// 与下游 gtt_bk 通信使用的 X-Actor-Id。
	ActorID string `json:"actor_id"`
	// 历史歌推推分析 UID。
	LegacyUID string `json:"legacy_uid,omitempty"`
	// 上游映射类型（analysis / music）。
	UpstreamUserType string `json:"upstream_user_type,omitempty"`
	// 权威 VIP 与 5 大权限点快照。
	Entitlements *GTTUserEntitlementSnapshot `json:"entitlements"`
	// 单次付费配额账户映射（song_trace_report / playlist_export）。
	Quotas map[string]models.GTTQuotaAccount `json:"quotas"`
	// 订阅消息事件开关配置列表。
	Subscriptions []models.GTTSubscriptionConfig `json:"subscriptions"`
	// 3 类官方微信订阅消息模板剩余可用授权次数。
	AuthCounts map[string]int64 `json:"auth_counts"`
	// 收藏总数。
	FavoritesTotal int64 `json:"favorites_total"`
	// 按类型统计的收藏数量。
	FavoritesByType map[string]int64 `json:"favorites_by_type"`
	// 最近收藏明细列表（最多 100 条）。
	Favorites []models.GTTFavorite `json:"favorites"`
	// 歌手盾保护目标列表（Cookie 密文已由模型 json:"-" 屏蔽）。
	ShieldTargets []models.GTTArtistShieldTarget `json:"shield_targets"`
	// 用户定制歌单榜列表。
	CustomRanks []models.GTTCustomPlaylistRank `json:"custom_ranks"`
}

// ComputeGTTExtendWindow 根据当前已存在的起止时间与续期天数计算新的生效窗口：
// 若当前尚未过期，则从原到期时间向后顺延 extendDays 天并保留原开始时间；
// 若已过期或尚未开通，则从 now 开始向后延 extendDays 天。
func ComputeGTTExtendWindow(existingStart, existingExpire *time.Time, extendDays int, now time.Time) (time.Time, time.Time) {
	if extendDays <= 0 {
		extendDays = 1
	}
	cst := time.FixedZone("CST", 8*3600)
	nowCST := now.In(cst)
	if existingExpire != nil && !existingExpire.IsZero() && existingExpire.After(nowCST) {
		start := nowCST
		if existingStart != nil && !existingStart.IsZero() {
			start = existingStart.In(cst)
		}
		return start, existingExpire.In(cst).AddDate(0, 0, extendDays)
	}
	return nowCST, nowCST.AddDate(0, 0, extendDays)
}

// SearchGTTAdminUsers 按手机号、本地 UserID、OpenID、昵称或历史 UID 检索租户用户并聚合关键权益摘要。
func SearchGTTAdminUsers(appID, keyword string, limit int) ([]GTTAdminUserSearchItem, error) {
	if db.DB == nil {
		return nil, errors.New("数据库未初始化")
	}
	cleanAppID := strings.TrimSpace(appID)
	if cleanAppID == "" {
		return nil, errors.New("app_id 不能为空")
	}
	if limit <= 0 || limit > 100 {
		limit = 30
	}
	kw := strings.TrimSpace(keyword)

	q := db.DB.Model(&models.User{}).Where("app_id = ?", cleanAppID)
	if kw != "" {
		// 同步检索 upstream_user_links.upstream_uid 命中的用户 ID，便于用老 UID 查询
		var linkUserIDs []int64
		_ = db.DB.Model(&models.UpstreamUserLink{}).
			Where("app_id = ? AND upstream = ? AND upstream_uid = ?", cleanAppID, "gtt_analytics", kw).
			Pluck("user_id", &linkUserIDs).Error

		likeKW := "%" + kw + "%"
		if numID, err := strconv.ParseInt(kw, 10, 64); err == nil && numID > 0 {
			if len(linkUserIDs) > 0 {
				q = q.Where("id = ? OR phone_number LIKE ? OR wechat_openid = ? OR nickname LIKE ? OR id IN ?", numID, likeKW, kw, likeKW, linkUserIDs)
			} else {
				q = q.Where("id = ? OR phone_number LIKE ? OR wechat_openid = ? OR nickname LIKE ?", numID, likeKW, kw, likeKW)
			}
		} else {
			if len(linkUserIDs) > 0 {
				q = q.Where("phone_number LIKE ? OR wechat_openid = ? OR nickname LIKE ? OR id IN ?", likeKW, kw, likeKW, linkUserIDs)
			} else {
				q = q.Where("phone_number LIKE ? OR wechat_openid = ? OR nickname LIKE ?", likeKW, kw, likeKW)
			}
		}
	}

	var users []models.User
	if err := q.Order("id DESC").Limit(limit).Find(&users).Error; err != nil {
		return nil, fmt.Errorf("查询用户列表失败: %w", err)
	}
	if len(users) == 0 {
		return []GTTAdminUserSearchItem{}, nil
	}

	userIDs := make([]int64, 0, len(users))
	for _, u := range users {
		userIDs = append(userIDs, u.ID)
	}

	// 批量查询历史 UID 映射与配额余额，避免列表 N+1 查询膨胀
	legacyUIDMap := map[int64]string{}
	var links []models.UpstreamUserLink
	_ = db.DB.Where("app_id = ? AND upstream = ? AND user_id IN ?", cleanAppID, "gtt_analytics", userIDs).Find(&links).Error
	for _, l := range links {
		legacyUIDMap[l.UserID] = l.UpstreamUID
	}

	quotaMap := map[int64]map[string]int64{}
	var accounts []models.GTTQuotaAccount
	_ = db.DB.Where("app_id = ? AND user_id IN ?", cleanAppID, userIDs).Find(&accounts).Error
	for _, acc := range accounts {
		if quotaMap[acc.UserID] == nil {
			quotaMap[acc.UserID] = map[string]int64{}
		}
		quotaMap[acc.UserID][acc.Ability] = acc.Balance
	}

	items := make([]GTTAdminUserSearchItem, 0, len(users))
	for _, u := range users {
		snap, _ := GetGTTUserEntitlementSnapshot(cleanAppID, u.ID)
		activeList := make([]string, 0)
		isVIP := false
		var vipExp *time.Time
		if snap != nil {
			isVIP = snap.IsVIP
			vipExp = snap.VIPExpireTime
			for _, accName := range []string{
				models.GTTAccessArtistDataAnalysis,
				models.GTTAccessUserPlaylistDataAnalysis,
				models.GTTAccessSongSourceAnalysis,
				models.GTTAccessSongTrendDetail,
				models.GTTAccessArtistShield,
			} {
				if snap.ActiveAccess[accName] {
					activeList = append(activeList, accName)
				}
			}
		}
		items = append(items, GTTAdminUserSearchItem{
			UserID:                u.ID,
			AppID:                 u.AppID,
			NickName:              u.NickName,
			PhoneNumber:           u.PhoneNumber,
			WechatOpenID:          u.WechatOpenID,
			LegacyUID:             legacyUIDMap[u.ID],
			IsVIP:                 isVIP,
			VIPExpireTime:         vipExp,
			ActiveAccess:          activeList,
			SongTraceBalance:      quotaMap[u.ID][models.GTTAbilitySongTraceReport],
			PlaylistExportBalance: quotaMap[u.ID][models.GTTAbilityPlaylistExport],
			CreatedAt:             u.CreatedAt,
		})
	}
	return items, nil
}

// GetGTTAdminUserProfile 获取运营后台单用户一站式完整业务画像。
func GetGTTAdminUserProfile(appID string, userID int64) (*GTTAdminUserProfile, error) {
	if db.DB == nil {
		return nil, errors.New("数据库未初始化")
	}
	cleanAppID := strings.TrimSpace(appID)
	if cleanAppID == "" || userID <= 0 {
		return nil, errors.New("app_id 与 user_id 不能为空")
	}

	var u models.User
	if err := db.DB.Where("app_id = ? AND id = ?", cleanAppID, userID).First(&u).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, domainError("NOT_FOUND", fmt.Sprintf("未找到租户 %s 下的用户 user_id=%d", cleanAppID, userID))
		}
		return nil, err
	}

	actorID, _ := EnsureGTTActorID(cleanAppID, u.ID, u.WechatOpenID)
	var link models.UpstreamUserLink
	legacyUID := ""
	upstreamUserType := ""
	if err := db.DB.Where("app_id = ? AND upstream = ? AND user_id = ?", cleanAppID, "gtt_analytics", u.ID).First(&link).Error; err == nil {
		legacyUID = link.UpstreamUID
		upstreamUserType = link.UpstreamUserType
	}

	snap, err := GetGTTUserEntitlementSnapshot(cleanAppID, u.ID)
	if err != nil {
		return nil, err
	}

	// 单次配额账户
	quotas := map[string]models.GTTQuotaAccount{
		models.GTTAbilitySongTraceReport: {AppID: cleanAppID, UserID: u.ID, Ability: models.GTTAbilitySongTraceReport},
		models.GTTAbilityPlaylistExport:  {AppID: cleanAppID, UserID: u.ID, Ability: models.GTTAbilityPlaylistExport},
	}
	var accRows []models.GTTQuotaAccount
	_ = db.DB.Where("app_id = ? AND user_id = ?", cleanAppID, u.ID).Find(&accRows).Error
	for _, acc := range accRows {
		quotas[acc.Ability] = acc
	}

	// 订阅消息配置与 3 类模板剩余授权次数
	var subs []models.GTTSubscriptionConfig
	_ = db.DB.Where("app_id = ? AND user_id = ?", cleanAppID, u.ID).Order("id ASC").Find(&subs).Error
	subSvc := NewGTTSubscribeMsgService()
	rawCounts := subSvc.GetAuthCountsMap(cleanAppID, u.ID, []string{
		gttDailyReportTmplID,
		gttAlertTmplID,
		gttTmplTaskComplete,
	})
	authCounts := map[string]int64{
		"daily_report":        rawCounts[gttDailyReportTmplID],
		"artist_shield_alert": rawCounts[gttAlertTmplID],
		"task_complete":       rawCounts[gttTmplTaskComplete],
	}

	// 收藏统计与明细
	var favTotal int64
	_ = db.DB.Model(&models.GTTFavorite{}).Where("app_id = ? AND user_id = ?", cleanAppID, u.ID).Count(&favTotal).Error
	type favGroupRow struct {
		FavType string `gorm:"column:fav_type"`
		Cnt     int64  `gorm:"column:cnt"`
	}
	var favGroups []favGroupRow
	_ = db.DB.Model(&models.GTTFavorite{}).
		Select("fav_type, COUNT(*) AS cnt").
		Where("app_id = ? AND user_id = ?", cleanAppID, u.ID).
		Group("fav_type").
		Scan(&favGroups).Error
	favByType := map[string]int64{
		models.GTTFavoriteTypeSong:         0,
		models.GTTFavoriteTypePlaylist:     0,
		models.GTTFavoriteTypeArtist:       0,
		models.GTTFavoriteTypeUserPlaylist: 0,
	}
	for _, g := range favGroups {
		favByType[g.FavType] = g.Cnt
	}
	var favs []models.GTTFavorite
	_ = db.DB.Where("app_id = ? AND user_id = ?", cleanAppID, u.ID).Order("created_at DESC").Limit(100).Find(&favs).Error

	// 歌手盾保护目标与定制歌单榜
	var shieldTargets []models.GTTArtistShieldTarget
	_ = db.DB.Where("app_id = ? AND user_id = ?", cleanAppID, u.ID).Order("id DESC").Find(&shieldTargets).Error

	var customRanks []models.GTTCustomPlaylistRank
	_ = db.DB.Where("app_id = ? AND user_id = ?", cleanAppID, u.ID).Order("sort_weight ASC, id DESC").Find(&customRanks).Error

	return &GTTAdminUserProfile{
		User: GTTAdminUserBasic{
			UserID:        u.ID,
			AppID:         u.AppID,
			NickName:      u.NickName,
			PhoneNumber:   u.PhoneNumber,
			WechatOpenID:  u.WechatOpenID,
			WechatUnionID: u.WechatUnionID,
			CreatedAt:     u.CreatedAt,
		},
		ActorID:          actorID,
		LegacyUID:        legacyUID,
		UpstreamUserType: upstreamUserType,
		Entitlements:     snap,
		Quotas:           quotas,
		Subscriptions:    subs,
		AuthCounts:       authCounts,
		FavoritesTotal:   favTotal,
		FavoritesByType:  favByType,
		Favorites:        favs,
		ShieldTargets:    shieldTargets,
		CustomRanks:      customRanks,
	}, nil
}

// ResolveDefaultGTTSubTemplateID 按订阅事件类型返回对应的官方微信模板 ID。
func ResolveDefaultGTTSubTemplateID(eventType string) (string, bool) {
	switch strings.TrimSpace(eventType) {
	case models.GTTSubEventFavoriteDailyReport, models.GTTSubEventArtistShieldReport:
		return gttDailyReportTmplID, true
	case models.GTTSubEventArtistShieldAlert:
		return gttAlertTmplID, true
	case models.GTTSubEventTaskComplete:
		return gttTmplTaskComplete, true
	default:
		return "", false
	}
}

// UpdateGTTAdminUserSubscription 管理员更新指定用户的订阅消息开关与时段配置。
func UpdateGTTAdminUserSubscription(appID string, userID int64, eventType string, isEnabled, checkFlag bool, configMap map[string]interface{}) (*models.GTTSubscriptionConfig, error) {
	if db.DB == nil {
		return nil, errors.New("数据库未初始化")
	}
	cleanAppID := strings.TrimSpace(appID)
	cleanEvent := strings.TrimSpace(eventType)
	tmplID, ok := ResolveDefaultGTTSubTemplateID(cleanEvent)
	if !ok {
		return nil, domainError("INVALID_ARGUMENT", "无效的订阅事件类型 event_type")
	}
	var u models.User
	if err := db.DB.Where("app_id = ? AND id = ?", cleanAppID, userID).First(&u).Error; err != nil {
		return nil, domainError("NOT_FOUND", "未找到目标用户")
	}
	return NewGTTSubscribeMsgService().UpsertSubscriptionConfig(cleanAppID, userID, u.WechatOpenID, cleanEvent, tmplID, isEnabled, checkFlag, configMap)
}

// FetchGTTAdminArtistShieldSummary 从下游 gtt_bk 查询指定用户的歌手盾小时汇总报告。
func FetchGTTAdminArtistShieldSummary(ctx context.Context, appID string, userID int64, windowTime string) (interface{}, error) {
	if db.DB == nil {
		return nil, errors.New("数据库未初始化")
	}
	cleanAppID := strings.TrimSpace(appID)
	var u models.User
	if err := db.DB.Where("app_id = ? AND id = ?", cleanAppID, userID).First(&u).Error; err != nil {
		return nil, domainError("NOT_FOUND", "未找到目标用户")
	}
	client, err := NewGTTInternalClientForTenant(cleanAppID)
	if err != nil {
		return nil, err
	}
	actorID, _ := EnsureGTTActorID(cleanAppID, u.ID, u.WechatOpenID)
	path := "/internal/v1/artist-shield/reports/summary"
	if wt := strings.TrimSpace(windowTime); wt != "" {
		path += "?window_time=" + url.QueryEscape(wt)
	}
	resp, err := client.DoJSON(ctx, http.MethodGet, path, nil, &GTTInternalClientOptions{
		ActorID: actorID,
		Timeout: gttInternalDefaultTimeout,
	})
	if err != nil {
		return nil, err
	}
	return resp.Data, nil
}

// TriggerGTTInternalOpsAction 运营后台受控白名单代理调用 gtt_bk 内部数据运维接口。
func TriggerGTTInternalOpsAction(ctx context.Context, appID, action string, payload map[string]interface{}) (interface{}, error) {
	cleanAppID := strings.TrimSpace(appID)
	client, err := NewGTTInternalClientForTenant(cleanAppID)
	if err != nil {
		return nil, err
	}

	var method, path string
	var body interface{}
	timeout := gttInternalLongTimeout

	switch strings.TrimSpace(action) {
	case "artist_shield_run_once":
		method = http.MethodPost
		path = "/internal/v1/ops/artist-shield/run-once"
	case "playlist_snapshot_backfill":
		method = http.MethodPost
		path = "/internal/v1/ops/playlists/snapshot-backfill"
	case "ranks_sync":
		method = http.MethodPost
		path = "/internal/v1/ops/ranks/sync"
	case "ranks_cache_clear":
		method = http.MethodPost
		path = "/internal/v1/ops/ranks/cache/clear"
		timeout = gttInternalDefaultTimeout
	case "playlist_increment_rebuild":
		method = http.MethodPost
		path = "/internal/v1/ops/playlists/increment/rebuild"
		body = map[string]string{
			"start_date": strings.TrimSpace(reqParamString(payload, "start_date")),
			"end_date":   strings.TrimSpace(reqParamString(payload, "end_date")),
		}
	case "playlist_increment_verify":
		method = http.MethodGet
		days := 7
		if d, ok := gttToInt(payload["days"]); ok && d > 0 && d <= 30 {
			days = d
		}
		path = fmt.Sprintf("/internal/v1/ops/playlists/increment/verify?days=%d", days)
		timeout = gttInternalDefaultTimeout
	default:
		return nil, domainError("INVALID_ARGUMENT", "不支持的运维操作 action: "+action)
	}

	resp, err := client.DoJSON(ctx, method, path, body, &GTTInternalClientOptions{
		Timeout: timeout,
	})
	if err != nil {
		return nil, err
	}
	return resp.Data, nil
}

// VerifyGTTTenantUserExists 校验目标 user_id 确实归属于指定租户 app_id，供管理后台 HTTP 与 MCP 共用。
func VerifyGTTTenantUserExists(appID string, userID int64) error {
	cleanAppID := strings.TrimSpace(appID)
	if cleanAppID == "" || userID <= 0 {
		return domainError("INVALID_ARGUMENT", "app_id 与 user_id 不能为空")
	}
	if db.DB == nil {
		return errors.New("数据库未初始化")
	}
	var cnt int64
	if err := db.DB.Model(&models.User{}).Where("app_id = ? AND id = ?", cleanAppID, userID).Count(&cnt).Error; err != nil {
		return err
	}
	if cnt == 0 {
		return domainError("NOT_FOUND", fmt.Sprintf("未找到租户 %s 下的用户 user_id=%d", cleanAppID, userID))
	}
	return nil
}

// ResolveGTTAdminUserID 支持直接传 user_id 或按 phone_number / open_id 解析租户下的本地用户 ID（方便 Agent 按手机号直接操作）。
func ResolveGTTAdminUserID(appID string, userID int64, phoneNumber, openID string) (int64, error) {
	cleanAppID := strings.TrimSpace(appID)
	if cleanAppID == "" {
		return 0, domainError("INVALID_ARGUMENT", "app_id 不能为空")
	}
	if userID > 0 {
		if err := VerifyGTTTenantUserExists(cleanAppID, userID); err != nil {
			return 0, err
		}
		return userID, nil
	}
	if db.DB == nil {
		return 0, errors.New("数据库未初始化")
	}
	phone := strings.TrimSpace(phoneNumber)
	oid := strings.TrimSpace(openID)
	if phone != "" {
		var u models.User
		if err := db.DB.Where("app_id = ? AND phone_number = ?", cleanAppID, phone).Order("id ASC").First(&u).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return 0, domainError("NOT_FOUND", fmt.Sprintf("未找到绑定手机号 %s 的用户", phone))
			}
			return 0, err
		}
		return u.ID, nil
	}
	if oid != "" {
		var u models.User
		if err := db.DB.Where("app_id = ? AND wechat_openid = ?", cleanAppID, oid).First(&u).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return 0, domainError("NOT_FOUND", fmt.Sprintf("未找到 OpenID=%s 的用户", oid))
			}
			return 0, err
		}
		return u.ID, nil
	}
	return 0, domainError("INVALID_ARGUMENT", "请提供 user_id、phone_number 或 open_id")
}

// ParseGTTAdminOptionalTime 严格解析管理端可选时间参数（空串返回 nil；非空格式错误直接报错阻断静默脏写）。
func ParseGTTAdminOptionalTime(raw string) (*time.Time, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return nil, nil
	}
	cst := time.FixedZone("CST", 8*3600)
	for _, layout := range []string{time.RFC3339Nano, time.RFC3339, "2006-01-02 15:04:05", "2006-01-02"} {
		if t, err := time.ParseInLocation(layout, s, cst); err == nil {
			return &t, nil
		}
	}
	return nil, fmt.Errorf("时间格式无效（支持 RFC3339 / YYYY-MM-DD HH:mm:ss / YYYY-MM-DD）: %s", s)
}

// GTTAdminVIPSaveInput 管理后台与 MCP 共用的 VIP 设置/续期入参。
type GTTAdminVIPSaveInput struct {
	// 所属小程序 AppID。
	AppID string `json:"app_id"`
	// 本地用户 ID（可留空，配合 PhoneNumber / OpenID 自动解析）。
	UserID int64 `json:"user_id"`
	// 手机号（可选，用于快捷定位用户）。
	PhoneNumber string `json:"phone_number"`
	// 微信 OpenID（可选，用于快捷定位用户）。
	OpenID string `json:"open_id"`
	// 是否开通 VIP。
	IsVIP bool `json:"is_vip"`
	// 快捷顺延天数（>0 时在当前未过期时间基础上自动顺延）。
	ExtendDays int `json:"extend_days"`
	// 指定 VIP 生效开始时间（CST）。
	VIPStartTime string `json:"vip_start_time"`
	// 指定 VIP 到期时间（CST）。
	VIPExpireTime string `json:"vip_expire_time"`
	// 操作备注。
	Remark string `json:"remark"`
}

// SaveGTTAdminVIP 统一执行管理后台与 MCP 的 VIP 开通、顺延与取消。
func SaveGTTAdminVIP(in GTTAdminVIPSaveInput, operator string) (*models.GTTUserVIP, error) {
	cleanAppID := strings.TrimSpace(in.AppID)
	uid, err := ResolveGTTAdminUserID(cleanAppID, in.UserID, in.PhoneNumber, in.OpenID)
	if err != nil {
		return nil, err
	}
	var startT, expT *time.Time
	isVIP := in.IsVIP
	if in.ExtendDays > 0 {
		snap, snapErr := GetGTTUserEntitlementSnapshot(cleanAppID, uid)
		if snapErr != nil {
			return nil, snapErr
		}
		s, e := ComputeGTTExtendWindow(snap.VIPStartTime, snap.VIPExpireTime, in.ExtendDays, time.Now())
		startT, expT = &s, &e
		isVIP = true
	} else {
		startT, err = ParseGTTAdminOptionalTime(in.VIPStartTime)
		if err != nil {
			return nil, domainError("INVALID_ARGUMENT", "vip_start_time "+err.Error())
		}
		expT, err = ParseGTTAdminOptionalTime(in.VIPExpireTime)
		if err != nil {
			return nil, domainError("INVALID_ARGUMENT", "vip_expire_time "+err.Error())
		}
		if isVIP && expT == nil {
			return nil, domainError("INVALID_ARGUMENT", "开通 VIP 时必须指定有效的 vip_expire_time 或 extend_days")
		}
	}
	return UpsertGTTUserVIP(cleanAppID, uid, isVIP, startT, expT, operator, in.Remark)
}

// GTTAdminAccessSaveInput 管理后台与 MCP 共用的 5 大权限点设置/续期/撤销入参。
type GTTAdminAccessSaveInput struct {
	// 所属小程序 AppID。
	AppID string `json:"app_id"`
	// 本地用户 ID（可留空，配合 PhoneNumber / OpenID 自动解析）。
	UserID int64 `json:"user_id"`
	// 手机号（可选）。
	PhoneNumber string `json:"phone_number"`
	// 微信 OpenID（可选）。
	OpenID string `json:"open_id"`
	// 权限点名称（5 大白名单之一）。
	AccessName string `json:"access_name"`
	// 快捷顺延天数（>0 时自动顺延并置为 active）。
	ExtendDays int `json:"extend_days"`
	// 指定开始时间（CST）。
	StartTime string `json:"start_time"`
	// 指定到期时间（CST）。
	ExpireTime string `json:"expire_time"`
	// 状态：active / revoked。
	Status string `json:"status"`
	// 操作备注。
	Remark string `json:"remark"`
}

// SaveGTTAdminAccess 统一执行管理后台与 MCP 的权限点设置/续期/撤销，并在修改歌手盾时异步同步下游。
func SaveGTTAdminAccess(in GTTAdminAccessSaveInput, operator string) (*models.GTTUserAccessGrant, error) {
	cleanAppID := strings.TrimSpace(in.AppID)
	cleanAccess := strings.TrimSpace(in.AccessName)
	if !models.IsValidGTTAccessName(cleanAccess) {
		return nil, domainError("INVALID_ARGUMENT", "无效的权限点名称 access_name")
	}
	uid, err := ResolveGTTAdminUserID(cleanAppID, in.UserID, in.PhoneNumber, in.OpenID)
	if err != nil {
		return nil, err
	}
	var startT, expT *time.Time
	status := in.Status
	if in.ExtendDays > 0 {
		var curStart, curExp *time.Time
		if snap, snapErr := GetGTTUserEntitlementSnapshot(cleanAppID, uid); snapErr == nil && snap != nil {
			for _, g := range snap.AccessList {
				if g.AccessName == cleanAccess {
					curStart = g.StartTime
					curExp = g.ExpireTime
					break
				}
			}
		}
		s, e := ComputeGTTExtendWindow(curStart, curExp, in.ExtendDays, time.Now())
		startT, expT = &s, &e
		status = "active"
	} else {
		startT, err = ParseGTTAdminOptionalTime(in.StartTime)
		if err != nil {
			return nil, domainError("INVALID_ARGUMENT", "start_time "+err.Error())
		}
		expT, err = ParseGTTAdminOptionalTime(in.ExpireTime)
		if err != nil {
			return nil, domainError("INVALID_ARGUMENT", "expire_time "+err.Error())
		}
	}
	row, err := UpsertGTTUserAccessGrant(cleanAppID, uid, cleanAccess, startT, expT, status, operator, in.Remark)
	if err != nil {
		return nil, err
	}
	if cleanAccess == models.GTTAccessArtistShield && !IsGTTCutoverForceOff() {
		go func(appID string, targetUID int64) {
			bgCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()
			_ = SyncUserArtistShieldTargetsToGTT(bgCtx, appID, targetUID)
		}(cleanAppID, uid)
	}
	return row, nil
}

// GTTAdminCustomRankSaveInput 管理后台与 MCP 共用的定制歌单榜保存入参。
type GTTAdminCustomRankSaveInput struct {
	// 所属小程序 AppID。
	AppID string `json:"app_id"`
	// 定制榜唯一 ID（新建可留空自动生成）。
	RankID string `json:"rank_id"`
	// 归属本地用户 ID。
	UserID int64 `json:"user_id"`
	// 归属用户手机号（可选）。
	PhoneNumber string `json:"tel_phone"`
	// 榜单名称。
	Name string `json:"name"`
	// 榜单描述。
	Description string `json:"description"`
	// 筛选排序条件 JSON 对象。
	Condition map[string]interface{} `json:"condition"`
	// 是否允许用户切换日期。
	AllowDateSwitch bool `json:"allow_date_switch"`
	// 是否启用。
	Enabled bool `json:"enabled"`
	// 排序权重。
	SortWeight int `json:"sort_weight"`
	// 生效开始时间（CST）。
	StartTime string `json:"start_time"`
	// 到期时间（CST）。
	ExpireTime string `json:"expire_time"`
	// 内部备注。
	Remark string `json:"remark"`
}

// SaveGTTAdminCustomRank 统一执行定制歌单榜创建/更新并在启用时异步预热缓存。
func SaveGTTAdminCustomRank(in GTTAdminCustomRankSaveInput) (*models.GTTCustomPlaylistRank, error) {
	if db.DB == nil {
		return nil, errors.New("数据库未初始化")
	}
	cleanAppID := strings.TrimSpace(in.AppID)
	cleanName := strings.TrimSpace(in.Name)
	if cleanAppID == "" || cleanName == "" {
		return nil, domainError("INVALID_ARGUMENT", "app_id 与 name 不能为空")
	}
	uid, err := ResolveGTTAdminUserID(cleanAppID, in.UserID, in.PhoneNumber, "")
	if err != nil {
		return nil, err
	}
	startT, err := ParseGTTAdminOptionalTime(in.StartTime)
	if err != nil {
		return nil, domainError("INVALID_ARGUMENT", "start_time "+err.Error())
	}
	expT, err := ParseGTTAdminOptionalTime(in.ExpireTime)
	if err != nil {
		return nil, domainError("INVALID_ARGUMENT", "expire_time "+err.Error())
	}
	rankID := strings.TrimSpace(in.RankID)
	if rankID == "" {
		rankID = "crank_" + strings.ReplaceAll(uuid.NewString(), "-", "")[:16]
	}
	cond := in.Condition
	if cond == nil {
		cond = map[string]interface{}{}
	}
	condBytes, _ := json.Marshal(cond)
	condJSON := models.NormalizeJSONBObject(string(condBytes))
	now := time.Now()
	var row models.GTTCustomPlaylistRank
	findErr := db.DB.Where("app_id = ? AND rank_id = ?", cleanAppID, rankID).First(&row).Error
	if errors.Is(findErr, gorm.ErrRecordNotFound) {
		row = models.GTTCustomPlaylistRank{
			AppID:           cleanAppID,
			RankID:          rankID,
			UserID:          uid,
			PhoneNumber:     strings.TrimSpace(in.PhoneNumber),
			Name:            cleanName,
			Description:     strings.TrimSpace(in.Description),
			Condition:       condJSON,
			AllowDateSwitch: in.AllowDateSwitch,
			Enabled:         in.Enabled,
			SortWeight:      in.SortWeight,
			StartTime:       startT,
			ExpireTime:      expT,
			Remark:          strings.TrimSpace(in.Remark),
			CreatedAt:       now,
			UpdatedAt:       now,
		}
		if err := db.DB.Create(&row).Error; err != nil {
			return nil, err
		}
	} else if findErr == nil {
		if row.UserID != uid {
			row.LegacyUID = ""
		}
		row.UserID = uid
		row.PhoneNumber = strings.TrimSpace(in.PhoneNumber)
		row.Name = cleanName
		row.Description = strings.TrimSpace(in.Description)
		row.Condition = condJSON
		row.AllowDateSwitch = in.AllowDateSwitch
		row.Enabled = in.Enabled
		row.SortWeight = in.SortWeight
		row.StartTime = startT
		row.ExpireTime = expT
		row.Remark = strings.TrimSpace(in.Remark)
		row.UpdatedAt = now
		if err := db.DB.Save(&row).Error; err != nil {
			return nil, err
		}
	} else {
		return nil, findErr
	}
	if row.Enabled {
		go func(appID string) {
			bgCtx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
			defer cancel()
			_, _ = WarmGTTActiveCustomRanks(bgCtx, appID)
		}(row.AppID)
	}
	return &row, nil
}

// DeleteGTTAdminCustomRank 删除租户下指定的定制歌单榜。
func DeleteGTTAdminCustomRank(appID, rankID string) error {
	if db.DB == nil {
		return errors.New("数据库未初始化")
	}
	cleanAppID := strings.TrimSpace(appID)
	cleanRankID := strings.TrimSpace(rankID)
	if cleanAppID == "" || cleanRankID == "" {
		return domainError("INVALID_ARGUMENT", "app_id 与 rank_id 不能为空")
	}
	res := db.DB.Where("app_id = ? AND rank_id = ?", cleanAppID, cleanRankID).Delete(&models.GTTCustomPlaylistRank{})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return domainError("NOT_FOUND", "未找到该租户下的定制歌单榜")
	}
	return nil
}

// SaveGTTAdminPromotionConfig 事务保存推广页面配置，保证同租户单默认不变量。
func SaveGTTAdminPromotionConfig(appID, configName, description string, tabs []interface{}, isDefault, isActive bool, operator string) (*models.GTTPromotionConfig, error) {
	if db.DB == nil {
		return nil, errors.New("数据库未初始化")
	}
	cleanAppID := strings.TrimSpace(appID)
	cleanConfigName := strings.TrimSpace(configName)
	if cleanAppID == "" || cleanConfigName == "" {
		return nil, domainError("INVALID_ARGUMENT", "app_id 与 config_name 不能为空")
	}
	if tabs == nil {
		tabs = []interface{}{}
	}
	tabsBytes, _ := json.Marshal(tabs)
	tabsJSON := models.NormalizeJSONBArray(string(tabsBytes))
	now := time.Now()
	var existing models.GTTPromotionConfig
	if err := db.DB.Transaction(func(tx *gorm.DB) error {
		if isDefault {
			if err := tx.Model(&models.GTTPromotionConfig{}).
				Where("app_id = ? AND config_name <> ? AND is_default = ?", cleanAppID, cleanConfigName, true).
				Updates(map[string]interface{}{
					"is_default": false,
					"updated_by": operator,
					"updated_at": now,
				}).Error; err != nil {
				return err
			}
		}
		err := tx.Where("app_id = ? AND config_name = ?", cleanAppID, cleanConfigName).First(&existing).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			existing = models.GTTPromotionConfig{
				AppID:       cleanAppID,
				ConfigName:  cleanConfigName,
				Description: strings.TrimSpace(description),
				Tabs:        tabsJSON,
				IsDefault:   isDefault,
				IsActive:    isActive,
				UpdatedBy:   operator,
				CreatedAt:   now,
				UpdatedAt:   now,
			}
			return tx.Create(&existing).Error
		}
		if err != nil {
			return err
		}
		existing.Description = strings.TrimSpace(description)
		existing.Tabs = tabsJSON
		existing.IsDefault = isDefault
		existing.IsActive = isActive
		existing.UpdatedBy = operator
		existing.UpdatedAt = now
		return tx.Save(&existing).Error
	}); err != nil {
		return nil, err
	}
	return &existing, nil
}

// UpdateGTTAdminContactTicketStatus 校验租户与状态枚举后更新歌单联系工单状态。
func UpdateGTTAdminContactTicketStatus(appID string, ticketID int64, status, remark string) error {
	if db.DB == nil {
		return errors.New("数据库未初始化")
	}
	cleanAppID := strings.TrimSpace(appID)
	cleanStatus := strings.ToLower(strings.TrimSpace(status))
	if cleanAppID == "" || ticketID <= 0 {
		return domainError("INVALID_ARGUMENT", "app_id 与 id 不能为空")
	}
	switch cleanStatus {
	case "pending", "contacted", "closed":
	default:
		return domainError("INVALID_ARGUMENT", "无效的工单状态，仅支持 pending / contacted / closed")
	}
	res := db.DB.Model(&models.GTTPlaylistContactTicket{}).
		Where("app_id = ? AND id = ?", cleanAppID, ticketID).
		Updates(map[string]interface{}{
			"status":     cleanStatus,
			"remark":     strings.TrimSpace(remark),
			"updated_at": time.Now(),
		})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return domainError("NOT_FOUND", "未找到该租户下的工单记录")
	}
	return nil
}

// DeleteGTTAdminArtistShieldTarget 删除歌手盾目标并在非熔断态下同步至下游 gtt_bk。
func DeleteGTTAdminArtistShieldTarget(ctx context.Context, appID string, targetID int64) (synced bool, err error) {
	if db.DB == nil {
		return false, errors.New("数据库未初始化")
	}
	cleanAppID := strings.TrimSpace(appID)
	if cleanAppID == "" || targetID <= 0 {
		return false, domainError("INVALID_ARGUMENT", "app_id 与 target_id 不能为空")
	}
	var target models.GTTArtistShieldTarget
	if err := db.DB.Where("app_id = ? AND id = ?", cleanAppID, targetID).First(&target).Error; err != nil {
		return false, domainError("NOT_FOUND", "未找到该租户下的歌手盾目标")
	}
	if err := db.DB.Delete(&target).Error; err != nil {
		return false, err
	}
	if IsGTTCutoverForceOff() {
		return false, nil
	}
	if syncErr := SyncUserArtistShieldTargetsToGTT(ctx, target.AppID, target.UserID); syncErr != nil {
		log.Printf("[GTTAdmin][ALERT] 删除歌手盾目标后同步至 gtt_bk 失败（PG 已删除，下游待补偿）: app=%s uid=%d target_id=%d err=%v",
			target.AppID, target.UserID, target.ID, syncErr)
		return false, syncErr
	}
	return true, nil
}
