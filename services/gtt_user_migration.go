// Package services gtt_user_migration.go
package services

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"hot_keyword/db"
	"hot_keyword/models"
	"log"
	"os"
	"strings"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// GTTLegacyAccessItem 对应歌推推 MongoDB gtt_user.access_list 中的单条权限点（不保留敏感 Cookie）。
type GTTLegacyAccessItem struct {
	// 权限点名称（如 artist_data_analysis / user_playlist_data_analysis / artist_shield）。
	Name string `json:"name" bson:"name"`
	// 权限生效时间。
	StartTime *time.Time `json:"start_time,omitempty" bson:"start_time,omitempty"`
	// 权限过期时间。
	ExpireTime *time.Time `json:"expire_time,omitempty" bson:"expire_time,omitempty"`
}

// GTTLegacyUserRecord 表示从歌推推线上 MongoDB gtt_user 集合导出的老用户记录。
type GTTLegacyUserRecord struct {
	// 上游唯一标识（MongoDB gtt_user.uid）。
	UID string `json:"uid" bson:"uid"`
	// 微信 OpenID。
	OpenID string `json:"open_id" bson:"open_id"`
	// 微信 UnionID。
	UnionID string `json:"union_id,omitempty" bson:"union_id,omitempty"`
	// 绑定手机号。
	TelPhone string `json:"tel_phone,omitempty" bson:"tel_phone,omitempty"`
	// 昵称。
	NickName string `json:"nick_name,omitempty" bson:"nick_name,omitempty"`
	// 头像地址。
	AvatarURL string `json:"avatar_url,omitempty" bson:"avatar_url,omitempty"`
	// 是否为 VIP 用户。
	IsVIP bool `json:"is_vip" bson:"is_vip"`
	// VIP 到期时间。
	VIPExpireTime *time.Time `json:"vip_expire_time,omitempty" bson:"vip_expire_time,omitempty"`
	// 已开通的分析权限点列表。
	AccessList []GTTLegacyAccessItem `json:"access_list,omitempty" bson:"access_list,omitempty"`
	// 可选自定义上游用户类型（默认 analysis）。
	UserType string `json:"user_type,omitempty" bson:"-"`
}

// GTTLegacyFetchOptions 描述拉取或筛选歌推推老用户时的过滤条件。
type GTTLegacyFetchOptions struct {
	// 是否仅筛选已绑定手机号（tel_phone 非空）的用户（不局限 VIP）。
	PhoneOnly bool `json:"phone_only"`
	// 是否仅筛选 VIP 用户。
	VIPOnly bool `json:"vip_only"`
	// 可选：仅筛选指定手机号列表。
	Phones []string `json:"phones,omitempty"`
}

// GTTLegacyMigrationPreview 汇总老用户迁移演练（dry-run）的分类统计。
type GTTLegacyMigrationPreview struct {
	// 目标小程序 AppID。
	AppID string `json:"app_id"`
	// 目标上游别名。
	Upstream string `json:"upstream"`
	// 符合筛选条件的总记录数。
	Total int `json:"total"`
	// 具备合法 uid 且至少有 open_id 或手机号的可导入记录数。
	ValidCount int `json:"valid_count"`
	// 已绑定手机号的合法记录数。
	PhoneBoundCount int `json:"phone_bound_count"`
	// 其中 VIP 用户数。
	VIPCount int `json:"vip_count"`
	// 其中非 VIP 用户数。
	NonVIPCount int `json:"non_vip_count"`
	// 具备原 open_id（同 AppID 下可零感知静默恢复）的记录数。
	WithOpenIDCount int `json:"with_open_id_count"`
	// 缺少 open_id、将以 phone:<手机号> 占位等待绑定认领的记录数。
	PhonePlaceholderCount int `json:"phone_placeholder_count"`
	// 缺少 uid 或同时缺少 open_id/tel_phone 预计跳过的记录数。
	InvalidSkippedCount int `json:"invalid_skipped_count"`
}

// GTTUserMigrationReport 汇总一次老用户批量幂等迁移的结果。
type GTTUserMigrationReport struct {
	// 目标小程序 AppID。
	AppID string `json:"app_id"`
	// 目标上游别名。
	Upstream string `json:"upstream"`
	// 总输入记录数。
	Total int `json:"total"`
	// 新建映射数。
	Imported int `json:"imported"`
	// 更新既有映射数。
	Updated int `json:"updated"`
	// 跳过无效记录数。
	Skipped int `json:"skipped"`
	// 迁移成功记录中已绑定手机号用户数。
	PhoneBoundCount int `json:"phone_bound_count"`
	// 迁移记录中 VIP 用户数。
	VIPCount int `json:"vip_count"`
	// 跳过的明细原因。
	Errors []string `json:"errors,omitempty"`
}

// UpstreamUserSummary 提供给页面信封 viewer 的非敏感老 VIP 身份摘要。
type UpstreamUserSummary struct {
	// 是否已关联上游老用户身份。
	UpstreamLinked bool `json:"upstream_linked"`
	// 是否已绑定手机号。
	PhoneBound bool `json:"phone_bound"`
	// 是否为有效期内 VIP。
	IsVIP bool `json:"is_vip"`
	// VIP 到期时间（RFC3339）。
	VIPExpireAt string `json:"vip_expire_at,omitempty"`
	// 已开通的非敏感权限点名称列表。
	AccessNames []string `json:"access_names,omitempty"`
}

