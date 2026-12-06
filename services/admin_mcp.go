// Package services admin_mcp.go
package services

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"hot_keyword/db"
	"hot_keyword/models"
	"net/url"
	"strings"
	"time"

	"gorm.io/gorm"
)

// AdminMCPOperations 是 MCP 可代理的管理后台业务操作白名单。
// 管理员用户和 MCP Token 永远不在此列表中。
var AdminMCPOperations = []string{
	"app.get", "app.save", "capability.get", "capability.save", "webview.get", "webview.save",
	"upstream.get", "upstream.save", "theme_tokens.get", "theme_tokens.save", "response_interceptors.get", "response_interceptors.save",
	"upstream_user.list", "upstream_user.import", "gtt.bootstrap_tenant",
	"gtt.user.search", "gtt.user.profile", "gtt.entitlements.get", "gtt.vip.save", "gtt.access.save",
	"gtt.quota.list", "gtt.quota.grant", "gtt.quota.ledgers", "gtt.subscription.save",
	"gtt.shield.list", "gtt.shield.save", "gtt.shield.delete", "gtt.shield.sync", "gtt.shield.summary",
	"gtt.custom_rank.list", "gtt.custom_rank.save", "gtt.custom_rank.delete", "gtt.custom_rank.warm",
	"gtt.kf.get", "gtt.kf.save", "gtt.promotion.list", "gtt.promotion.save",
	"gtt.ticket.list", "gtt.ticket.update", "gtt.ops.execute",
	"product.list", "product.save", "category.list", "category.save", "category.archive",
	"membership.list", "membership.save", "membership.archive", "article.list", "article.save", "article.archive",
	"comment.list", "comment.moderate", "operation.list", "config.get", "config.save", "drama.list", "drama.save", "ai_breakthrough.seed",
}

var adminMCPReadOperations = map[string]bool{
	"app.get": true, "capability.get": true, "webview.get": true, "upstream.get": true,
	"theme_tokens.get": true, "response_interceptors.get": true, "upstream_user.list": true,
	"gtt.user.search": true, "gtt.user.profile": true, "gtt.entitlements.get": true,
	"gtt.quota.list": true, "gtt.quota.ledgers": true, "gtt.shield.list": true, "gtt.shield.summary": true,
	"gtt.custom_rank.list": true, "gtt.kf.get": true, "gtt.promotion.list": true, "gtt.ticket.list": true,
	"product.list": true, "category.list": true, "membership.list": true, "article.list": true, "comment.list": true,
	"operation.list": true, "config.get": true, "drama.list": true,
}

// ExecuteAdminMCPOperation 通过统一服务层代理管理后台操作，不接受任意 SQL、URL 或脚本。
func ExecuteAdminMCPOperation(actor, appID, operation string, payload map[string]interface{}) (interface{}, error) {
	return ExecuteAdminMCPOperationWithTenant(actor, "", appID, operation, payload)
}

