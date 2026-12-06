// Package services gtt_full_migration.go
package services

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"hot_keyword/db"
	"hot_keyword/models"
	"log"
	"sort"
	"strconv"
	"strings"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// GTTFullMigrationOptions 定义存量 MongoDB 迁移与对账执行参数。
type GTTFullMigrationOptions struct {
	// 目标小程序 AppID（默认同 AppID wx65fe7dea9481f691 原地升级）。
	AppID string `json:"app_id"`
	// 上游别名（默认 gtt_analytics）。
	Upstream string `json:"upstream"`
	// 源 MongoDB URI。
	MongoURI string `json:"mongo_uri"`
	// 源 MongoDB 数据库名。
	MongoDB string `json:"mongo_db"`
	// 仅演练模式：只读统计不写 PostgreSQL。
	DryRun bool `json:"dry_run"`
	// 仅对账模式：对比 MongoDB 与 PostgreSQL 数据一致性。
	VerifyOnly bool `json:"verify_only"`
	// 指定迁移步骤（为空表示全量：users,promotion,contact,favorites,subscriptions,custom_ranks,quotas,artist_shield）。
	Steps []string `json:"steps,omitempty"`
	// 迁移完定制榜后是否自动调用 gtt_bk /warm 预热。
	WarmCustomRanks bool `json:"warm_custom_ranks"`
	// 迁移完歌手盾后是否自动调用 gtt_bk /targets/sync 同步。
	SyncArtistShield bool `json:"sync_artist_shield"`
}

// GTTQuotaReconcileItem 记录单个能力维度的配额余额零差额对账明细。
type GTTQuotaReconcileItem struct {
	// 能力标识（song_trace_report / playlist_export）。
	Ability string `json:"ability"`
	// 源库 MongoDB 未使用配额总数。
	MongoUnusedTotal int64 `json:"mongo_unused_total"`
	// 目标库 PostgreSQL 可用配额余额总和。
	PGBalanceTotal int64 `json:"pg_balance_total"`
	// 差额（PG - Mongo），严格为 0 才算通过。
	Diff int64 `json:"diff"`
}

// GTTFullMigrationReport 汇总一次性迁移与对账结果。
type GTTFullMigrationReport struct {
	// 目标小程序 AppID。
	AppID string `json:"app_id"`
	// 是否为 DryRun。
	DryRun bool `json:"dry_run"`
	// 是否为 VerifyOnly。
	VerifyOnly bool `json:"verify_only"`
	// 已执行的步骤列表。
	ExecutedSteps []string `json:"executed_steps"`
	// 各项统计计数（users/vips/access_grants/favorites/sub_configs/sub_auths/custom_ranks/quotas/shield_targets/promotions/contacts）。
	Counts map[string]int64 `json:"counts"`
	// 手机号自动合并次数统计。
	PhoneMergedCount int64 `json:"phone_merged_count"`
	// 同手机号合并时被吸收的次老号 UID 清单（灰度期间可填入下游 GTT_LEGACY_*_EXCLUDE_UIDS 防双发）。
	MergedSecondaryLegacyUIDs []string `json:"merged_secondary_legacy_uids,omitempty"`
	// 配额零差额对账明细。
	QuotaReconcile []GTTQuotaReconcileItem `json:"quota_reconcile,omitempty"`
	// 所有关键对账项是否 100% 一致（配额差额为 0）。
	ReconciliationOK bool `json:"reconciliation_ok"`
	// 警告或跳过明细。
	Warnings []string `json:"warnings,omitempty"`
}

// mongoGTTUserDoc 完整对应 gtt_bk MongoDB gtt_user 集合文档结构（含 shield_config 与 vip_start_time）。
type mongoGTTUserDoc struct {
	UID           string    `bson:"uid"`
	OpenID        string    `bson:"open_id"`
	UnionID       string    `bson:"union_id"`
	TelPhone      string    `bson:"tel_phone"`
	NickName      string    `bson:"nick_name"`
	AvatarURL     string    `bson:"avatar_url"`
	IsVIP         bool      `bson:"is_vip"`
	VIPStartTime  time.Time `bson:"vip_start_time"`
	VIPExpireTime time.Time `bson:"vip_expire_time"`
	AccessList    []struct {
		Name         string    `bson:"name"`
		StartTime    time.Time `bson:"start_time"`
		ExpireTime   time.Time `bson:"expire_time"`
		ShieldConfig []struct {
			ArtistID   string `bson:"artist_id"`
			ArtistName string `bson:"artist_name"`
			Cookie     string `bson:"cookie"`
		} `bson:"shield_config"`
	} `bson:"access_list"`
}

// RunGTTFullMigration 执行存量 MongoDB → PostgreSQL 分步/全量迁移与零差额对账。
func RunGTTFullMigration(ctx context.Context, opts GTTFullMigrationOptions) (*GTTFullMigrationReport, error) {
	if strings.TrimSpace(opts.AppID) == "" {
		return nil, errors.New("app_id 不能为空")
	}
	if strings.TrimSpace(opts.Upstream) == "" {
		opts.Upstream = "gtt_analytics"
	}
	if strings.TrimSpace(opts.MongoURI) == "" || strings.TrimSpace(opts.MongoDB) == "" {
		return nil, errors.New("mongo_uri 与 mongo_db 不能为空")
	}
	if !opts.DryRun && db.DB == nil {
		return nil, errors.New("PostgreSQL 数据库未初始化")
	}

	mClient, err := mongo.Connect(ctx, options.Client().ApplyURI(opts.MongoURI))
	if err != nil {
		return nil, fmt.Errorf("连接源 MongoDB 失败: %w", err)
	}
	defer func() {
		dCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = mClient.Disconnect(dCtx)
	}()
	mDB := mClient.Database(opts.MongoDB)

	stepSet := parseMigrationSteps(opts.Steps)
	report := &GTTFullMigrationReport{
		AppID:            strings.TrimSpace(opts.AppID),
		DryRun:           opts.DryRun,
		VerifyOnly:       opts.VerifyOnly,
		ExecutedSteps:    make([]string, 0),
		Counts:           map[string]int64{},
		ReconciliationOK: true,
		Warnings:         make([]string, 0),
	}

	// 1. 构建/加载 legacy_uid -> local_user_id 映射表（支持同手机号自动合并与分步重跑完整映射重建）
	uidToLocalUser := make(map[string]int64)
	if !opts.VerifyOnly && stepSet["users"] {
		report.ExecutedSteps = append(report.ExecutedSteps, "users")
		if err := migrateGTTUsersAndEntitlements(ctx, mDB, opts, report, uidToLocalUser); err != nil {
			return report, err
		}
	} else if !opts.VerifyOnly {
		if !opts.DryRun {
			loadUIDMapFromPG(opts.AppID, opts.Upstream, uidToLocalUser)
		}
		if err := enrichUIDMapFromMongo(ctx, mDB, opts.AppID, opts.DryRun, uidToLocalUser); err != nil {
			return report, err
		}
	}

	if !opts.VerifyOnly && stepSet["promotion"] {
		report.ExecutedSteps = append(report.ExecutedSteps, "promotion")
		if err := migrateGTTPromotions(ctx, mDB, opts, report); err != nil {
			return report, err
		}
	}

	if !opts.VerifyOnly && stepSet["contact"] {
		report.ExecutedSteps = append(report.ExecutedSteps, "contact")
		if err := migrateGTTPlaylistContacts(ctx, mDB, opts, report, uidToLocalUser); err != nil {
			return report, err
		}
	}

	if !opts.VerifyOnly && stepSet["favorites"] {
		report.ExecutedSteps = append(report.ExecutedSteps, "favorites")
		if err := migrateGTTFavorites(ctx, mDB, opts, report, uidToLocalUser); err != nil {
			return report, err
		}
	}

	if !opts.VerifyOnly && stepSet["subscriptions"] {
		report.ExecutedSteps = append(report.ExecutedSteps, "subscriptions")
		if err := migrateGTTSubscriptions(ctx, mDB, opts, report, uidToLocalUser); err != nil {
			return report, err
		}
	}

	if !opts.VerifyOnly && stepSet["custom_ranks"] {
		report.ExecutedSteps = append(report.ExecutedSteps, "custom_ranks")
		if err := migrateGTTCustomRanks(ctx, mDB, opts, report, uidToLocalUser); err != nil {
			return report, err
		}
		if opts.WarmCustomRanks && !opts.DryRun {
			warmed, wErr := WarmGTTActiveCustomRanksWithOptions(ctx, opts.AppID, false)
			if wErr != nil {
				report.Warnings = append(report.Warnings, "定制榜预热失败: "+wErr.Error())
			} else {
				report.Counts["custom_ranks_warmed"] = int64(warmed)
			}
		}
	}

	if !opts.VerifyOnly && stepSet["quotas"] {
		report.ExecutedSteps = append(report.ExecutedSteps, "quotas")
		if err := migrateGTTQuotas(ctx, mDB, opts, report, uidToLocalUser); err != nil {
			return report, err
		}
	}

	if !opts.VerifyOnly && stepSet["artist_shield"] {
		report.ExecutedSteps = append(report.ExecutedSteps, "artist_shield")
		if err := migrateGTTArtistShield(ctx, mDB, opts, report, uidToLocalUser); err != nil {
			return report, err
		}
	}

	// 资金/权益零差额硬对账（DryRun 除外）
	if !opts.DryRun && (opts.VerifyOnly || stepSet["quotas"]) {
		if err := verifyGTTQuotaZeroDiff(ctx, mDB, opts.AppID, report); err != nil {
			return report, err
		}
	}

	return report, nil
}

