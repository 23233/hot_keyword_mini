// Package models gtt_business.go
package models

import (
	"strings"
	"time"

	"gorm.io/gorm"
)

// GTT 收藏类型、订阅事件类型与单次配额能力常量定义。
const (
	GTTFavoriteTypeSong         = "song"
	GTTFavoriteTypePlaylist     = "playlist"
	GTTFavoriteTypeArtist       = "artist"
	GTTFavoriteTypeUserPlaylist = "user_playlist"

	GTTSubEventFavoriteDailyReport = "favorite_daily_report"
	GTTSubEventArtistShieldReport  = "artist_shield_report"
	GTTSubEventArtistShieldAlert   = "artist_shield_alert"
	GTTSubEventTaskComplete        = "task_complete"

	GTTAbilitySongTraceReport = "song_trace_report"
	GTTAbilityPlaylistExport  = "playlist_export"
	GTTAbilityPlaylistMonitor = "user_playlist_monitor"

	GTTJobStatusQueued  = "queued"
	GTTJobStatusRunning = "running"
	GTTJobStatusReady   = "ready"
	GTTJobStatusFailed  = "failed"
)

// IsValidGTTQuotaAbility 校验单次配额能力名是否在受控白名单内（song_trace_report / playlist_export）。
func IsValidGTTQuotaAbility(ability string) bool {
	switch strings.TrimSpace(ability) {
	case GTTAbilitySongTraceReport, GTTAbilityPlaylistExport:
		return true
	default:
		return false
	}
}

// GTTFavorite 保存用户对歌曲、歌单、歌手、网易云用户歌单的收藏关系。
type GTTFavorite struct {
	// 自增主键。
	ID int64 `gorm:"column:id;primaryKey;autoIncrement" json:"id"`
	// 所属小程序 AppID。
	AppID string `gorm:"column:app_id;size:64;not null;uniqueIndex:idx_gtt_fav_unique;index:idx_gtt_fav_list" json:"app_id"`
	// 本地用户 ID。
	UserID int64 `gorm:"column:user_id;not null;uniqueIndex:idx_gtt_fav_unique;index:idx_gtt_fav_list" json:"user_id"`
	// 收藏类型：song / playlist / artist / user_playlist。
	FavType string `gorm:"column:fav_type;size:32;not null;uniqueIndex:idx_gtt_fav_unique;index:idx_gtt_fav_list" json:"type"`
	// 目标网易云 ID。
	TargetID string `gorm:"column:target_id;size:64;not null;uniqueIndex:idx_gtt_fav_unique" json:"target_id"`
	// 收藏时间（用于倒序排列）。
	CreatedAt time.Time `gorm:"column:created_at;index:idx_gtt_fav_list" json:"favorite_time"`
}

// TableName 自定义 GTTFavorite 表名。
func (GTTFavorite) TableName() string {
	return "gtt_favorites"
}

// GTTSubscriptionConfig 保存用户对微信订阅消息事件的开关与通知时段配置。
type GTTSubscriptionConfig struct {
	// 自增主键。
	ID int64 `gorm:"column:id;primaryKey;autoIncrement" json:"id"`
	// 所属小程序 AppID。
	AppID string `gorm:"column:app_id;size:64;not null;uniqueIndex:idx_gtt_sub_cfg_unique;index:idx_gtt_sub_cfg_event" json:"app_id"`
	// 本地用户 ID。
	UserID int64 `gorm:"column:user_id;not null;uniqueIndex:idx_gtt_sub_cfg_unique" json:"user_id"`
	// 微信 OpenID 快照。
	OpenID string `gorm:"column:open_id;size:128;not null;index" json:"open_id"`
	// 事件类型：favorite_daily_report / artist_shield_report / artist_shield_alert / task_complete。
	EventType string `gorm:"column:event_type;size:64;not null;uniqueIndex:idx_gtt_sub_cfg_unique;index:idx_gtt_sub_cfg_event" json:"event_type"`
	// 使用的微信订阅消息模板 ID。
	TemplateID string `gorm:"column:template_id;size:128;not null" json:"template_id"`
	// 是否启用推送。
	IsEnabled bool `gorm:"column:is_enabled;not null;default:false;index:idx_gtt_sub_cfg_event" json:"is_enabled"`
	// 是否勾选持续订阅。
	CheckFlag bool `gorm:"column:check_flag;not null;default:false" json:"check_flag"`
	// 扩展配置 JSONB（如歌手盾 notify_start_hour / notify_end_hour）。
	Config string `gorm:"column:config;type:jsonb;default:'{}'" json:"config,omitempty"`
	// 最近一次成功发送时间。
	LastSentAt *time.Time `gorm:"column:last_sent_at" json:"last_sent_time,omitempty"`
	// 创建时间。
	CreatedAt time.Time `gorm:"column:created_at" json:"created_at"`
	// 更新时间。
	UpdatedAt time.Time `gorm:"column:updated_at" json:"updated_at"`
}

