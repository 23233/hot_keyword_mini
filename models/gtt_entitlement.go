// Package models gtt_entitlement.go
package models

import (
	"strings"
	"time"
)

// GTT 5 大功能权限点常量定义。
const (
	GTTAccessArtistDataAnalysis       = "artist_data_analysis"
	GTTAccessUserPlaylistDataAnalysis = "user_playlist_data_analysis"
	GTTAccessSongSourceAnalysis       = "song_source_analysis"
	GTTAccessSongTrendDetail          = "song_trend_detail"
	GTTAccessArtistShield             = "artist_shield"
)

// IsValidGTTAccessName 校验权限点名称是否属于歌推推 5 大受控权限白名单。
func IsValidGTTAccessName(name string) bool {
	switch strings.TrimSpace(name) {
	case GTTAccessArtistDataAnalysis,
		GTTAccessUserPlaylistDataAnalysis,
		GTTAccessSongSourceAnalysis,
		GTTAccessSongTrendDetail,
		GTTAccessArtistShield:
		return true
	default:
		return false
	}
}

// GTTUserVIP 保存歌推推数据中心用户的 VIP 会员权威状态（与 AI 破甲付费会员隔离防状态污染）。
type GTTUserVIP struct {
	// 自增主键。
	ID int64 `gorm:"column:id;primaryKey;autoIncrement" json:"id"`
	// 所属小程序 AppID。
	AppID string `gorm:"column:app_id;size:64;not null;uniqueIndex:idx_gtt_vip_app_user;index:idx_gtt_vip_app_legacy" json:"app_id"`
	// 关联本系统 users 表主键 ID。
	UserID int64 `gorm:"column:user_id;not null;uniqueIndex:idx_gtt_vip_app_user" json:"user_id"`
	// 关联原 gtt_user.uid（便于平滑迁移与 X-Actor-Id 衔接）。
	LegacyUID string `gorm:"column:legacy_uid;size:128;index:idx_gtt_vip_app_legacy" json:"legacy_uid,omitempty"`
	// 手机号快照（便于按手机号排查与认领）。
	PhoneNumber string `gorm:"column:phone_number;size:32;index" json:"phone_number,omitempty"`
	// 是否开通 VIP。
	IsVIP bool `gorm:"column:is_vip;not null;default:false" json:"is_vip"`
	// VIP 生效开始时间。
	VIPStartTime *time.Time `gorm:"column:vip_start_time" json:"vip_start_time,omitempty"`
	// VIP 到期时间。
	VIPExpireTime *time.Time `gorm:"column:vip_expire_time;index" json:"vip_expire_time,omitempty"`
	// 最近操作人。
	UpdatedBy string `gorm:"column:updated_by;size:64" json:"updated_by,omitempty"`
	// 备注说明。
	Remark string `gorm:"column:remark;size:255" json:"remark,omitempty"`
	// 创建时间。
	CreatedAt time.Time `gorm:"column:created_at" json:"created_at"`
	// 更新时间。
	UpdatedAt time.Time `gorm:"column:updated_at" json:"updated_at"`
}

// TableName 自定义 GTTUserVIP 表名。
func (GTTUserVIP) TableName() string {
	return "gtt_user_vips"
}

// IsActiveAt 判断 VIP 在指定时刻是否有效（必须存在未过期的 VIPExpireTime，且已到达 VIPStartTime）。
func (v *GTTUserVIP) IsActiveAt(now time.Time) bool {
	if v == nil || !v.IsVIP {
		return false
	}
	if v.VIPExpireTime == nil || v.VIPExpireTime.IsZero() {
		return false
	}
	if v.VIPStartTime != nil && !v.VIPStartTime.IsZero() && now.Before(*v.VIPStartTime) {
		return false
	}
	if now.After(*v.VIPExpireTime) {
		return false
	}
	return true
}