func parseMigrationSteps(steps []string) map[string]bool {
	all := []string{"users", "promotion", "contact", "favorites", "subscriptions", "custom_ranks", "quotas", "artist_shield"}
	set := make(map[string]bool, len(all))
	if len(steps) == 0 {
		for _, s := range all {
			set[s] = true
		}
		return set
	}
	for _, s := range steps {
		if t := strings.ToLower(strings.TrimSpace(s)); t != "" {
			set[t] = true
		}
	}
	return set
}

func loadUIDMapFromPG(appID, upstream string, out map[string]int64) {
	if db.DB == nil {
		return
	}
	var links []models.UpstreamUserLink
	_ = db.DB.Where("app_id = ? AND upstream = ? AND user_id > 0", appID, upstream).Find(&links).Error
	for _, l := range links {
		if uid := strings.TrimSpace(l.UpstreamUID); uid != "" {
			out[uid] = l.UserID
		}
	}
	var vips []models.GTTUserVIP
	_ = db.DB.Where("app_id = ? AND legacy_uid <> '' AND user_id > 0", appID).Find(&vips).Error
	for _, v := range vips {
		if uid := strings.TrimSpace(v.LegacyUID); uid != "" {
			if _, exists := out[uid]; !exists {
				out[uid] = v.UserID
			}
		}
	}
}

// enrichUIDMapFromMongo 在分步迁移（跳过 users）或 DryRun 预检时，只读扫描 MongoDB gtt_user 补齐全部 uid -> local_user_id 映射，
// 确保同手机号被合并的次老号在单独重跑 quotas / favorites / subscriptions / custom_ranks 时不会漏映射。
func enrichUIDMapFromMongo(ctx context.Context, mDB *mongo.Database, appID string, dryRun bool, out map[string]int64) error {
	proj := options.Find().SetProjection(bson.M{"uid": 1, "open_id": 1, "tel_phone": 1})
	cur, err := mDB.Collection("gtt_user").Find(ctx, bson.M{}, proj)
	if err != nil {
		return fmt.Errorf("只读扫描 MongoDB gtt_user 重建 UID 映射失败: %w", err)
	}
	defer cur.Close(ctx)

	var syntheticID int64 = 1
	openIDToSynth := make(map[string]int64)
	phoneToSynth := make(map[string]int64)
	for cur.Next(ctx) {
		var doc struct {
			UID      string `bson:"uid"`
			OpenID   string `bson:"open_id"`
			TelPhone string `bson:"tel_phone"`
		}
		if err := cur.Decode(&doc); err != nil {
			log.Printf("[GTTFullMigration][WARN] 重建 UID 映射时解码 gtt_user 失败: %v", err)
			continue
		}
		uid := strings.TrimSpace(doc.UID)
		openID := strings.TrimSpace(doc.OpenID)
		phone := strings.TrimSpace(doc.TelPhone)
		if uid == "" || (openID == "" && phone == "") {
			continue
		}
		if _, exists := out[uid]; exists {
			continue
		}
		if dryRun || db.DB == nil {
			// DryRun 模式不访问 PG，使用内存合成 ID 以保证后续各步骤演练统计与真实归并一致
			var assigned int64
			if openID != "" {
				assigned = openIDToSynth[openID]
			}
			if assigned == 0 && phone != "" {
				assigned = phoneToSynth[phone]
			}
			if assigned == 0 {
				assigned = syntheticID
				syntheticID++
			}
			if openID != "" {
				openIDToSynth[openID] = assigned
			}
			if phone != "" {
				phoneToSynth[phone] = assigned
			}
			out[uid] = assigned
			continue
		}
		var u models.User
		matched := false
		if openID != "" {
			if err := db.DB.Where("app_id = ? AND wechat_openid = ?", appID, openID).First(&u).Error; err == nil {
				matched = true
			}
		}
		if !matched && phone != "" {
			if err := db.DB.Where("app_id = ? AND phone_number = ?", appID, phone).Order("id ASC").First(&u).Error; err == nil {
				matched = true
			}
		}
		if matched && u.ID > 0 {
			out[uid] = u.ID
		}
	}
	return cur.Err()
}

// normalizeBSONValue 递归将 mongo-driver 反序列化出的 primitive.D / primitive.A 转为标准 JSON 安全的 Go map/slice，
// 防止 json.Marshal 输出 [{"Key":"...","Value":"..."}] 畸形结构。
func normalizeBSONValue(v interface{}) interface{} {
	switch val := v.(type) {
	case primitive.D:
		m := make(map[string]interface{}, len(val))
		for _, elem := range val {
			m[elem.Key] = normalizeBSONValue(elem.Value)
		}
		return m
	case primitive.M:
		m := make(map[string]interface{}, len(val))
		for k, item := range val {
			m[k] = normalizeBSONValue(item)
		}
		return m
	case map[string]interface{}:
		m := make(map[string]interface{}, len(val))
		for k, item := range val {
			m[k] = normalizeBSONValue(item)
		}
		return m
	case primitive.A:
		arr := make([]interface{}, len(val))
		for i, item := range val {
			arr[i] = normalizeBSONValue(item)
		}
		return arr
	case []interface{}:
		arr := make([]interface{}, len(val))
		for i, item := range val {
			arr[i] = normalizeBSONValue(item)
		}
		return arr
	default:
		return v
	}
}

// normalizeLegacySubscriptionLastSentTime 对齐 gtt_bk SubscriptionConfig 历史 Unix 秒时间戳修复逻辑。
func normalizeLegacySubscriptionLastSentTime(value time.Time) *time.Time {
	if value.IsZero() {
		return nil
	}
	legacyMillis := value.UnixMilli()
	if legacyMillis <= 0 {
		return nil
	}
	if value.Before(time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)) {
		t := time.Unix(legacyMillis, 0).UTC()
		return &t
	}
	t := value
	return &t
}