// ExecuteAdminMCPOperationWithTenant 在单租户凭证上下文中代理管理后台操作，阻止单租户凭证修改全局表。
func ExecuteAdminMCPOperationWithTenant(actor, tenantID, appID, operation string, payload map[string]interface{}) (interface{}, error) {
	if strings.TrimSpace(actor) == "" || strings.TrimSpace(appID) == "" {
		return nil, errors.New("操作人和 app_id 不能为空")
	}
	if strings.HasPrefix(operation, "admin.") || strings.HasPrefix(operation, "admin_user.") || strings.HasPrefix(operation, "mcp_token.") {
		return nil, errors.New("MCP 禁止管理员账号和 MCP Token 管理操作")
	}
	if strings.TrimSpace(tenantID) != "" && (strings.HasPrefix(operation, "config.") || strings.HasPrefix(operation, "drama.")) {
		return nil, fmt.Errorf("多租户越权拦截: 单租户凭证禁止访问全局表操作 %s", operation)
	}
	if db.DB == nil {
		return nil, errors.New("数据库未初始化")
	}
	if !containsString(AdminMCPOperations, operation) {
		return nil, fmt.Errorf("MCP 未登记管理操作: %s", operation)
	}
	if payload == nil {
		payload = map[string]interface{}{}
	}
	if !adminMCPReadOperations[operation] && payload["confirmed"] != true {
		return nil, errors.New("管理写操作必须传入 confirmed=true 二次确认")
	}
	var app models.MiniApp
	if err := db.DB.Where("app_id = ?", appID).First(&app).Error; err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	} else if errors.Is(err, gorm.ErrRecordNotFound) && operation != "app.save" && operation != "gtt.bootstrap_tenant" {
		return nil, errors.New("小程序不存在")
	}
	switch operation {
	case "app.get":
		return safeMiniApp(&app), nil
	case "app.save":
		var input models.MiniApp
		if err := decodePayload(payload, &input); err != nil {
			return nil, err
		}
		input.AppID = appID
		// 强制剥离敏感密钥字段，禁止通过 MCP 覆写小程序密钥与微信支付密钥。
		input.AppSecret = ""
		input.PaymentMchID = ""
		input.PaymentMchSerialNo = ""
		input.PaymentAPIv3Key = ""
		input.PaymentPrivateKey = ""
		if strings.TrimSpace(input.CosCdnUrl) != "" {
			trimmedCDN := strings.TrimRight(strings.TrimSpace(input.CosCdnUrl), "/")
			cdnURL, err := url.Parse(trimmedCDN)
			if err != nil || cdnURL.Scheme != "https" || cdnURL.Host == "" || cdnURL.RawQuery != "" || cdnURL.Fragment != "" {
				return nil, errors.New("图片 CDN 必须是无查询参数的 HTTPS 根地址")
			}
			input.CosCdnUrl = trimmedCDN
		}
		if err := NewSDUIService().SaveApp(&input); err != nil {
			return nil, err
		}
		var saved models.MiniApp
		if err := db.DB.Where("app_id = ?", appID).First(&saved).Error; err != nil {
			return nil, err
		}
		return safeMiniApp(&saved), nil
	case "capability.get":
		return ListAppCapabilities(appID)
	case "capability.save":
		capability := textPayload(payload, "capability")
		var entry models.CapabilityMatrixEntry
		if err := decodePayload(payload["config"], &entry); err != nil {
			return nil, err
		}
		if err := ConfigureAppCapability(appID, capability, entry, actor); err != nil {
			return nil, err
		}
		return entry, nil
	case "webview.get":
		return ListWebViews(appID)
	case "webview.save":
		var entries []WebViewEntry
		if err := decodePayload(payload["entries"], &entries); err != nil {
			return nil, err
		}
		if err := SaveWebViews(appID, entries); err != nil {
			return nil, err
		}
		return entries, nil
	case "upstream.get":
		return ListUpstreamsMasked(appID)
	case "upstream.save":
		rawUpstreams := payload["upstreams"]
		if rawUpstreams == nil {
			rawUpstreams = payload["configs"]
		}
		var configs map[string]APIUpstreamConfig
		if err := decodePayload(rawUpstreams, &configs); err != nil {
			return nil, err
		}
		if err := SaveUpstreams(appID, configs, actor); err != nil {
			return nil, err
		}
		return ListUpstreamsMasked(appID)
	case "theme_tokens.get":
		return GetTenantThemeTokens(appID)
	case "theme_tokens.save":
		rawTokens := payload["theme_tokens"]
		if rawTokens == nil {
			rawTokens = payload["tokens"]
		}
		var tokens map[string]string
		if err := decodePayload(rawTokens, &tokens); err != nil {
			return nil, err
		}
		if err := SaveTenantThemeTokens(appID, tokens); err != nil {
			return nil, err
		}
		return tokens, nil
	case "response_interceptors.get":
		return GetTenantResponseInterceptors(appID)
	case "response_interceptors.save":
		rawInterceptors := payload["response_interceptors"]
		if rawInterceptors == nil {
			rawInterceptors = payload["interceptors"]
		}
		var interceptors []models.ResponseInterceptor
		if err := decodePayload(rawInterceptors, &interceptors); err != nil {
			return nil, err
		}
		if err := SaveTenantResponseInterceptors(appID, interceptors); err != nil {
			return nil, err
		}
		return interceptors, nil
	case "upstream_user.list":
		upstream, _ := payload["upstream"].(string)
		limit := 50
		if rawLimit, ok := payload["limit"].(float64); ok && rawLimit > 0 {
			limit = int(rawLimit)
		}
		return ListUpstreamUserLinks(appID, upstream, limit)
	case "upstream_user.import":
		upstream, _ := payload["upstream"].(string)
		rawUsers := payload["users"]
		if rawUsers == nil {
			rawUsers = payload["records"]
		}
		var records []GTTLegacyUserRecord
		if err := decodePayload(rawUsers, &records); err != nil {
			return nil, err
		}
		return ImportGTTLegacyUsers(appID, upstream, records)
	case "gtt.bootstrap_tenant":
		gttBaseURL := textPayload(payload, "gtt_base_url")
		overwrite, _ := payload["overwrite"].(bool)
		return BootstrapGTTTenant(actor, appID, gttBaseURL, overwrite)
	case "gtt.user.search":
		limit := 30
		if v, ok := numericID(payload["limit"]); ok && v > 0 {
			limit = int(v)
		}
		return SearchGTTAdminUsers(appID, textPayload(payload, "keyword"), limit)
	case "gtt.user.profile":
		uid, _ := numericID(payload["user_id"])
		resolvedUID, err := ResolveGTTAdminUserID(appID, uid, textPayload(payload, "phone_number"), textPayload(payload, "open_id"))
		if err != nil {
			return nil, err
		}
		return GetGTTAdminUserProfile(appID, resolvedUID)
	case "gtt.entitlements.get":
		uid, _ := numericID(payload["user_id"])
		resolvedUID, err := ResolveGTTAdminUserID(appID, uid, textPayload(payload, "phone_number"), textPayload(payload, "open_id"))
		if err != nil {
			return nil, err
		}
		return GetGTTUserEntitlementSnapshot(appID, resolvedUID)
	case "gtt.vip.save":
		var in GTTAdminVIPSaveInput
		if err := decodePayload(payload, &in); err != nil {
			return nil, err
		}
		in.AppID = appID
		return SaveGTTAdminVIP(in, "mcp:"+actor)
	case "gtt.access.save":
		var in GTTAdminAccessSaveInput
		if err := decodePayload(payload, &in); err != nil {
			return nil, err
		}
		in.AppID = appID
		return SaveGTTAdminAccess(in, "mcp:"+actor)
	case "gtt.quota.list":
		q := db.DB.Model(&models.GTTQuotaAccount{}).Where("app_id = ?", appID)
		if filterUID, hasFilter, err := resolveOptionalMCPFilterUserID(appID, payload); err != nil {
			return nil, err
		} else if hasFilter {
			q = q.Where("user_id = ?", filterUID)
		}
		if ab := textPayload(payload, "ability"); ab != "" {
			q = q.Where("ability = ?", ab)
		}
		var rows []models.GTTQuotaAccount
		err := q.Order("updated_at DESC").Limit(100).Find(&rows).Error
		return rows, err
	case "gtt.quota.grant":
		uid, _ := numericID(payload["user_id"])
		resolvedUID, err := ResolveGTTAdminUserID(appID, uid, textPayload(payload, "phone_number"), textPayload(payload, "open_id"))
		if err != nil {
			return nil, err
		}
		ability := textPayload(payload, "ability")
		if !models.IsValidGTTQuotaAbility(ability) {
			return nil, errors.New("无效的能力类型 ability，仅支持 song_trace_report / playlist_export")
		}
		delta, ok := numericID(payload["delta"])
		if !ok || delta <= 0 {
			return nil, errors.New("delta 必须为大于 0 的整数")
		}
		balanceAfter, applied, err := NewGTTQuotaService().GrantQuota(
			appID, resolvedUID, ability, delta, "grant", "", textPayload(payload, "idempotency_key"), "mcp:"+actor, textPayload(payload, "remark"),
		)
		if err != nil {
			return nil, err
		}
		return map[string]interface{}{"user_id": resolvedUID, "ability": ability, "balance": balanceAfter, "applied": applied}, nil
	case "gtt.quota.ledgers":
		q := db.DB.Model(&models.GTTQuotaLedger{}).Where("app_id = ?", appID)
		if filterUID, hasFilter, err := resolveOptionalMCPFilterUserID(appID, payload); err != nil {
			return nil, err
		} else if hasFilter {
			q = q.Where("user_id = ?", filterUID)
		}
		if ab := textPayload(payload, "ability"); ab != "" {
			q = q.Where("ability = ?", ab)
		}
		limit := 100
		if v, ok := numericID(payload["limit"]); ok && v > 0 && v <= 200 {
			limit = int(v)
		}
		var rows []models.GTTQuotaLedger
		err := q.Order("id DESC").Limit(limit).Find(&rows).Error
		return rows, err
	case "gtt.subscription.save":
		uid, _ := numericID(payload["user_id"])
		resolvedUID, err := ResolveGTTAdminUserID(appID, uid, textPayload(payload, "phone_number"), textPayload(payload, "open_id"))
		if err != nil {
			return nil, err
		}
		isEnabled, _ := payload["is_enabled"].(bool)
		checkFlag, _ := payload["check_flag"].(bool)
		cfgMap, _ := payload["config"].(map[string]interface{})
		return UpdateGTTAdminUserSubscription(appID, resolvedUID, textPayload(payload, "event_type"), isEnabled, checkFlag, cfgMap)
	case "gtt.shield.list":
		q := db.DB.Model(&models.GTTArtistShieldTarget{}).Where("app_id = ?", appID)
		if filterUID, hasFilter, err := resolveOptionalMCPFilterUserID(appID, payload); err != nil {
			return nil, err
		} else if hasFilter {
			q = q.Where("user_id = ?", filterUID)
		}
		var rows []models.GTTArtistShieldTarget
		err := q.Order("id DESC").Limit(200).Find(&rows).Error
		return rows, err
	case "gtt.shield.save":
		uid, _ := numericID(payload["user_id"])
		resolvedUID, err := ResolveGTTAdminUserID(appID, uid, textPayload(payload, "phone_number"), textPayload(payload, "open_id"))
		if err != nil {
			return nil, err
		}
		enabled := true
		if rawEn, exists := payload["enabled"]; exists {
			if b, ok := rawEn.(bool); ok {
				enabled = b
			}
		}
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		return UpsertGTTArtistShieldTarget(ctx, appID, resolvedUID, textPayload(payload, "artist_id"), textPayload(payload, "artist_name"), textPayload(payload, "cookie"), enabled)
	case "gtt.shield.delete":
		targetID, ok := numericID(payload["id"])
		if !ok || targetID <= 0 {
			return nil, errors.New("歌手盾目标 id 无效")
		}
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		synced, err := DeleteGTTAdminArtistShieldTarget(ctx, appID, targetID)
		if err != nil {
			return nil, err
		}
		return map[string]interface{}{"deleted": true, "synced": synced, "id": targetID}, nil
	case "gtt.shield.sync":
		if IsGTTCutoverForceOff() {
			return nil, errors.New("当前处于 GTT_CUTOVER_FORCE_OFF 全局紧急回切态，禁止向 gtt_bk 写入歌手盾目标")
		}
		uid, _ := numericID(payload["user_id"])
		resolvedUID, err := ResolveGTTAdminUserID(appID, uid, textPayload(payload, "phone_number"), textPayload(payload, "open_id"))
		if err != nil {
			return nil, err
		}
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		if err := SyncUserArtistShieldTargetsToGTT(ctx, appID, resolvedUID); err != nil {
			return nil, err
		}
		return map[string]interface{}{"synced": true, "user_id": resolvedUID}, nil
	case "gtt.shield.summary":
		uid, _ := numericID(payload["user_id"])
		resolvedUID, err := ResolveGTTAdminUserID(appID, uid, textPayload(payload, "phone_number"), textPayload(payload, "open_id"))
		if err != nil {
			return nil, err
		}
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		return FetchGTTAdminArtistShieldSummary(ctx, appID, resolvedUID, textPayload(payload, "window_time"))
	case "gtt.custom_rank.list":
		q := db.DB.Model(&models.GTTCustomPlaylistRank{}).Where("app_id = ?", appID)
		if filterUID, hasFilter, err := resolveOptionalMCPFilterUserID(appID, payload); err != nil {
			return nil, err
		} else if hasFilter {
			q = q.Where("user_id = ?", filterUID)
		}
		var rows []models.GTTCustomPlaylistRank
		err := q.Order("sort_weight ASC, id DESC").Limit(200).Find(&rows).Error
		return rows, err
	case "gtt.custom_rank.save":
		var in GTTAdminCustomRankSaveInput
		if err := decodePayload(payload, &in); err != nil {
			return nil, err
		}
		in.AppID = appID
		return SaveGTTAdminCustomRank(in)
	case "gtt.custom_rank.delete":
		if err := DeleteGTTAdminCustomRank(appID, textPayload(payload, "rank_id")); err != nil {
			return nil, err
		}
		return map[string]interface{}{"deleted": true, "rank_id": textPayload(payload, "rank_id")}, nil
	case "gtt.custom_rank.warm":
		ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
		defer cancel()
		warmed, err := WarmGTTActiveCustomRanksWithOptions(ctx, appID, false)
		if err != nil {
			return nil, err
		}
		return map[string]interface{}{"warmed_conditions": warmed}, nil
	case "gtt.kf.get":
		return GetGTTKFInfoLocal(appID)
	case "gtt.kf.save":
		hour := 10
		if h, ok := numericID(payload["ranking_update_hour"]); ok {
			hour = int(h)
		}
		return SaveGTTKFConfigLocal(appID, textPayload(payload, "wx"), textPayload(payload, "img"), textPayload(payload, "ranking_update_time_text"), hour, "mcp:"+actor)
	case "gtt.promotion.list":
		var rows []models.GTTPromotionConfig
		err := db.DB.Where("app_id = ?", appID).Order("is_default DESC, id DESC").Find(&rows).Error
		return rows, err
	case "gtt.promotion.save":
		tabs, _ := payload["tabs"].([]interface{})
		isDefault, _ := payload["is_default"].(bool)
		isActive, _ := payload["is_active"].(bool)
		return SaveGTTAdminPromotionConfig(appID, textPayload(payload, "config_name"), textPayload(payload, "description"), tabs, isDefault, isActive, "mcp:"+actor)
	case "gtt.ticket.list":
		q := db.DB.Model(&models.GTTPlaylistContactTicket{}).Where("app_id = ?", appID)
		if st := textPayload(payload, "status"); st != "" {
			q = q.Where("status = ?", st)
		}
		var rows []models.GTTPlaylistContactTicket
		err := q.Order("id DESC").Limit(100).Find(&rows).Error
		return rows, err
	case "gtt.ticket.update":
		id, ok := numericID(payload["id"])
		if !ok || id <= 0 {
			return nil, errors.New("工单 id 无效")
		}
		if err := UpdateGTTAdminContactTicketStatus(appID, id, textPayload(payload, "status"), textPayload(payload, "remark")); err != nil {
			return nil, err
		}
		return map[string]interface{}{"updated": true, "id": id}, nil
	case "gtt.ops.execute":
		action := textPayload(payload, "action")
		ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
		defer cancel()
		return TriggerGTTInternalOpsAction(ctx, appID, action, payload)
	case "product.list":
		var rows []models.Product
		err := db.DB.Where("app_id = ?", appID).Order("id asc").Find(&rows).Error
		return rows, err
	case "product.save":
		var row models.Product
		if err := decodePayload(payload, &row); err != nil {
			return nil, err
		}
		row.ID = 0
		row.AppID = appID
		if row.SKU == "" || row.Name == "" || row.PriceFen <= 0 {
			return nil, errors.New("商品 SKU、名称和金额必须有效")
		}
		row.Status = normalizeStatus(row.Status)
		if err := db.DB.Where("app_id = ? AND sku = ?", appID, row.SKU).Assign(map[string]interface{}{"name": row.Name, "description": row.Description, "price_fen": row.PriceFen, "status": row.Status, "updated_at": time.Now()}).FirstOrCreate(&row).Error; err != nil {
			return nil, err
		}
		return row, nil
	case "category.list":
		var rows []models.ArticleCategory
		err := db.DB.Where("app_id = ?", appID).Order("sort asc,id asc").Find(&rows).Error
		return rows, err
	case "category.save":
		var row models.ArticleCategory
		if err := decodePayload(payload, &row); err != nil {
			return nil, err
		}
		row.ID = 0
		row.AppID = appID
		if row.Slug == "" || row.Name == "" {
			return nil, errors.New("栏目标识和名称必须有效")
		}
		if err := db.DB.Where("app_id = ? AND slug = ?", appID, row.Slug).Assign(map[string]interface{}{"name": row.Name, "summary": row.Summary, "sort": row.Sort, "status": normalizeStatus(row.Status), "updated_at": time.Now()}).FirstOrCreate(&row).Error; err != nil {
			return nil, err
		}
		return row, nil
	case "category.archive":
		return archiveRow(appID, payload, &models.ArticleCategory{}, "栏目")
	case "membership.list":
		var rows []models.MembershipLevel
		err := db.DB.Where("app_id = ?", appID).Order("level asc").Find(&rows).Error
		return rows, err
	case "membership.save":
		var row models.MembershipLevel
		if err := decodePayload(payload, &row); err != nil {
			return nil, err
		}
		row.AppID = appID
		if err := NewMembershipService().SavePlan(&row); err != nil {
			return nil, err
		}
		return row, nil
	case "membership.archive":
		return archiveRow(appID, payload, &models.MembershipLevel{}, "会员等级")
	case "article.list":
		var rows []models.Article
		err := db.DB.Where("app_id = ?", appID).Order("id desc").Find(&rows).Error
		return rows, err
	case "article.save":
		var row models.Article
		if err := decodePayload(payload, &row); err != nil {
			return nil, err
		}
		row.AppID = appID
		if err := NewArticleService().SaveArticle(&row); err != nil {
			return nil, err
		}
		return row, nil
	case "article.archive":
		return archiveRow(appID, payload, &models.Article{}, "文章")
	case "comment.list":
		var rows []models.ArticleComment
		err := db.DB.Where("app_id = ?", appID).Order("id desc").Find(&rows).Error
		return rows, err
	case "comment.moderate":
		id, ok := numericID(payload["id"])
		if !ok || id <= 0 {
			return nil, errors.New("评论 id 无效")
		}
		if err := NewCommentService().Moderate(appID, id, textPayload(payload, "status"), textPayload(payload, "reason")); err != nil {
			return nil, err
		}
		return map[string]interface{}{"status": "updated", "id": id}, nil
	case "operation.list":
		var rows []models.PlatformOperation
		err := db.DB.Where("app_id = ?", appID).Order("updated_at desc").Limit(100).Find(&rows).Error
		return rows, err
	case "config.get":
		return getAdminConfig()
	case "config.save":
		return saveAdminConfig(payload)
	case "ai_breakthrough.seed":
		if err := NewMembershipService().SeedDefaultPlans(appID); err != nil {
			return nil, err
		}
		if err := NewArticleService().SeedDefaultContent(appID); err != nil {
			return nil, err
		}
		return map[string]interface{}{"status": "seeded", "app_id": appID}, nil
	case "drama.list":
		var rows []models.Drama
		err := db.DB.Order("id desc").Find(&rows).Error
		return rows, err
	case "drama.save":
		var row models.Drama
		if err := decodePayload(payload, &row); err != nil {
			return nil, err
		}
		if row.ID <= 0 {
			return nil, errors.New("短剧 id 无效")
		}
		updates := map[string]interface{}{"title": row.Title, "subtitle": row.Subtitle, "cover_url": row.CoverUrl, "banner_url": row.BannerUrl, "total_episodes": row.TotalEpisodes, "rating": row.Rating, "hot_score": row.HotScore, "tags": row.Tags, "description": row.Description, "highlights": row.Highlights, "play_mode": row.PlayMode, "finder_user_name": row.FinderUserName, "channels_feed_id": row.ChannelsFeedID, "web_url": row.WebUrl, "updated_at": time.Now()}
		if err := db.DB.Model(&models.Drama{}).Where("id = ?", row.ID).Updates(updates).Error; err != nil {
			return nil, err
		}
		return row, nil
	}
	return nil, errors.New("管理操作执行失败")
}

