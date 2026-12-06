// Package models gtt_ops_config.go
package models

import (
	"time"

	"gorm.io/gorm"
)

// GTTKFConfig 托管歌推推客服微信号、二维码图片及排行榜更新时间文案（取代 gtt_bk POST /mini/kf_info）。
type GTTKFConfig struct {
	// 自增主键。
	ID int64 `gorm:"column:id;primaryKey;autoIncrement" json:"id"`
	// 所属小程序 AppID（每租户唯一）。
	AppID string `gorm:"column:app_id;size:64;not null;uniqueIndex" json:"app_id"`
	// 客服微信号（默认 l1ll03）。
	WechatID string `gorm:"column:wechat_id;size:64;not null;default:'l1ll03'" json:"wx"`
	// 客服二维码图片（支持 data:image/... base64 或 HTTPS 图片地址）。
	QRImage string `gorm:"column:qr_image;type:text" json:"img"`
	// 排行榜更新时间提示文案（默认 每日10点）。
	RankingUpdateTimeText string `gorm:"column:ranking_update_time_text;size:64;not null;default:'每日10点'" json:"ranking_update_time_text"`
	// 排行榜更新小时（默认 10）。
	RankingUpdateHour int `gorm:"column:ranking_update_hour;not null;default:10" json:"ranking_update_hour"`
	// 最近操作人。
	UpdatedBy string `gorm:"column:updated_by;size:64" json:"updated_by,omitempty"`
	// 创建时间。
	CreatedAt time.Time `gorm:"column:created_at" json:"created_at"`
	// 更新时间。
	UpdatedAt time.Time `gorm:"column:updated_at" json:"updated_at"`
}

// TableName 自定义 GTTKFConfig 表名。
func (GTTKFConfig) TableName() string {
	return "gtt_kf_configs"
}

// GTTPromotionConfig 托管歌推推推广页 Tab 配置（取代 gtt_bk gtt_promotion_config 集合）。
type GTTPromotionConfig struct {
	// 自增主键。
	ID int64 `gorm:"column:id;primaryKey;autoIncrement" json:"id"`
	// 所属小程序 AppID。
	AppID string `gorm:"column:app_id;size:64;not null;uniqueIndex:idx_gtt_promo_app_name" json:"app_id"`
	// 配置名称（如 default）。
	ConfigName string `gorm:"column:config_name;size:64;not null;uniqueIndex:idx_gtt_promo_app_name" json:"config_name"`
	// 配置说明。
	Description string `gorm:"column:description;size:255" json:"description,omitempty"`
	// Tab 列表配置 JSONB（与原 gtt_bk []TabConfig 结构 1:1 一致）。
	Tabs string `gorm:"column:tabs;type:jsonb;default:'[]'" json:"tabs"`
	// 是否为默认配置。
	IsDefault bool `gorm:"column:is_default;not null;default:false;index" json:"is_default"`
	// 是否启用。
	IsActive bool `gorm:"column:is_active;not null;default:true;index" json:"is_active"`
	// 最近操作人。
	UpdatedBy string `gorm:"column:updated_by;size:64" json:"updated_by,omitempty"`
	// 创建时间。
	CreatedAt time.Time `gorm:"column:created_at" json:"created_at"`
	// 更新时间。
	UpdatedAt time.Time `gorm:"column:updated_at" json:"updated_at"`
}

// TableName 自定义 GTTPromotionConfig 表名。
func (GTTPromotionConfig) TableName() string {
	return "gtt_promotion_configs"
}

// BeforeSave 入库前归一化 JSONB 数组列。
func (p *GTTPromotionConfig) BeforeSave(_ *gorm.DB) error {
	p.Tabs = NormalizeJSONBArray(p.Tabs)
	return nil
}

// GTTPlaylistContactTicket 托管歌单联系客服工单记录（取代 gtt_bk gtt_playlist_contact_need 集合）。
type GTTPlaylistContactTicket struct {
	// 自增主键。
	ID int64 `gorm:"column:id;primaryKey;autoIncrement" json:"id"`
	// 所属小程序 AppID。
	AppID string `gorm:"column:app_id;size:64;not null;index:idx_gtt_contact_app_user" json:"app_id"`
	// 发起用户 ID。
	UserID int64 `gorm:"column:user_id;index:idx_gtt_contact_app_user" json:"user_id"`
	// 兼容原 gtt_user.uid。
	LegacyUID string `gorm:"column:legacy_uid;size:128;index" json:"legacy_uid,omitempty"`
	// 迁移来源记录唯一 ID（用于迁移幂等去重）。
	LegacyRecordID string `gorm:"column:legacy_record_id;size:128;index" json:"legacy_record_id,omitempty"`
	// 目标歌单 ID。
	PlaylistID string `gorm:"column:playlist_id;size:64;not null;index" json:"play_list_id"`
	// 工单处理状态：pending / contacted / closed。
	Status string `gorm:"column:status;size:24;not null;default:'pending';index" json:"status"`
	// 客服跟进备注。
	Remark string `gorm:"column:remark;size:512" json:"remark,omitempty"`
	// 创建时间。
	CreatedAt time.Time `gorm:"column:created_at;index" json:"created_at"`
	// 更新时间。
	UpdatedAt time.Time `gorm:"column:updated_at" json:"updated_at"`
}

// TableName 自定义 GTTPlaylistContactTicket 表名。
func (GTTPlaylistContactTicket) TableName() string {
	return "gtt_playlist_contact_tickets"
}
