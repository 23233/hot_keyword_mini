// Package services gtt_quota.go
package services

import (
	"errors"
	"fmt"
	"hot_keyword/db"
	"hot_keyword/models"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// GTTQuotaService 管理单次消耗型能力（song_trace_report / playlist_export）的配额账本、行锁扣减与幂等退额。
type GTTQuotaService struct{}

// NewGTTQuotaService 创建单次配额账本服务实例。
func NewGTTQuotaService() *GTTQuotaService {
	return &GTTQuotaService{}
}

// GetBalance 查询用户在指定能力上的可用剩余次数。
func (s *GTTQuotaService) GetBalance(appID string, userID int64, ability string) (int64, error) {
	if db.DB == nil || strings.TrimSpace(appID) == "" || userID <= 0 || strings.TrimSpace(ability) == "" {
		return 0, nil
	}
	var acc models.GTTQuotaAccount
	err := db.DB.Where("app_id = ? AND user_id = ? AND ability = ?", strings.TrimSpace(appID), userID, strings.TrimSpace(ability)).First(&acc).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	return acc.Balance, nil
}

// GrantQuota 幂等发放或迁移单次配额（delta 必须 > 0；相同 idempotencyKey 不重复入账）。
func (s *GTTQuotaService) GrantQuota(appID string, userID int64, ability string, delta int64, txType, refID, idempotencyKey, operator, remark string) (int64, bool, error) {
	if db.DB == nil {
		return 0, false, errors.New("数据库未初始化")
	}
	appID = strings.TrimSpace(appID)
	ability = strings.TrimSpace(ability)
	idempotencyKey = strings.TrimSpace(idempotencyKey)
	if appID == "" || userID <= 0 || ability == "" || delta <= 0 {
		return 0, false, domainError("INVALID_ARGUMENT", "配额发放参数不合法")
	}
	if txType == "" {
		txType = "grant"
	}
	if idempotencyKey == "" {
		idempotencyKey = fmt.Sprintf("%s:%s:%d:%d", txType, ability, userID, time.Now().UnixNano())
	}

	var balanceAfter int64
	var applied bool
	err := db.DB.Transaction(func(tx *gorm.DB) error {
		// 1. 幂等校验
		var existing models.GTTQuotaLedger
		if err := tx.Where("app_id = ? AND idempotency_key = ?", appID, idempotencyKey).First(&existing).Error; err == nil {
			balanceAfter = existing.BalanceAfter
			applied = false
			return nil
		} else if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}

		// 2. 初始化并锁定账户行
		acc, err := lockOrInitQuotaAccount(tx, appID, userID, ability)
		if err != nil {
			return err
		}
		acc.Balance += delta
		if txType == "refund" {
			acc.TotalRefunded += delta
		} else {
			acc.TotalGranted += delta
		}
		acc.UpdatedAt = time.Now()
		if err := tx.Save(acc).Error; err != nil {
			return err
		}
		balanceAfter = acc.Balance

		// 3. 写入账本流水
		ledger := models.GTTQuotaLedger{
			AppID:          appID,
			UserID:         userID,
			Ability:        ability,
			Delta:          delta,
			BalanceAfter:   acc.Balance,
			TxType:         txType,
			RefID:          strings.TrimSpace(refID),
			IdempotencyKey: idempotencyKey,
			Operator:       strings.TrimSpace(operator),
			Remark:         strings.TrimSpace(remark),
			CreatedAt:      time.Now(),
		}
		if err := tx.Create(&ledger).Error; err != nil {
			return err
		}
		applied = true
		return nil
	})
	return balanceAfter, applied, err
}

// consumeQuotaInTx 在既有数据库事务内加悲观行锁扣减配额并落库流水（无重复逻辑核心实现）。
func consumeQuotaInTx(tx *gorm.DB, appID string, userID int64, ability string, cost int64, refID, idempotencyKey, remark string) (int64, error) {
	var existing models.GTTQuotaLedger
	if err := tx.Where("app_id = ? AND idempotency_key = ?", appID, idempotencyKey).First(&existing).Error; err == nil {
		return existing.BalanceAfter, nil
	} else if !errors.Is(err, gorm.ErrRecordNotFound) {
		return 0, err
	}

	acc, err := lockOrInitQuotaAccount(tx, appID, userID, ability)
	if err != nil {
		return 0, err
	}
	if acc.Balance < cost {
		return 0, domainError("QUOTA_EXCEEDED", fmt.Sprintf("可用次数不足（需要 %d 次，当前剩余 %d 次），请联系客服购买", cost, acc.Balance))
	}
	acc.Balance -= cost
	acc.TotalConsumed += cost
	acc.UpdatedAt = time.Now()
	if err := tx.Save(acc).Error; err != nil {
		return 0, err
	}

	ledger := models.GTTQuotaLedger{
		AppID:          appID,
		UserID:         userID,
		Ability:        ability,
		Delta:          -cost,
		BalanceAfter:   acc.Balance,
		TxType:         "consume",
		RefID:          strings.TrimSpace(refID),
		IdempotencyKey: idempotencyKey,
		Operator:       "system",
		Remark:         strings.TrimSpace(remark),
		CreatedAt:      time.Now(),
	}
	if err := tx.Create(&ledger).Error; err != nil {
		return 0, err
	}
	return acc.Balance, nil
}