// resolveOptionalMCPFilterUserID 为列表类 MCP 操作提供可选用户过滤解析（支持 user_id、phone_number 或 open_id）。
func resolveOptionalMCPFilterUserID(appID string, payload map[string]interface{}) (int64, bool, error) {
	uid, _ := numericID(payload["user_id"])
	phone := textPayload(payload, "phone_number")
	oid := textPayload(payload, "open_id")
	if uid <= 0 && phone == "" && oid == "" {
		return 0, false, nil
	}
	resolved, err := ResolveGTTAdminUserID(appID, uid, phone, oid)
	if err != nil {
		return 0, false, err
	}
	return resolved, true, nil
}

func safeMiniApp(app *models.MiniApp) map[string]interface{} {
	raw, _ := json.Marshal(app)
	var result map[string]interface{}
	_ = json.Unmarshal(raw, &result)
	return result
}
func decodePayload(value interface{}, target interface{}) error {
	raw, err := json.Marshal(value)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(raw, target); err != nil {
		return fmt.Errorf("管理操作参数无效: %w", err)
	}
	return nil
}
func textPayload(payload map[string]interface{}, key string) string {
	v, _ := payload[key].(string)
	return strings.TrimSpace(v)
}
func normalizeStatus(value string) string {
	if value == "inactive" {
		return value
	}
	return "active"
}