// TableName 自定义 GTTSubscriptionConfig 表名。
func (GTTSubscriptionConfig) TableName() string {
	return "gtt_subscription_configs"
}

// BeforeSave 入库前归一化 JSONB 对象列。
func (c *GTTSubscriptionConfig) BeforeSave(_ *gorm.DB) error {
	c.Config = NormalizeJSONBObject(c.Config)
	return nil
}

// GTTSubscriptionAuth 保存微信一次性订阅消息可用授权次数池。
type GTTSubscriptionAuth struct {
	// 自增主键。
	ID int64 `gorm:"column:id;primaryKey;autoIncrement" json:"id"`
	// 所属小程序 AppID。
	AppID string `gorm:"column:app_id;size:64;not null;index:idx_gtt_sub_auth_avail" json:"app_id"`
	// 本地用户 ID。
	UserID int64 `gorm:"column:user_id;not null;index:idx_gtt_sub_auth_avail" json:"user_id"`
	// 微信订阅消息模板 ID。
	TemplateID string `gorm:"column:template_id;size:128;not null;index:idx_gtt_sub_auth_avail" json:"template_id"`
	// 迁移来源记录唯一 ID（防重复迁移）。
	LegacyRecordID string `gorm:"column:legacy_record_id;size:128;index" json:"legacy_record_id,omitempty"`
	// 是否已消耗。
	IsUsed bool `gorm:"column:is_used;not null;default:false;index:idx_gtt_sub_auth_avail" json:"is_used"`
	// 授权时间（Unix 秒）。
	AuthTime int64 `gorm:"column:auth_time;not null" json:"auth_time"`
	// 消耗时间（Unix 秒）。
	UsedTime int64 `gorm:"column:used_time;not null;default:0" json:"used_time"`
	// 被哪个事件消耗。
	UsedBy string `gorm:"column:used_by;size:64" json:"used_by,omitempty"`
	// 幂等投递键（同一 delivery_key 不重复扣减）。
	DeliveryKey string `gorm:"column:delivery_key;size:160;index" json:"delivery_key,omitempty"`
	// 创建时间。
	CreatedAt time.Time `gorm:"column:created_at" json:"created_at"`
}

// TableName 自定义 GTTSubscriptionAuth 表名。
func (GTTSubscriptionAuth) TableName() string {
	return "gtt_subscription_auths"
}

// GTTSubscriptionSendLog 记录微信订阅消息发送审计日志。
type GTTSubscriptionSendLog struct {
	// 自增主键。
	ID int64 `gorm:"column:id;primaryKey;autoIncrement" json:"id"`
	// 所属小程序 AppID。
	AppID string `gorm:"column:app_id;size:64;not null;index:idx_gtt_sub_log_user" json:"app_id"`
	// 本地用户 ID。
	UserID int64 `gorm:"column:user_id;not null;index:idx_gtt_sub_log_user" json:"user_id"`
	// 事件类型。
	EventType string `gorm:"column:event_type;size:64;not null;index" json:"event_type"`
	// 模板 ID。
	TemplateID string `gorm:"column:template_id;size:128;not null" json:"template_id"`
	// 发送状态：success / failed / skipped。
	SendStatus string `gorm:"column:send_status;size:24;not null;index" json:"send_status"`
	// 失败或跳过原因。
	ErrorMsg string `gorm:"column:error_msg;type:text" json:"error_msg,omitempty"`
	// 发送的消息载荷 JSONB。
	MessageData string `gorm:"column:message_data;type:jsonb;default:'{}'" json:"message_data,omitempty"`
	// 幂等投递键。
	DeliveryKey string `gorm:"column:delivery_key;size:160;index" json:"delivery_key,omitempty"`
	// 发送时间。
	SendTime time.Time `gorm:"column:send_time;index:idx_gtt_sub_log_user" json:"send_time"`
}

// TableName 自定义 GTTSubscriptionSendLog 表名。
func (GTTSubscriptionSendLog) TableName() string {
	return "gtt_subscription_send_logs"
}

