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
	"os"
	"strings"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
	"gorm.io/gorm"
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
	if err != nil || link == nil {
		return &UpstreamUserSummary{
			UpstreamLinked: false,
			PhoneBound:     strings.TrimSpace(user.PhoneNumber) != "",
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
	return &UpstreamUserSummary{
		UpstreamLinked: true,
		PhoneBound:     strings.TrimSpace(link.PhoneNumber) != "" || strings.TrimSpace(user.PhoneNumber) != "",
		IsVIP:          activeVIP,
		VIPExpireAt:    expireStr,
		AccessNames:    accessObj.AccessNames,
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