// archiveRow 统一执行可恢复的后台停用操作。
func archiveRow(app string, payload map[string]interface{}, model interface{}, label string) (interface{}, error) {
	id, ok := numericID(payload["id"])
	if !ok || id <= 0 {
		return nil, fmt.Errorf("%s id 无效", label)
	}
	status := "inactive"
	if label == "文章" {
		status = "archived"
	}
	result := db.DB.Model(model).Where("app_id = ? AND id = ?", app, id).Update("status", status)
	if result.Error != nil {
		return nil, result.Error
	}
	if result.RowsAffected == 0 {
		return nil, gorm.ErrRecordNotFound
	}
	return map[string]interface{}{"status": status, "id": id}, nil
}

func numericID(value interface{}) (int64, bool) {
	switch v := value.(type) {
	case float64:
		return int64(v), v == float64(int64(v))
	case int:
		return int64(v), true
	case int64:
		return v, true
	case json.Number:
		i, err := v.Int64()
		return i, err == nil
	default:
		return 0, false
	}
}

type adminConfigPayload struct {
	DisplayMode    string                 `json:"display_mode"`
	WebviewURL     string                 `json:"webview_url"`
	PageTitle      string                 `json:"page_title"`
	PageSubtitle   string                 `json:"page_subtitle"`
	Announcement   string                 `json:"announcement"`
	ShareTitle     string                 `json:"share_title"`
	ShareDesc      string                 `json:"share_desc"`
	ShareCover     string                 `json:"share_cover"`
	ActionChannels []models.ActionChannel `json:"action_channels"`
	FloatingButton *models.FloatingButton `json:"floating_button"`
}