// parseLegacySubscriptionLastSentTime 兼容解码 MongoDB gtt_subscription_config.last_sent_time 的全部历史 BSON 异构形态
// （DateTime / time.Time / int64 秒或毫秒 / int32 秒 / float64 / RFC3339 或日期字符串），避免解码失败跳过整条订阅配置。
func parseLegacySubscriptionLastSentTime(raw interface{}) *time.Time {
	if raw == nil {
		return nil
	}
	fromInt64 := func(v int64) *time.Time {
		if v <= 0 {
			return nil
		}
		if v >= 1e12 {
			t := time.UnixMilli(v).UTC()
			return &t
		}
		t := time.Unix(v, 0).UTC()
		return &t
	}
	switch v := raw.(type) {
	case time.Time:
		return normalizeLegacySubscriptionLastSentTime(v)
	case primitive.DateTime:
		return normalizeLegacySubscriptionLastSentTime(v.Time())
	case int64:
		return fromInt64(v)
	case int32:
		return fromInt64(int64(v))
	case int:
		return fromInt64(int64(v))
	case float64:
		return fromInt64(int64(v))
	case string:
		if parsed, ok := parseGTTTime(v); ok {
			return normalizeLegacySubscriptionLastSentTime(parsed)
		}
		if iv, err := strconv.ParseInt(strings.TrimSpace(v), 10, 64); err == nil {
			return fromInt64(iv)
		}
		return nil
	default:
		return nil
	}
}

// migrateGTTUsersAndEntitlements 迁移 gtt_user → users + upstream_user_links + gtt_user_vips + gtt_user_access_grants。
// 按拍板规则：同手机号多条记录自动合并（VIP 与权限点保留最长到期时间）。
func migrateGTTUsersAndEntitlements(ctx context.Context, mDB *mongo.Database, opts GTTFullMigrationOptions, report *GTTFullMigrationReport, uidToLocalUser map[string]int64) error {
	cur, err := mDB.Collection("gtt_user").Find(ctx, bson.M{})
	if err != nil {
		return fmt.Errorf("读取 MongoDB gtt_user 失败: %w", err)
	}
	defer cur.Close(ctx)

	now := time.Now()
	var dryRunSynthID int64 = 1
	dryOpenIDMap := make(map[string]int64)
	dryPhoneMap := make(map[string]int64)
	secondaryUIDSeen := make(map[string]struct{})
	recordSecondaryUID := func(legacyUID string) {
		legacyUID = strings.TrimSpace(legacyUID)
		if legacyUID == "" {
			return
		}
		if _, dup := secondaryUIDSeen[legacyUID]; dup {
			return
		}
		secondaryUIDSeen[legacyUID] = struct{}{}
		report.MergedSecondaryLegacyUIDs = append(report.MergedSecondaryLegacyUIDs, legacyUID)
	}
	for cur.Next(ctx) {
		var doc mongoGTTUserDoc
		if err := cur.Decode(&doc); err != nil {
			report.Warnings = append(report.Warnings, fmt.Sprintf("解码 gtt_user 失败: %v", err))
			continue
		}
		uid := strings.TrimSpace(doc.UID)
		openID := strings.TrimSpace(doc.OpenID)
		phone := strings.TrimSpace(doc.TelPhone)
		if uid == "" || (openID == "" && phone == "") {
			continue
		}
		report.Counts["mongo_users"]++
		if opts.DryRun {
			// DryRun 模式也维护内存映射，确保后续步骤（favorites/subscriptions/quotas/custom_ranks/artist_shield）演练计数准确
			var assigned int64
			if openID != "" {
				assigned = dryOpenIDMap[openID]
			}
			if assigned == 0 && phone != "" {
				if existing := dryPhoneMap[phone]; existing > 0 {
					assigned = existing
					report.PhoneMergedCount++
					recordSecondaryUID(uid)
				}
			}
			if assigned == 0 {
				assigned = dryRunSynthID
				dryRunSynthID++
			}
			if openID != "" {
				dryOpenIDMap[openID] = assigned
			}
			if phone != "" {
				dryPhoneMap[phone] = assigned
			}
			uidToLocalUser[uid] = assigned
			if doc.IsVIP && !doc.VIPExpireTime.IsZero() {
				report.Counts["vips_migrated"]++
			}
			report.Counts["access_grants_migrated"] += int64(len(doc.AccessList))
			continue
		}

		// 1. 解析或创建本地 users 行（优先按 open_id 匹配，同时防范 PG 已有空手机号 open_id 行导致的同手机号分裂）
		var user models.User
		found := false
		if openID != "" {
			if err := db.DB.Where("app_id = ? AND wechat_openid = ?", opts.AppID, openID).First(&user).Error; err == nil {
				found = true
				// 若该手机号已归属本租户下的另一本地用户，需执行同手机号合并，杜绝同一手机号在 PG 分裂成双账号
				if phone != "" && user.PhoneNumber == "" {
					var phoneUser models.User
					if pErr := db.DB.Where("app_id = ? AND phone_number = ? AND id <> ?", opts.AppID, phone, user.ID).Order("id ASC").First(&phoneUser).Error; pErr == nil {
						if strings.HasPrefix(phoneUser.WechatOpenID, "phone:") {
							// 已有仅手机号占位号：将其全部业务资产合并至当前真实 open_id 用户
							if mergeErr := db.DB.Transaction(func(tx *gorm.DB) error {
								return MergeGTTPlaceholderUserDataTx(tx, opts.AppID, opts.Upstream, phoneUser.ID, user.ID, openID)
							}); mergeErr != nil {
								report.Warnings = append(report.Warnings, fmt.Sprintf("合并同手机号占位账号失败 uid=%s from=%d to=%d: %v", uid, phoneUser.ID, user.ID, mergeErr))
							} else {
								report.PhoneMergedCount++
							}
						} else {
							// 已有另一真实主账号持有该手机号：归入该主账号并显式上报 open_id 冲突告警（含两个本地 ID 与 OpenID），
							// 杜绝静默孤立旧 open_id 账号导致用户微信登录后看不到合并资产，同时避免贸然覆盖另一微信用户身份。
							report.Counts["openid_phone_conflicts"]++
							report.Warnings = append(report.Warnings, fmt.Sprintf(
								"[CONFLICT] 同手机号存在双真实 open_id 账号，已归并资产至主账号 phone_user_id=%d (openid=%s)，原 open_id 账号 orphan_user_id=%d (openid=%s, uid=%s, phone=%s) 请人工核对确认",
								phoneUser.ID, phoneUser.WechatOpenID, user.ID, openID, uid, phone,
							))
							user = phoneUser
							report.PhoneMergedCount++
							recordSecondaryUID(uid)
						}
					}
				}
			}
		}
		if !found && phone != "" {
			if err := db.DB.Where("app_id = ? AND phone_number = ?", opts.AppID, phone).Order("id ASC").First(&user).Error; err == nil {
				found = true
				report.PhoneMergedCount++
				recordSecondaryUID(uid)
			}
		}
		if !found {
			effOpenID := openID
			if effOpenID == "" {
				effOpenID = "phone:" + phone
			}
			user = models.User{
				AppID:         opts.AppID,
				WechatOpenID:  effOpenID,
				WechatUnionID: strings.TrimSpace(doc.UnionID),
				PhoneNumber:   phone,
				NickName:      strings.TrimSpace(doc.NickName),
				AvatarUrl:     strings.TrimSpace(doc.AvatarURL),
				CreatedAt:     now,
				UpdatedAt:     now,
			}
			if err := db.DB.Create(&user).Error; err != nil {
				report.Warnings = append(report.Warnings, fmt.Sprintf("创建本地用户失败 uid=%s: %v", uid, err))
				continue
			}
			report.Counts["pg_users_created"]++
		} else {
			updates := map[string]interface{}{}
			if phone != "" && user.PhoneNumber == "" {
				updates["phone_number"] = phone
			}
			if openID != "" && strings.HasPrefix(user.WechatOpenID, "phone:") {
				updates["wechat_openid"] = openID
			}
			if len(updates) > 0 {
				updates["updated_at"] = now
				_ = db.DB.Model(&user).Updates(updates).Error
			}
		}
		uidToLocalUser[uid] = user.ID

		// 2. 同步写入或回填 upstream_user_links（保持过渡期旧通道与 X-Actor-Id 映射）
		linkOpenID := openID
		if linkOpenID == "" {
			linkOpenID = user.WechatOpenID
		}
		var vipExpPtr *time.Time
		if !doc.VIPExpireTime.IsZero() {
			t := doc.VIPExpireTime
			vipExpPtr = &t
		}
		var vipStartPtr *time.Time
		if !doc.VIPStartTime.IsZero() {
			t := doc.VIPStartTime
			vipStartPtr = &t
		}
		// 严格对齐原 gtt_bk：缺少到期时间的记录不得视为有效 VIP
		effectiveIsVIP := doc.IsVIP && vipExpPtr != nil

		var existLink models.UpstreamUserLink
		linkFindErr := db.DB.Where("app_id = ? AND upstream = ? AND wechat_openid = ?", opts.AppID, opts.Upstream, linkOpenID).First(&existLink).Error
		if errors.Is(linkFindErr, gorm.ErrRecordNotFound) {
			// 若同手机号先迁入了 phone: 占位记录再遇到真实 openid，先按 user_id 复用/原地升级占位链接，杜绝同一 user_id 下双挂
			linkFindErr = db.DB.Where("app_id = ? AND upstream = ? AND user_id = ?", opts.AppID, opts.Upstream, user.ID).First(&existLink).Error
		}
		if errors.Is(linkFindErr, gorm.ErrRecordNotFound) {
			linkSeed := models.UpstreamUserLink{
				AppID:            opts.AppID,
				Upstream:         opts.Upstream,
				UserID:           user.ID,
				WechatOpenID:     linkOpenID,
				PhoneNumber:      phone,
				UpstreamUID:      uid,
				UpstreamUserType: "analysis",
				NickName:         strings.TrimSpace(doc.NickName),
				IsVIP:            effectiveIsVIP,
				VIPExpireAt:      vipExpPtr,
				CreatedAt:        now,
				UpdatedAt:        now,
			}
			if err := db.DB.Clauses(clause.OnConflict{DoNothing: true}).Create(&linkSeed).Error; err != nil {
				return fmt.Errorf("写入 upstream_user_links 失败 uid=%s: %w", uid, err)
			}
		} else if linkFindErr == nil {
			if existLink.UpstreamUID != "" && existLink.UpstreamUID != uid {
				recordSecondaryUID(uid)
			}
			linkUpdates := map[string]interface{}{}
			if existLink.UserID == 0 {
				linkUpdates["user_id"] = user.ID
			}
			if strings.HasPrefix(existLink.WechatOpenID, "phone:") && openID != "" {
				linkUpdates["wechat_openid"] = openID
			}
			if existLink.PhoneNumber == "" && phone != "" {
				linkUpdates["phone_number"] = phone
			}
			if effectiveIsVIP && (!existLink.IsVIP || (vipExpPtr != nil && (existLink.VIPExpireAt == nil || vipExpPtr.After(*existLink.VIPExpireAt)))) {
				linkUpdates["is_vip"] = true
				linkUpdates["vip_expire_at"] = vipExpPtr
			}
			if len(linkUpdates) > 0 {
				linkUpdates["updated_at"] = now
				if err := db.DB.Model(&existLink).Updates(linkUpdates).Error; err != nil {
					return fmt.Errorf("回填 upstream_user_links 失败 uid=%s: %w", uid, err)
				}
			}
		} else {
			return fmt.Errorf("查询 upstream_user_links 失败 uid=%s: %w", uid, linkFindErr)
		}

		// 3. 写入/合并权威 VIP 表（同手机号多条记录取最长到期时间）
		if err := mergeVIPRecord(opts.AppID, user.ID, uid, phone, effectiveIsVIP, vipStartPtr, vipExpPtr); err != nil {
			return fmt.Errorf("写入 gtt_user_vips 失败 uid=%s: %w", uid, err)
		}
		if effectiveIsVIP {
			report.Counts["vips_migrated"]++
		}

		// 4. 写入/合并 5 大权限点（同名权限点取最长到期时间）
		for _, item := range doc.AccessList {
			name := strings.TrimSpace(item.Name)
			if name == "" {
				continue
			}
			var sPtr, ePtr *time.Time
			if !item.StartTime.IsZero() {
				t := item.StartTime
				sPtr = &t
			}
			if !item.ExpireTime.IsZero() {
				t := item.ExpireTime
				ePtr = &t
			}
			if err := mergeAccessGrant(opts.AppID, user.ID, uid, name, sPtr, ePtr); err != nil {
				return fmt.Errorf("写入 gtt_user_access_grants 失败 uid=%s access=%s: %w", uid, name, err)
			}
			report.Counts["access_grants_migrated"]++
		}
	}
	if len(report.MergedSecondaryLegacyUIDs) > 1 {
		sort.Strings(report.MergedSecondaryLegacyUIDs)
	}
	return cur.Err()
}