// BeforeSave 入库前归一化 JSONB 对象列。
func (l *GTTSubscriptionSendLog) BeforeSave(_ *gorm.DB) error {
	l.MessageData = NormalizeJSONBObject(l.MessageData)
	return nil
}

// GTTCustomPlaylistRank 保存用户购买的定制歌单排行榜权益配置。
type GTTCustomPlaylistRank struct {
	// 自增主键。
	ID int64 `gorm:"column:id;primaryKey;autoIncrement" json:"id"`
	// 所属小程序 AppID。
	AppID string `gorm:"column:app_id;size:64;not null;uniqueIndex:uk_gtt_crank_app_rank;index:idx_gtt_crank_app_user" json:"app_id"`
	// 定制榜租户内唯一 ID（保留迁移时的原 rank_id，按 app_id+rank_id 联合唯一防止多租户冲突）。
	RankID string `gorm:"column:rank_id;size:64;not null;uniqueIndex:uk_gtt_crank_app_rank" json:"rank_id"`
	// 归属本地用户 ID。
	UserID int64 `gorm:"column:user_id;not null;index:idx_gtt_crank_app_user" json:"user_id"`
	// 兼容原 gtt_user.uid。
	LegacyUID string `gorm:"column:legacy_uid;size:128;index" json:"user_uid,omitempty"`
	// 所属用户手机号快照。
	PhoneNumber string `gorm:"column:phone_number;size:32;index" json:"tel_phone,omitempty"`
	// 榜单名称。
	Name string `gorm:"column:name;size:128;not null" json:"name"`
	// 榜单说明。
	Description string `gorm:"column:description;size:512" json:"description,omitempty"`
	// 筛选与排序条件 JSONB（1:1 对齐 CustomPlaylistRankCondition）。
	Condition string `gorm:"column:condition;type:jsonb;default:'{}'" json:"condition"`
	// 是否允许切换历史日期。
	AllowDateSwitch bool `gorm:"column:allow_date_switch;not null;default:false" json:"allow_date_switch"`
	// 是否启用。
	Enabled bool `gorm:"column:enabled;not null;default:true;index" json:"enabled"`
	// 展示排序权重（越小越靠前）。
	SortWeight int `gorm:"column:sort_weight;not null;default:0" json:"sort_weight"`
	// 生效开始时间。
	StartTime *time.Time `gorm:"column:start_time" json:"start_time,omitempty"`
	// 生效结束时间。
	ExpireTime *time.Time `gorm:"column:expire_time;index" json:"expire_time,omitempty"`
	// 后台备注。
	Remark string `gorm:"column:remark;size:512" json:"remark,omitempty"`
	// 创建时间。
	CreatedAt time.Time `gorm:"column:created_at" json:"created_at"`
	// 更新时间。
	UpdatedAt time.Time `gorm:"column:updated_at" json:"updated_at"`
}

// TableName 自定义 GTTCustomPlaylistRank 表名。
func (GTTCustomPlaylistRank) TableName() string {
	return "gtt_custom_playlist_ranks"
}

// BeforeSave 入库前归一化 JSONB 对象列。
func (r *GTTCustomPlaylistRank) BeforeSave(_ *gorm.DB) error {
	r.Condition = NormalizeJSONBObject(r.Condition)
	return nil
}

// StatusAt 计算指定时刻的定制榜状态与有效性（与原 gtt_bk 语义 1:1 一致）。
func (r *GTTCustomPlaylistRank) StatusAt(now time.Time) (status string, isValid bool) {
	if !r.Enabled {
		return "disabled", false
	}
	if r.StartTime != nil && !r.StartTime.IsZero() && now.Before(*r.StartTime) {
		return "not_started", false
	}
	if r.ExpireTime != nil && !r.ExpireTime.IsZero() && now.After(*r.ExpireTime) {
		return "expired", false
	}
	return "valid", true
}