func getAdminConfig() (interface{}, error) {
	drama, err := NewDramaService().GetDefaultDrama()
	if err != nil {
		return nil, err
	}
	var cfg models.PageConfig
	if err := db.DB.Where("drama_id = ?", drama.ID).First(&cfg).Error; err != nil {
		return nil, err
	}
	return map[string]interface{}{"drama": drama, "config": cfg}, nil
}

func saveAdminConfig(payload map[string]interface{}) (interface{}, error) {
	var input adminConfigPayload
	if err := decodePayload(payload, &input); err != nil {
		return nil, err
	}
	drama, err := NewDramaService().GetDefaultDrama()
	if err != nil {
		return nil, err
	}
	channels, _ := json.Marshal(input.ActionChannels)
	updates := map[string]interface{}{"display_mode": input.DisplayMode, "webview_url": input.WebviewURL, "page_title": input.PageTitle, "page_subtitle": input.PageSubtitle, "announcement": input.Announcement, "share_title": input.ShareTitle, "share_desc": input.ShareDesc, "share_cover": input.ShareCover, "action_channels": string(channels), "updated_at": time.Now()}
	if input.FloatingButton != nil {
		raw, _ := json.Marshal(input.FloatingButton)
		updates["floating_button"] = string(raw)
	}
	if result := db.DB.Model(&models.PageConfig{}).Where("drama_id = ?", drama.ID).Updates(updates); result.Error != nil {
		return nil, result.Error
	}
	return getAdminConfig()
}