func mergeVIPRecord(appID string, userID int64, legacyUID, phone string, isVIP bool, startTime, expireTime *time.Time) error {
	now := time.Now()
	var existing models.GTTUserVIP
	err := db.DB.Where("app_id = ? AND user_id = ?", appID, userID).First(&existing).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return db.DB.Create(&models.GTTUserVIP{
			AppID:         appID,
			UserID:        userID,
			LegacyUID:     legacyUID,
			PhoneNumber:   phone,
			IsVIP:         isVIP,
			VIPStartTime:  startTime,
			VIPExpireTime: expireTime,
			UpdatedBy:     "migration",
			CreatedAt:     now,
			UpdatedAt:     now,
		}).Error
	}
	if err != nil {
		return err
	}
	// 自动合并策略：仅在有效 VIP 记录（isVIP=true）参与合并时才延长到期时间，杜绝非 VIP 历史脏时间被错拼成更长 VIP
	if isVIP {
		existing.IsVIP = true
		if expireTime != nil && (existing.VIPExpireTime == nil || expireTime.After(*existing.VIPExpireTime)) {
			existing.VIPExpireTime = expireTime
		}
		if startTime != nil && (existing.VIPStartTime == nil || startTime.Before(*existing.VIPStartTime)) {
			existing.VIPStartTime = startTime
		}
	} else if !existing.IsVIP && expireTime != nil && (existing.VIPExpireTime == nil || expireTime.After(*existing.VIPExpireTime)) {
		existing.VIPExpireTime = expireTime
	}
	if existing.LegacyUID == "" && legacyUID != "" {
		existing.LegacyUID = legacyUID
	}
	if existing.PhoneNumber == "" && phone != "" {
		existing.PhoneNumber = phone
	}
	existing.UpdatedAt = now
	return db.DB.Save(&existing).Error
}

func mergeAccessGrant(appID string, userID int64, legacyUID, name string, startTime, expireTime *time.Time) error {
	now := time.Now()
	var existing models.GTTUserAccessGrant
	err := db.DB.Where("app_id = ? AND user_id = ? AND access_name = ?", appID, userID, name).First(&existing).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return db.DB.Create(&models.GTTUserAccessGrant{
			AppID:      appID,
			UserID:     userID,
			LegacyUID:  legacyUID,
			AccessName: name,
			StartTime:  startTime,
			ExpireTime: expireTime,
			Status:     "active",
			UpdatedBy:  "migration",
			CreatedAt:  now,
			UpdatedAt:  now,
		}).Error
	}
	if err != nil {
		return err
	}
	// 同权限点保留最长到期时间
	if expireTime != nil && (existing.ExpireTime == nil || expireTime.After(*existing.ExpireTime)) {
		existing.ExpireTime = expireTime
		existing.Status = "active"
	}
	if startTime != nil && (existing.StartTime == nil || startTime.Before(*existing.StartTime)) {
		existing.StartTime = startTime
	}
	existing.UpdatedAt = now
	return db.DB.Save(&existing).Error
}