// GTTQuotaAccount 保存用户单次消耗型能力（song_trace_report / playlist_export）的配额实时余额。
type GTTQuotaAccount struct {
	// 自增主键。
	ID int64 `gorm:"column:id;primaryKey;autoIncrement" json:"id"`
	// 所属小程序 AppID。
	AppID string `gorm:"column:app_id;size:64;not null;uniqueIndex:idx_gtt_quota_acc_unique" json:"app_id"`
	// 本地用户 ID。
	UserID int64 `gorm:"column:user_id;not null;uniqueIndex:idx_gtt_quota_acc_unique" json:"user_id"`
	// 能力标识：song_trace_report / playlist_export。
	Ability string `gorm:"column:ability;size:64;not null;uniqueIndex:idx_gtt_quota_acc_unique" json:"ability"`
	// 当前可用次数余额（严格非负）。
	Balance int64 `gorm:"column:balance;not null;default:0" json:"balance"`
	// 累计发放/迁移次数。
	TotalGranted int64 `gorm:"column:total_granted;not null;default:0" json:"total_granted"`
	// 累计消耗次数。
	TotalConsumed int64 `gorm:"column:total_consumed;not null;default:0" json:"total_consumed"`
	// 累计失败退额次数。
	TotalRefunded int64 `gorm:"column:total_refunded;not null;default:0" json:"total_refunded"`
	// 创建时间。
	CreatedAt time.Time `gorm:"column:created_at" json:"created_at"`
	// 更新时间。
	UpdatedAt time.Time `gorm:"column:updated_at" json:"updated_at"`
}

// TableName 自定义 GTTQuotaAccount 表名。
func (GTTQuotaAccount) TableName() string {
	return "gtt_quota_accounts"
}

// GTTQuotaLedger 保存单次配额的每一次发放、扣减、退额与迁移明细流水（通过幂等键杜绝重复扣退）。
type GTTQuotaLedger struct {
	// 自增主键。
	ID int64 `gorm:"column:id;primaryKey;autoIncrement" json:"id"`
	// 所属小程序 AppID。
	AppID string `gorm:"column:app_id;size:64;not null;uniqueIndex:idx_gtt_quota_ledger_idem;index:idx_gtt_quota_ledger_user" json:"app_id"`
	// 本地用户 ID。
	UserID int64 `gorm:"column:user_id;not null;index:idx_gtt_quota_ledger_user" json:"user_id"`
	// 能力标识。
	Ability string `gorm:"column:ability;size:64;not null;index:idx_gtt_quota_ledger_user" json:"ability"`
	// 变动值（正数为发放/退额，负数为扣减）。
	Delta int64 `gorm:"column:delta;not null" json:"delta"`
	// 变动后账户余额。
	BalanceAfter int64 `gorm:"column:balance_after;not null" json:"balance_after"`
	// 流水类型：migrate / grant / consume / refund / adjust。
	TxType string `gorm:"column:tx_type;size:24;not null;index" json:"tx_type"`
	// 关联外部引用 ID（如 job_id）。
	RefID string `gorm:"column:ref_id;size:128;index" json:"ref_id,omitempty"`
	// 幂等键（同租户全局唯一，保证按 job_id 仅退额一次）。
	IdempotencyKey string `gorm:"column:idempotency_key;size:192;not null;uniqueIndex:idx_gtt_quota_ledger_idem" json:"idempotency_key"`
	// 操作人或来源。
	Operator string `gorm:"column:operator;size:64" json:"operator,omitempty"`
	// 备注说明。
	Remark string `gorm:"column:remark;size:255" json:"remark,omitempty"`
	// 创建时间。
	CreatedAt time.Time `gorm:"column:created_at;index:idx_gtt_quota_ledger_user" json:"created_at"`
}

// TableName 自定义 GTTQuotaLedger 表名。
func (GTTQuotaLedger) TableName() string {
	return "gtt_quota_ledgers"
}