// GTTBootstrapReport 表示歌推推租户配置与全量 34 页 SDUI 协议一键初始化的结果报告。
type GTTBootstrapReport struct {
	// 租户小程序 AppID
	AppID string `json:"app_id"`
	// 生效的歌推推上游服务基础地址
	GTTBaseURL string `json:"gtt_base_url"`
	// 本次是否新建了租户记录
	TenantCreated bool `json:"tenant_created"`
	// 歌推推全量模板页数
	TotalPages int `json:"total_pages"`
	// 本次新创建的页面数
	CreatedPages int `json:"created_pages"`
	// 本次覆盖更新的页面数
	UpdatedPages int `json:"updated_pages"`
	// 本次跳过保留的已存在页面数
	SkippedPages int `json:"skipped_pages"`
	// 已写入或更新的页面 ID 列表
	SyncedPageIDs []string `json:"synced_page_ids"`
	// 已存在且未开启 overwrite 而跳过保留的页面 ID 列表
	SkippedPageIDs []string `json:"skipped_page_ids"`
}

// BootstrapGTTTenant 幂等一键初始化或同步歌推推租户配置与全部 34 页 SDUI 协议至数据库。
// 默认 overwrite=false 时跳过已存在的页面，避免覆盖运营人员手工修改后的线上页面。
func BootstrapGTTTenant(actor, appID, gttBaseURL string, overwrite bool) (*GTTBootstrapReport, error) {
	cleanAppID := strings.TrimSpace(appID)
	if cleanAppID == "" {
		return nil, errors.New("app_id 不能为空")
	}
	if db.DB == nil {
		return nil, errors.New("数据库未初始化")
	}
	cleanActor := strings.TrimSpace(actor)
	if cleanActor == "" {
		cleanActor = "admin"
	}

	// 1. 幂等初始化或补齐租户基础信息，保留已有密钥、真实上游地址与 CDN 配置
	var existingApp models.MiniApp
	tenantCreated := false
	err := db.DB.Where("app_id = ?", cleanAppID).First(&existingApp).Error
	if err != nil {
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, err
		}
		tenantCreated = true
	}

	// 若调用方未显式传入 gttBaseURL，优先继承库内已有的非占位上游地址，防止误用示例域名覆盖生产上游
	effectiveBaseURL := strings.TrimSpace(gttBaseURL)
	if effectiveBaseURL == "" && !tenantCreated && strings.TrimSpace(existingApp.APIUpstreams) != "" {
		var existingUpstreams map[string]APIUpstreamConfig
		if uErr := json.Unmarshal([]byte(existingApp.APIUpstreams), &existingUpstreams); uErr == nil {
			if prev, ok := existingUpstreams["gtt_analytics"]; ok {
				cand := strings.TrimRight(strings.TrimSpace(prev.BaseURL), "/")
				if cand != "" && !strings.Contains(cand, "example.com") {
					effectiveBaseURL = cand
				}
			}
		}
	}

	preset := BuildGTTTenantPreset(cleanAppID, effectiveBaseURL)
	sduiService := NewSDUIService()

	if tenantCreated {
		newApp := models.MiniApp{
			AppID:          preset.AppID,
			AppName:        preset.AppName,
			CurrentPage:    preset.CurrentPage,
			FallbackPageID: preset.FallbackPageID,
		}
		if err := sduiService.SaveApp(&newApp); err != nil {
			return nil, fmt.Errorf("创建歌推推租户失败: %w", err)
		}
	} else if overwrite || strings.TrimSpace(existingApp.CurrentPage) == "" || strings.TrimSpace(existingApp.AppName) == "" {
		updateApp := existingApp
		if overwrite || strings.TrimSpace(updateApp.AppName) == "" {
			updateApp.AppName = preset.AppName
		}
		if overwrite || strings.TrimSpace(updateApp.CurrentPage) == "" {
			updateApp.CurrentPage = preset.CurrentPage
		}
		if overwrite || strings.TrimSpace(updateApp.FallbackPageID) == "" {
			updateApp.FallbackPageID = preset.FallbackPageID
		}
		if err := sduiService.SaveApp(&updateApp); err != nil {
			return nil, fmt.Errorf("更新歌推推租户基础信息失败: %w", err)
		}
	}

	// 2. 同步能力矩阵、上游代理、主题令牌、响应拦截器与 WebView 注册表；overwrite=false 时不覆盖已有配置
	isEmptyJSON := func(raw string) bool {
		t := strings.TrimSpace(raw)
		return t == "" || t == "{}" || t == "[]" || t == "null"
	}
	if tenantCreated || overwrite || isEmptyJSON(existingApp.CapabilityMatrix) {
		for capKey, entry := range preset.CapabilityMatrix {
			if err := ConfigureAppCapability(preset.AppID, capKey, entry, cleanActor); err != nil {
				return nil, fmt.Errorf("同步能力 %s 失败: %w", capKey, err)
			}
		}
	}
	if tenantCreated || overwrite || isEmptyJSON(existingApp.APIUpstreams) {
		if err := SaveUpstreams(preset.AppID, preset.APIUpstreams, cleanActor); err != nil {
			return nil, fmt.Errorf("同步上游代理配置失败: %w", err)
		}
	}
	if tenantCreated || overwrite || isEmptyJSON(existingApp.ThemeTokens) {
		if err := SaveTenantThemeTokens(preset.AppID, preset.ThemeTokens); err != nil {
			return nil, fmt.Errorf("同步主题令牌失败: %w", err)
		}
	}
	if tenantCreated || overwrite || isEmptyJSON(existingApp.ResponseInterceptors) {
		if err := SaveTenantResponseInterceptors(preset.AppID, preset.ResponseInterceptors); err != nil {
			return nil, fmt.Errorf("同步响应拦截器失败: %w", err)
		}
	}
	if tenantCreated || overwrite || isEmptyJSON(existingApp.WebViewRegistry) {
		if err := SaveWebViews(preset.AppID, preset.WebViewRegistry); err != nil {
			return nil, fmt.Errorf("同步 WebView 注册表失败: %w", err)
		}
	}

	// 3. 幂等写入全部 34 页 SDUI 协议（使用 SaveSystemSeedPage 跳过互链校验，严禁向线上表写入空壳占位页）
	pages := BuildGTTAllPages(preset.AppID)
	report := &GTTBootstrapReport{
		AppID:          preset.AppID,
		GTTBaseURL:     preset.APIUpstreams["gtt_analytics"].BaseURL,
		TenantCreated:  tenantCreated,
		TotalPages:     len(pages),
		SyncedPageIDs:  make([]string, 0, len(pages)),
		SkippedPageIDs: make([]string, 0),
	}

	var existingPages []models.DynamicPage
	if err := db.DB.Select("page_id").Where("app_id = ?", preset.AppID).Find(&existingPages).Error; err != nil {
		return nil, fmt.Errorf("查询已有页面集合失败: %w", err)
	}
	existingSet := make(map[string]bool, len(existingPages))
	for _, ep := range existingPages {
		existingSet[strings.ToLower(strings.TrimSpace(ep.PageID))] = true
	}

	// 逐页执行强协议校验与审计落库（跳过互链校验，避免写入空壳占位页）
	for _, page := range pages {
		if page == nil {
			continue
		}
		page.AppID = preset.AppID
		page.PageID = strings.ToLower(strings.TrimSpace(page.PageID))
		if page.Status == "" {
			page.Status = "published"
		}
		if existingSet[page.PageID] {
			if !overwrite {
				report.SkippedPages++
				report.SkippedPageIDs = append(report.SkippedPageIDs, page.PageID)
				continue
			}
			if err := sduiService.SaveSystemSeedPage(page, cleanActor, "歌推推 1:1 模板覆盖同步", 0); err != nil {
				return nil, fmt.Errorf("覆盖更新页面 %s 失败: %w", page.PageID, err)
			}
			report.UpdatedPages++
			report.SyncedPageIDs = append(report.SyncedPageIDs, page.PageID)
			continue
		}

		if err := sduiService.SaveSystemSeedPage(page, cleanActor, "歌推推 1:1 模板一键初始化", 0); err != nil {
			return nil, fmt.Errorf("初始化页面 %s 失败: %w", page.PageID, err)
		}
		report.CreatedPages++
		report.SyncedPageIDs = append(report.SyncedPageIDs, page.PageID)
	}

	return report, nil
}