// mongoPromotionContentItem 强类型对应 gtt_bk PromotionConfig ContentItem（避免 primitive.D 序列化畸形）。
type mongoPromotionContentItem struct {
	Type    string `json:"type" bson:"type"`
	Content string `json:"content,omitempty" bson:"content,omitempty"`
	URL     string `json:"url,omitempty" bson:"url,omitempty"`
	AltText string `json:"alt_text,omitempty" bson:"alt_text,omitempty"`
}

// mongoPromotionTab 强类型对应 gtt_bk PromotionConfig TabConfig。
type mongoPromotionTab struct {
	TabName      string                      `json:"tab_name" bson:"tab_name"`
	Title        string                      `json:"title" bson:"title"`
	ContentItems []mongoPromotionContentItem `json:"content_items" bson:"content_items"`
	Order        int                         `json:"order" bson:"order"`
	IsActive     bool                        `json:"is_active" bson:"is_active"`
}

func migrateGTTPromotions(ctx context.Context, mDB *mongo.Database, opts GTTFullMigrationOptions, report *GTTFullMigrationReport) error {
	cur, err := mDB.Collection("gtt_promotion_config").Find(ctx, bson.M{})
	if err != nil {
		return fmt.Errorf("读取 MongoDB gtt_promotion_config 失败: %w", err)
	}
	defer cur.Close(ctx)
	now := time.Now()
	for cur.Next(ctx) {
		var doc struct {
			ConfigName  string              `bson:"config_name"`
			Description string              `bson:"description"`
			Tabs        []mongoPromotionTab `bson:"tabs"`
			IsDefault   bool                `bson:"is_default"`
			IsActive    bool                `bson:"is_active"`
		}
		if err := cur.Decode(&doc); err != nil {
			report.Warnings = append(report.Warnings, fmt.Sprintf("解码 gtt_promotion_config 失败: %v", err))
			continue
		}
		name := strings.TrimSpace(doc.ConfigName)
		if name == "" {
			name = "default"
		}
		report.Counts["promotions"]++
		if opts.DryRun {
			continue
		}
		if doc.Tabs == nil {
			doc.Tabs = []mongoPromotionTab{}
		}
		tabsBytes, err := json.Marshal(doc.Tabs)
		if err != nil {
			return fmt.Errorf("序列化推广配置 tabs 失败 config=%s: %w", name, err)
		}
		row := models.GTTPromotionConfig{
			AppID:       opts.AppID,
			ConfigName:  name,
			Description: doc.Description,
			Tabs:        string(tabsBytes),
			IsDefault:   doc.IsDefault,
			IsActive:    doc.IsActive,
			UpdatedBy:   "migration",
			CreatedAt:   now,
			UpdatedAt:   now,
		}
		if err := db.DB.Clauses(clause.OnConflict{
			Columns:   []clause.Column{{Name: "app_id"}, {Name: "config_name"}},
			DoUpdates: clause.AssignmentColumns([]string{"description", "tabs", "is_default", "is_active", "updated_at"}),
		}).Create(&row).Error; err != nil {
			return fmt.Errorf("写入 gtt_promotion_configs 失败 config=%s: %w", name, err)
		}
	}
	return cur.Err()
}

func migrateGTTPlaylistContacts(ctx context.Context, mDB *mongo.Database, opts GTTFullMigrationOptions, report *GTTFullMigrationReport, uidMap map[string]int64) error {
	cur, err := mDB.Collection("gtt_playlist_contact_need").Find(ctx, bson.M{})
	if err != nil {
		return fmt.Errorf("读取 MongoDB gtt_playlist_contact_need 失败: %w", err)
	}
	defer cur.Close(ctx)
	for cur.Next(ctx) {
		var doc struct {
			ID          primitive.ObjectID `bson:"_id"`
			UID         string             `bson:"uid"`
			PlayListID  string             `bson:"play_list_id"`
			NeedUserUID string             `bson:"need_user_uid"`
			CreateAt    time.Time          `bson:"create_at"`
		}
		if err := cur.Decode(&doc); err != nil {
			report.Warnings = append(report.Warnings, fmt.Sprintf("解码 gtt_playlist_contact_need 失败: %v", err))
			continue
		}
		report.Counts["contact_tickets"]++
		if opts.DryRun {
			continue
		}
		legacyID := doc.UID
		if legacyID == "" {
			legacyID = doc.ID.Hex()
		}
		var existCnt int64
		_ = db.DB.Model(&models.GTTPlaylistContactTicket{}).
			Where("app_id = ? AND legacy_record_id = ?", opts.AppID, legacyID).Count(&existCnt).Error
		if existCnt > 0 {
			continue
		}
		created := doc.CreateAt
		if created.IsZero() {
			created = time.Now()
		}
		if err := db.DB.Create(&models.GTTPlaylistContactTicket{
			AppID:          opts.AppID,
			UserID:         uidMap[strings.TrimSpace(doc.NeedUserUID)],
			LegacyUID:      strings.TrimSpace(doc.NeedUserUID),
			LegacyRecordID: legacyID,
			PlaylistID:     strings.TrimSpace(doc.PlayListID),
			Status:         "pending",
			CreatedAt:      created,
			UpdatedAt:      time.Now(),
		}).Error; err != nil {
			return fmt.Errorf("写入 gtt_playlist_contact_tickets 失败 legacy_id=%s: %w", legacyID, err)
		}
	}
	return cur.Err()
}

func migrateGTTFavorites(ctx context.Context, mDB *mongo.Database, opts GTTFullMigrationOptions, report *GTTFullMigrationReport, uidMap map[string]int64) error {
	cur, err := mDB.Collection("user_favorite").Find(ctx, bson.M{})
	if err != nil {
		return fmt.Errorf("读取 MongoDB user_favorite 失败: %w", err)
	}
	defer cur.Close(ctx)
	for cur.Next(ctx) {
		var doc struct {
			UserID   string    `bson:"user_id"`
			Type     string    `bson:"type"`
			TargetID string    `bson:"target_id"`
			CreateAt time.Time `bson:"create_at"`
		}
		if err := cur.Decode(&doc); err != nil {
			report.Warnings = append(report.Warnings, fmt.Sprintf("解码 user_favorite 失败: %v", err))
			continue
		}
		localUID := uidMap[strings.TrimSpace(doc.UserID)]
		favType := normalizeGTTFavoriteType(doc.Type)
		targetID := strings.TrimSpace(doc.TargetID)
		if localUID <= 0 || favType == "" || targetID == "" {
			if localUID <= 0 && strings.TrimSpace(doc.UserID) != "" {
				report.Counts["favorites_skipped_unmapped"]++
			}
			continue
		}
		report.Counts["favorites"]++
		if opts.DryRun {
			continue
		}
		created := doc.CreateAt
		if created.IsZero() {
			created = time.Now()
		}
		if err := db.DB.Clauses(clause.OnConflict{DoNothing: true}).Create(&models.GTTFavorite{
			AppID:     opts.AppID,
			UserID:    localUID,
			FavType:   favType,
			TargetID:  targetID,
			CreatedAt: created,
		}).Error; err != nil {
			return fmt.Errorf("写入 gtt_favorites 失败 user_id=%d target=%s: %w", localUID, targetID, err)
		}
	}
	return cur.Err()
}

