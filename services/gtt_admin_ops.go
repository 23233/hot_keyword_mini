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
	"math"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// gttOrderedAccessNames 歌推推 5 大功能权限点固定展示顺序。
var gttOrderedAccessNames = []string{
	models.GTTAccessArtistDataAnalysis,
	models.GTTAccessUserPlaylistDataAnalysis,
	models.GTTAccessSongSourceAnalysis,
	models.GTTAccessSongTrendDetail,
	models.GTTAccessArtistShield,
}

// GTTAdminUserSummary 运营后台通用客户身份摘要（内嵌于各业务列表，取代裸 user_id 展示）。
type GTTAdminUserSummary struct {
	// 本地用户 ID。
	UserID int64 `json:"user_id"`
	// 用户昵称。
	NickName string `json:"nick_name"`
	// 绑定手机号。
	PhoneNumber string `json:"phone_number"`
	// 面向运营的友好主显示名（优先昵称，其次手机号，兜底“客户 #ID”）。
	DisplayName string `json:"display_name"`
	// 当前 VIP 是否有效。
	IsVIP bool `json:"is_vip"`
	// VIP 运营状态：active（有效）/ expiring（7天内到期）/ expired（已过期）/ none（未开通）。
	VIPStatus string `json:"vip_status"`
	// VIP 剩余有效天数（已过期或未开通时为 0）。
	VIPDaysLeft int `json:"vip_days_left"`
	// VIP 到期时间。
	VIPExpireTime *time.Time `json:"vip_expire_time,omitempty"`
	// 当前生效的功能权限点列表。
	ActiveAccess []string `json:"active_access"`
	// 历史已过期或已撤销的功能权限点列表。
	ExpiredAccess []string `json:"expired_access,omitempty"`
	// 单曲溯源剩余次数。
	SongTraceBalance int64 `json:"song_trace_balance"`
	// 歌单导出剩余次数。
	PlaylistExportBalance int64 `json:"playlist_export_balance"`
}

// GTTAdminUserSearchItem 运营后台用户搜索列表项。
type GTTAdminUserSearchItem struct {
	// 本地用户 ID。
	UserID int64 `json:"user_id"`
	// 所属小程序 AppID。
	AppID string `json:"app_id"`
	// 用户昵称。
	NickName string `json:"nick_name"`
	// 面向运营的友好主显示名。
	DisplayName string `json:"display_name"`
	// 绑定手机号。
	PhoneNumber string `json:"phone_number"`
	// 微信 OpenID。
	WechatOpenID string `json:"wechat_open_id"`
	// 历史歌推推分析 UID（若存在）。
	LegacyUID string `json:"legacy_uid,omitempty"`
	// 当前 VIP 是否有效。
	IsVIP bool `json:"is_vip"`
	// VIP 运营状态：active / expiring / expired / none。
	VIPStatus string `json:"vip_status"`
	// VIP 剩余天数。
	VIPDaysLeft int `json:"vip_days_left"`
	// VIP 到期时间。
	VIPExpireTime *time.Time `json:"vip_expire_time,omitempty"`
	// 当前生效的权限点名称列表。
	ActiveAccess []string `json:"active_access"`
	// 历史已过期或已撤销的权限点名称列表。
	ExpiredAccess []string `json:"expired_access,omitempty"`
	// 单曲溯源剩余次数。
	SongTraceBalance int64 `json:"song_trace_balance"`
	// 歌单导出剩余次数。
	PlaylistExportBalance int64 `json:"playlist_export_balance"`
	// 注册时间。
	CreatedAt time.Time `json:"created_at"`
}

// GTTAdminUserSearchResult 运营后台客户检索分页与计数封装。
type GTTAdminUserSearchResult struct {
	// 当前筛选命中的客户列表。
	Items []GTTAdminUserSearchItem `json:"items"`
	// 命中总人数（不受单页 limit 截断）。
	Total int `json:"total"`
	// 生效的筛选分组名称。
	Filter string `json:"filter"`
}

// GTTAdminOverview 歌推推租户全局运营概览指标。
type GTTAdminOverview struct {
	// 租户总注册用户数。
	TotalUsers int64 `json:"total_users"`
	// 已绑定手机号用户数。
	BoundPhoneUsers int64 `json:"bound_phone_users"`
	// 核心付费/有权益客户数（含有效/历史 VIP、有效/历史权限或有配额余额）。
	PayingUsers int64 `json:"paying_users"`
	// 当前生效 VIP 客户数。
	ActiveVIPUsers int64 `json:"active_vip_users"`
	// 7 天内即将到期 VIP 客户数。
	ExpiringVIPUsers int64 `json:"expiring_vip_users"`
	// 历史已过期 VIP 客户数。
	ExpiredVIPUsers int64 `json:"expired_vip_users"`
	// 拥有任意生效功能权限的客户数。
	ActiveAccessUsers int64 `json:"active_access_users"`
	// 拥有单次配额余额（>0）的客户数。
	HasQuotaUsers int64 `json:"has_quota_users"`
	// 待处理歌单联系工单数。
	PendingTickets int64 `json:"pending_tickets"`
	// 全部歌单联系工单数。
	TotalTickets int64 `json:"total_tickets"`
	// 当前真正生效中的歌手盾目标数（权限有效且已启用）。
	ActiveShieldTargets int64 `json:"active_shield_targets"`
	// 生效中但 Cookie 异常需紧急处理的歌手盾目标数。
	CookieAlertShieldTargets int64 `json:"cookie_alert_shield_targets"`
	// 历史已停用或权限已过期的歌手盾目标数。
	InactiveShieldTargets int64 `json:"inactive_shield_targets"`
	// 歌手盾目标总数。
	TotalShieldTargets int64 `json:"total_shield_targets"`
	// 当前生效中的定制歌单榜数。
	ActiveCustomRanks int64 `json:"active_custom_ranks"`
	// 历史已过期/未开始/已停用的定制歌单榜数。
	InactiveCustomRanks int64 `json:"inactive_custom_ranks"`
	// 定制歌单榜总数。
	TotalCustomRanks int64 `json:"total_custom_ranks"`
}