// ConsumeQuota 在数据库事务中加悲观行锁预扣配额（cost 必须 > 0；余额不足返回 QUOTA_EXCEEDED）。
func (s *GTTQuotaService) ConsumeQuota(appID string, userID int64, ability string, cost int64, refID, idempotencyKey, remark string) (int64, error) {
	return s.ConsumeQuotaWithJobTx(appID, userID, ability, cost, refID, idempotencyKey, remark, nil)
}

// ConsumeQuotaWithJobTx 在同一个数据库事务内原子执行「行锁预扣配额 + 预登记 GTTAsyncJob」，
// 彻底消除“已扣额但建任务记录失败”导致的 Webhook 孤儿丢弃与永久漏退额风险。
func (s *GTTQuotaService) ConsumeQuotaWithJobTx(appID string, userID int64, ability string, cost int64, refID, idempotencyKey, remark string, job *models.GTTAsyncJob) (int64, error) {
	if db.DB == nil {
		return 0, errors.New("数据库未初始化")
	}
	appID = strings.TrimSpace(appID)
	ability = strings.TrimSpace(ability)
	idempotencyKey = strings.TrimSpace(idempotencyKey)
	if appID == "" || userID <= 0 || ability == "" || cost <= 0 {
		return 0, domainError("INVALID_ARGUMENT", "配额扣减参数不合法")
	}
	if idempotencyKey == "" {
		idempotencyKey = fmt.Sprintf("consume:%s:%d:%d", ability, userID, time.Now().UnixNano())
	}

	var balanceAfter int64
	err := db.DB.Transaction(func(tx *gorm.DB) error {
		bal, cErr := consumeQuotaInTx(tx, appID, userID, ability, cost, refID, idempotencyKey, remark)
		if cErr != nil {
			return cErr
		}
		balanceAfter = bal
		if job != nil && strings.TrimSpace(job.JobID) != "" {
			if jErr := tx.Clauses(clause.OnConflict{
				Columns:   []clause.Column{{Name: "job_id"}},
				DoNothing: true,
			}).Create(job).Error; jErr != nil {
				return jErr
			}
		}
		return nil
	})
	return balanceAfter, err
}

// RefundQuotaByJobID 按 job_id 幂等退还失败任务预扣的配额，同时将 gtt_async_jobs.quota_refunded 置为 true。
func (s *GTTQuotaService) RefundQuotaByJobID(jobID, reason string) (bool, error) {
	if db.DB == nil {
		return false, errors.New("数据库未初始化")
	}
	jobID = strings.TrimSpace(jobID)
	if jobID == "" {
		return false, nil
	}
	var refunded bool
	err := db.DB.Transaction(func(tx *gorm.DB) error {
		var job models.GTTAsyncJob
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("job_id = ?", jobID).
			First(&job).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				// 返回可重试 503 错误：防止 gtt_bk 极速回调 job.failed 时本地尚未写完 gtt_async_jobs 导致永久漏退
				return domainError("UNAVAILABLE", fmt.Sprintf("尚未找到任务记录 job_id=%s，等待上游重试退额", jobID))
			}
			return err
		}
		if job.QuotaRefunded || job.CostQuota <= 0 {
			return nil
		}
		idemKey := "refund:job:" + job.JobID
		var existing models.GTTQuotaLedger
		if err := tx.Where("app_id = ? AND idempotency_key = ?", job.AppID, idemKey).First(&existing).Error; err == nil {
			// 已有退额流水，仅同步标记位
			return tx.Model(&job).Updates(map[string]interface{}{
				"quota_refunded": true,
				"updated_at":     time.Now(),
			}).Error
		} else if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}

		acc, err := lockOrInitQuotaAccount(tx, job.AppID, job.UserID, job.Ability)
		if err != nil {
			return err
		}
		acc.Balance += job.CostQuota
		acc.TotalRefunded += job.CostQuota
		acc.UpdatedAt = time.Now()
		if err := tx.Save(acc).Error; err != nil {
			return err
		}

		ledger := models.GTTQuotaLedger{
			AppID:          job.AppID,
			UserID:         job.UserID,
			Ability:        job.Ability,
			Delta:          job.CostQuota,
			BalanceAfter:   acc.Balance,
			TxType:         "refund",
			RefID:          job.JobID,
			IdempotencyKey: idemKey,
			Operator:       "system",
			Remark:         strings.TrimSpace(reason),
			CreatedAt:      time.Now(),
		}
		if err := tx.Create(&ledger).Error; err != nil {
			return err
		}
		if err := tx.Model(&job).Updates(map[string]interface{}{
			"quota_refunded": true,
			"status":         models.GTTJobStatusFailed,
			"error_msg":      strings.TrimSpace(reason),
			"updated_at":     time.Now(),
		}).Error; err != nil {
			return err
		}
		refunded = true
		return nil
	})
	return refunded, err
}

func lockOrInitQuotaAccount(tx *gorm.DB, appID string, userID int64, ability string) (*models.GTTQuotaAccount, error) {
	now := time.Now()
	seed := models.GTTQuotaAccount{
		AppID:     appID,
		UserID:    userID,
		Ability:   ability,
		Balance:   0,
		CreatedAt: now,
		UpdatedAt: now,
	}
	if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&seed).Error; err != nil {
		return nil, err
	}
	var acc models.GTTQuotaAccount
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("app_id = ? AND user_id = ? AND ability = ?", appID, userID, ability).
		First(&acc).Error; err != nil {
		return nil, err
	}
	return &acc, nil
}