func migrateGTTSubscriptions(ctx context.Context, mDB *mongo.Database, opts GTTFullMigrationOptions, report *GTTFullMigrationReport, uidMap map[string]int64) error {
	// 1. 迁移 gtt_subscription_config（保留 last_sent_time 并防止同手机号多老号互相覆盖启用态）
	curCfg, err := mDB.Collection("gtt_subscription_config").Find(ctx, bson.M{})
	if err != nil {
		return fmt.Errorf("读取 MongoDB gtt_subscription_config 失败: %w", err)
	}
	defer curCfg.Close(ctx)
	now := time.Now()
	for curCfg.Next(ctx) {
		var doc struct {
			UserUID      string                 `bson:"user_uid"`
			OpenID       string                 `bson:"open_id"`
			EventType    string                 `bson:"event_type"`
			TemplateID   string                 `bson:"template_id"`
			IsEnabled    bool                   `bson:"is_enabled"`
			CheckFlag    bool                   `bson:"check_flag"`
			Config       map[string]interface{} `bson:"config"`
			LastSentTime interface{}            `bson:"last_sent_time"`
		}
		if err := curCfg.Decode(&doc); err != nil {
			report.Warnings = append(report.Warnings, fmt.Sprintf("解码 gtt_subscription_config 失败: %v", err))
			continue
		}
		localUID := uidMap[strings.TrimSpace(doc.UserUID)]
		eventType := strings.TrimSpace(doc.EventType)
		if localUID <= 0 || eventType == "" {
			continue
		}
		report.Counts["sub_configs"]++
		if opts.DryRun {
			continue
		}
		safeCfg := normalizeBSONValue(doc.Config)
		cfgJSON := marshalJSONString(safeCfg, "{}")
		lastSentPtr := parseLegacySubscriptionLastSentTime(doc.LastSentTime)

		var existing models.GTTSubscriptionConfig
		findErr := db.DB.Where("app_id = ? AND user_id = ? AND event_type = ?", opts.AppID, localUID, eventType).First(&existing).Error
		if errors.Is(findErr, gorm.ErrRecordNotFound) {
			row := models.GTTSubscriptionConfig{
				AppID:      opts.AppID,
				UserID:     localUID,
				OpenID:     strings.TrimSpace(doc.OpenID),
				EventType:  eventType,
				TemplateID: strings.TrimSpace(doc.TemplateID),
				IsEnabled:  doc.IsEnabled,
				CheckFlag:  doc.CheckFlag,
				Config:     cfgJSON,
				LastSentAt: lastSentPtr,
				CreatedAt:  now,
				UpdatedAt:  now,
			}
			if err := db.DB.Create(&row).Error; err != nil {
				return fmt.Errorf("写入 gtt_subscription_configs 失败 user_id=%d event=%s: %w", localUID, eventType, err)
			}
		} else if findErr == nil {
			// 多号归并安全合并：启用标志取并集，通知时段保留非空配置，发送时间取较晚值
			if doc.IsEnabled {
				existing.IsEnabled = true
			}
			if doc.CheckFlag {
				existing.CheckFlag = true
			}
			if existing.OpenID == "" && strings.TrimSpace(doc.OpenID) != "" {
				existing.OpenID = strings.TrimSpace(doc.OpenID)
			}
			if existing.TemplateID == "" && strings.TrimSpace(doc.TemplateID) != "" {
				existing.TemplateID = strings.TrimSpace(doc.TemplateID)
			}
			if (existing.Config == "" || existing.Config == "{}") && cfgJSON != "{}" {
				existing.Config = cfgJSON
			}
			if lastSentPtr != nil && (existing.LastSentAt == nil || lastSentPtr.After(*existing.LastSentAt)) {
				existing.LastSentAt = lastSentPtr
			}
			existing.UpdatedAt = now
			if err := db.DB.Save(&existing).Error; err != nil {
				return fmt.Errorf("合并更新 gtt_subscription_configs 失败 user_id=%d event=%s: %w", localUID, eventType, err)
			}
		} else {
			return fmt.Errorf("查询 gtt_subscription_configs 失败 user_id=%d event=%s: %w", localUID, eventType, findErr)
		}
	}
	if err := curCfg.Err(); err != nil {
		return fmt.Errorf("遍历 MongoDB gtt_subscription_config 游标失败: %w", err)
	}

	// 2. 同 AppID 原地升级：迁移 gtt_subscription_auth 中所有 is_used == false 的剩余授权次数
	curAuth, err := mDB.Collection("gtt_subscription_auth").Find(ctx, bson.M{"is_used": false})
	if err != nil {
		return fmt.Errorf("读取 MongoDB gtt_subscription_auth 失败: %w", err)
	}
	defer curAuth.Close(ctx)
	for curAuth.Next(ctx) {
		var doc struct {
			ID         primitive.ObjectID `bson:"_id"`
			UID        string             `bson:"uid"`
			UserUID    string             `bson:"user_uid"`
			TemplateID string             `bson:"template_id"`
			AuthTime   int64              `bson:"auth_time"`
		}
		if err := curAuth.Decode(&doc); err != nil {
			report.Warnings = append(report.Warnings, fmt.Sprintf("解码 gtt_subscription_auth 失败: %v", err))
			continue
		}
		localUID := uidMap[strings.TrimSpace(doc.UserUID)]
		if localUID <= 0 || strings.TrimSpace(doc.TemplateID) == "" {
			continue
		}
		report.Counts["sub_auths_available"]++
		if opts.DryRun {
			continue
		}
		legacyID := doc.UID
		if legacyID == "" {
			legacyID = doc.ID.Hex()
		}
		var dup int64
		if err := db.DB.Model(&models.GTTSubscriptionAuth{}).
			Where("app_id = ? AND legacy_record_id = ?", opts.AppID, legacyID).Count(&dup).Error; err != nil {
			return fmt.Errorf("检查订阅授权去重失败 legacy_id=%s: %w", legacyID, err)
		}
		if dup > 0 {
			continue
		}
		authTime := doc.AuthTime
		if authTime <= 0 {
			authTime = now.Unix()
		}
		if err := db.DB.Create(&models.GTTSubscriptionAuth{
			AppID:          opts.AppID,
			UserID:         localUID,
			TemplateID:     strings.TrimSpace(doc.TemplateID),
			LegacyRecordID: legacyID,
			IsUsed:         false,
			AuthTime:       authTime,
			CreatedAt:      now,
		}).Error; err != nil {
			return fmt.Errorf("写入 gtt_subscription_auths 失败 legacy_id=%s: %w", legacyID, err)
		}
	}
	return curAuth.Err()
}

// mongoCustomPlaylistRankCondition 强类型对应 gtt_bk CustomPlaylistRankCondition，彻底杜绝 primitive.D 序列化畸形。
type mongoCustomPlaylistRankCondition struct {
	SortBy             string   `json:"sort_by" bson:"sort_by"`
	SortOrder          string   `json:"sort_order" bson:"sort_order"`
	MaxLimit           int      `json:"max_limit" bson:"max_limit"`
	MinPlayIncr        *int64   `json:"min_play_incr,omitempty" bson:"min_play_incr,omitempty"`
	MaxPlayIncr        *int64   `json:"max_play_incr,omitempty" bson:"max_play_incr,omitempty"`
	MinSubscribedIncr  *int64   `json:"min_subscribed_incr,omitempty" bson:"min_subscribed_incr,omitempty"`
	MaxSubscribedIncr  *int64   `json:"max_subscribed_incr,omitempty" bson:"max_subscribed_incr,omitempty"`
	MinShareIncr       *int64   `json:"min_share_incr,omitempty" bson:"min_share_incr,omitempty"`
	MaxShareIncr       *int64   `json:"max_share_incr,omitempty" bson:"max_share_incr,omitempty"`
	MinCommentIncr     *int64   `json:"min_comment_incr,omitempty" bson:"min_comment_incr,omitempty"`
	MaxCommentIncr     *int64   `json:"max_comment_incr,omitempty" bson:"max_comment_incr,omitempty"`
	MinPlayCount       *int64   `json:"min_play_count,omitempty" bson:"min_play_count,omitempty"`
	MaxPlayCount       *int64   `json:"max_play_count,omitempty" bson:"max_play_count,omitempty"`
	MinSubscribedCount *int64   `json:"min_subscribed_count,omitempty" bson:"min_subscribed_count,omitempty"`
	MaxSubscribedCount *int64   `json:"max_subscribed_count,omitempty" bson:"max_subscribed_count,omitempty"`
	CreatorType        string   `json:"creator_type" bson:"creator_type"`
	Tags               []string `json:"tags,omitempty" bson:"tags,omitempty"`
	TagsMatchMode      string   `json:"tags_match_mode,omitempty" bson:"tags_match_mode,omitempty"`
	NameKeyword        string   `json:"name_keyword,omitempty" bson:"name_keyword,omitempty"`
	ExcludeNameKeyword string   `json:"exclude_name_keyword,omitempty" bson:"exclude_name_keyword,omitempty"`
	CreatorKeyword     string   `json:"creator_keyword,omitempty" bson:"creator_keyword,omitempty"`
}