// GTTAdminArtistShieldTargetItem 附带客户身份摘要与真实生效状态的歌手盾目标列表项。
type GTTAdminArtistShieldTargetItem struct {
	models.GTTArtistShieldTarget
	// 归属客户身份摘要。
	UserSummary *GTTAdminUserSummary `json:"user_summary"`
	// 真实业务状态：active / cookie_expired / access_expired / disabled。
	EffectiveStatus string `json:"effective_status"`
	// 真实业务状态中文标签。
	EffectiveStatusLabel string `json:"effective_status_label"`
	// 归属客户当前是否拥有有效的歌手盾功能权限。
	ShieldAccessActive bool `json:"shield_access_active"`
	// 归属客户的歌手盾权限到期时间（若存在）。
	ShieldAccessExpireTime *time.Time `json:"shield_access_expire_time,omitempty"`
}

// GTTAdminArtistShieldTargetListResult 歌手盾托管列表与分态统计封装。
type GTTAdminArtistShieldTargetListResult struct {
	// 筛选后的列表项。
	Items []GTTAdminArtistShieldTargetItem `json:"items"`
	// 当前生效中目标数（含生效但 Cookie 异常）。
	ActiveCount int `json:"active_count"`
	// 历史停用或权限已过期目标数。
	InactiveCount int `json:"inactive_count"`
	// Cookie 异常告警目标数。
	CookieAlertCount int `json:"cookie_alert_count"`
	// 总条数。
	TotalCount int `json:"total_count"`
}

// GTTAdminCustomRankItem 附带客户身份摘要与有效状态的定制歌单榜列表项。
type GTTAdminCustomRankItem struct {
	models.GTTCustomPlaylistRank
	// 归属客户身份摘要。
	UserSummary *GTTAdminUserSummary `json:"user_summary"`
	// 实时有效状态：valid / not_started / expired / disabled。
	EffectiveStatus string `json:"effective_status"`
	// 实时有效状态中文标签。
	EffectiveStatusLabel string `json:"effective_status_label"`
	// 距离到期剩余天数（无到期时间或已过期时为 0）。
	DaysLeft int `json:"days_left"`
}

// GTTAdminCustomRankListResult 定制歌单榜列表与分态统计封装。
type GTTAdminCustomRankListResult struct {
	// 筛选后的列表项。
	Items []GTTAdminCustomRankItem `json:"items"`
	// 生效中榜单数。
	ActiveCount int `json:"active_count"`
	// 非生效（已过期/未开始/已停用）榜单数。
	InactiveCount int `json:"inactive_count"`
	// 总条数。
	TotalCount int `json:"total_count"`
}

// GTTAdminContactTicketItem 附带客户身份摘要的歌单联系工单列表项。
type GTTAdminContactTicketItem struct {
	models.GTTPlaylistContactTicket
	// 兼容别名字段，确保前后端统一读取歌单 ID。
	PlaylistIDCompat string `json:"playlist_id"`
	// 提单客户身份摘要。
	UserSummary *GTTAdminUserSummary `json:"user_summary"`
}