// GTTUserAccessGrant 保存用户在歌推推数据中心的独立功能权限点及其有效期。
type GTTUserAccessGrant struct {
	// 自增主键。
	ID int64 `gorm:"column:id;primaryKey;autoIncrement" json:"id"`
	// 所属小程序 AppID。
	AppID string `gorm:"column:app_id;size:64;not null;uniqueIndex:idx_gtt_access_app_user_name;index:idx_gtt_access_app_name" json:"app_id"`
	// 关联本系统 users 表主键 ID。
	UserID int64 `gorm:"column:user_id;not null;uniqueIndex:idx_gtt_access_app_user_name" json:"user_id"`
	// 关联原 gtt_user.uid。
	LegacyUID string `gorm:"column:legacy_uid;size:128;index" json:"legacy_uid,omitempty"`
	// 权限点名称（artist_data_analysis / user_playlist_data_analysis / song_source_analysis / song_trend_detail / artist_shield）。
	AccessName string `gorm:"column:access_name;size:64;not null;uniqueIndex:idx_gtt_access_app_user_name;index:idx_gtt_access_app_name" json:"access_name"`
	// 生效开始时间。
	StartTime *time.Time `gorm:"column:start_time" json:"start_time,omitempty"`
	// 过期时间。
	ExpireTime *time.Time `gorm:"column:expire_time;index" json:"expire_time,omitempty"`
	// 状态：active / revoked。
	Status string `gorm:"column:status;size:16;not null;default:'active'" json:"status"`
	// 最近操作人。
	UpdatedBy string `gorm:"column:updated_by;size:64" json:"updated_by,omitempty"`
	// 备注说明。
	Remark string `gorm:"column:remark;size:255" json:"remark,omitempty"`
	// 创建时间。
	CreatedAt time.Time `gorm:"column:created_at" json:"created_at"`
	// 更新时间。
	UpdatedAt time.Time `gorm:"column:updated_at" json:"updated_at"`
}

// TableName 自定义 GTTUserAccessGrant 表名。
func (GTTUserAccessGrant) TableName() string {
	return "gtt_user_access_grants"
}

// IsActiveAt 判断权限点在指定时刻是否有效（严格对齐原 gtt_bk：必须存在未过期的 ExpireTime 且不早于 StartTime）。
func (g *GTTUserAccessGrant) IsActiveAt(now time.Time) bool {
	if g == nil || g.Status == "revoked" {
		return false
	}
	if g.ExpireTime == nil || g.ExpireTime.IsZero() {
		return false
	}
	if g.StartTime != nil && !g.StartTime.IsZero() && now.Before(*g.StartTime) {
		return false
	}
	if now.After(*g.ExpireTime) {
		return false
	}
	return true
}

// GTTDailyLimitCounter 作为 Redis 未启用时的每日分析次数限流降级计数表（按北京时间自然日重置）。
type GTTDailyLimitCounter struct {
	// 自增主键。
	ID int64 `gorm:"column:id;primaryKey;autoIncrement" json:"id"`
	// 所属小程序 AppID。
	AppID string `gorm:"column:app_id;size:64;not null;uniqueIndex:idx_gtt_daily_limit_key" json:"app_id"`
	// 用户 ID。
	UserID int64 `gorm:"column:user_id;not null;uniqueIndex:idx_gtt_daily_limit_key" json:"user_id"`
	// 限流维度（analysis / access_artist / access_user_playlist）。
	Bucket string `gorm:"column:bucket;size:48;not null;uniqueIndex:idx_gtt_daily_limit_key" json:"bucket"`
	// 北京时间日期 YYYY-MM-DD。
	DayKey string `gorm:"column:day_key;size:16;not null;uniqueIndex:idx_gtt_daily_limit_key" json:"day_key"`
	// 当日已消耗次数。
	UsedCount int64 `gorm:"column:used_count;not null;default:0" json:"used_count"`
	// 更新时间。
	UpdatedAt time.Time `gorm:"column:updated_at" json:"updated_at"`
}

// TableName 自定义 GTTDailyLimitCounter 表名。
func (GTTDailyLimitCounter) TableName() string {
	return "gtt_daily_limit_counters"
}