func migrateGTTCustomRanks(ctx context.Context, mDB *mongo.Database, opts GTTFullMigrationOptions, report *GTTFullMigrationReport, uidMap map[string]int64) error {
	cur, err := mDB.Collection("custom_playlist_rank").Find(ctx, bson.M{})
	if err != nil {
		return fmt.Errorf("读取 MongoDB custom_playlist_rank 失败: %w", err)
	}
	defer cur.Close(ctx)
	now := time.Now()
	for cur.Next(ctx) {
		var doc struct {
			RankID          string                           `bson:"rank_id"`
			UserUID         string                           `bson:"user_uid"`
			TelPhone        string                           `bson:"tel_phone"`
			Name            string                           `bson:"name"`
			Description     string                           `bson:"description"`
			Condition       mongoCustomPlaylistRankCondition `bson:"condition"`
			AllowDateSwitch bool                             `bson:"allow_date_switch"`
			Enabled         bool                             `bson:"enabled"`
			SortWeight      int                              `bson:"sort_weight"`
			StartTime       interface{}                      `bson:"start_time"`
			ExpireTime      interface{}                      `bson:"expire_time"`
			Remark          string                           `bson:"remark"`
		}
		if err := cur.Decode(&doc); err != nil {
			report.Warnings = append(report.Warnings, fmt.Sprintf("解码 custom_playlist_rank 失败: %v", err))
			continue
		}
		localUID := uidMap[strings.TrimSpace(doc.UserUID)]
		rankID := strings.TrimSpace(doc.RankID)
		if localUID <= 0 || rankID == "" {
			if localUID <= 0 && rankID != "" {
				report.Warnings = append(report.Warnings, fmt.Sprintf("定制榜迁移未找到映射用户: rank_id=%s user_uid=%s", rankID, doc.UserUID))
			}
			continue
		}
		report.Counts["custom_ranks"]++
		if opts.DryRun {
			continue
		}
		sPtr := parseLegacySubscriptionLastSentTime(doc.StartTime)
		ePtr := parseLegacySubscriptionLastSentTime(doc.ExpireTime)
		condBytes, err := json.Marshal(doc.Condition)
		if err != nil {
			return fmt.Errorf("序列化定制榜条件失败 rank_id=%s: %w", rankID, err)
		}
		row := models.GTTCustomPlaylistRank{
			AppID:           opts.AppID,
			RankID:          rankID,
			UserID:          localUID,
			LegacyUID:       strings.TrimSpace(doc.UserUID),
			PhoneNumber:     strings.TrimSpace(doc.TelPhone),
			Name:            strings.TrimSpace(doc.Name),
			Description:     strings.TrimSpace(doc.Description),
			Condition:       string(condBytes),
			AllowDateSwitch: doc.AllowDateSwitch,
			Enabled:         doc.Enabled,
			SortWeight:      doc.SortWeight,
			StartTime:       sPtr,
			ExpireTime:      ePtr,
			Remark:          strings.TrimSpace(doc.Remark),
			CreatedAt:       now,
			UpdatedAt:       now,
		}
		if err := db.DB.Clauses(clause.OnConflict{
			Columns:   []clause.Column{{Name: "app_id"}, {Name: "rank_id"}},
			DoUpdates: clause.AssignmentColumns([]string{"user_id", "name", "description", "condition", "allow_date_switch", "enabled", "sort_weight", "start_time", "expire_time", "remark", "updated_at"}),
		}).Create(&row).Error; err != nil {
			return fmt.Errorf("写入 gtt_custom_playlist_ranks 失败 rank_id=%s: %w", rankID, err)
		}
	}
	return cur.Err()
}

// migrateGTTQuotas 按 {user_uid, ability} 聚合 single_use_quota 中 is_used == false 剩余次数，幂等写入配额账本。
func migrateGTTQuotas(ctx context.Context, mDB *mongo.Database, opts GTTFullMigrationOptions, report *GTTFullMigrationReport, uidMap map[string]int64) error {
	pipeline := mongo.Pipeline{
		{{Key: "$match", Value: bson.M{"is_used": false}}},
		{{Key: "$group", Value: bson.M{
			"_id": bson.M{
				"user_uid": "$user_uid",
				"ability":  "$ability",
			},
			"count": bson.M{"$sum": 1},
		}}},
	}
	cur, err := mDB.Collection("single_use_quota").Aggregate(ctx, pipeline)
	if err != nil {
		return fmt.Errorf("聚合 MongoDB single_use_quota 失败: %w", err)
	}
	defer cur.Close(ctx)

	quotaSvc := NewGTTQuotaService()
	for cur.Next(ctx) {
		var row struct {
			ID struct {
				UserUID string `bson:"user_uid"`
				Ability string `bson:"ability"`
			} `bson:"_id"`
			Count int64 `bson:"count"`
		}
		if err := cur.Decode(&row); err != nil {
			return fmt.Errorf("解码 MongoDB single_use_quota 聚合结果失败: %w", err)
		}
		if row.Count <= 0 {
			continue
		}
		uid := strings.TrimSpace(row.ID.UserUID)
		ability := strings.TrimSpace(row.ID.Ability)
		localUID := uidMap[uid]
		if localUID <= 0 {
			report.Counts["quota_orphan_units"] += row.Count
			report.Warnings = append(report.Warnings, fmt.Sprintf("配额迁移未找到映射用户: user_uid=%s ability=%s count=%d", uid, ability, row.Count))
			continue
		}
		report.Counts["quota_units_total"] += row.Count
		if opts.DryRun {
			continue
		}
		// 以原 user_uid + ability 作为唯一幂等键：同手机号合并多老号时会自动把余额累加到合并后的 localUID，且重跑脚本绝不重复加额！
		idemKey := fmt.Sprintf("migrate:%s:%s", uid, ability)
		if _, _, err := quotaSvc.GrantQuota(opts.AppID, localUID, ability, row.Count, "migrate", uid, idemKey, "migration", "存量 single_use_quota 一次性迁移"); err != nil {
			return fmt.Errorf("写入配额账本失败 user_uid=%s ability=%s: %w", uid, ability, err)
		}
	}
	return cur.Err()
}

// decideMigratedShieldTargetMerge 决定同手机号多老号合并同一歌手盾目标时的更新策略：
// - overwriteCookie: 仅当当前老号自身权限有效（docShieldActive），或库内已有记录尚未启用时才允许覆盖 Cookie，
//   彻底避免先迁入的有效老号新 Cookie 被后遍历到的过期老号旧 Cookie 覆写。
// - nextEnabled: 最终启用态取并集（只升不降），保证合并后权威有效权限不会降级停用。
func decideMigratedShieldTargetMerge(existingEnabled, docShieldActive, finalEnabled bool) (overwriteCookie bool, nextEnabled bool) {
	nextEnabled = existingEnabled || finalEnabled
	overwriteCookie = docShieldActive || !existingEnabled
	return overwriteCookie, nextEnabled
}

