// Package models upstream_user_link.go
package models

import (
	"time"

	"gorm.io/gorm"
)

// UpstreamUserLink 保存租户用户在外部上游服务（如歌推推 gtt_bk MongoDB）中的身份映射，
// 用于在 BFF 代理转发时无感签发上游令牌，让迁移过来的老 VIP 用户继续使用数据与分析能力。
type UpstreamUserLink struct {
	// 自增主键。
	ID int64 `gorm:"column:id;primaryKey;autoIncrement" json:"id"`
	// 所属小程序 AppID。
	AppID string `gorm:"column:app_id;size:64;not null;uniqueIndex:idx_upstream_link_openid;index:idx_upstream_link_phone;index:idx_upstream_link_uid" json:"app_id"`
	// 上游服务别名（如 gtt_analytics）。
	Upstream string `gorm:"column:upstream;size:64;not null;uniqueIndex:idx_upstream_link_openid;index:idx_upstream_link_phone;index:idx_upstream_link_uid" json:"upstream"`
	// 关联本系统 users 表主键 ID（尚未在本系统登录过的迁移用户可为 0，首次登录时自动绑定）。
	UserID int64 `gorm:"column:user_id;index" json:"user_id"`
	// 微信 OpenID（与 AppID、Upstream 联合唯一；按手机号导入尚未回填 OpenID 时以 phone:<手机号> 占位避免空串唯一键冲突）。
	WechatOpenID string `gorm:"column:wechat_openid;size:128;not null;uniqueIndex:idx_upstream_link_openid" json:"wechat_open_id"`
	// 绑定的手机号（用于按手机号认领老 VIP 身份）。
	PhoneNumber string `gorm:"column:phone_number;size:32;index:idx_upstream_link_phone" json:"phone_number,omitempty"`
	// 上游服务中的唯一用户标识（如歌推推 MongoDB gtt_user 集合的 uid）。
	UpstreamUID string `gorm:"column:upstream_uid;size:128;not null;index:idx_upstream_link_uid" json:"upstream_uid"`
	// 上游用户类型（如 analysis / music，默认 analysis）。
	UpstreamUserType string `gorm:"column:upstream_user_type;size:32;not null;default:'analysis'" json:"upstream_user_type"`
	// 展示昵称快照。
	NickName string `gorm:"column:nickname;size:128" json:"nick_name,omitempty"`
	// 是否为 VIP 用户（仅用于前端展示摘要，真实权限仍由上游实时校验）。
	IsVIP bool `gorm:"column:is_vip;not null;default:false" json:"is_vip"`
	// VIP 到期时间。
	VIPExpireAt *time.Time `gorm:"column:vip_expire_at" json:"vip_expire_at,omitempty"`
	// 权限点非敏感摘要 JSONB（如已开通的分析权限点名称列表，不包含任何 Cookie 或密钥）。
	AccessSummary string `gorm:"column:access_summary;type:jsonb;default:'{}'" json:"access_summary,omitempty"`
	// 创建时间。
	CreatedAt time.Time `gorm:"column:created_at" json:"created_at"`
	// 更新时间。
	UpdatedAt time.Time `gorm:"column:updated_at" json:"updated_at"`
}

// TableName 自定义 UpstreamUserLink 模型的表名。
func (UpstreamUserLink) TableName() string {
	return "upstream_user_links"
}

// BeforeSave 在入库前归一化 JSONB 列，防止空串触发 PostgreSQL 22P02 错误。
func (u *UpstreamUserLink) BeforeSave(_ *gorm.DB) error {
	u.AccessSummary = NormalizeJSONBObject(u.AccessSummary)
	return nil
}