// GTTAdminQuotaLedgerItem 附带客户身份摘要的单次配额变动流水项。
type GTTAdminQuotaLedgerItem struct {
	models.GTTQuotaLedger
	// 归属客户身份摘要。
	UserSummary *GTTAdminUserSummary `json:"user_summary"`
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

// FormatGTTAdminUserDisplayName 生成面向运营人员的友好客户称呼（优先昵称，其次手机号，兜底“客户 #ID”）。
func FormatGTTAdminUserDisplayName(nickName, phone string, userID int64) string {
	if n := strings.TrimSpace(nickName); n != "" {
		return n
	}
	if p := strings.TrimSpace(phone); p != "" {
		return p
	}
	if userID > 0 {
		return fmt.Sprintf("客户 #%d", userID)
	}
	return "未命名客户"
}

// ComputeGTTDaysLeft 计算距离到期时间的剩余天数（向上取整，已过期或空值返回 0）。
func ComputeGTTDaysLeft(expire *time.Time, now time.Time) int {
	if expire == nil || expire.IsZero() || !expire.After(now) {
		return 0
	}
	days := int(math.Ceil(expire.Sub(now).Hours() / 24.0))
	if days < 1 {
		days = 1
	}
	return days
}

// ComputeGTTVIPDisplayStatus 计算面向运营的 VIP 状态（active/expiring/expired/none）及剩余天数。
func ComputeGTTVIPDisplayStatus(isActive bool, expire *time.Time, now time.Time) (string, int) {
	if isActive {
		days := ComputeGTTDaysLeft(expire, now)
		if days <= 7 {
			return "expiring", days
		}
		return "active", days
	}
	if expire != nil && !expire.IsZero() && now.After(*expire) {
		return "expired", 0
	}
	return "none", 0
}

// ComputeGTTArtistShieldEffectiveStatus 结合配置开关、客户歌手盾权限有效期与 Cookie 健康度计算真实业务状态。
func ComputeGTTArtistShieldEffectiveStatus(target models.GTTArtistShieldTarget, shieldAccessActive bool) (status, label string, isEffective bool) {
	if !target.Enabled {
		return "disabled", "已手动停用", false
	}
	if !shieldAccessActive {
		return "access_expired", "权限已过期（未生效）", false
	}
	if strings.ToLower(strings.TrimSpace(target.CookieStatus)) != "active" {
		return "cookie_expired", "Cookie 异常", true
	}
	return "active", "监控生效中", true
}

// ComputeGTTCustomRankEffectiveStatus 计算定制歌单榜实时有效状态、中文文案及距离到期剩余天数。
func ComputeGTTCustomRankEffectiveStatus(rank models.GTTCustomPlaylistRank, now time.Time) (status, label string, isEffective bool, daysLeft int) {
	st, ok := rank.StatusAt(now)
	switch st {
	case "valid":
		return "valid", "生效中", ok, ComputeGTTDaysLeft(rank.ExpireTime, now)
	case "not_started":
		return "not_started", "未开始", ok, ComputeGTTDaysLeft(rank.ExpireTime, now)
	case "expired":
		return "expired", "已过期", ok, 0
	default:
		return "disabled", "已停用", ok, 0
	}
}

// gttAdminUserBatchBundle 批量客户摘要聚合结果（同时携带历史 UID 与歌手盾权限到期信息，零 N+1）。
type gttAdminUserBatchBundle struct {
	Summaries         map[int64]*GTTAdminUserSummary
	LegacyUIDs        map[int64]string
	ShieldAccessValid map[int64]bool
	ShieldAccessExp   map[int64]*time.Time
}

// batchBuildGTTAdminUserSummaries 一次批量查询并组装指定 userIDs 的完整运营客户身份摘要。
func batchBuildGTTAdminUserSummaries(appID string, userIDs []int64, now time.Time) *gttAdminUserBatchBundle {
	bundle := &gttAdminUserBatchBundle{
		Summaries:         map[int64]*GTTAdminUserSummary{},
		LegacyUIDs:        map[int64]string{},
		ShieldAccessValid: map[int64]bool{},
		ShieldAccessExp:   map[int64]*time.Time{},
	}
	cleanAppID := strings.TrimSpace(appID)
	if db.DB == nil || cleanAppID == "" || len(userIDs) == 0 {
		return bundle
	}

	// 去重 userIDs
	seen := make(map[int64]struct{}, len(userIDs))
	uniqIDs := make([]int64, 0, len(userIDs))
	for _, uid := range userIDs {
		if uid <= 0 {
			continue
		}
		if _, ok := seen[uid]; !ok {
			seen[uid] = struct{}{}
			uniqIDs = append(uniqIDs, uid)
		}
	}
	if len(uniqIDs) == 0 {
		return bundle
	}

	var users []models.User
	_ = db.DB.Where("app_id = ? AND id IN ?", cleanAppID, uniqIDs).Find(&users).Error
	userMap := make(map[int64]models.User, len(users))
	for _, u := range users {
		userMap[u.ID] = u
	}

	var vips []models.GTTUserVIP
	_ = db.DB.Where("app_id = ? AND user_id IN ?", cleanAppID, uniqIDs).Find(&vips).Error
	vipMap := make(map[int64]models.GTTUserVIP, len(vips))
	for _, v := range vips {
		vipMap[v.UserID] = v
	}

	var links []models.UpstreamUserLink
	_ = db.DB.Where("app_id = ? AND upstream = ? AND user_id IN ?", cleanAppID, "gtt_analytics", uniqIDs).Find(&links).Error
	linkMap := make(map[int64]models.UpstreamUserLink, len(links))
	for _, l := range links {
		linkMap[l.UserID] = l
		bundle.LegacyUIDs[l.UserID] = l.UpstreamUID
	}

	var grants []models.GTTUserAccessGrant
	_ = db.DB.Where("app_id = ? AND user_id IN ?", cleanAppID, uniqIDs).Order("id ASC").Find(&grants).Error
	grantMap := make(map[int64]map[string]models.GTTUserAccessGrant, len(uniqIDs))
	for _, g := range grants {
		if grantMap[g.UserID] == nil {
			grantMap[g.UserID] = map[string]models.GTTUserAccessGrant{}
		}
		grantMap[g.UserID][strings.TrimSpace(g.AccessName)] = g
	}

	var accounts []models.GTTQuotaAccount
	_ = db.DB.Where("app_id = ? AND user_id IN ?", cleanAppID, uniqIDs).Find(&accounts).Error
	quotaMap := make(map[int64]map[string]int64, len(uniqIDs))
	for _, acc := range accounts {
		if quotaMap[acc.UserID] == nil {
			quotaMap[acc.UserID] = map[string]int64{}
		}
		quotaMap[acc.UserID][acc.Ability] = acc.Balance
	}

	for _, uid := range uniqIDs {
		u := userMap[uid]
		isVIP := false
		var vipExp *time.Time
		if v, ok := vipMap[uid]; ok {
			isVIP = v.IsActiveAt(now)
			vipExp = v.VIPExpireTime
		} else if l, ok := linkMap[uid]; ok {
			// 与 GetGTTUserEntitlementSnapshot 保持完全一致的过渡兜底口径
			isVIP = l.IsVIP && l.VIPExpireAt != nil && !l.VIPExpireAt.IsZero() && !now.After(*l.VIPExpireAt)
			vipExp = l.VIPExpireAt
		}
		vipStatus, vipDaysLeft := ComputeGTTVIPDisplayStatus(isVIP, vipExp, now)

		activeAccess := make([]string, 0)
		expiredAccess := make([]string, 0)
		uGrants := grantMap[uid]
		for _, accName := range gttOrderedAccessNames {
			g, exists := uGrants[accName]
			if !exists {
				continue
			}
			if g.IsActiveAt(now) {
				activeAccess = append(activeAccess, accName)
				if accName == models.GTTAccessArtistShield {
					bundle.ShieldAccessValid[uid] = true
					bundle.ShieldAccessExp[uid] = g.ExpireTime
				}
			} else {
				expiredAccess = append(expiredAccess, accName)
				if accName == models.GTTAccessArtistShield {
					bundle.ShieldAccessExp[uid] = g.ExpireTime
				}
			}
		}

		bundle.Summaries[uid] = &GTTAdminUserSummary{
			UserID:                uid,
			NickName:              u.NickName,
			PhoneNumber:           u.PhoneNumber,
			DisplayName:           FormatGTTAdminUserDisplayName(u.NickName, u.PhoneNumber, uid),
			IsVIP:                 isVIP,
			VIPStatus:             vipStatus,
			VIPDaysLeft:           vipDaysLeft,
			VIPExpireTime:         vipExp,
			ActiveAccess:          activeAccess,
			ExpiredAccess:         expiredAccess,
			SongTraceBalance:      quotaMap[uid][models.GTTAbilitySongTraceReport],
			PlaylistExportBalance: quotaMap[uid][models.GTTAbilityPlaylistExport],
		}
	}
	return bundle
}

// GetGTTAdminOverview 汇总租户全局运营 KPI（有效 VIP、临期提醒、权限客户、待办工单、生效中歌手盾/定制榜）。
func GetGTTAdminOverview(appID string) (*GTTAdminOverview, error) {
	if db.DB == nil {
		return nil, errors.New("数据库未初始化")
	}
	cleanAppID := strings.TrimSpace(appID)
	if cleanAppID == "" {
		return nil, domainError("INVALID_ARGUMENT", "app_id 不能为空")
	}
	now := time.Now()
	ov := &GTTAdminOverview{}

	_ = db.DB.Model(&models.User{}).Where("app_id = ?", cleanAppID).Count(&ov.TotalUsers).Error
	_ = db.DB.Model(&models.User{}).Where("app_id = ? AND phone_number <> ''", cleanAppID).Count(&ov.BoundPhoneUsers).Error

	// 聚合 VIP / 权限 / 配额关联的客户集合
	payingSet := map[int64]struct{}{}
	activeAccessSet := map[int64]struct{}{}
	hasQuotaSet := map[int64]struct{}{}
	shieldValidSet := map[int64]bool{}

	var vips []models.GTTUserVIP
	_ = db.DB.Where("app_id = ?", cleanAppID).Find(&vips).Error
	vipSeen := map[int64]bool{}
	for _, v := range vips {
		vipSeen[v.UserID] = true
		active := v.IsActiveAt(now)
		st, _ := ComputeGTTVIPDisplayStatus(active, v.VIPExpireTime, now)
		switch st {
		case "active":
			ov.ActiveVIPUsers++
			payingSet[v.UserID] = struct{}{}
		case "expiring":
			ov.ActiveVIPUsers++
			ov.ExpiringVIPUsers++
			payingSet[v.UserID] = struct{}{}
		case "expired":
			ov.ExpiredVIPUsers++
			payingSet[v.UserID] = struct{}{}
		}
	}

	// 过渡兜底：检查未建档 gtt_user_vips 但 upstream_user_links 标记 VIP 的用户
	var links []models.UpstreamUserLink
	_ = db.DB.Where("app_id = ? AND upstream = ? AND is_vip = ?", cleanAppID, "gtt_analytics", true).Find(&links).Error
	for _, l := range links {
		if vipSeen[l.UserID] {
			continue
		}
		active := l.VIPExpireAt != nil && !l.VIPExpireAt.IsZero() && !now.After(*l.VIPExpireAt)
		st, _ := ComputeGTTVIPDisplayStatus(active, l.VIPExpireAt, now)
		switch st {
		case "active":
			ov.ActiveVIPUsers++
			payingSet[l.UserID] = struct{}{}
		case "expiring":
			ov.ActiveVIPUsers++
			ov.ExpiringVIPUsers++
			payingSet[l.UserID] = struct{}{}
		case "expired":
			ov.ExpiredVIPUsers++
			payingSet[l.UserID] = struct{}{}
		}
	}

	var grants []models.GTTUserAccessGrant
	_ = db.DB.Where("app_id = ?", cleanAppID).Find(&grants).Error
	for _, g := range grants {
		payingSet[g.UserID] = struct{}{}
		if g.IsActiveAt(now) {
			activeAccessSet[g.UserID] = struct{}{}
			if strings.TrimSpace(g.AccessName) == models.GTTAccessArtistShield {
				shieldValidSet[g.UserID] = true
			}
		}
	}

	var accounts []models.GTTQuotaAccount
	_ = db.DB.Where("app_id = ? AND balance > 0", cleanAppID).Find(&accounts).Error
	for _, acc := range accounts {
		hasQuotaSet[acc.UserID] = struct{}{}
		payingSet[acc.UserID] = struct{}{}
	}

	ov.ActiveAccessUsers = int64(len(activeAccessSet))
	ov.HasQuotaUsers = int64(len(hasQuotaSet))
	ov.PayingUsers = int64(len(payingSet))

	// 工单统计
	_ = db.DB.Model(&models.GTTPlaylistContactTicket{}).Where("app_id = ?", cleanAppID).Count(&ov.TotalTickets).Error
	_ = db.DB.Model(&models.GTTPlaylistContactTicket{}).Where("app_id = ? AND status = ?", cleanAppID, "pending").Count(&ov.PendingTickets).Error

	// 歌手盾目标按真实生效状态统计
	var targets []models.GTTArtistShieldTarget
	_ = db.DB.Where("app_id = ?", cleanAppID).Find(&targets).Error
	ov.TotalShieldTargets = int64(len(targets))
	for _, t := range targets {
		st, _, isEff := ComputeGTTArtistShieldEffectiveStatus(t, shieldValidSet[t.UserID])
		if isEff {
			ov.ActiveShieldTargets++
			if st == "cookie_expired" {
				ov.CookieAlertShieldTargets++
			}
		} else {
			ov.InactiveShieldTargets++
		}
	}

	// 定制歌单榜按实时状态统计
	var ranks []models.GTTCustomPlaylistRank
	_ = db.DB.Where("app_id = ?", cleanAppID).Find(&ranks).Error
	ov.TotalCustomRanks = int64(len(ranks))
	for _, r := range ranks {
		if _, ok := r.StatusAt(now); ok {
			ov.ActiveCustomRanks++
		} else {
			ov.InactiveCustomRanks++
		}
	}

	return ov, nil
}

// SearchGTTAdminUsers 按手机号、本地 UserID、OpenID、昵称或历史 UID 检索租户用户并聚合关键权益摘要（保持 MCP 签名兼容）。
func SearchGTTAdminUsers(appID, keyword string, limit int) ([]GTTAdminUserSearchItem, error) {
	res, err := SearchGTTAdminUsersWithOptions(appID, keyword, "all", limit)
	if err != nil {
		return nil, err
	}
	return res.Items, nil
}

// SearchGTTAdminUsersWithOptions 支持按运营客户分组筛选（paying/vip/vip_expiring/vip_expired/has_access/has_quota/bound_phone/all）与关键词检索。
func SearchGTTAdminUsersWithOptions(appID, keyword, filter string, limit int) (*GTTAdminUserSearchResult, error) {
	if db.DB == nil {
		return nil, errors.New("数据库未初始化")
	}
	cleanAppID := strings.TrimSpace(appID)
	if cleanAppID == "" {
		return nil, errors.New("app_id 不能为空")
	}
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	kw := strings.TrimSpace(keyword)
	cleanFilter := strings.ToLower(strings.TrimSpace(filter))
	if cleanFilter == "" {
		cleanFilter = "all"
	}
	now := time.Now()

	// 先构建基础用户查询（支持按手机号/昵称/OpenID/UserID/历史 UID 检索）
	q := db.DB.Model(&models.User{}).Where("app_id = ?", cleanAppID)
	if cleanFilter == "bound_phone" {
		q = q.Where("phone_number <> ''")
	}
	if kw != "" {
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

	// 若按权益/付费分组筛选，先在权益表收窄候选 user_id 集合，避免在大表全扫
	isEntitlementFilter := cleanFilter == "paying" || cleanFilter == "vip" || cleanFilter == "vip_expiring" ||
		cleanFilter == "vip_expired" || cleanFilter == "has_access" || cleanFilter == "has_quota" ||
		strings.HasPrefix(cleanFilter, "access:")
	if isEntitlementFilter {
		candSet := map[int64]struct{}{}
		addIDs := func(ids []int64) {
			for _, id := range ids {
				if id > 0 {
					candSet[id] = struct{}{}
				}
			}
		}
		if cleanFilter == "paying" || cleanFilter == "vip" || cleanFilter == "vip_expiring" || cleanFilter == "vip_expired" {
			var ids []int64
			_ = db.DB.Model(&models.GTTUserVIP{}).Where("app_id = ?", cleanAppID).Pluck("user_id", &ids).Error
			addIDs(ids)
			var linkIDs []int64
			_ = db.DB.Model(&models.UpstreamUserLink{}).Where("app_id = ? AND upstream = ? AND is_vip = ?", cleanAppID, "gtt_analytics", true).Pluck("user_id", &linkIDs).Error
			addIDs(linkIDs)
		}
		if cleanFilter == "paying" || cleanFilter == "has_access" || strings.HasPrefix(cleanFilter, "access:") {
			var ids []int64
			gq := db.DB.Model(&models.GTTUserAccessGrant{}).Where("app_id = ?", cleanAppID)
			if strings.HasPrefix(cleanFilter, "access:") {
				gq = gq.Where("access_name = ?", strings.TrimPrefix(cleanFilter, "access:"))
			}
			_ = gq.Pluck("user_id", &ids).Error
			addIDs(ids)
		}
		if cleanFilter == "paying" || cleanFilter == "has_quota" {
			var ids []int64
			_ = db.DB.Model(&models.GTTQuotaAccount{}).Where("app_id = ? AND balance > 0", cleanAppID).Pluck("user_id", &ids).Error
			addIDs(ids)
		}
		if len(candSet) == 0 {
			return &GTTAdminUserSearchResult{Items: []GTTAdminUserSearchItem{}, Total: 0, Filter: cleanFilter}, nil
		}
		candIDs := make([]int64, 0, len(candSet))
		for id := range candSet {
			candIDs = append(candIDs, id)
		}
		q = q.Where("id IN ?", candIDs)
	}

	var users []models.User
	if isEntitlementFilter {
		// 权益候选人数通常不大，拉全量后做精准状态判定与运营价值排序，再按 limit 截断
		if err := q.Order("id DESC").Limit(1000).Find(&users).Error; err != nil {
			return nil, fmt.Errorf("查询用户列表失败: %w", err)
		}
	} else {
		var totalCount int64
		_ = q.Count(&totalCount).Error
		if err := q.Order("id DESC").Limit(limit).Find(&users).Error; err != nil {
			return nil, fmt.Errorf("查询用户列表失败: %w", err)
		}
		if len(users) == 0 {
			return &GTTAdminUserSearchResult{Items: []GTTAdminUserSearchItem{}, Total: int(totalCount), Filter: cleanFilter}, nil
		}
		userIDs := make([]int64, 0, len(users))
		for _, u := range users {
			userIDs = append(userIDs, u.ID)
		}
		bundle := batchBuildGTTAdminUserSummaries(cleanAppID, userIDs, now)
		items := make([]GTTAdminUserSearchItem, 0, len(users))
		for _, u := range users {
			sum := bundle.Summaries[u.ID]
			items = append(items, buildGTTAdminUserSearchItem(u, sum, bundle.LegacyUIDs[u.ID]))
		}
		return &GTTAdminUserSearchResult{Items: items, Total: int(totalCount), Filter: cleanFilter}, nil
	}

	if len(users) == 0 {
		return &GTTAdminUserSearchResult{Items: []GTTAdminUserSearchItem{}, Total: 0, Filter: cleanFilter}, nil
	}
	userIDs := make([]int64, 0, len(users))
	for _, u := range users {
		userIDs = append(userIDs, u.ID)
	}
	bundle := batchBuildGTTAdminUserSummaries(cleanAppID, userIDs, now)

	filtered := make([]GTTAdminUserSearchItem, 0, len(users))
	for _, u := range users {
		sum := bundle.Summaries[u.ID]
		if sum == nil {
			continue
		}
		matched := false
		switch {
		case cleanFilter == "paying":
			matched = sum.VIPStatus != "none" || len(sum.ActiveAccess) > 0 || len(sum.ExpiredAccess) > 0 ||
				sum.SongTraceBalance > 0 || sum.PlaylistExportBalance > 0
		case cleanFilter == "vip":
			matched = sum.IsVIP
		case cleanFilter == "vip_expiring":
			matched = sum.VIPStatus == "expiring"
		case cleanFilter == "vip_expired":
			matched = sum.VIPStatus == "expired"
		case cleanFilter == "has_access":
			matched = len(sum.ActiveAccess) > 0
		case cleanFilter == "has_quota":
			matched = sum.SongTraceBalance > 0 || sum.PlaylistExportBalance > 0
		case strings.HasPrefix(cleanFilter, "access:"):
			targetAcc := strings.TrimPrefix(cleanFilter, "access:")
			for _, a := range sum.ActiveAccess {
				if a == targetAcc {
					matched = true
					break
				}
			}
		default:
			matched = true
		}
		if matched {
			filtered = append(filtered, buildGTTAdminUserSearchItem(u, sum, bundle.LegacyUIDs[u.ID]))
		}
	}

	// 按运营优先级排序：临期 VIP > 有效 VIP > 有有效权限 > 有配额余额 > 历史过期，同类按快到期优先/ID 倒序
	sort.SliceStable(filtered, func(i, j int) bool {
		pi := gttAdminUserSortPriority(filtered[i])
		pj := gttAdminUserSortPriority(filtered[j])
		if pi != pj {
			return pi < pj
		}
		if filtered[i].IsVIP && filtered[j].IsVIP && filtered[i].VIPExpireTime != nil && filtered[j].VIPExpireTime != nil {
			if !filtered[i].VIPExpireTime.Equal(*filtered[j].VIPExpireTime) {
				return filtered[i].VIPExpireTime.Before(*filtered[j].VIPExpireTime)
			}
		}
		return filtered[i].UserID > filtered[j].UserID
	})

	total := len(filtered)
	if len(filtered) > limit {
		filtered = filtered[:limit]
	}
	return &GTTAdminUserSearchResult{
		Items:  filtered,
		Total:  total,
		Filter: cleanFilter,
	}, nil
}

func buildGTTAdminUserSearchItem(u models.User, sum *GTTAdminUserSummary, legacyUID string) GTTAdminUserSearchItem {
	item := GTTAdminUserSearchItem{
		UserID:       u.ID,
		AppID:        u.AppID,
		NickName:     u.NickName,
		DisplayName:  FormatGTTAdminUserDisplayName(u.NickName, u.PhoneNumber, u.ID),
		PhoneNumber:  u.PhoneNumber,
		WechatOpenID: u.WechatOpenID,
		LegacyUID:    legacyUID,
		VIPStatus:    "none",
		ActiveAccess: []string{},
		CreatedAt:    u.CreatedAt,
	}
	if sum != nil {
		item.DisplayName = sum.DisplayName
		item.IsVIP = sum.IsVIP
		item.VIPStatus = sum.VIPStatus
		item.VIPDaysLeft = sum.VIPDaysLeft
		item.VIPExpireTime = sum.VIPExpireTime
		item.ActiveAccess = sum.ActiveAccess
		item.ExpiredAccess = sum.ExpiredAccess
		item.SongTraceBalance = sum.SongTraceBalance
		item.PlaylistExportBalance = sum.PlaylistExportBalance
	}
	return item
}

func gttAdminUserSortPriority(it GTTAdminUserSearchItem) int {
	switch {
	case it.VIPStatus == "expiring":
		return 0
	case it.VIPStatus == "active":
		return 1
	case len(it.ActiveAccess) > 0:
		return 2
	case it.SongTraceBalance > 0 || it.PlaylistExportBalance > 0:
		return 3
	case it.VIPStatus == "expired" || len(it.ExpiredAccess) > 0:
		return 4
	default:
		return 5
	}
}

// ListGTTAdminArtistShieldTargets 查询歌手盾托管列表，批量注入客户身份摘要与真实生效状态（支持 active/inactive/all 过滤）。
func ListGTTAdminArtistShieldTargets(appID string, userID int64, scope string) (*GTTAdminArtistShieldTargetListResult, error) {
	if db.DB == nil {
		return nil, errors.New("数据库未初始化")
	}
	cleanAppID := strings.TrimSpace(appID)
	q := db.DB.Model(&models.GTTArtistShieldTarget{})
	if cleanAppID != "" {
		q = q.Where("app_id = ?", cleanAppID)
	}
	if userID > 0 {
		q = q.Where("user_id = ?", userID)
	}
	var rows []models.GTTArtistShieldTarget
	if err := q.Order("id DESC").Limit(300).Find(&rows).Error; err != nil {
		return nil, err
	}
	res := &GTTAdminArtistShieldTargetListResult{
		Items:      make([]GTTAdminArtistShieldTargetItem, 0, len(rows)),
		TotalCount: len(rows),
	}
	if len(rows) == 0 {
		return res, nil
	}

	userIDs := make([]int64, 0, len(rows))
	for _, r := range rows {
		userIDs = append(userIDs, r.UserID)
	}
	now := time.Now()
	bundle := batchBuildGTTAdminUserSummaries(cleanAppID, userIDs, now)
	cleanScope := strings.ToLower(strings.TrimSpace(scope))
	if cleanScope == "" {
		cleanScope = "all"
	}

	for _, r := range rows {
		shieldValid := bundle.ShieldAccessValid[r.UserID]
		st, label, isEff := ComputeGTTArtistShieldEffectiveStatus(r, shieldValid)
		if isEff {
			res.ActiveCount++
			if st == "cookie_expired" {
				res.CookieAlertCount++
			}
		} else {
			res.InactiveCount++
		}
		if cleanScope == "active" && !isEff {
			continue
		}
		if cleanScope == "inactive" && isEff {
			continue
		}
		res.Items = append(res.Items, GTTAdminArtistShieldTargetItem{
			GTTArtistShieldTarget:  r,
			UserSummary:            bundle.Summaries[r.UserID],
			EffectiveStatus:        st,
			EffectiveStatusLabel:   label,
			ShieldAccessActive:     shieldValid,
			ShieldAccessExpireTime: bundle.ShieldAccessExp[r.UserID],
		})
	}
	return res, nil
}

// ListGTTAdminCustomRanks 查询定制歌单榜列表，批量注入客户身份摘要与实时有效状态（支持 active/inactive/all 过滤）。
func ListGTTAdminCustomRanks(appID string, userID int64, scope string) (*GTTAdminCustomRankListResult, error) {
	if db.DB == nil {
		return nil, errors.New("数据库未初始化")
	}
	cleanAppID := strings.TrimSpace(appID)
	q := db.DB.Model(&models.GTTCustomPlaylistRank{})
	if cleanAppID != "" {
		q = q.Where("app_id = ?", cleanAppID)
	}
	if userID > 0 {
		q = q.Where("user_id = ?", userID)
	}
	var rows []models.GTTCustomPlaylistRank
	if err := q.Order("sort_weight ASC, id DESC").Limit(300).Find(&rows).Error; err != nil {
		return nil, err
	}
	res := &GTTAdminCustomRankListResult{
		Items:      make([]GTTAdminCustomRankItem, 0, len(rows)),
		TotalCount: len(rows),
	}
	if len(rows) == 0 {
		return res, nil
	}

	userIDs := make([]int64, 0, len(rows))
	for _, r := range rows {
		userIDs = append(userIDs, r.UserID)
	}
	now := time.Now()
	bundle := batchBuildGTTAdminUserSummaries(cleanAppID, userIDs, now)
	cleanScope := strings.ToLower(strings.TrimSpace(scope))
	if cleanScope == "" {
		cleanScope = "all"
	}

	for _, r := range rows {
		st, label, isEff, daysLeft := ComputeGTTCustomRankEffectiveStatus(r, now)
		if isEff {
			res.ActiveCount++
		} else {
			res.InactiveCount++
		}
		if cleanScope == "active" && !isEff {
			continue
		}
		if cleanScope == "inactive" && isEff {
			continue
		}
		res.Items = append(res.Items, GTTAdminCustomRankItem{
			GTTCustomPlaylistRank: r,
			UserSummary:           bundle.Summaries[r.UserID],
			EffectiveStatus:       st,
			EffectiveStatusLabel:  label,
			DaysLeft:              daysLeft,
		})
	}
	return res, nil
}

// ListGTTAdminContactTickets 查询歌单联系工单并批量注入提单客户身份摘要。
func ListGTTAdminContactTickets(appID, status string) ([]GTTAdminContactTicketItem, error) {
	if db.DB == nil {
		return nil, errors.New("数据库未初始化")
	}
	cleanAppID := strings.TrimSpace(appID)
	cleanStatus := strings.TrimSpace(status)
	q := db.DB.Model(&models.GTTPlaylistContactTicket{})
	if cleanAppID != "" {
		q = q.Where("app_id = ?", cleanAppID)
	}
	if cleanStatus != "" {
		q = q.Where("status = ?", cleanStatus)
	}
	var rows []models.GTTPlaylistContactTicket
	if err := q.Order("id DESC").Limit(150).Find(&rows).Error; err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return []GTTAdminContactTicketItem{}, nil
	}
	userIDs := make([]int64, 0, len(rows))
	for _, r := range rows {
		userIDs = append(userIDs, r.UserID)
	}
	bundle := batchBuildGTTAdminUserSummaries(cleanAppID, userIDs, time.Now())
	items := make([]GTTAdminContactTicketItem, 0, len(rows))
	for _, r := range rows {
		items = append(items, GTTAdminContactTicketItem{
			GTTPlaylistContactTicket: r,
			PlaylistIDCompat:         r.PlaylistID,
			UserSummary:              bundle.Summaries[r.UserID],
		})
	}
	return items, nil
}

// ListGTTAdminQuotaLedgers 查询配额变动流水并批量注入归属客户身份摘要。
func ListGTTAdminQuotaLedgers(appID string, userID int64, ability string) ([]GTTAdminQuotaLedgerItem, error) {
	if db.DB == nil {
		return nil, errors.New("数据库未初始化")
	}
	cleanAppID := strings.TrimSpace(appID)
	cleanAbility := strings.TrimSpace(ability)
	q := db.DB.Model(&models.GTTQuotaLedger{})
	if cleanAppID != "" {
		q = q.Where("app_id = ?", cleanAppID)
	}
	if userID > 0 {
		q = q.Where("user_id = ?", userID)
	}
	if cleanAbility != "" {
		q = q.Where("ability = ?", cleanAbility)
	}
	var rows []models.GTTQuotaLedger
	if err := q.Order("id DESC").Limit(100).Find(&rows).Error; err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return []GTTAdminQuotaLedgerItem{}, nil
	}
	userIDs := make([]int64, 0, len(rows))
	for _, r := range rows {
		userIDs = append(userIDs, r.UserID)
	}
	bundle := batchBuildGTTAdminUserSummaries(cleanAppID, userIDs, time.Now())
	items := make([]GTTAdminQuotaLedgerItem, 0, len(rows))
	for _, r := range rows {
		items = append(items, GTTAdminQuotaLedgerItem{
			GTTQuotaLedger: r,
			UserSummary:    bundle.Summaries[r.UserID],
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
	phoneSnapshot := strings.TrimSpace(in.PhoneNumber)
	if phoneSnapshot == "" {
		var u models.User
		if uErr := db.DB.Select("phone_number").Where("app_id = ? AND id = ?", cleanAppID, uid).First(&u).Error; uErr == nil {
			phoneSnapshot = strings.TrimSpace(u.PhoneNumber)
		}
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
			PhoneNumber:     phoneSnapshot,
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
		row.PhoneNumber = phoneSnapshot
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
