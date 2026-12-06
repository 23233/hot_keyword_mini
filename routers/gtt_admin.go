// Package routers gtt_admin.go
package routers

import (
	"hot_keyword/db"
	"hot_keyword/models"
	"hot_keyword/routers/middleware"
	"hot_keyword/services"
	"strings"
	"time"

	"github.com/kataras/iris/v12"
)

// RegisterGTTAdminRoutes 注册歌推推数据中台业务态运营管理后台 API（/api/v1/admin/gtt/*）。
// 所有业务逻辑统一委托 services/gtt_admin_ops.go 与 services/gtt_*.go 无头服务，与 MCP 通道共享单一实现。
func RegisterGTTAdminRoutes(adminParty iris.Party) {
	gtt := adminParty.Party("/gtt")
	requireWrite := middleware.RequireAdminRole("super_admin", "admin")

	// 1. 用户检索与一站式业务画像（1:1 承接旧 vip_admin/query）
	gtt.Get("/users/search", func(ctx iris.Context) {
		appID := strings.TrimSpace(ctx.URLParam("app_id"))
		keyword := strings.TrimSpace(ctx.URLParam("keyword"))
		limit := ctx.URLParamIntDefault("limit", 30)
		list, err := services.SearchGTTAdminUsers(appID, keyword, limit)
		if err != nil {
			ctx.StatusCode(iris.StatusBadRequest)
			_ = ctx.JSON(iris.Map{"code": 400, "msg": err.Error()})
			return
		}
		_ = ctx.JSON(iris.Map{"code": 0, "msg": "success", "data": list})
	})

	gtt.Get("/users/{user_id:int64}/profile", func(ctx iris.Context) {
		appID := strings.TrimSpace(ctx.URLParam("app_id"))
		userID, _ := ctx.Params().GetInt64("user_id")
		profile, err := services.GetGTTAdminUserProfile(appID, userID)
		if err != nil {
			writeGTTAdminErr(ctx, err)
			return
		}
		_ = ctx.JSON(iris.Map{"code": 0, "msg": "success", "data": profile})
	})

	// 2. VIP 会员与 5 大功能权限点权威管理
	gtt.Get("/entitlements", func(ctx iris.Context) {
		appID := strings.TrimSpace(ctx.URLParam("app_id"))
		userID := ctx.URLParamInt64Default("user_id", 0)
		if appID == "" || userID <= 0 {
			ctx.StatusCode(iris.StatusBadRequest)
			_ = ctx.JSON(iris.Map{"code": 400, "msg": "app_id 与 user_id 不能为空"})
			return
		}
		snap, err := services.GetGTTUserEntitlementSnapshot(appID, userID)
		if err != nil {
			ctx.StatusCode(iris.StatusInternalServerError)
			_ = ctx.JSON(iris.Map{"code": 500, "msg": err.Error()})
			return
		}
		_ = ctx.JSON(iris.Map{"code": 0, "msg": "success", "data": snap})
	})

	gtt.Post("/vip", requireWrite, func(ctx iris.Context) {
		var req services.GTTAdminVIPSaveInput
		if err := ctx.ReadJSON(&req); err != nil {
			ctx.StatusCode(iris.StatusBadRequest)
			_ = ctx.JSON(iris.Map{"code": 400, "msg": "VIP 参数解析失败"})
			return
		}
		operator := ctx.Values().GetStringDefault("admin_username", "admin")
		row, err := services.SaveGTTAdminVIP(req, operator)
		if err != nil {
			writeGTTAdminErr(ctx, err)
			return
		}
		_ = ctx.JSON(iris.Map{"code": 0, "msg": "VIP 权益已保存", "data": row})
	})

	gtt.Post("/access", requireWrite, func(ctx iris.Context) {
		var req services.GTTAdminAccessSaveInput
		if err := ctx.ReadJSON(&req); err != nil {
			ctx.StatusCode(iris.StatusBadRequest)
			_ = ctx.JSON(iris.Map{"code": 400, "msg": "权限点参数解析失败"})
			return
		}
		operator := ctx.Values().GetStringDefault("admin_username", "admin")
		row, err := services.SaveGTTAdminAccess(req, operator)
		if err != nil {
			writeGTTAdminErr(ctx, err)
			return
		}
		_ = ctx.JSON(iris.Map{"code": 0, "msg": "权限点已保存", "data": row})
	})

	// 2.5 订阅消息配置调整
	gtt.Post("/subscriptions", requireWrite, func(ctx iris.Context) {
		var req struct {
			AppID     string                 `json:"app_id"`
			UserID    int64                  `json:"user_id"`
			EventType string                 `json:"event_type"`
			IsEnabled bool                   `json:"is_enabled"`
			CheckFlag bool                   `json:"check_flag"`
			Config    map[string]interface{} `json:"config"`
		}
		if err := ctx.ReadJSON(&req); err != nil {
			ctx.StatusCode(iris.StatusBadRequest)
			_ = ctx.JSON(iris.Map{"code": 400, "msg": "订阅配置参数解析失败"})
			return
		}
		if err := services.VerifyGTTTenantUserExists(req.AppID, req.UserID); err != nil {
			writeGTTAdminErr(ctx, err)
			return
		}
		row, err := services.UpdateGTTAdminUserSubscription(req.AppID, req.UserID, req.EventType, req.IsEnabled, req.CheckFlag, req.Config)
		if err != nil {
			writeGTTAdminErr(ctx, err)
			return
		}
		_ = ctx.JSON(iris.Map{"code": 0, "msg": "订阅配置已更新", "data": row})
	})

	// 3. 客服配置、推广 Tab 配置与歌单联系工单
	gtt.Get("/kf-config", func(ctx iris.Context) {
		appID := strings.TrimSpace(ctx.URLParam("app_id"))
		data, err := services.GetGTTKFInfoLocal(appID)
		if err != nil {
			ctx.StatusCode(iris.StatusInternalServerError)
			_ = ctx.JSON(iris.Map{"code": 500, "msg": err.Error()})
			return
		}
		_ = ctx.JSON(iris.Map{"code": 0, "msg": "success", "data": data})
	})

	gtt.Post("/kf-config", requireWrite, func(ctx iris.Context) {
		var req struct {
			AppID                 string `json:"app_id"`
			WechatID              string `json:"wx"`
			QRImage               string `json:"img"`
			RankingUpdateTimeText string `json:"ranking_update_time_text"`
			RankingUpdateHour     int    `json:"ranking_update_hour"`
		}
		if err := ctx.ReadJSON(&req); err != nil {
			ctx.StatusCode(iris.StatusBadRequest)
			_ = ctx.JSON(iris.Map{"code": 400, "msg": "客服配置参数解析失败"})
			return
		}
		operator := ctx.Values().GetStringDefault("admin_username", "admin")
		row, err := services.SaveGTTKFConfigLocal(req.AppID, req.WechatID, req.QRImage, req.RankingUpdateTimeText, req.RankingUpdateHour, operator)
		if err != nil {
			ctx.StatusCode(iris.StatusBadRequest)
			_ = ctx.JSON(iris.Map{"code": 400, "msg": err.Error()})
			return
		}
		_ = ctx.JSON(iris.Map{"code": 0, "msg": "客服配置已保存", "data": row})
	})

	gtt.Get("/promotion-configs", func(ctx iris.Context) {
		if db.DB == nil {
			ctx.StatusCode(iris.StatusServiceUnavailable)
			_ = ctx.JSON(iris.Map{"code": 503, "msg": "数据库未初始化"})
			return
		}
		appID := strings.TrimSpace(ctx.URLParam("app_id"))
		var list []models.GTTPromotionConfig
		_ = db.DB.Where("app_id = ?", appID).Order("is_default DESC, id DESC").Find(&list).Error
		_ = ctx.JSON(iris.Map{"code": 0, "msg": "success", "data": list})
	})

	gtt.Post("/promotion-configs", requireWrite, func(ctx iris.Context) {
		var req struct {
			AppID       string        `json:"app_id"`
			ConfigName  string        `json:"config_name"`
			Description string        `json:"description"`
			Tabs        []interface{} `json:"tabs"`
			IsDefault   bool          `json:"is_default"`
			IsActive    bool          `json:"is_active"`
		}
		if err := ctx.ReadJSON(&req); err != nil {
			ctx.StatusCode(iris.StatusBadRequest)
			_ = ctx.JSON(iris.Map{"code": 400, "msg": "推广配置参数解析失败"})
			return
		}
		operator := ctx.Values().GetStringDefault("admin_username", "admin")
		row, err := services.SaveGTTAdminPromotionConfig(req.AppID, req.ConfigName, req.Description, req.Tabs, req.IsDefault, req.IsActive, operator)
		if err != nil {
			writeGTTAdminErr(ctx, err)
			return
		}
		_ = ctx.JSON(iris.Map{"code": 0, "msg": "推广配置已保存", "data": row})
	})

	gtt.Get("/contact-tickets", func(ctx iris.Context) {
		if db.DB == nil {
			ctx.StatusCode(iris.StatusServiceUnavailable)
			_ = ctx.JSON(iris.Map{"code": 503, "msg": "数据库未初始化"})
			return
		}
		appID := strings.TrimSpace(ctx.URLParam("app_id"))
		status := strings.TrimSpace(ctx.URLParam("status"))
		q := db.DB.Model(&models.GTTPlaylistContactTicket{})
		if appID != "" {
			q = q.Where("app_id = ?", appID)
		}
		if status != "" {
			q = q.Where("status = ?", status)
		}
		var list []models.GTTPlaylistContactTicket
		_ = q.Order("id DESC").Limit(100).Find(&list).Error
		_ = ctx.JSON(iris.Map{"code": 0, "msg": "success", "data": list})
	})

	gtt.Post("/contact-tickets/{id:int64}/status", requireWrite, func(ctx iris.Context) {
		id, _ := ctx.Params().GetInt64("id")
		var req struct {
			AppID  string `json:"app_id"`
			Status string `json:"status"`
			Remark string `json:"remark"`
		}
		if err := ctx.ReadJSON(&req); err != nil {
			ctx.StatusCode(iris.StatusBadRequest)
			_ = ctx.JSON(iris.Map{"code": 400, "msg": "工单参数解析失败"})
			return
		}
		if err := services.UpdateGTTAdminContactTicketStatus(req.AppID, id, req.Status, req.Remark); err != nil {
			writeGTTAdminErr(ctx, err)
			return
		}
		_ = ctx.JSON(iris.Map{"code": 0, "msg": "工单状态已更新"})
	})

	// 4. 定制歌单排行榜 CRUD 与缓存预热
	gtt.Get("/custom-ranks", func(ctx iris.Context) {
		if db.DB == nil {
			ctx.StatusCode(iris.StatusServiceUnavailable)
			_ = ctx.JSON(iris.Map{"code": 503, "msg": "数据库未初始化"})
			return
		}
		appID := strings.TrimSpace(ctx.URLParam("app_id"))
		userID := ctx.URLParamInt64Default("user_id", 0)
		q := db.DB.Model(&models.GTTCustomPlaylistRank{})
		if appID != "" {
			q = q.Where("app_id = ?", appID)
		}
		if userID > 0 {
			q = q.Where("user_id = ?", userID)
		}
		var list []models.GTTCustomPlaylistRank
		_ = q.Order("sort_weight ASC, id DESC").Limit(200).Find(&list).Error
		_ = ctx.JSON(iris.Map{"code": 0, "msg": "success", "data": list})
	})

	gtt.Post("/custom-ranks", requireWrite, func(ctx iris.Context) {
		var req services.GTTAdminCustomRankSaveInput
		if err := ctx.ReadJSON(&req); err != nil {
			ctx.StatusCode(iris.StatusBadRequest)
			_ = ctx.JSON(iris.Map{"code": 400, "msg": "定制歌单榜参数解析失败"})
			return
		}
		row, err := services.SaveGTTAdminCustomRank(req)
		if err != nil {
			writeGTTAdminErr(ctx, err)
			return
		}
		_ = ctx.JSON(iris.Map{"code": 0, "msg": "定制歌单榜已保存", "data": row})
	})

	gtt.Delete("/custom-ranks/{rank_id:string}", requireWrite, func(ctx iris.Context) {
		rankID := strings.TrimSpace(ctx.Params().Get("rank_id"))
		appID := strings.TrimSpace(ctx.URLParam("app_id"))
		if err := services.DeleteGTTAdminCustomRank(appID, rankID); err != nil {
			writeGTTAdminErr(ctx, err)
			return
		}
		_ = ctx.JSON(iris.Map{"code": 0, "msg": "定制歌单榜已删除"})
	})

	gtt.Post("/custom-ranks/warm", requireWrite, func(ctx iris.Context) {
		var req struct {
			AppID string `json:"app_id"`
		}
		_ = ctx.ReadJSON(&req)
		warmed, err := services.WarmGTTActiveCustomRanksWithOptions(ctx.Request().Context(), req.AppID, false)
		if err != nil {
			ctx.StatusCode(iris.StatusBadGateway)
			_ = ctx.JSON(iris.Map{"code": 502, "msg": err.Error()})
			return
		}
		_ = ctx.JSON(iris.Map{"code": 0, "msg": "预热完成", "data": iris.Map{"warmed_conditions": warmed}})
	})

	// 5. 单次配额账本查询、发放与流水审计
	gtt.Get("/quotas", func(ctx iris.Context) {
		if db.DB == nil {
			ctx.StatusCode(iris.StatusServiceUnavailable)
			_ = ctx.JSON(iris.Map{"code": 503, "msg": "数据库未初始化"})
			return
		}
		appID := strings.TrimSpace(ctx.URLParam("app_id"))
		userID := ctx.URLParamInt64Default("user_id", 0)
		ability := strings.TrimSpace(ctx.URLParam("ability"))
		q := db.DB.Model(&models.GTTQuotaAccount{})
		if appID != "" {
			q = q.Where("app_id = ?", appID)
		}
		if userID > 0 {
			q = q.Where("user_id = ?", userID)
		}
		if ability != "" {
			q = q.Where("ability = ?", ability)
		}
		var list []models.GTTQuotaAccount
		_ = q.Order("updated_at DESC").Limit(100).Find(&list).Error
		_ = ctx.JSON(iris.Map{"code": 0, "msg": "success", "data": list})
	})

	gtt.Post("/quotas/grant", requireWrite, func(ctx iris.Context) {
		var req struct {
			AppID          string `json:"app_id"`
			UserID         int64  `json:"user_id"`
			Ability        string `json:"ability"`
			Delta          int64  `json:"delta"`
			IdempotencyKey string `json:"idempotency_key"`
			Remark         string `json:"remark"`
		}
		if err := ctx.ReadJSON(&req); err != nil {
			ctx.StatusCode(iris.StatusBadRequest)
			_ = ctx.JSON(iris.Map{"code": 400, "msg": "配额发放参数解析失败"})
			return
		}
		cleanAbility := strings.TrimSpace(req.Ability)
		if !models.IsValidGTTQuotaAbility(cleanAbility) {
			ctx.StatusCode(iris.StatusBadRequest)
			_ = ctx.JSON(iris.Map{"code": 400, "msg": "无效的能力类型 ability，仅支持 song_trace_report / playlist_export"})
			return
		}
		if err := services.VerifyGTTTenantUserExists(req.AppID, req.UserID); err != nil {
			writeGTTAdminErr(ctx, err)
			return
		}
		operator := ctx.Values().GetStringDefault("admin_username", "admin")
		balanceAfter, applied, err := services.NewGTTQuotaService().GrantQuota(
			req.AppID, req.UserID, cleanAbility, req.Delta, "grant", "", req.IdempotencyKey, operator, req.Remark,
		)
		if err != nil {
			writeGTTAdminErr(ctx, err)
			return
		}
		_ = ctx.JSON(iris.Map{"code": 0, "msg": "配额发放完成", "data": iris.Map{"balance": balanceAfter, "applied": applied}})
	})

	gtt.Get("/quotas/ledgers", func(ctx iris.Context) {
		if db.DB == nil {
			ctx.StatusCode(iris.StatusServiceUnavailable)
			_ = ctx.JSON(iris.Map{"code": 503, "msg": "数据库未初始化"})
			return
		}
		appID := strings.TrimSpace(ctx.URLParam("app_id"))
		userID := ctx.URLParamInt64Default("user_id", 0)
		ability := strings.TrimSpace(ctx.URLParam("ability"))
		q := db.DB.Model(&models.GTTQuotaLedger{})
		if appID != "" {
			q = q.Where("app_id = ?", appID)
		}
		if userID > 0 {
			q = q.Where("user_id = ?", userID)
		}
		if ability != "" {
			q = q.Where("ability = ?", ability)
		}
		var list []models.GTTQuotaLedger
		_ = q.Order("id DESC").Limit(100).Find(&list).Error
		_ = ctx.JSON(iris.Map{"code": 0, "msg": "success", "data": list})
	})

	// 6. 歌手盾保护目标、Cookie 加密托管与实时报告排查
	gtt.Get("/artist-shield/targets", func(ctx iris.Context) {
		if db.DB == nil {
			ctx.StatusCode(iris.StatusServiceUnavailable)
			_ = ctx.JSON(iris.Map{"code": 503, "msg": "数据库未初始化"})
			return
		}
		appID := strings.TrimSpace(ctx.URLParam("app_id"))
		userID := ctx.URLParamInt64Default("user_id", 0)
		q := db.DB.Model(&models.GTTArtistShieldTarget{})
		if appID != "" {
			q = q.Where("app_id = ?", appID)
		}
		if userID > 0 {
			q = q.Where("user_id = ?", userID)
		}
		var list []models.GTTArtistShieldTarget
		_ = q.Order("id DESC").Limit(200).Find(&list).Error
		_ = ctx.JSON(iris.Map{"code": 0, "msg": "success", "data": list})
	})

	gtt.Post("/artist-shield/targets", requireWrite, func(ctx iris.Context) {
		var req struct {
			AppID      string `json:"app_id"`
			UserID     int64  `json:"user_id"`
			ArtistID   string `json:"artist_id"`
			ArtistName string `json:"artist_name"`
			Cookie     string `json:"cookie"`
			Enabled    *bool  `json:"enabled"`
		}
		if err := ctx.ReadJSON(&req); err != nil {
			ctx.StatusCode(iris.StatusBadRequest)
			_ = ctx.JSON(iris.Map{"code": 400, "msg": "歌手盾目标参数解析失败"})
			return
		}
		if err := services.VerifyGTTTenantUserExists(req.AppID, req.UserID); err != nil {
			writeGTTAdminErr(ctx, err)
			return
		}
		enabled := true
		if req.Enabled != nil {
			enabled = *req.Enabled
		}
		row, err := services.UpsertGTTArtistShieldTarget(ctx.Request().Context(), req.AppID, req.UserID, req.ArtistID, req.ArtistName, req.Cookie, enabled)
		if err != nil {
			status, code := actionErrorStatus(err)
			ctx.StatusCode(status)
			_ = ctx.JSON(iris.Map{"code": status, "error_code": code, "msg": err.Error(), "data": row})
			return
		}
		_ = ctx.JSON(iris.Map{"code": 0, "msg": "歌手盾目标已保存并同步至数据引擎", "data": row})
	})

	gtt.Delete("/artist-shield/targets/{id:int64}", requireWrite, func(ctx iris.Context) {
		id, _ := ctx.Params().GetInt64("id")
		appID := strings.TrimSpace(ctx.URLParam("app_id"))
		synced, err := services.DeleteGTTAdminArtistShieldTarget(ctx.Request().Context(), appID, id)
		if err != nil {
			status, code := actionErrorStatus(err)
			if status == iris.StatusInternalServerError {
				// 删除已落库但同步下游失败时按 502 明确提示运营补同步
				ctx.StatusCode(iris.StatusBadGateway)
				_ = ctx.JSON(iris.Map{
					"code":    502,
					"deleted": true,
					"synced":  false,
					"msg":     "本地歌手盾目标已删除，但同步至下游数据引擎失败，请立即调用 /artist-shield/sync 补同步: " + err.Error(),
				})
				return
			}
			ctx.StatusCode(status)
			_ = ctx.JSON(iris.Map{"code": status, "error_code": code, "msg": err.Error()})
			return
		}
		msg := "歌手盾目标已删除并同步"
		if !synced {
			msg = "本地歌手盾目标已删除（当前处于全局熔断态，跳过同步下游）"
		}
		_ = ctx.JSON(iris.Map{"code": 0, "deleted": true, "synced": synced, "msg": msg})
	})

	gtt.Post("/artist-shield/sync", requireWrite, func(ctx iris.Context) {
		var req struct {
			AppID  string `json:"app_id"`
			UserID int64  `json:"user_id"`
		}
		if err := ctx.ReadJSON(&req); err != nil || strings.TrimSpace(req.AppID) == "" || req.UserID <= 0 {
			ctx.StatusCode(iris.StatusBadRequest)
			_ = ctx.JSON(iris.Map{"code": 400, "msg": "app_id 与 user_id 不能为空"})
			return
		}
		if services.IsGTTCutoverForceOff() {
			ctx.StatusCode(iris.StatusConflict)
			_ = ctx.JSON(iris.Map{"code": 409, "msg": "当前处于 GTT_CUTOVER_FORCE_OFF 全局紧急回切态，禁止向 gtt_bk 写入歌手盾目标"})
			return
		}
		if err := services.SyncUserArtistShieldTargetsToGTT(ctx.Request().Context(), req.AppID, req.UserID); err != nil {
			ctx.StatusCode(iris.StatusBadGateway)
			_ = ctx.JSON(iris.Map{"code": 502, "msg": err.Error()})
			return
		}
		_ = ctx.JSON(iris.Map{"code": 0, "msg": "歌手盾监控目标全量同步成功"})
	})

	gtt.Get("/artist-shield/summary", func(ctx iris.Context) {
		appID := strings.TrimSpace(ctx.URLParam("app_id"))
		userID := ctx.URLParamInt64Default("user_id", 0)
		windowTime := strings.TrimSpace(ctx.URLParam("window_time"))
		if appID == "" || userID <= 0 {
			ctx.StatusCode(iris.StatusBadRequest)
			_ = ctx.JSON(iris.Map{"code": 400, "msg": "app_id 与 user_id 不能为空"})
			return
		}
		data, err := services.FetchGTTAdminArtistShieldSummary(ctx.Request().Context(), appID, userID, windowTime)
		if err != nil {
			writeGTTAdminErr(ctx, err)
			return
		}
		_ = ctx.JSON(iris.Map{"code": 0, "msg": "success", "data": data})
	})

	// 7. 下游纯数据引擎受控运维触发
	gtt.Post("/ops/{action:string}", requireWrite, func(ctx iris.Context) {
		action := strings.TrimSpace(ctx.Params().Get("action"))
		var req struct {
			AppID     string `json:"app_id"`
			StartDate string `json:"start_date"`
			EndDate   string `json:"end_date"`
			Days      int    `json:"days"`
		}
		_ = ctx.ReadJSON(&req)
		cleanAppID := strings.TrimSpace(req.AppID)
		if cleanAppID == "" {
			cleanAppID = strings.TrimSpace(ctx.URLParam("app_id"))
		}
		if cleanAppID == "" {
			ctx.StatusCode(iris.StatusBadRequest)
			_ = ctx.JSON(iris.Map{"code": 400, "msg": "app_id 不能为空"})
			return
		}
		data, err := services.TriggerGTTInternalOpsAction(ctx.Request().Context(), cleanAppID, action, map[string]interface{}{
			"start_date": req.StartDate,
			"end_date":   req.EndDate,
			"days":       req.Days,
		})
		if err != nil {
			writeGTTAdminErr(ctx, err)
			return
		}
		_ = ctx.JSON(iris.Map{"code": 0, "msg": "运维指令已执行", "data": data})
	})
}

// writeGTTAdminErr 统一将无头服务领域错误映射为规范 HTTP 状态码与 JSON 错误体。
func writeGTTAdminErr(ctx iris.Context, err error) {
	status, code := actionErrorStatus(err)
	ctx.StatusCode(status)
	_ = ctx.JSON(iris.Map{"code": status, "error_code": code, "msg": err.Error()})
}

// parseOptionalAdminTime 转发至 services.ParseGTTAdminOptionalTime（单一无头实现）。
func parseOptionalAdminTime(raw string) (*time.Time, error) {
	return services.ParseGTTAdminOptionalTime(raw)
}