func migrateGTTArtistShield(ctx context.Context, mDB *mongo.Database, opts GTTFullMigrationOptions, report *GTTFullMigrationReport, uidMap map[string]int64) error {
	filter := bson.M{
		"access_list.name": models.GTTAccessArtistShield,
	}
	cur, err := mDB.Collection("gtt_user").Find(ctx, filter)
	if err != nil {
		return fmt.Errorf("读取 MongoDB 歌手盾配置失败: %w", err)
	}
	defer cur.Close(ctx)

	syncedUsers := make(map[int64]bool)
	now := time.Now()
	for cur.Next(ctx) {
		var doc mongoGTTUserDoc
		if err := cur.Decode(&doc); err != nil {
			report.Warnings = append(report.Warnings, fmt.Sprintf("解码 gtt_user（歌手盾）失败: %v", err))
			continue
		}
		localUID := uidMap[strings.TrimSpace(doc.UID)]
		if localUID <= 0 {
			continue
		}
		// 结合合并后 PG 权威权限快照判定最终歌手盾有效态，避免同手机号“过期老号带歌手1 + 有效老号带歌手2”合并后误停用歌手1
		mergedShieldActive := false
		if !opts.DryRun && db.DB != nil {
			if snap, snapErr := GetGTTUserEntitlementSnapshot(opts.AppID, localUID); snapErr == nil && snap != nil {
				mergedShieldActive = snap.ActiveAccess[models.GTTAccessArtistShield]
			}
		}
		for _, acc := range doc.AccessList {
			if strings.TrimSpace(acc.Name) != models.GTTAccessArtistShield {
				continue
			}
			// 区分“当前文档自身有效态（决定 Cookie 可信度）”与“合并后最终启用态（决定目标是否开启采集）”
			docShieldActive := !acc.ExpireTime.IsZero() && !now.After(acc.ExpireTime) && (acc.StartTime.IsZero() || !now.Before(acc.StartTime))
			finalEnabled := mergedShieldActive || docShieldActive
			for _, sc := range acc.ShieldConfig {
				aid := strings.TrimSpace(sc.ArtistID)
				cookie := strings.TrimSpace(sc.Cookie)
				if aid == "" || cookie == "" {
					continue
				}
				report.Counts["shield_targets"]++
				if finalEnabled {
					report.Counts["shield_targets_active"]++
				}
				if opts.DryRun {
					continue
				}
				cipherCookie, encErr := EncryptGTTCookie(cookie)
				if encErr != nil {
					return fmt.Errorf("加密歌手盾 Cookie 失败（请确认已配置 GTT_COOKIE_ENC_KEY）: %w", encErr)
				}
				var existing models.GTTArtistShieldTarget
				findErr := db.DB.Where("app_id = ? AND user_id = ? AND artist_id = ?", opts.AppID, localUID, aid).First(&existing).Error
				if errors.Is(findErr, gorm.ErrRecordNotFound) {
					row := models.GTTArtistShieldTarget{
						AppID:            opts.AppID,
						UserID:           localUID,
						ArtistID:         aid,
						ArtistName:       strings.TrimSpace(sc.ArtistName),
						CookieCiphertext: cipherCookie,
						CookieStatus:     "active",
						Enabled:          finalEnabled,
						CreatedAt:        now,
						UpdatedAt:        now,
					}
					if err := db.DB.Create(&row).Error; err != nil {
						return fmt.Errorf("写入 gtt_artist_shield_targets 失败 user_id=%d artist_id=%s: %w", localUID, aid, err)
					}
				} else if findErr != nil {
					return fmt.Errorf("查询 gtt_artist_shield_targets 失败 user_id=%d artist_id=%s: %w", localUID, aid, findErr)
				} else {
					overwriteCookie, nextEnabled := decideMigratedShieldTargetMerge(existing.Enabled, docShieldActive, finalEnabled)
					updates := map[string]interface{}{}
					if overwriteCookie {
						updates["artist_name"] = strings.TrimSpace(sc.ArtistName)
						updates["cookie_ciphertext"] = cipherCookie
						updates["cookie_status"] = "active"
					}
					if nextEnabled != existing.Enabled {
						updates["enabled"] = nextEnabled
					}
					if len(updates) > 0 {
						updates["updated_at"] = now
						if err := db.DB.Model(&existing).Updates(updates).Error; err != nil {
							return fmt.Errorf("更新 gtt_artist_shield_targets 失败 user_id=%d artist_id=%s: %w", localUID, aid, err)
						}
					}
				}
				if finalEnabled {
					syncedUsers[localUID] = true
				}
			}
		}
	}
	if opts.SyncArtistShield && !opts.DryRun {
		for localUID := range syncedUsers {
			if err := SyncUserArtistShieldTargetsToGTT(ctx, opts.AppID, localUID); err != nil {
				report.Warnings = append(report.Warnings, fmt.Sprintf("同步歌手盾目标至 gtt_bk 失败 user_id=%d: %v", localUID, err))
			} else {
				report.Counts["shield_users_synced"]++
			}
		}
	}
	return cur.Err()
}

// verifyGTTQuotaZeroDiff 对比 MongoDB single_use_quota(is_used=false) 与 PostgreSQL gtt_quota_accounts.balance 总余额，要求差额严格为 0。
func verifyGTTQuotaZeroDiff(ctx context.Context, mDB *mongo.Database, appID string, report *GTTFullMigrationReport) error {
	pipeline := mongo.Pipeline{
		{{Key: "$match", Value: bson.M{"is_used": false}}},
		{{Key: "$group", Value: bson.M{
			"_id":   "$ability",
			"total": bson.M{"$sum": 1},
		}}},
	}
	cur, err := mDB.Collection("single_use_quota").Aggregate(ctx, pipeline)
	if err != nil {
		return fmt.Errorf("对账聚合 MongoDB single_use_quota 失败: %w", err)
	}
	defer cur.Close(ctx)

	mongoTotals := map[string]int64{}
	for cur.Next(ctx) {
		var row struct {
			Ability string `bson:"_id"`
			Total   int64  `bson:"total"`
		}
		if err := cur.Decode(&row); err != nil {
			return fmt.Errorf("对账解码 MongoDB single_use_quota 聚合结果失败: %w", err)
		}
		if strings.TrimSpace(row.Ability) != "" {
			mongoTotals[strings.TrimSpace(row.Ability)] = row.Total
		}
	}
	if err := cur.Err(); err != nil {
		return fmt.Errorf("对账遍历 MongoDB single_use_quota 游标失败: %w", err)
	}

	type pgSumRow struct {
		Ability string `gorm:"column:ability"`
		Total   int64  `gorm:"column:total"`
	}
	var pgRows []pgSumRow
	if err := db.DB.Model(&models.GTTQuotaAccount{}).
		Select("ability, COALESCE(SUM(balance), 0) AS total").
		Where("app_id = ?", appID).
		Group("ability").
		Scan(&pgRows).Error; err != nil {
		return fmt.Errorf("对账查询 PostgreSQL gtt_quota_accounts 失败: %w", err)
	}
	pgTotals := map[string]int64{}
	for _, r := range pgRows {
		pgTotals[strings.TrimSpace(r.Ability)] = r.Total
	}

	abilities := map[string]struct{}{}
	for k := range mongoTotals {
		abilities[k] = struct{}{}
	}
	for k := range pgTotals {
		abilities[k] = struct{}{}
	}

	for ab := range abilities {
		mVal := mongoTotals[ab]
		pVal := pgTotals[ab]
		diff := pVal - mVal
		report.QuotaReconcile = append(report.QuotaReconcile, GTTQuotaReconcileItem{
			Ability:          ab,
			MongoUnusedTotal: mVal,
			PGBalanceTotal:   pVal,
			Diff:             diff,
		})
		if diff != 0 {
			report.ReconciliationOK = false
			report.Warnings = append(report.Warnings, fmt.Sprintf("配额零差额对账失败 ability=%s: mongo=%d pg=%d diff=%d", ab, mVal, pVal, diff))
		}
	}
	return nil
}
