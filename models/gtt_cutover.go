// Package models gtt_cutover.go
package models

import (
	"time"

	"gorm.io/gorm"
)

// GTT 数据分析域内部业务路由分组常量定义（全量直切至本地中台 + /internal/v1/*）。
const (
	GTTCutoverBatch1 = "batch1" // 静态运营配置与公开只读数据
	GTTCutoverBatch2 = "batch2" // 核心无状态数据分析、日限流与权限门控
	GTTCutoverBatch3 = "batch3" // 收藏 CRUD 与 VIP 11:00 收藏日报
	GTTCutoverBatch4 = "batch4" // 定制歌单排行榜配置与查榜/预热
	GTTCutoverBatch5 = "batch5" // 单次配额账本与异步长任务（溯源/导出）
	GTTCutoverBatch6 = "batch6" // 歌手盾监控目标托管、Cookie 加密与告警
)

// GTTWebhookEvent 保存从 gtt_bk 接收的出站 Webhook 事件记录，用于 event_id 幂等去重与故障审计。
type GTTWebhookEvent struct {
	// 事件全局唯一 ID（来自 X-GTT-Event-Id）。
	EventID string `gorm:"column:event_id;primaryKey;size:128" json:"event_id"`
	// 事件类型（job.completed / job.failed 等）。
	EventType string `gorm:"column:event_type;size:64;not null;index" json:"event_type"`
	// 归属操作人标识（actor_id）。
	ActorID string `gorm:"column:actor_id;size:128;index" json:"actor_id,omitempty"`
	// 事件原始载荷 JSONB。
	Payload string `gorm:"column:payload;type:jsonb;default:'{}'" json:"payload"`
	// 处理状态：processing / processed / failed。
	Status string `gorm:"column:status;size:24;not null;default:'processing';index" json:"status"`
	// 处理失败时的错误信息。
	ErrorMsg string `gorm:"column:error_msg;type:text" json:"error_msg,omitempty"`
	// 接收时间（首次接收时间，用于判断孤儿重试窗口）。
	ReceivedAt time.Time `gorm:"column:received_at;index" json:"received_at"`
	// 最近状态更新时间（用于 processing 租约超时判断）。
	UpdatedAt time.Time `gorm:"column:updated_at;index" json:"updated_at"`
	// 处理完成时间。
	ProcessedAt *time.Time `gorm:"column:processed_at" json:"processed_at,omitempty"`
}

// TableName 自定义 GTTWebhookEvent 表名。
func (GTTWebhookEvent) TableName() string {
	return "gtt_webhook_events"
}

// BeforeSave 入库前归一化 JSONB 对象列。
func (e *GTTWebhookEvent) BeforeSave(_ *gorm.DB) error {
	e.Payload = NormalizeJSONBObject(e.Payload)
	return nil
}