// GTTAsyncJob 跟踪通过 /internal/v1/jobs/* 与批量监听提交的异步长任务，支撑 Webhook 回调与兜底轮询。
type GTTAsyncJob struct {
	// 自增主键。
	ID int64 `gorm:"column:id;primaryKey;autoIncrement" json:"id"`
	// 下游 gtt_bk 返回的全局唯一任务 ID（report_id / job_id）。
	JobID string `gorm:"column:job_id;size:128;not null;uniqueIndex" json:"job_id"`
	// 所属小程序 AppID。
	AppID string `gorm:"column:app_id;size:64;not null;index:idx_gtt_job_user_ability" json:"app_id"`
	// 本地用户 ID。
	UserID int64 `gorm:"column:user_id;not null;index:idx_gtt_job_user_ability" json:"user_id"`
	// 传给 gtt_bk 的 X-Actor-Id。
	ActorID string `gorm:"column:actor_id;size:128;not null;index" json:"actor_id"`
	// 任务能力类型：song_trace_report / playlist_export / user_playlist_monitor。
	Ability string `gorm:"column:ability;size:64;not null;index:idx_gtt_job_user_ability;index:idx_gtt_job_poll" json:"ability"`
	// 目标 ID（歌曲/歌单/网易云用户 ID）。
	TargetID string `gorm:"column:target_id;size:64" json:"target_id"`
	// 目标名称快照。
	TargetName string `gorm:"column:target_name;size:255" json:"target_name"`
	// 日期列表 JSONB。
	Dates string `gorm:"column:dates;type:jsonb;default:'[]'" json:"dates"`
	// 预扣配额次数（失败时按此数幂等退额）。
	CostQuota int64 `gorm:"column:cost_quota;not null;default:0" json:"cost_quota"`
	// 任务状态：running / ready / failed。
	Status string `gorm:"column:status;size:24;not null;default:'running';index:idx_gtt_job_poll" json:"status"`
	// 产出条目数。
	ItemCount int `gorm:"column:item_count;not null;default:0" json:"item_count"`
	// 失败原因。
	ErrorMsg string `gorm:"column:error_msg;type:text" json:"error_msg,omitempty"`
	// 失败配额是否已退回。
	QuotaRefunded bool `gorm:"column:quota_refunded;not null;default:false" json:"quota_refunded"`
	// 完成通知发送时间（非空表示已通知）。
	NotifiedAt *time.Time `gorm:"column:notified_at" json:"notified_at,omitempty"`
	// 报告过期时间。
	ExpireTime *time.Time `gorm:"column:expire_time" json:"expire_time,omitempty"`
	// 创建时间。
	CreatedAt time.Time `gorm:"column:created_at;index:idx_gtt_job_user_ability" json:"created_at"`
	// 更新时间。
	UpdatedAt time.Time `gorm:"column:updated_at;index:idx_gtt_job_poll" json:"updated_at"`
}

// TableName 自定义 GTTAsyncJob 表名。
func (GTTAsyncJob) TableName() string {
	return "gtt_async_jobs"
}

// BeforeSave 入库前归一化 JSONB 数组列。
func (j *GTTAsyncJob) BeforeSave(_ *gorm.DB) error {
	j.Dates = NormalizeJSONBArray(j.Dates)
	return nil
}

// GTTArtistShieldTarget 托管歌手盾保护歌手与加密后的网易云 Cookie，变更时幂等全量同步至 gtt_bk。
type GTTArtistShieldTarget struct {
	// 自增主键。
	ID int64 `gorm:"column:id;primaryKey;autoIncrement" json:"id"`
	// 所属小程序 AppID。
	AppID string `gorm:"column:app_id;size:64;not null;uniqueIndex:idx_gtt_shield_unique;index:idx_gtt_shield_app_user" json:"app_id"`
	// 本地用户 ID。
	UserID int64 `gorm:"column:user_id;not null;uniqueIndex:idx_gtt_shield_unique;index:idx_gtt_shield_app_user" json:"user_id"`
	// 网易云歌手 ID。
	ArtistID string `gorm:"column:artist_id;size:64;not null;uniqueIndex:idx_gtt_shield_unique" json:"artist_id"`
	// 歌手名称。
	ArtistName string `gorm:"column:artist_name;size:128" json:"artist_name"`
	// AES-256-GCM 加密后的网易云 Cookie（严禁序列化对外输出）。
	CookieCiphertext string `gorm:"column:cookie_ciphertext;type:text;not null" json:"-"`
	// Cookie 健康状态：active / expired。
	CookieStatus string `gorm:"column:cookie_status;size:24;not null;default:'active'" json:"cookie_status"`
	// 最近一次 Cookie 失效告警原因。
	LastCookieError string `gorm:"column:last_cookie_error;type:text" json:"last_cookie_error,omitempty"`
	// 最近一次 Cookie 失效时间。
	LastExpiredAt *time.Time `gorm:"column:last_expired_at" json:"last_expired_at,omitempty"`
	// 是否启用监控。
	Enabled bool `gorm:"column:enabled;not null;default:true;index" json:"enabled"`
	// 最近一次同步到 gtt_bk 的时间。
	LastSyncedAt *time.Time `gorm:"column:last_synced_at" json:"last_synced_at,omitempty"`
	// 创建时间。
	CreatedAt time.Time `gorm:"column:created_at" json:"created_at"`
	// 更新时间。
	UpdatedAt time.Time `gorm:"column:updated_at" json:"updated_at"`
}

// TableName 自定义 GTTArtistShieldTarget 表名。
func (GTTArtistShieldTarget) TableName() string {
	return "gtt_artist_shield_targets"
}