// ImportGTTLegacyUsers 将歌推推老用户按 200 条分批幂等导入 PostgreSQL（同步 upsert users 与 upstream_user_links）。
func ImportGTTLegacyUsers(appID, upstream string, records []GTTLegacyUserRecord) (*GTTUserMigrationReport, error) {
	appID = strings.TrimSpace(appID)
	upstream = strings.TrimSpace(upstream)
	if appID == "" {
		return nil, errors.New("app_id 不能为空")
	}
	if upstream == "" {
		upstream = "gtt_analytics"
	}
	if db.DB == nil {
		return nil, errors.New("数据库未初始化")
	}

	report := &GTTUserMigrationReport{
		AppID:    appID,
		Upstream: upstream,
		Total:    len(records),
		Errors:   make([]string, 0),
	}
	now := time.Now()
	const batchSize = 200

	for batchStart := 0; batchStart < len(records); batchStart += batchSize {
		batchEnd := batchStart + batchSize
		if batchEnd > len(records) {
			batchEnd = len(records)
		}
		batch := records[batchStart:batchEnd]

		err := db.DB.Transaction(func(tx *gorm.DB) error {
			for offset, rec := range batch {
				rowNo := batchStart + offset + 1
				uid := strings.TrimSpace(rec.UID)
				openID := strings.TrimSpace(rec.OpenID)
				phone := strings.TrimSpace(rec.TelPhone)
				if uid == "" || (openID == "" && phone == "") {
					report.Skipped++
					report.Errors = append(report.Errors, fmt.Sprintf("第 %d 条记录缺少 uid 或 open_id/tel_phone", rowNo))
					continue
				}

				// 若历史记录仅有手机号、尚未记录 open_id，使用稳定占位键防止唯一索引冲突；用户首次微信登录时自动回填真实 open_id
				linkOpenID := openID
				if linkOpenID == "" {
					linkOpenID = "phone:" + phone
				}

				// 独立检测 upstream_uid 与 wechat_openid 冲突，避免唯一索引冲突导致整批回滚
				var byUID models.UpstreamUserLink
				errByUID := tx.Where("app_id = ? AND upstream = ? AND upstream_uid = ?", appID, upstream, uid).First(&byUID).Error
				hasByUID := errByUID == nil
				if errByUID != nil && !errors.Is(errByUID, gorm.ErrRecordNotFound) {
					return fmt.Errorf("查询上游用户映射失败 (uid=%s): %w", uid, errByUID)
				}

				var byOpenID models.UpstreamUserLink
				errByOpenID := tx.Where("app_id = ? AND upstream = ? AND wechat_openid = ?", appID, upstream, linkOpenID).First(&byOpenID).Error
				hasByOpenID := errByOpenID == nil
				if errByOpenID != nil && !errors.Is(errByOpenID, gorm.ErrRecordNotFound) {
					return fmt.Errorf("查询上游用户映射失败 (open_id=%s): %w", linkOpenID, errByOpenID)
				}

				if hasByUID && hasByOpenID && byUID.ID != byOpenID.ID {
					report.Skipped++
					report.Errors = append(report.Errors, fmt.Sprintf("第 %d 条记录存在映射冲突: uid=%s (id=%d) 与 open_id=%s (id=%d) 分属不同记录", rowNo, uid, byUID.ID, linkOpenID, byOpenID.ID))
					continue
				}
				if hasByUID && openID != "" && byUID.WechatOpenID != "" && byUID.WechatOpenID != openID && !strings.HasPrefix(byUID.WechatOpenID, "phone:") {
					var conflictCount int64
					if err := tx.Model(&models.UpstreamUserLink{}).
						Where("app_id = ? AND upstream = ? AND wechat_openid = ? AND id <> ?", appID, upstream, openID, byUID.ID).
						Count(&conflictCount).Error; err != nil {
						return fmt.Errorf("检测 open_id 冲突失败 (uid=%s): %w", uid, err)
					}
					if conflictCount > 0 {
						report.Skipped++
						report.Errors = append(report.Errors, fmt.Sprintf("第 %d 条记录 open_id 冲突: uid=%s 目标 open_id=%s 已被其他记录占用", rowNo, uid, openID))
						continue
					}
				}
				if hasByOpenID && byOpenID.UpstreamUID != "" && byOpenID.UpstreamUID != uid {
					report.Skipped++
					report.Errors = append(report.Errors, fmt.Sprintf("第 %d 条记录 upstream_uid 冲突: open_id=%s 已绑定 uid=%s，无法覆盖为 %s", rowNo, linkOpenID, byOpenID.UpstreamUID, uid))
					continue
				}

				var localUserID int64
				if openID != "" {
					var user models.User
					findErr := tx.Where("app_id = ? AND wechat_openid = ?", appID, openID).First(&user).Error
					if errors.Is(findErr, gorm.ErrRecordNotFound) {
						user = models.User{
							AppID:         appID,
							WechatOpenID:  openID,
							WechatUnionID: strings.TrimSpace(rec.UnionID),
							PhoneNumber:   phone,
							NickName:      strings.TrimSpace(rec.NickName),
							AvatarUrl:     strings.TrimSpace(rec.AvatarURL),
							CreatedAt:     now,
							UpdatedAt:     now,
						}
						if err := tx.Create(&user).Error; err != nil {
							return fmt.Errorf("创建本地用户失败 (uid=%s): %w", uid, err)
						}
						localUserID = user.ID
					} else if findErr != nil {
						return fmt.Errorf("查询本地用户失败 (uid=%s): %w", uid, findErr)
					} else {
						updates := map[string]interface{}{"updated_at": now}
						if phone != "" && user.PhoneNumber == "" {
							updates["phone_number"] = phone
						}
						if strings.TrimSpace(rec.NickName) != "" && user.NickName == "" {
							updates["nickname"] = strings.TrimSpace(rec.NickName)
						}
						if strings.TrimSpace(rec.AvatarURL) != "" && user.AvatarUrl == "" {
							updates["avatar_url"] = strings.TrimSpace(rec.AvatarURL)
						}
						if len(updates) > 1 {
							if err := tx.Model(&user).Updates(updates).Error; err != nil {
								return fmt.Errorf("更新本地用户失败 (uid=%s): %w", uid, err)
							}
						}
						localUserID = user.ID
					}
				}

				accessNames := make([]string, 0, len(rec.AccessList))
				for _, item := range rec.AccessList {
					name := strings.TrimSpace(item.Name)
					if name != "" {
						accessNames = append(accessNames, name)
					}
				}
				summaryJSON, _ := json.Marshal(map[string]interface{}{
					"access_names": accessNames,
				})
				userType := strings.TrimSpace(rec.UserType)
				if userType == "" {
					userType = "analysis"
				}
				// 清洗 MongoDB 非指针 time.Time 可能写入的零值时间，避免落库为 0001-01-01
				vipExpireAt := rec.VIPExpireTime
				if vipExpireAt != nil && vipExpireAt.IsZero() {
					vipExpireAt = nil
				}

				if !hasByUID && !hasByOpenID {
					link := models.UpstreamUserLink{
						AppID:            appID,
						Upstream:         upstream,
						UserID:           localUserID,
						WechatOpenID:     linkOpenID,
						PhoneNumber:      phone,
						UpstreamUID:      uid,
						UpstreamUserType: userType,
						NickName:         strings.TrimSpace(rec.NickName),
						IsVIP:            rec.IsVIP,
						VIPExpireAt:      vipExpireAt,
						AccessSummary:    string(summaryJSON),
						CreatedAt:        now,
						UpdatedAt:        now,
					}
					if err := tx.Create(&link).Error; err != nil {
						return fmt.Errorf("写入上游用户映射失败 (uid=%s): %w", uid, err)
					}
					report.Imported++
				} else {
					existing := byUID
					if !hasByUID {
						existing = byOpenID
					}
					existing.UpstreamUID = uid
					existing.UpstreamUserType = userType
					if openID != "" {
						existing.WechatOpenID = openID
					}
					if phone != "" {
						existing.PhoneNumber = phone
					}
					if localUserID > 0 {
						existing.UserID = localUserID
					}
					if strings.TrimSpace(rec.NickName) != "" {
						existing.NickName = strings.TrimSpace(rec.NickName)
					}
					existing.IsVIP = rec.IsVIP
					existing.VIPExpireAt = vipExpireAt
					existing.AccessSummary = string(summaryJSON)
					existing.UpdatedAt = now
					if err := tx.Save(&existing).Error; err != nil {
						return fmt.Errorf("更新上游用户映射失败 (uid=%s): %w", uid, err)
					}
					report.Updated++
				}

				if phone != "" {
					report.PhoneBoundCount++
				}
				if rec.IsVIP {
					report.VIPCount++
				}
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	return report, nil
}

// ResolveOrClaimUpstreamUserLink 根据当前用户 OpenID 或已绑手机号查找上游映射；
// 若按手机号命中此前按手机号导入的老 VIP 记录，则自动回填真实 OpenID 与本地 UserID。
func ResolveOrClaimUpstreamUserLink(appID, upstream string, userID int64, openID string) (*models.UpstreamUserLink, error) {
	if db.DB == nil || strings.TrimSpace(appID) == "" || strings.TrimSpace(upstream) == "" {
		return nil, nil
	}
	openID = strings.TrimSpace(openID)
	if strings.HasPrefix(openID, "guest_") {
		openID = ""
	}
	if openID == "" && userID <= 0 {
		return nil, nil
	}

	var link models.UpstreamUserLink
	if userID > 0 {
		// 先检查同租户同手机号是否存在由存量迁移脚本创建的 phone: 占位账号，若存在则在事务内无损合并全部 GTT 业务资产
		if mergedLink, mergeErr := claimAndMergePlaceholderUserByPhone(appID, upstream, userID, openID); mergeErr != nil {
			return nil, mergeErr
		} else if mergedLink != nil {
			return mergedLink, nil
		}
	}
	if openID != "" {
		if err := db.DB.Where("app_id = ? AND upstream = ? AND wechat_openid = ?", appID, upstream, openID).First(&link).Error; err == nil {
			if userID > 0 && link.UserID == 0 {
				res := db.DB.Model(&models.UpstreamUserLink{}).
					Where("id = ? AND user_id = 0", link.ID).
					Updates(map[string]interface{}{"user_id": userID, "updated_at": time.Now()})
				if res.Error != nil {
					return nil, fmt.Errorf("回填上游映射 user_id 失败: %w", res.Error)
				}
				if res.RowsAffected == 1 {
					link.UserID = userID
				}
			}
			return &link, nil
		}
	}
	if userID > 0 {
		if err := db.DB.Where("app_id = ? AND upstream = ? AND user_id = ?", appID, upstream, userID).First(&link).Error; err == nil {
			return &link, nil
		}
		// 按本地用户已绑定的手机号在事务内原子认领未绑定老 VIP 映射，严禁跨用户劫持
		var user models.User
		if err := db.DB.Where("app_id = ? AND id = ?", appID, userID).First(&user).Error; err == nil && strings.TrimSpace(user.PhoneNumber) != "" {
			phone := strings.TrimSpace(user.PhoneNumber)
			var claimed *models.UpstreamUserLink
			claimErr := db.DB.Transaction(func(tx *gorm.DB) error {
				var candidate models.UpstreamUserLink
				if err := tx.Where(
					"app_id = ? AND upstream = ? AND phone_number = ? AND user_id = 0 AND wechat_openid LIKE ?",
					appID, upstream, phone, "phone:%",
				).First(&candidate).Error; err != nil {
					if errors.Is(err, gorm.ErrRecordNotFound) {
						return nil
					}
					return err
				}
				updates := map[string]interface{}{
					"user_id":    userID,
					"updated_at": time.Now(),
				}
				if openID != "" {
					updates["wechat_openid"] = openID
				}
				res := tx.Model(&models.UpstreamUserLink{}).
					Where(
						"id = ? AND app_id = ? AND upstream = ? AND phone_number = ? AND user_id = 0 AND wechat_openid LIKE ?",
						candidate.ID, appID, upstream, phone, "phone:%",
					).
					Updates(updates)
				if res.Error != nil {
					return fmt.Errorf("原子认领老 VIP 映射失败: %w", res.Error)
				}
				if res.RowsAffected != 1 {
					return nil
				}
				candidate.UserID = userID
				if openID != "" {
					candidate.WechatOpenID = openID
				}
				claimed = &candidate
				return nil
			})
			if claimErr != nil {
				return nil, claimErr
			}
			if claimed != nil {
				return claimed, nil
			}
		}
	}
	return nil, nil
}

// claimAndMergePlaceholderUserByPhone 检测当前已绑手机号的真实用户是否存在同手机号的 phone: 占位迁移用户，
// 若存在则在单事务内原子合并该占位用户下的全部 GTT 业务资产与上游映射，彻底避免老付费用户绑定手机号后资产孤立。
func claimAndMergePlaceholderUserByPhone(appID, upstream string, realUserID int64, realOpenID string) (*models.UpstreamUserLink, error) {
	if db.DB == nil || strings.TrimSpace(appID) == "" || realUserID <= 0 {
		return nil, nil
	}
	var realUser models.User
	if err := db.DB.Where("app_id = ? AND id = ?", appID, realUserID).First(&realUser).Error; err != nil {
		return nil, nil
	}
	phone := strings.TrimSpace(realUser.PhoneNumber)
	if phone == "" || strings.HasPrefix(realUser.WechatOpenID, "phone:") {
		return nil, nil
	}
	if realOpenID == "" && !strings.HasPrefix(realUser.WechatOpenID, "guest_") {
		realOpenID = strings.TrimSpace(realUser.WechatOpenID)
	}

	var placeholders []models.User
	if err := db.DB.Where(
		"app_id = ? AND id <> ? AND phone_number = ? AND wechat_openid LIKE ?",
		appID, realUserID, phone, "phone:%",
	).Order("id ASC").Find(&placeholders).Error; err != nil || len(placeholders) == 0 {
		return nil, nil
	}

	var claimedLink *models.UpstreamUserLink
	mergedShieldTargets := false
	err := db.DB.Transaction(func(tx *gorm.DB) error {
		for _, ph := range placeholders {
			merged, hasShield, mergeErr := mergeGTTPlaceholderUserDataTx(tx, appID, upstream, ph.ID, realUserID, realOpenID)
			if mergeErr != nil {
				return mergeErr
			}
			if !merged {
				// 并发请求中该占位用户已被先到事务完成认领并释放，直接跳过避免重复更新
				continue
			}
			if hasShield {
				mergedShieldTargets = true
			}
			// mergeGTTPlaceholderUserDataTx 已在事务内释放占位账号 phone_number 并改写 wechat_openid 标记，无需重复更新
		}
		var link models.UpstreamUserLink
		if findErr := tx.Where("app_id = ? AND upstream = ? AND user_id = ?", appID, upstream, realUserID).First(&link).Error; findErr == nil {
			claimedLink = &link
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	// 若本次占位认领合并了歌手盾监控目标，未处于全局熔断态时异步同步至 gtt_bk
	if mergedShieldTargets && !IsGTTCutoverForceOff() {
		go func(aID string, uID int64) {
			syncCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()
			if syncErr := SyncUserArtistShieldTargetsToGTT(syncCtx, aID, uID); syncErr != nil {
				log.Printf("[GTTUserMigration] 占位认领后同步歌手盾目标至 gtt_bk 失败: app=%s uid=%d err=%v", aID, uID, syncErr)
			}
		}(appID, realUserID)
	}
	return claimedLink, nil
}

// MergeGTTPlaceholderUserDataTx 在事务内将仅手机号占位用户（wechat_openid 以 phone: 开头）名下的全部 GTT 业务资产无损合并至真实用户。
func MergeGTTPlaceholderUserDataTx(tx *gorm.DB, appID, upstream string, fromUserID, toUserID int64, realOpenID string) error {
	_, _, err := mergeGTTPlaceholderUserDataTx(tx, appID, upstream, fromUserID, toUserID, realOpenID)
	return err
}

// mergeGTTPlaceholderUserDataTx 执行占位用户全量业务资产合并，返回是否实际完成合并及是否涉及歌手盾监控目标迁移。
func mergeGTTPlaceholderUserDataTx(tx *gorm.DB, appID, upstream string, fromUserID, toUserID int64, realOpenID string) (bool, bool, error) {
	if tx == nil || strings.TrimSpace(appID) == "" || fromUserID <= 0 || toUserID <= 0 || fromUserID == toUserID {
		return false, false, nil
	}
	// 并发安全守卫：按主键升序对源/目标用户行加 FOR UPDATE 悲观行锁，杜绝首屏并发请求触发重复认领或死锁
	firstID, secondID := fromUserID, toUserID
	if firstID > secondID {
		firstID, secondID = secondID, firstID
	}
	var lockedUsers []models.User
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("app_id = ? AND id IN ?", appID, []int64{firstID, secondID}).
		Order("id ASC").
		Find(&lockedUsers).Error; err != nil {
		return false, false, err
	}
	var fromUser *models.User
	for i := range lockedUsers {
		if lockedUsers[i].ID == fromUserID {
			fromUser = &lockedUsers[i]
			break
		}
	}
	if fromUser == nil {
		return false, false, nil
	}
	// 加锁后二次校验源用户必须是同租户的 phone: 占位记录，防止并发重复合并或误合并真实微信账号
	if !strings.HasPrefix(strings.TrimSpace(fromUser.WechatOpenID), "phone:") {
		return false, false, nil
	}

	now := time.Now()
	mergedShieldTargets := false

	// 1. 合并权威 VIP（保留最长到期时间与最早开始时间）
	var fromVIP models.GTTUserVIP
	if err := tx.Where("app_id = ? AND user_id = ?", appID, fromUserID).First(&fromVIP).Error; err == nil {
		var toVIP models.GTTUserVIP
		toErr := tx.Where("app_id = ? AND user_id = ?", appID, toUserID).First(&toVIP).Error
		if errors.Is(toErr, gorm.ErrRecordNotFound) {
			if err := tx.Model(&fromVIP).Updates(map[string]interface{}{
				"user_id":    toUserID,
				"updated_at": now,
			}).Error; err != nil {
				return false, false, err
			}
		} else if toErr == nil {
			if fromVIP.IsVIP {
				toVIP.IsVIP = true
				if fromVIP.VIPExpireTime != nil && (toVIP.VIPExpireTime == nil || fromVIP.VIPExpireTime.After(*toVIP.VIPExpireTime)) {
					toVIP.VIPExpireTime = fromVIP.VIPExpireTime
				}
				if fromVIP.VIPStartTime != nil && (toVIP.VIPStartTime == nil || fromVIP.VIPStartTime.Before(*toVIP.VIPStartTime)) {
					toVIP.VIPStartTime = fromVIP.VIPStartTime
				}
			} else if !toVIP.IsVIP && toVIP.VIPExpireTime == nil && fromVIP.VIPExpireTime != nil {
				toVIP.VIPExpireTime = fromVIP.VIPExpireTime
			}
			if toVIP.LegacyUID == "" && fromVIP.LegacyUID != "" {
				toVIP.LegacyUID = fromVIP.LegacyUID
			}
			if toVIP.PhoneNumber == "" && fromVIP.PhoneNumber != "" {
				toVIP.PhoneNumber = fromVIP.PhoneNumber
			}
			toVIP.UpdatedAt = now
			if err := tx.Save(&toVIP).Error; err != nil {
				return false, false, err
			}
			if err := tx.Delete(&fromVIP).Error; err != nil {
				return false, false, err
			}
		} else {
			return false, false, toErr
		}
	}

	// 2. 合并 5 大权限点（仅采纳非 revoked 有效授权并取最长到期时间）
	var fromGrants []models.GTTUserAccessGrant
	if err := tx.Where("app_id = ? AND user_id = ?", appID, fromUserID).Find(&fromGrants).Error; err != nil {
		return false, false, err
	}
	for _, g := range fromGrants {
		var existing models.GTTUserAccessGrant
		err := tx.Where("app_id = ? AND user_id = ? AND access_name = ?", appID, toUserID, g.AccessName).First(&existing).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			if err := tx.Model(&g).Updates(map[string]interface{}{"user_id": toUserID, "updated_at": now}).Error; err != nil {
				return false, false, err
			}
		} else if err == nil {
			fromRevoked := strings.EqualFold(strings.TrimSpace(g.Status), "revoked")
			existingRevoked := strings.EqualFold(strings.TrimSpace(existing.Status), "revoked")
			if !fromRevoked {
				if existingRevoked {
					// 主账号原记录处于 revoked 而占位账号持有非撤销授权时，以占位授权覆盖并恢复 active 状态
					existing.Status = "active"
					existing.ExpireTime = g.ExpireTime
					existing.StartTime = g.StartTime
				} else {
					if g.ExpireTime != nil && (existing.ExpireTime == nil || g.ExpireTime.After(*existing.ExpireTime)) {
						existing.ExpireTime = g.ExpireTime
					}
					if g.StartTime != nil && (existing.StartTime == nil || g.StartTime.Before(*existing.StartTime)) {
						existing.StartTime = g.StartTime
					}
				}
			}
			if existing.LegacyUID == "" && g.LegacyUID != "" {
				existing.LegacyUID = g.LegacyUID
			}
			existing.UpdatedAt = now
			if err := tx.Save(&existing).Error; err != nil {
				return false, false, err
			}
			if err := tx.Delete(&g).Error; err != nil {
				return false, false, err
			}
		} else {
			return false, false, err
		}
	}

	// 3. 合并收藏（按 fav_type + target_id 去重）
	var fromFavs []models.GTTFavorite
	if err := tx.Where("app_id = ? AND user_id = ?", appID, fromUserID).Find(&fromFavs).Error; err != nil {
		return false, false, err
	}
	for _, fav := range fromFavs {
		var cnt int64
		_ = tx.Model(&models.GTTFavorite{}).
			Where("app_id = ? AND user_id = ? AND fav_type = ? AND target_id = ?", appID, toUserID, fav.FavType, fav.TargetID).
			Count(&cnt).Error
		if cnt == 0 {
			if err := tx.Model(&fav).Update("user_id", toUserID).Error; err != nil {
				return false, false, err
			}
		} else if err := tx.Delete(&fav).Error; err != nil {
			return false, false, err
		}
	}

	// 4. 合并订阅配置（并回填真实 OpenID）
	var fromSubCfgs []models.GTTSubscriptionConfig
	if err := tx.Where("app_id = ? AND user_id = ?", appID, fromUserID).Find(&fromSubCfgs).Error; err != nil {
		return false, false, err
	}
	for _, cfg := range fromSubCfgs {
		var existing models.GTTSubscriptionConfig
		err := tx.Where("app_id = ? AND user_id = ? AND event_type = ?", appID, toUserID, cfg.EventType).First(&existing).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			updates := map[string]interface{}{"user_id": toUserID, "updated_at": now}
			if realOpenID != "" {
				updates["open_id"] = realOpenID
			}
			if err := tx.Model(&cfg).Updates(updates).Error; err != nil {
				return false, false, err
			}
		} else if err == nil {
			if cfg.IsEnabled {
				existing.IsEnabled = true
			}
			if cfg.CheckFlag {
				existing.CheckFlag = true
			}
			if (existing.Config == "" || existing.Config == "{}") && cfg.Config != "" && cfg.Config != "{}" {
				existing.Config = cfg.Config
			}
			if realOpenID != "" {
				existing.OpenID = realOpenID
			}
			existing.UpdatedAt = now
			if err := tx.Save(&existing).Error; err != nil {
				return false, false, err
			}
			if err := tx.Delete(&cfg).Error; err != nil {
				return false, false, err
			}
		} else {
			return false, false, err
		}
	}

	// 5. 合并单次配额账户（加行锁并严格相加，保证资金/权益零差额且杜绝并发重复累加）
	var fromAccounts []models.GTTQuotaAccount
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("app_id = ? AND user_id = ?", appID, fromUserID).
		Order("id ASC").
		Find(&fromAccounts).Error; err != nil {
		return false, false, err
	}
	for _, acc := range fromAccounts {
		var existing models.GTTQuotaAccount
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("app_id = ? AND user_id = ? AND ability = ?", appID, toUserID, acc.Ability).
			First(&existing).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			if err := tx.Model(&acc).Updates(map[string]interface{}{"user_id": toUserID, "updated_at": now}).Error; err != nil {
				return false, false, err
			}
		} else if err == nil {
			existing.Balance += acc.Balance
			existing.TotalGranted += acc.TotalGranted
			existing.TotalConsumed += acc.TotalConsumed
			existing.TotalRefunded += acc.TotalRefunded
			existing.UpdatedAt = now
			if err := tx.Save(&existing).Error; err != nil {
				return false, false, err
			}
			if err := tx.Delete(&acc).Error; err != nil {
				return false, false, err
			}
		} else {
			return false, false, err
		}
	}

	// 6. 合并歌手盾监控目标（冲突时优先保留启用态与有效加密 Cookie）
	var fromShields []models.GTTArtistShieldTarget
	if err := tx.Where("app_id = ? AND user_id = ?", appID, fromUserID).Find(&fromShields).Error; err != nil {
		return false, false, err
	}
	for _, st := range fromShields {
		mergedShieldTargets = true
		var existing models.GTTArtistShieldTarget
		err := tx.Where("app_id = ? AND user_id = ? AND artist_id = ?", appID, toUserID, st.ArtistID).First(&existing).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			if err := tx.Model(&st).Updates(map[string]interface{}{"user_id": toUserID, "updated_at": now}).Error; err != nil {
				return false, false, err
			}
		} else if err == nil {
			needUpdate := false
			if st.Enabled && !existing.Enabled {
				existing.Enabled = true
				needUpdate = true
			}
			if strings.TrimSpace(st.CookieCiphertext) != "" && (strings.TrimSpace(existing.CookieCiphertext) == "" || (st.Enabled && existing.CookieStatus != "active")) {
				existing.CookieCiphertext = st.CookieCiphertext
				existing.CookieStatus = st.CookieStatus
				existing.LastCookieError = st.LastCookieError
				needUpdate = true
			}
			if existing.ArtistName == "" && st.ArtistName != "" {
				existing.ArtistName = st.ArtistName
				needUpdate = true
			}
			if needUpdate {
				existing.UpdatedAt = now
				if err := tx.Save(&existing).Error; err != nil {
					return false, false, err
				}
			}
			if err := tx.Delete(&st).Error; err != nil {
				return false, false, err
			}
		} else {
			return false, false, err
		}
	}

	// 7. 合并每日限流计数（冲突则累加）
	var fromCounters []models.GTTDailyLimitCounter
	if err := tx.Where("app_id = ? AND user_id = ?", appID, fromUserID).Find(&fromCounters).Error; err != nil {
		return false, false, err
	}
	for _, c := range fromCounters {
		var existing models.GTTDailyLimitCounter
		err := tx.Where("app_id = ? AND user_id = ? AND bucket = ? AND day_key = ?", appID, toUserID, c.Bucket, c.DayKey).First(&existing).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			if err := tx.Model(&c).Updates(map[string]interface{}{"user_id": toUserID, "updated_at": now}).Error; err != nil {
				return false, false, err
			}
		} else if err == nil {
			existing.UsedCount += c.UsedCount
			existing.UpdatedAt = now
			if err := tx.Save(&existing).Error; err != nil {
				return false, false, err
			}
			if err := tx.Delete(&c).Error; err != nil {
				return false, false, err
			}
		} else {
			return false, false, err
		}
	}

	// 7.5 安全迁移 gtt_subscription_auths（规避部分唯一索引 ux_gtt_sub_auth_delivery 冲突）
	if err := mergeGTTSubscriptionAuthsTx(tx, appID, fromUserID, toUserID); err != nil {
		return false, false, err
	}

	// 8. 其余无唯一键冲突的明细/配置/流水表直接迁移归属
	for _, tbl := range []interface{}{
		&models.GTTSubscriptionSendLog{},
		&models.GTTCustomPlaylistRank{},
		&models.GTTQuotaLedger{},
		&models.GTTAsyncJob{},
		&models.GTTPlaylistContactTicket{},
	} {
		if err := tx.Model(tbl).Where("app_id = ? AND user_id = ?", appID, fromUserID).Update("user_id", toUserID).Error; err != nil {
			return false, false, err
		}
	}

	// 9. 迁移 upstream_user_links（保持 X-Actor-Id 沿用老 gtt_user.uid，避免丢失上游监控映射）
	var fromLinks []models.UpstreamUserLink
	if err := tx.Where("app_id = ? AND user_id = ?", appID, fromUserID).Find(&fromLinks).Error; err != nil {
		return false, false, err
	}
	for _, l := range fromLinks {
		if upstream != "" && l.Upstream != upstream {
			continue
		}
		var existing models.UpstreamUserLink
		err := tx.Where("app_id = ? AND upstream = ? AND user_id = ?", appID, l.Upstream, toUserID).First(&existing).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			updates := map[string]interface{}{"user_id": toUserID, "updated_at": now}
			if realOpenID != "" {
				var openIDClash int64
				_ = tx.Model(&models.UpstreamUserLink{}).
					Where("app_id = ? AND upstream = ? AND wechat_openid = ? AND id <> ?", appID, l.Upstream, realOpenID, l.ID).
					Count(&openIDClash).Error
				if openIDClash == 0 {
					updates["wechat_openid"] = realOpenID
				}
			}
			if err := tx.Model(&l).Updates(updates).Error; err != nil {
				return false, false, err
			}
		} else if err == nil {
			// 目标已有映射时，若目标缺少老 upstream_uid（或仅是 hkm: 伪 ID）而占位链接携带老 UID，则继承老 UID 保证 actor_id 延续性
			existUID := strings.TrimSpace(existing.UpstreamUID)
			fromUID := strings.TrimSpace(l.UpstreamUID)
			updates := map[string]interface{}{}
			if fromUID != "" && !strings.HasPrefix(fromUID, "hkm:") && (existUID == "" || strings.HasPrefix(existUID, "hkm:")) {
				updates["upstream_uid"] = fromUID
			} else if fromUID != "" && existUID != "" && fromUID != existUID && !strings.HasPrefix(fromUID, "hkm:") && !strings.HasPrefix(existUID, "hkm:") {
				log.Printf("[GTTUserClaim][AUDIT] 检测到同一用户双历史 upstream_uid 冲突，保留主 UID=%s 并归档合并占位 UID=%s (app=%s to_user_id=%d from_user_id=%d)",
					existUID, fromUID, appID, toUserID, fromUserID)
			}
			if l.IsVIP && l.VIPExpireAt != nil && (!existing.IsVIP || existing.VIPExpireAt == nil || l.VIPExpireAt.After(*existing.VIPExpireAt)) {
				updates["is_vip"] = true
				updates["vip_expire_at"] = l.VIPExpireAt
			}
			if len(updates) > 0 {
				updates["updated_at"] = now
				_ = tx.Model(&existing).Updates(updates).Error
			}
			if err := tx.Delete(&l).Error; err != nil {
				return false, false, err
			}
		} else {
			return false, false, err
		}
	}

	// 10. 清理已认领占位账号的 phone_number 并改写含 fromUserID 的 claimed: 唯一标记，避免后续二次增量迁移命中或同手机号撞唯一约束
	claimedOpenID := strings.TrimSpace(fromUser.WechatOpenID)
	if !strings.HasPrefix(claimedOpenID, "claimed:") {
		claimedOpenID = fmt.Sprintf("claimed:%d:%s", fromUserID, claimedOpenID)
	}
	if err := tx.Model(&models.User{}).
		Where("app_id = ? AND id = ?", appID, fromUserID).
		Updates(map[string]interface{}{
			"phone_number":  "",
			"wechat_openid": claimedOpenID,
			"updated_at":    now,
		}).Error; err != nil {
		return false, false, err
	}

	return true, mergedShieldTargets, nil
}

// mergeGTTSubscriptionAuthsTx 安全迁移订阅消息授权池：
// 1. 未使用授权（delivery_key=''）不受部分唯一索引约束，直接迁移归属；
// 2. 已消费授权（delivery_key<>''）先清理与目标用户 (template_id, delivery_key) 重复的行，再迁移不冲突行，
//    彻底杜绝 ux_gtt_sub_auth_delivery 唯一索引冲突导致认领事务回滚。
func mergeGTTSubscriptionAuthsTx(tx *gorm.DB, appID string, fromUserID, toUserID int64) error {
	if err := tx.Model(&models.GTTSubscriptionAuth{}).
		Where("app_id = ? AND user_id = ? AND (delivery_key = '' OR delivery_key IS NULL)", appID, fromUserID).
		Update("user_id", toUserID).Error; err != nil {
		return err
	}
	var consumedAuths []models.GTTSubscriptionAuth
	if err := tx.Where("app_id = ? AND user_id = ? AND delivery_key <> ''", appID, fromUserID).
		Find(&consumedAuths).Error; err != nil {
		return err
	}
	for _, a := range consumedAuths {
		var dupCount int64
		if err := tx.Model(&models.GTTSubscriptionAuth{}).
			Where("app_id = ? AND user_id = ? AND template_id = ? AND delivery_key = ?", appID, toUserID, a.TemplateID, a.DeliveryKey).
			Count(&dupCount).Error; err != nil {
			return err
		}
		if dupCount > 0 {
			if err := tx.Delete(&a).Error; err != nil {
				return err
			}
			continue
		}
		if err := tx.Model(&a).Update("user_id", toUserID).Error; err != nil {
			return err
		}
	}
	return nil
}

// GetUpstreamUserSummary 返回指定用户在当前租户下的非敏感上游 VIP 摘要，供信封 viewer 使用。
func GetUpstreamUserSummary(appID string, userID int64) *UpstreamUserSummary {
	if db.DB == nil || strings.TrimSpace(appID) == "" || userID <= 0 {
		return nil
	}
	var user models.User
	if err := db.DB.Where("app_id = ? AND id = ?", appID, userID).First(&user).Error; err != nil {
		return nil
	}
	link, err := ResolveOrClaimUpstreamUserLink(appID, "gtt_analytics", user.ID, user.WechatOpenID)
	hasLocal, localVIP, localVIPExp, localAccess := loadLocalEntitlementSummary(appID, user.ID)
	if err != nil || link == nil {
		return &UpstreamUserSummary{
			UpstreamLinked: false,
			PhoneBound:     strings.TrimSpace(user.PhoneNumber) != "",
			IsVIP:          localVIP,
			VIPExpireAt:    localVIPExp,
			AccessNames:    localAccess,
		}
	}
	activeVIP := link.IsVIP
	expireStr := ""
	if link.VIPExpireAt != nil {
		expireStr = link.VIPExpireAt.Format(time.RFC3339)
		if activeVIP && time.Now().After(*link.VIPExpireAt) {
			activeVIP = false
		}
	}
	var accessObj struct {
		AccessNames []string `json:"access_names"`
	}
	_ = json.Unmarshal([]byte(link.AccessSummary), &accessObj)
	accessNames := accessObj.AccessNames
	if hasLocal {
		activeVIP = localVIP
		if localVIPExp != "" {
			expireStr = localVIPExp
		}
		accessNames = localAccess
	}
	return &UpstreamUserSummary{
		UpstreamLinked: true,
		PhoneBound:     strings.TrimSpace(link.PhoneNumber) != "" || strings.TrimSpace(user.PhoneNumber) != "",
		IsVIP:          activeVIP,
		VIPExpireAt:    expireStr,
		AccessNames:    accessNames,
	}
}

// ListUpstreamUserLinks 查询指定租户已迁移的上游用户映射列表（供管理后台与 MCP 审计使用）。
func ListUpstreamUserLinks(appID, upstream string, limit int) ([]models.UpstreamUserLink, error) {
	if db.DB == nil {
		return nil, errors.New("数据库未初始化")
	}
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	query := db.DB.Where("app_id = ?", strings.TrimSpace(appID))
	if strings.TrimSpace(upstream) != "" {
		query = query.Where("upstream = ?", strings.TrimSpace(upstream))
	}
	var list []models.UpstreamUserLink
	if err := query.Order("is_vip DESC, id DESC").Limit(limit).Find(&list).Error; err != nil {
		return nil, err
	}
	return list, nil
}

// LoadGTTLegacyUsersFromFile 从本地 JSON 数组文件或 mongoexport JSONL 文件读取老用户记录。
func LoadGTTLegacyUsersFromFile(filePath string) ([]GTTLegacyUserRecord, error) {
	raw, err := os.ReadFile(filePath)
	if err != nil {
		return nil, fmt.Errorf("读取迁移文件失败: %w", err)
	}
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" {
		return []GTTLegacyUserRecord{}, nil
	}
	if strings.HasPrefix(trimmed, "[") {
		var list []GTTLegacyUserRecord
		if err := json.Unmarshal([]byte(trimmed), &list); err != nil {
			return nil, fmt.Errorf("解析 JSON 数组失败: %w", err)
		}
		return list, nil
	}
	// 兼容 mongoexport 默认的逐行 JSONL 格式
	list := make([]GTTLegacyUserRecord, 0)
	scanner := bufio.NewScanner(strings.NewReader(trimmed))
	scanner.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	lineNo := 0
	for scanner.Scan() {
		lineNo++
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		var item GTTLegacyUserRecord
		if err := json.Unmarshal([]byte(line), &item); err != nil {
			return nil, fmt.Errorf("解析 JSONL 第 %d 行失败: %w", lineNo, err)
		}
		list = append(list, item)
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	return list, nil
}

// FilterGTTLegacyUsers 按给定选项在内存中筛选歌推推老用户记录（支持仅已绑手机号、仅 VIP 及指定手机号列表）。
func FilterGTTLegacyUsers(records []GTTLegacyUserRecord, opts GTTLegacyFetchOptions) []GTTLegacyUserRecord {
	phoneSet := make(map[string]struct{}, len(opts.Phones))
	for _, p := range opts.Phones {
		if trimmed := strings.TrimSpace(p); trimmed != "" {
			phoneSet[trimmed] = struct{}{}
		}
	}
	if !opts.PhoneOnly && !opts.VIPOnly && len(phoneSet) == 0 {
		return records
	}
	filtered := make([]GTTLegacyUserRecord, 0, len(records))
	for _, rec := range records {
		phone := strings.TrimSpace(rec.TelPhone)
		if opts.PhoneOnly && phone == "" {
			continue
		}
		if opts.VIPOnly && !rec.IsVIP {
			continue
		}
		if len(phoneSet) > 0 {
			if _, ok := phoneSet[phone]; !ok {
				continue
			}
		}
		filtered = append(filtered, rec)
	}
	return filtered
}

// BuildGTTLegacyMigrationPreview 生成老用户迁移预演统计，不读写 PostgreSQL。
func BuildGTTLegacyMigrationPreview(appID, upstream string, records []GTTLegacyUserRecord) GTTLegacyMigrationPreview {
	preview := GTTLegacyMigrationPreview{
		AppID:    strings.TrimSpace(appID),
		Upstream: strings.TrimSpace(upstream),
		Total:    len(records),
	}
	if preview.Upstream == "" {
		preview.Upstream = "gtt_analytics"
	}
	for _, rec := range records {
		uid := strings.TrimSpace(rec.UID)
		openID := strings.TrimSpace(rec.OpenID)
		phone := strings.TrimSpace(rec.TelPhone)
		if uid == "" || (openID == "" && phone == "") {
			preview.InvalidSkippedCount++
			continue
		}
		preview.ValidCount++
		if phone != "" {
			preview.PhoneBoundCount++
		}
		if rec.IsVIP {
			preview.VIPCount++
		} else {
			preview.NonVIPCount++
		}
		if openID != "" {
			preview.WithOpenIDCount++
		} else {
			preview.PhonePlaceholderCount++
		}
	}
	return preview
}

// FetchGTTLegacyUsersFromMongo 只读连接歌推推 MongoDB gtt_user 集合拉取老用户（兼容旧签名）。
func FetchGTTLegacyUsersFromMongo(ctx context.Context, mongoURI, dbName string, vipOnly bool, phones []string) ([]GTTLegacyUserRecord, error) {
	return FetchGTTLegacyUsersFromMongoWithOptions(ctx, mongoURI, dbName, GTTLegacyFetchOptions{
		VIPOnly: vipOnly,
		Phones:  phones,
	})
}

// FetchGTTLegacyUsersFromMongoWithOptions 只读连接歌推推 MongoDB gtt_user 集合按选项拉取老用户（支持仅已绑手机号、仅 VIP、指定手机号）。
func FetchGTTLegacyUsersFromMongoWithOptions(ctx context.Context, mongoURI, dbName string, opts GTTLegacyFetchOptions) ([]GTTLegacyUserRecord, error) {
	if strings.TrimSpace(mongoURI) == "" || strings.TrimSpace(dbName) == "" {
		return nil, errors.New("mongo_uri 与 mongo_db 不能为空")
	}
	client, err := mongo.Connect(ctx, options.Client().ApplyURI(mongoURI))
	if err != nil {
		return nil, fmt.Errorf("连接 MongoDB 失败: %w", err)
	}
	defer func() {
		disconnectCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = client.Disconnect(disconnectCtx)
	}()

	filter := bson.M{}
	if opts.VIPOnly {
		filter["is_vip"] = true
	}
	cleanPhones := make([]string, 0, len(opts.Phones))
	for _, p := range opts.Phones {
		if t := strings.TrimSpace(p); t != "" {
			cleanPhones = append(cleanPhones, t)
		}
	}
	if len(cleanPhones) > 0 {
		filter["tel_phone"] = bson.M{"$in": cleanPhones}
	} else if opts.PhoneOnly {
		// 仅筛选已绑定手机号的老用户（不局限 VIP）
		filter["tel_phone"] = bson.M{"$exists": true, "$nin": []interface{}{"", nil}}
	}

	// 只投影迁移需要的非敏感字段，避免拉取不必要的历史大字段
	findOpts := options.Find().SetProjection(bson.M{
		"uid":                    1,
		"open_id":                1,
		"union_id":               1,
		"tel_phone":              1,
		"nick_name":              1,
		"avatar_url":             1,
		"is_vip":                 1,
		"vip_expire_time":        1,
		"access_list.name":       1,
		"access_list.start_time": 1,
		"access_list.expire_time": 1,
	})

	cursor, err := client.Database(dbName).Collection("gtt_user").Find(ctx, filter, findOpts)
	if err != nil {
		return nil, fmt.Errorf("查询 MongoDB gtt_user 失败: %w", err)
	}
	defer cursor.Close(ctx)

	records := make([]GTTLegacyUserRecord, 0)
	for cursor.Next(ctx) {
		var rec GTTLegacyUserRecord
		if err := cursor.Decode(&rec); err != nil {
			return nil, fmt.Errorf("流式解码 MongoDB gtt_user 失败: %w", err)
		}
		records = append(records, rec)
	}
	if err := cursor.Err(); err != nil {
		return nil, fmt.Errorf("遍历 MongoDB gtt_user 游标失败: %w", err)
	}
	// Go 侧二次清洗（例如剔除仅包含空白字符的 tel_phone）
	return FilterGTTLegacyUsers(records, opts), nil
}
