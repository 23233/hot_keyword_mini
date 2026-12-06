// Package routers admin.go
package routers

import (
	"encoding/json"
	"fmt"
	"hot_keyword/config"
	"hot_keyword/db"
	"hot_keyword/models"
	"hot_keyword/routers/middleware"
	"hot_keyword/services"
	"net/url"
	"strings"
	"time"

	"github.com/kataras/iris/v12"
)

// AdminUpdateConfigRequest 保存页面配置请求参数
type AdminUpdateConfigRequest struct {
	// 展示模式: immersive_video / episode_grid / direct_portal / gallery_matrix / webview
	DisplayMode string `json:"display_mode"`
	// Webview模式目标跳转链接
	WebviewUrl string `json:"webview_url"`
	// 小程序页面主标题
	PageTitle string `json:"page_title"`
	// 小程序页面副标题
	PageSubtitle string `json:"page_subtitle"`
	// 顶部横幅公告
	Announcement string `json:"announcement"`
	// 分享标题
	ShareTitle string `json:"share_title"`
	// 分享描述
	ShareDesc string `json:"share_desc"`
	// 分享封面图
	ShareCover string `json:"share_cover"`
	// 看后续承接渠道列表
	ActionChannels []models.ActionChannel `json:"action_channels"`
	// 悬浮按钮配置
	FloatingButton *models.FloatingButton `json:"floating_button"`
}

// AdminUpdateDramaRequest 保存短剧信息请求参数
type AdminUpdateDramaRequest struct {
	// 剧集ID
	ID int64 `json:"id"`
	// 短剧标题
	Title string `json:"title"`
	// 宣传副标题
	Subtitle string `json:"subtitle"`
	// 竖版封面海报
	CoverUrl string `json:"cover_url"`
	// 横版宣传Banner
	BannerUrl string `json:"banner_url"`
	// 总集数
	TotalEpisodes int `json:"total_episodes"`
	// 评分
	Rating float64 `json:"rating"`
	// 热度指数
	HotScore int64 `json:"hot_score"`
	// 分类标签
	Tags string `json:"tags"`
	// 剧情简介
	Description string `json:"description"`
	// 爆款看点
	Highlights string `json:"highlights"`
	// 默认播放模式 (direct_video / channels_embedded / channels_video / web_view / none)
	PlayMode string `json:"play_mode"`
	// 微信视频号ID (内嵌与跳转通用参数)
	FinderUserName string `json:"finder_user_name"`
	// 微信视频号动态ID (内嵌与跳转通用参数)
	ChannelsFeedID string `json:"channels_feed_id"`
	// 外部网页播放链接
	WebUrl string `json:"web_url"`
}

// SavePageAdminReq 管理后台保存/发布页面请求结构
type SavePageAdminReq struct {
	models.DynamicPage
	// 是否发布到线上 (默认为 false 存为草稿，true 需 release/admin 权限和人工显式确认)
	Publish bool `json:"publish"`
	// 人工显式确认标记 (发布时必填 true)
	Confirmed bool `json:"confirmed"`
	// 期望版本号 (乐观锁 CAS 比对，若大于 0 必须与当前库内版本一致)
	ExpectedRevision int `json:"expected_revision"`
	// 发布审计备注
	Remark string `json:"remark"`
}

// PublishPageDraftReq 管理后台显式发布草稿请求入参
type PublishPageDraftReq struct {
	// 所属小程序 AppID
	AppID string `json:"app_id"`
	// 目标页面 PageID
	PageID string `json:"page_id"`
	// 人工显式确认标记 (必填 true)
	Confirmed bool `json:"confirmed"`
	// 期望版本号 (乐观锁 CAS 比对)
	ExpectedRevision int `json:"expected_revision"`
	// 发布审计备注
	Remark string `json:"remark"`
}

// SetCurrentPageReq 设置激活主页请求
type SetCurrentPageReq struct {
	// 小程序 AppID
	AppID string `json:"app_id"`
	// 目标主页 PageID
	PageID string `json:"page_id"`
}

// ConfigureCapabilityReq 配置单个租户通用能力。
type ConfigureCapabilityReq struct {
	// 小程序 AppID。
	AppID string `json:"app_id"`
	// 公共能力键。
	Capability string `json:"capability"`
	// 能力配置。
	Config models.CapabilityMatrixEntry `json:"config"`
	// 启用能力时的人工确认。
	Confirmed bool `json:"confirmed"`
}

// ApplyTemplateReq 套用行业模板请求入参
type ApplyTemplateReq struct {
	// 行业模板 ID (如 tpl_drama_standard, tpl_game_redeem)
	TemplateID string `json:"template_id"`
	// 所属小程序 AppID
	AppID string `json:"app_id"`
	// 目标页面 PageID
	PageID string `json:"page_id"`
	// 目标页面主标题 (可选，默认为模板预设名称)
	Title string `json:"title"`
}

// SaveTemplateReq 管理后台保存用户 SDUI 模板请求入参。
type SaveTemplateReq struct {
	services.SDUITemplate
	// 期望模板修订版本；新建传 0，更新必须传当前版本
	ExpectedRevision int `json:"expected_revision"`
}

// GenerateShareCardReq 一键生成分享卡片请求入参
type GenerateShareCardReq struct {
	// 所属小程序 AppID
	AppID string `json:"app_id"`
	// 目标页面 PageID
	PageID string `json:"page_id"`
	// 部署服务 Host 域名 (可选，为空自动读取当前 host)
	Host string `json:"host"`
}

// RollbackPageReq 页面版本回滚请求
type RollbackPageReq struct {
	// 所属小程序 AppID
	AppID string `json:"app_id"`
	// 目标页面 PageID
	PageID string `json:"page_id"`
	// 目标历史修订版本号 (如 2)
	TargetRevision int `json:"target_revision"`
	// 人工显式确认标记 (必填 true)
	Confirmed bool `json:"confirmed"`
}

// PatchPageReq 协议打补丁请求入参
type PatchPageReq struct {
	// 所属小程序 AppID
	AppID string `json:"app_id"`
	// 目标页面 PageID
	PageID string `json:"page_id"`
	// 补丁操作集
	Ops []services.PatchOp `json:"ops"`
}

// AdminPresignedUploadReq 管理后台图片直传 COS 请求参数。
type AdminPresignedUploadReq struct {
	// 所属小程序 AppID
	AppID string `json:"appId"`
	// 兼容使用下划线命名的调用方
	LegacyAppID string `json:"app_id"`
	// 原始文件名
	FileName string `json:"fileName"`
	// 文件大小（字节）
	FileSize int64 `json:"fileSize"`
	// 图片 MIME 类型
	ContentType string `json:"contentType"`
	// 资源分类
	OwnerType string `json:"ownerType"`
	// 资源所属业务 ID（预留，当前对象键使用随机 UUID）
	OwnerID int64 `json:"ownerId"`
}

// RegisterAdminRoutes 注册管理后台相关路由
func RegisterAdminRoutes(party iris.Party) {
	// 直接以管理员认证中间件创建子 Party，强制复制父级中间件切片，避免覆盖同级 API 的租户中间件。
	adminParty := party.Party("/api/v1/admin", middleware.AdminAuthMiddleware)
	// 挂载只读角色写操作防御门禁 (viewer 角色禁止变更数据)
	adminParty.Use(middleware.ViewerReadOnlyMiddleware)

	// 挂载管理员登录与账户生命周期 CRUD 路由
	RegisterAdminUserRoutes(adminParty)
	RegisterMCPTokenRoutes(adminParty)
	RegisterDomainAdminRoutes(adminParty)
	RegisterAIBreakthroughAdminRoutes(adminParty)

	dramaService := services.NewDramaService()
	sduiService := services.NewSDUIService()
	templateService := services.NewTemplateService()

	// 管理后台图片统一通过预签名 PUT 直传 COS，业务数据只保存 CDN 地址。
	adminParty.Post("/files/presigned-upload-url", func(ctx iris.Context) {
		var req AdminPresignedUploadReq
		if err := ctx.ReadJSON(&req); err != nil {
			ctx.StatusCode(iris.StatusBadRequest)
			ctx.JSON(iris.Map{"code": 400, "msg": "图片上传参数不完整"})
			return
		}
		if strings.TrimSpace(req.AppID) == "" {
			req.AppID = req.LegacyAppID
		}
		if strings.TrimSpace(req.AppID) == "" || strings.TrimSpace(req.FileName) == "" {
			ctx.StatusCode(iris.StatusBadRequest)
			ctx.JSON(iris.Map{"code": 400, "msg": "图片上传参数不完整"})
			return
		}
		result, err := services.PrepareCOSUpload(ctx.Request().Context(), services.COSUploadRequest{AppID: req.AppID, FileName: req.FileName, FileSize: req.FileSize, ContentType: req.ContentType, OwnerType: req.OwnerType})
		if err != nil {
			ctx.StatusCode(iris.StatusBadRequest)
			ctx.JSON(iris.Map{"code": 400, "msg": err.Error()})
			return
		}

		ctx.JSON(iris.Map{
			"code": 0,
			"msg":  "success",
			"data": iris.Map{
				"presignedUrl":       result.PresignedURL,
				"finalCosFileUrl":    result.FinalCosFileURL,
				"presigned_url":      result.PresignedURL,
				"final_cos_file_url": result.FinalCosFileURL,
				"fileKey":            result.FileKey,
				"file_key":           result.FileKey,
				"contentType":        result.ContentType,
				"content_type":       result.ContentType,
				"uploadHeaders":      result.UploadHeaders,
				"upload_headers":     result.UploadHeaders,
				"expiresIn":          result.ExpiresIn,
				"expires_in":         result.ExpiresIn,
			},
		})
	})

	// 1. 获取当前全局页面与渠道配置 (管理后台完整数据)
	adminParty.Get("/config", func(ctx iris.Context) {
		homeData, err := dramaService.GetHomeData("")
		if err != nil {
			ctx.StatusCode(iris.StatusInternalServerError)
			ctx.JSON(iris.Map{"code": 500, "msg": err.Error()})
			return
		}
		ctx.JSON(iris.Map{
			"code": 0,
			"msg":  "success",
			"data": homeData,
		})
	})

	// 2. 保存更新页面与渠道配置
	adminParty.Post("/config", middleware.RequireAdminRole("super_admin", "admin"), func(ctx iris.Context) {
		var req AdminUpdateConfigRequest
		if err := ctx.ReadJSON(&req); err != nil {
			ctx.StatusCode(iris.StatusBadRequest)
			ctx.JSON(iris.Map{"code": 400, "msg": "请求参数无效: " + err.Error()})
			return
		}

		drama, err := dramaService.GetDefaultDrama()
		if err != nil {
			ctx.StatusCode(iris.StatusInternalServerError)
			ctx.JSON(iris.Map{"code": 500, "msg": "获取短剧数据失败: " + err.Error()})
			return
		}

		channelsJSON, _ := json.Marshal(req.ActionChannels)

		updateMap := map[string]interface{}{
			"display_mode":    req.DisplayMode,
			"webview_url":     req.WebviewUrl,
			"page_title":      req.PageTitle,
			"page_subtitle":   req.PageSubtitle,
			"announcement":    req.Announcement,
			"share_title":     req.ShareTitle,
			"share_desc":      req.ShareDesc,
			"share_cover":     req.ShareCover,
			"action_channels": string(channelsJSON),
		}

		if req.FloatingButton != nil {
			fbJSON, _ := json.Marshal(req.FloatingButton)
			updateMap["floating_button"] = string(fbJSON)
		}

		err = db.DB.Model(&models.PageConfig{}).
			Where("drama_id = ?", drama.ID).
			Updates(updateMap).Error
		if err != nil {
			ctx.StatusCode(iris.StatusInternalServerError)
			ctx.JSON(iris.Map{"code": 500, "msg": "更新配置失败: " + err.Error()})
			return
		}

		ctx.JSON(iris.Map{"code": 0, "msg": "配置已成功保存并同步到线上"})
	})

	// 3. 保存更新短剧主信息及视频号核心参数
	adminParty.Post("/drama", middleware.RequireAdminRole("super_admin", "admin"), func(ctx iris.Context) {
		var req AdminUpdateDramaRequest
		if err := ctx.ReadJSON(&req); err != nil {
			ctx.StatusCode(iris.StatusBadRequest)
			ctx.JSON(iris.Map{"code": 400, "msg": "参数格式错误: " + err.Error()})
			return
		}

		updateData := map[string]interface{}{
			"title":            req.Title,
			"subtitle":         req.Subtitle,
			"cover_url":        req.CoverUrl,
			"banner_url":       req.BannerUrl,
			"total_episodes":   req.TotalEpisodes,
			"rating":           req.Rating,
			"hot_score":        req.HotScore,
			"tags":             req.Tags,
			"description":      req.Description,
			"highlights":       req.Highlights,
			"play_mode":        req.PlayMode,
			"finder_user_name": req.FinderUserName,
			"channels_feed_id": req.ChannelsFeedID,
			"web_url":          req.WebUrl,
		}

		err := db.DB.Model(&models.Drama{}).Where("id = ?", req.ID).Updates(updateData).Error
		if err != nil {
			ctx.StatusCode(iris.StatusInternalServerError)
			ctx.JSON(iris.Map{"code": 500, "msg": "更新短剧信息失败: " + err.Error()})
			return
		}

		ctx.JSON(iris.Map{"code": 0, "msg": "短剧信息及视频号参数已更新"})
	})

	// 4. 多小程序管理: 获取小程序列表
	adminParty.Get("/apps", func(ctx iris.Context) {
		apps, err := sduiService.ListApps()
		if err != nil {
			ctx.StatusCode(iris.StatusInternalServerError)
			ctx.JSON(iris.Map{"code": 500, "msg": "获取小程序列表失败: " + err.Error()})
			return
		}
		ctx.JSON(iris.Map{"code": 0, "msg": "success", "data": apps})
	})

	// 5. 多小程序管理: 新增或更新小程序配置
	adminParty.Post("/apps", middleware.RequireAdminRole("super_admin", "admin"), func(ctx iris.Context) {
		var input struct {
			AppID                string `json:"app_id"`
			AppSecret            string `json:"app_secret"`
			AppName              string `json:"app_name"`
			CurrentPage          string `json:"current_page"`
			ReleaseMode          string `json:"release_mode"`
			FallbackPageID       string `json:"fallback_page_id"`
			CosCdnUrl            string `json:"cos_cdn_url"`
			PaymentMchID         string `json:"payment_mch_id"`
			PaymentMchSerialNo   string `json:"payment_mch_serial_no"`
			PaymentAPIv3Key      string `json:"payment_api_v3_key"`
			PaymentPrivateKey    string `json:"payment_private_key"`
			TencentMapKey        string `json:"tencent_map_key"`
			SubscribeTemplateIDs string `json:"subscribe_template_ids"`
			AdUnitIDs            string `json:"ad_unit_ids"`
		}
		if err := ctx.ReadJSON(&input); err != nil || input.AppID == "" {
			ctx.StatusCode(iris.StatusBadRequest)
			ctx.JSON(iris.Map{"code": 400, "msg": "小程序参数不合法"})
			return
		}
		if input.CosCdnUrl != "" {
			cdnURL, err := url.Parse(strings.TrimRight(strings.TrimSpace(input.CosCdnUrl), "/"))
			if err != nil || cdnURL.Scheme != "https" || cdnURL.Host == "" || cdnURL.RawQuery != "" || cdnURL.Fragment != "" {
				ctx.StatusCode(iris.StatusBadRequest)
				ctx.JSON(iris.Map{"code": 400, "msg": "图片 CDN 必须是无查询参数的 HTTPS 根地址"})
				return
			}
			input.CosCdnUrl = strings.TrimRight(strings.TrimSpace(input.CosCdnUrl), "/")
		}
		app := models.MiniApp{AppID: input.AppID, AppSecret: input.AppSecret, AppName: input.AppName, CurrentPage: input.CurrentPage, ReleaseMode: input.ReleaseMode, FallbackPageID: input.FallbackPageID, CosCdnUrl: input.CosCdnUrl, PaymentMchID: input.PaymentMchID, PaymentMchSerialNo: input.PaymentMchSerialNo, PaymentAPIv3Key: input.PaymentAPIv3Key, PaymentPrivateKey: input.PaymentPrivateKey, TencentMapKey: input.TencentMapKey, SubscribeTemplateIDs: input.SubscribeTemplateIDs, AdUnitIDs: input.AdUnitIDs}
		if err := sduiService.SaveApp(&app); err != nil {
			ctx.StatusCode(iris.StatusInternalServerError)
			ctx.JSON(iris.Map{"code": 500, "msg": "保存小程序失败: " + err.Error()})
			return
		}
		ctx.JSON(iris.Map{"code": 0, "msg": "小程序配置已保存"})
	})

	// 多小程序管理: 删除小程序 (受角色鉴权、显式确认与依赖数据守卫约束)
	adminParty.Delete("/apps/{app_id:string}", middleware.RequireAdminRole("super_admin", "admin"), func(ctx iris.Context) {
		appID := strings.TrimSpace(ctx.Params().Get("app_id"))
		if appID == "" {
			appID = strings.TrimSpace(ctx.URLParam("app_id"))
		}
		if appID == "" || ctx.URLParam("confirmed") != "true" {
			ctx.StatusCode(iris.StatusBadRequest)
			ctx.JSON(iris.Map{"code": 400, "msg": "删除小程序必须提供 app_id 且显式确认 confirmed=true"})
			return
		}
		if err := sduiService.DeleteApp(appID); err != nil {
			ctx.StatusCode(iris.StatusBadRequest)
			ctx.JSON(iris.Map{"code": 400, "msg": err.Error()})
			return
		}
		ctx.JSON(iris.Map{"code": 0, "msg": "小程序已删除"})
	})

	// 通用能力平台：读取指定 AppID 的公共能力注册与租户状态。
	adminParty.Get("/capabilities", func(ctx iris.Context) {
		appID := strings.TrimSpace(ctx.URLParam("app_id"))
		capabilities, err := services.ListAppCapabilities(appID)
		if err != nil {
			ctx.StatusCode(iris.StatusBadRequest)
			ctx.JSON(iris.Map{"code": 400, "msg": err.Error()})
			return
		}
		ctx.JSON(iris.Map{"code": 0, "msg": "success", "data": capabilities})
	})
	adminParty.Get("/production-readiness", func(ctx iris.Context) {
		report, err := services.CheckProductionReadiness(ctx.URLParam("app_id"), config.Cfg)
		if err != nil {
			ctx.StatusCode(iris.StatusBadRequest)
			_ = ctx.JSON(iris.Map{"code": 400, "msg": err.Error()})
			return
		}
		_ = ctx.JSON(iris.Map{"code": 0, "data": report})
	})

	// 通用能力平台：原子配置单项能力并写入审计。
	adminParty.Post("/capability", middleware.RequireAdminRole("super_admin", "admin"), func(ctx iris.Context) {
		var req ConfigureCapabilityReq
		if err := ctx.ReadJSON(&req); err != nil || strings.TrimSpace(req.AppID) == "" || strings.TrimSpace(req.Capability) == "" {
			ctx.StatusCode(iris.StatusBadRequest)
			ctx.JSON(iris.Map{"code": 400, "msg": "能力配置参数不完整"})
			return
		}
		if req.Config.State == "enabled" && !req.Confirmed {
			ctx.StatusCode(iris.StatusBadRequest)
			ctx.JSON(iris.Map{"code": 400, "msg": "启用能力必须人工确认 confirmed=true"})
			return
		}
		operator := ctx.Values().GetStringDefault("admin_username", "admin")
		if err := services.ConfigureAppCapability(req.AppID, req.Capability, req.Config, operator); err != nil {
			ctx.StatusCode(iris.StatusBadRequest)
			ctx.JSON(iris.Map{"code": 400, "msg": err.Error()})
			return
		}
		ctx.JSON(iris.Map{"code": 0, "msg": "能力配置已更新"})
	})

	// WebView 注册表：按 AppID 管理已审核 HTTPS 地址、url_key、用途、版本和启停状态。
	adminParty.Get("/webviews", func(ctx iris.Context) {
		appID := strings.TrimSpace(ctx.URLParam("app_id"))
		entries, err := services.ListWebViews(appID)
		if err != nil {
			ctx.StatusCode(iris.StatusBadRequest)
			ctx.JSON(iris.Map{"code": 400, "msg": err.Error()})
			return
		}
		ctx.JSON(iris.Map{"code": 0, "data": entries})
	})
	adminParty.Post("/webviews", middleware.RequireAdminRole("super_admin", "admin"), func(ctx iris.Context) {
		var req struct {
			AppID   string                  `json:"app_id"`
			Entries []services.WebViewEntry `json:"entries"`
		}
		if err := ctx.ReadJSON(&req); err != nil || strings.TrimSpace(req.AppID) == "" {
			ctx.StatusCode(iris.StatusBadRequest)
			ctx.JSON(iris.Map{"code": 400, "msg": "WebView 注册参数不完整"})
			return
		}
		if err := services.SaveWebViews(req.AppID, req.Entries); err != nil {
			ctx.StatusCode(iris.StatusBadRequest)
			ctx.JSON(iris.Map{"code": 400, "msg": err.Error()})
			return
		}
		ctx.JSON(iris.Map{"code": 0, "msg": "WebView 注册表已保存", "data": req.Entries})
	})

	// 商品管理：商品和金额只由后台配置，客户端不得传入金额。
	adminParty.Get("/products", func(ctx iris.Context) {
		appID := strings.TrimSpace(ctx.URLParam("app_id"))
		var products []models.Product
		if err := db.DB.Where("app_id = ?", appID).Order("id asc").Find(&products).Error; err != nil {
			ctx.StatusCode(iris.StatusInternalServerError)
			ctx.JSON(iris.Map{"code": 500, "msg": "获取商品失败: " + err.Error()})
			return
		}
		ctx.JSON(iris.Map{"code": 0, "data": products})
	})
	adminParty.Post("/products", middleware.RequireAdminRole("super_admin", "admin"), func(ctx iris.Context) {
		var product models.Product
		if err := ctx.ReadJSON(&product); err != nil || product.AppID == "" || product.SKU == "" || product.Name == "" || product.PriceFen <= 0 {
			ctx.StatusCode(iris.StatusBadRequest)
			ctx.JSON(iris.Map{"code": 400, "msg": "商品参数不完整或金额无效"})
			return
		}
		if product.Status == "" {
			product.Status = models.ProductStatusActive
		}
		if product.Status != models.ProductStatusActive && product.Status != models.ProductStatusInactive {
			ctx.StatusCode(iris.StatusBadRequest)
			ctx.JSON(iris.Map{"code": 400, "msg": "商品状态无效"})
			return
		}
		product.CreatedAt = time.Now()
		product.UpdatedAt = time.Now()
		if err := db.DB.Where("app_id = ? AND sku = ?", product.AppID, product.SKU).Assign(map[string]interface{}{"name": product.Name, "description": product.Description, "price_fen": product.PriceFen, "status": product.Status, "updated_at": product.UpdatedAt}).FirstOrCreate(&product).Error; err != nil {
			ctx.StatusCode(iris.StatusInternalServerError)
			ctx.JSON(iris.Map{"code": 500, "msg": "保存商品失败: " + err.Error()})
			return
		}
		ctx.JSON(iris.Map{"code": 0, "data": product})
	})

	// 通用能力沙箱：管理后台可查看并执行本地动作，便于验收状态机与幂等结果。
	adminParty.Get("/operations", func(ctx iris.Context) {
		appID := strings.TrimSpace(ctx.URLParam("app_id"))
		if appID == "" {
			ctx.StatusCode(iris.StatusBadRequest)
			_ = ctx.JSON(iris.Map{"code": 400, "msg": "app_id 不能为空"})
			return
		}
		var rows []models.PlatformOperation
		query := db.DB.Where("app_id = ?", appID).Order("updated_at desc")
		if endpoint := strings.TrimSpace(ctx.URLParam("endpoint")); endpoint != "" {
			query = query.Where("kind = ?", endpoint)
		}
		if err := query.Limit(100).Find(&rows).Error; err != nil {
			ctx.StatusCode(iris.StatusInternalServerError)
			_ = ctx.JSON(iris.Map{"code": 500, "msg": "读取通用能力操作失败: " + err.Error()})
			return
		}
		ctx.JSON(iris.Map{"code": 0, "data": rows})
	})
	adminParty.Post("/operations/execute", middleware.RequireAdminRole("super_admin", "admin"), func(ctx iris.Context) {
		var req struct {
			AppID          string                 `json:"app_id"`
			Endpoint       string                 `json:"endpoint"`
			OpenID         string                 `json:"open_id"`
			Payload        map[string]interface{} `json:"payload"`
			IdempotencyKey string                 `json:"idempotency_key"`
		}
		if err := ctx.ReadJSON(&req); err != nil || strings.TrimSpace(req.AppID) == "" || strings.TrimSpace(req.Endpoint) == "" {
			ctx.StatusCode(iris.StatusBadRequest)
			_ = ctx.JSON(iris.Map{"code": 400, "msg": "app_id 和 endpoint 不能为空"})
			return
		}
		openID := strings.TrimSpace(req.OpenID)
		if openID == "" {
			openID = "admin_sandbox"
		}
		result, err := services.NewActionEndpointService().ExecuteActionEndpoint(req.AppID, openID, req.Endpoint, req.Payload, req.IdempotencyKey)
		if err != nil {
			ctx.StatusCode(iris.StatusBadRequest)
			_ = ctx.JSON(iris.Map{"code": 400, "msg": err.Error()})
			return
		}
		ctx.JSON(iris.Map{"code": 0, "data": result})
	})
	adminParty.Post("/payment/sandbox", middleware.RequireAdminRole("super_admin", "admin"), func(ctx iris.Context) {
		if config.Cfg != nil && config.Cfg.IsProduction() {
			ctx.StatusCode(iris.StatusNotFound)
			_ = ctx.JSON(iris.Map{"code": 404, "msg": "生产环境不开放支付沙箱"})
			return
		}
		var req struct {
			AppID          string `json:"app_id"`
			UserID         int64  `json:"user_id"`
			OpenID         string `json:"open_id"`
			SKU            string `json:"sku"`
			OutTradeNo     string `json:"out_trade_no"`
			Operation      string `json:"operation"`
			IdempotencyKey string `json:"idempotency_key"`
		}
		if err := ctx.ReadJSON(&req); err != nil || req.AppID == "" || req.UserID <= 0 || req.Operation == "" {
			ctx.StatusCode(iris.StatusBadRequest)
			_ = ctx.JSON(iris.Map{"code": 400, "msg": "app_id、user_id 和 operation 不能为空"})
			return
		}
		service := services.NewPaymentService()
		if strings.EqualFold(req.Operation, "create") {
			if req.OpenID == "" {
				req.OpenID = fmt.Sprintf("admin-user-%d", req.UserID)
			}
			order, err := service.CreateSandboxOrder(req.AppID, req.UserID, req.OpenID, req.SKU, req.IdempotencyKey)
			if err != nil {
				ctx.StatusCode(iris.StatusBadRequest)
				_ = ctx.JSON(iris.Map{"code": 400, "msg": err.Error()})
				return
			}
			ctx.JSON(iris.Map{"code": 0, "data": order})
			return
		}
		if req.OutTradeNo == "" {
			ctx.StatusCode(iris.StatusBadRequest)
			_ = ctx.JSON(iris.Map{"code": 400, "msg": "out_trade_no 不能为空"})
			return
		}
		order, err := service.ApplySandboxTransition(req.AppID, req.UserID, req.OutTradeNo, req.Operation)
		if err != nil {
			ctx.StatusCode(iris.StatusBadRequest)
			_ = ctx.JSON(iris.Map{"code": 400, "msg": err.Error()})
			return
		}
		ctx.JSON(iris.Map{"code": 0, "data": order})
	})

	// 6. 动态页面管理: 获取指定小程序的全部页面
	adminParty.Get("/pages", func(ctx iris.Context) {
		appID := ctx.URLParam("app_id")
		pages, err := sduiService.ListPages(appID)
		if err != nil {
			ctx.StatusCode(iris.StatusInternalServerError)
			ctx.JSON(iris.Map{"code": 500, "msg": "获取页面列表失败: " + err.Error()})
			return
		}
		ctx.JSON(iris.Map{"code": 0, "msg": "success", "data": pages})
	})

	// 7. 动态页面管理: 获取单个页面原始协议
	adminParty.Get("/page", func(ctx iris.Context) {
		appID := ctx.URLParam("app_id")
		pageID := ctx.URLParam("page_id")
		page, err := sduiService.GetRawPage(appID, pageID)
		if err != nil {
			ctx.StatusCode(iris.StatusNotFound)
			ctx.JSON(iris.Map{"code": 404, "msg": "未找到指定页面: " + err.Error()})
			return
		}
		ctx.JSON(iris.Map{"code": 0, "msg": "success", "data": page})
	})

	// 8. 动态页面管理: 获取单个页面草稿箱协议
	adminParty.Get("/page/draft", func(ctx iris.Context) {
		appID := ctx.URLParam("app_id")
		pageID := ctx.URLParam("page_id")
		draft, err := sduiService.GetRawDraft(appID, pageID)
		if err != nil {
			ctx.StatusCode(iris.StatusNotFound)
			ctx.JSON(iris.Map{"code": 404, "msg": "未找到指定草稿: " + err.Error()})
			return
		}
		ctx.JSON(iris.Map{"code": 0, "msg": "success", "data": draft})
	})

	// 9. 动态页面管理: 保存草稿协议或执行受控发布 (受角色鉴权与人工确认门禁严格约束)
	adminParty.Post("/page", func(ctx iris.Context) {
		var req SavePageAdminReq
		if err := ctx.ReadJSON(&req); err != nil || req.AppID == "" || req.PageID == "" {
			ctx.StatusCode(iris.StatusBadRequest)
			ctx.JSON(iris.Map{"code": 400, "msg": "页面参数不合法"})
			return
		}
		// page_id 统一小写规范化，保证 MySQL 与 PostgreSQL 下 (app_id, page_id) 唯一语义一致
		req.PageID = strings.ToLower(strings.TrimSpace(req.PageID))

		operator := ctx.Values().GetString("admin_username")
		if operator == "" {
			operator = "admin"
		}

		// A. 默认流程: 存为草稿 (无发布风险，普通 editor 可执行)
		if !req.Publish {
			draft := models.DynamicPageDraft{
				AppID:        req.AppID,
				PageID:       req.PageID,
				Revision:     req.Revision,
				Status:       "draft",
				Hidden:       req.Hidden,
				Title:        req.Title,
				BusinessType: req.BusinessType,
				Intent:       req.Intent,
				Theme:        req.Theme,
				AccentColor:  req.AccentColor,
				RequireAuth:  req.RequireAuth,
				ShareConfig:  req.ShareConfig,
				LayoutConfig: req.LayoutConfig,
				Blocks:       req.Blocks,
				DataSources:  req.DataSources,
				Keyword:      req.Keyword,
				Source:       req.Source,
				CampaignID:   req.CampaignID,
				ExpiresAt:    req.ExpiresAt,
				UpdatedBy:    operator,
			}
			if err := sduiService.SaveDraftWithAudit(&draft, operator, req.ExpectedRevision); err != nil {
				ctx.StatusCode(iris.StatusInternalServerError)
				ctx.JSON(iris.Map{"code": 500, "msg": "保存草稿失败: " + err.Error()})
				return
			}
			ctx.JSON(iris.Map{"code": 0, "msg": "页面协议已成功保存至草稿箱", "data": draft})
			return
		}

		// B. 发布流程: 执行双重严格门禁 (角色权限 + 显式人工确认 + 乐观锁 CAS)
		userRole := ctx.Values().GetString("admin_role")
		if userRole != "super_admin" && userRole != "admin" {
			ctx.StatusCode(iris.StatusForbidden)
			ctx.JSON(iris.Map{"code": 403, "msg": "【权限不足】当前账户角色无 release 权限，禁止直接发布线上页面，请提交管理员审批"})
			return
		}

		if !req.Confirmed {
			ctx.StatusCode(iris.StatusBadRequest)
			ctx.JSON(iris.Map{"code": 400, "msg": "【发布门禁拦截】必须由人工审核通过并在参数中显式确认 confirmed: true 方可发布上线"})
			return
		}

		targetPage := req.DynamicPage
		targetPage.Status = "published"
		if err := sduiService.SavePageWithAudit(&targetPage, operator, req.Remark, req.ExpectedRevision); err != nil {
			ctx.StatusCode(iris.StatusInternalServerError)
			ctx.JSON(iris.Map{"code": 500, "msg": "发布动态页面失败: " + err.Error()})
			return
		}
		ctx.JSON(iris.Map{"code": 0, "msg": "页面协议已成功发布上线", "data": targetPage})
	})

	// 10. 动态页面管理: 显式发布草稿箱页面至线上 (受 release 角色权限与 confirmed 门禁保护)
	adminParty.Post("/page/publish", middleware.RequireAdminRole("super_admin", "admin"), func(ctx iris.Context) {
		var req PublishPageDraftReq
		if err := ctx.ReadJSON(&req); err != nil || req.AppID == "" || req.PageID == "" {
			ctx.StatusCode(iris.StatusBadRequest)
			ctx.JSON(iris.Map{"code": 400, "msg": "请求参数不合法"})
			return
		}

		if !req.Confirmed {
			ctx.StatusCode(iris.StatusBadRequest)
			ctx.JSON(iris.Map{"code": 400, "msg": "【发布门禁拦截】必须人工确认发布 confirmed: true"})
			return
		}

		operator := ctx.Values().GetString("admin_username")
		if operator == "" {
			operator = "admin"
		}

		publishedPage, err := sduiService.PublishDraftWithRevision(req.AppID, req.PageID, operator, req.Remark, req.ExpectedRevision)
		if err != nil {
			ctx.StatusCode(iris.StatusInternalServerError)
			ctx.JSON(iris.Map{"code": 500, "msg": "发布草稿失败: " + err.Error()})
			return
		}

		ctx.JSON(iris.Map{
			"code": 0,
			"msg":  "草稿已成功发布生效",
			"data": publishedPage,
		})
	})

	// 11. 动态页面管理: 设为线上当前激活主页
	adminParty.Post("/page/set_current", middleware.RequireAdminRole("super_admin", "admin"), func(ctx iris.Context) {
		var req SetCurrentPageReq
		if err := ctx.ReadJSON(&req); err != nil || req.AppID == "" || req.PageID == "" {
			ctx.StatusCode(iris.StatusBadRequest)
			ctx.JSON(iris.Map{"code": 400, "msg": "请求参数不完整"})
			return
		}
		if err := sduiService.SetCurrentPage(req.AppID, req.PageID); err != nil {
			ctx.StatusCode(iris.StatusInternalServerError)
			ctx.JSON(iris.Map{"code": 500, "msg": "设置主页失败: " + err.Error()})
			return
		}
		ctx.JSON(iris.Map{"code": 0, "msg": "已成功设为线上主页"})
	})

	// 12. 行业模板库: 获取可用模板列表
	adminParty.Get("/templates", func(ctx iris.Context) {
		appID := ctx.URLParam("app_id")
		bType := ctx.URLParam("business_type")
		templates, err := templateService.ListTemplates(appID, bType)
		if err != nil {
			ctx.StatusCode(iris.StatusInternalServerError)
			ctx.JSON(iris.Map{"code": 500, "msg": "获取模板列表失败: " + err.Error()})
			return
		}
		ctx.JSON(iris.Map{
			"code": 0,
			"msg":  "success",
			"data": templates,
		})
	})

	// 12.1 行业模板库: 读取内置模板或指定小程序内的用户模板。
	adminParty.Get("/templates/{template_id:string}", func(ctx iris.Context) {
		template, err := templateService.GetTemplate(ctx.URLParam("app_id"), ctx.Params().Get("template_id"))
		if err != nil {
			ctx.StatusCode(iris.StatusNotFound)
			ctx.JSON(iris.Map{"code": 404, "msg": err.Error()})
			return
		}
		ctx.JSON(iris.Map{"code": 0, "msg": "success", "data": template})
	})

	// 12.2 行业模板库: 新建或更新当前小程序的用户模板。
	adminParty.Post("/templates", func(ctx iris.Context) {
		var raw json.RawMessage
		if err := ctx.ReadJSON(&raw); err != nil {
			ctx.StatusCode(iris.StatusBadRequest)
			ctx.JSON(iris.Map{"code": 400, "msg": "模板 JSON 无效"})
			return
		}
		if err := services.ValidateSDUIStyleJSON(raw); err != nil {
			ctx.StatusCode(iris.StatusBadRequest)
			ctx.JSON(iris.Map{"code": 400, "msg": err.Error()})
			return
		}
		var req SaveTemplateReq
		if err := json.Unmarshal(raw, &req); err != nil {
			ctx.StatusCode(iris.StatusBadRequest)
			ctx.JSON(iris.Map{"code": 400, "msg": "模板参数无效: " + err.Error()})
			return
		}
		operator := ctx.Values().GetString("admin_username")
		template, err := templateService.SaveCustomTemplate(&req.SDUITemplate, operator, req.ExpectedRevision)
		if err != nil {
			ctx.StatusCode(iris.StatusBadRequest)
			ctx.JSON(iris.Map{"code": 400, "msg": "保存模板失败: " + err.Error()})
			return
		}
		ctx.JSON(iris.Map{"code": 0, "msg": "模板已保存", "data": template})
	})

	// 12.3 行业模板库: 按版本删除用户模板，内置模板不可删除。
	adminParty.Delete("/templates/{template_id:string}", func(ctx iris.Context) {
		expectedRevision, err := ctx.URLParamInt("expected_revision")
		if err != nil {
			ctx.StatusCode(iris.StatusBadRequest)
			ctx.JSON(iris.Map{"code": 400, "msg": "expected_revision 必须为正整数"})
			return
		}
		if err := templateService.DeleteCustomTemplate(ctx.URLParam("app_id"), ctx.Params().Get("template_id"), expectedRevision); err != nil {
			ctx.StatusCode(iris.StatusBadRequest)
			ctx.JSON(iris.Map{"code": 400, "msg": "删除模板失败: " + err.Error()})
			return
		}
		ctx.JSON(iris.Map{"code": 0, "msg": "模板已删除"})
	})

	// 13. 行业模板库: 一键套用模板至页面草稿箱 (严格仅存草稿，杜绝直接发布线上表)
	adminParty.Post("/templates/apply", func(ctx iris.Context) {
		var req ApplyTemplateReq
		if err := ctx.ReadJSON(&req); err != nil || req.TemplateID == "" || req.AppID == "" || req.PageID == "" {
			ctx.StatusCode(iris.StatusBadRequest)
			ctx.JSON(iris.Map{"code": 400, "msg": "请完整提供 template_id, app_id 与 page_id"})
			return
		}
		// page_id 统一小写规范化，保证 MySQL 与 PostgreSQL 下 (app_id, page_id) 唯一语义一致
		req.PageID = strings.ToLower(strings.TrimSpace(req.PageID))

		page, err := templateService.ApplyTemplateToPage(req.TemplateID, req.AppID, req.PageID, req.Title)
		if err != nil {
			ctx.StatusCode(iris.StatusInternalServerError)
			ctx.JSON(iris.Map{"code": 500, "msg": "套用模板失败: " + err.Error()})
			return
		}

		operator := ctx.Values().GetString("admin_username")
		if operator == "" {
			operator = "admin"
		}

		// 严格安全合规: 套用模板仅派生保存至草稿箱，绝不直接写线上表
		draft := models.DynamicPageDraft{
			AppID:        page.AppID,
			PageID:       page.PageID,
			Status:       "draft",
			Hidden:       page.Hidden,
			Title:        page.Title,
			BusinessType: page.BusinessType,
			Intent:       page.Intent,
			Theme:        page.Theme,
			AccentColor:  page.AccentColor,
			RequireAuth:  page.RequireAuth,
			ShareConfig:  page.ShareConfig,
			LayoutConfig: page.LayoutConfig,
			Blocks:       page.Blocks,
			DataSources:  page.DataSources,
			Keyword:      page.Keyword,
			Source:       page.Source,
			CampaignID:   page.CampaignID,
			ExpiresAt:    page.ExpiresAt,
			UpdatedBy:    operator,
		}

		if err := sduiService.SaveDraftWithAudit(&draft, operator, 0); err != nil {
			ctx.StatusCode(iris.StatusInternalServerError)
			ctx.JSON(iris.Map{"code": 500, "msg": "套用模板保存草稿失败: " + err.Error()})
			return
		}

		ctx.JSON(iris.Map{
			"code": 0,
			"msg":  "模板套用成功，已保存至草稿箱，请核验无误后提交发布",
			"data": draft,
		})
	})

	// 12. 视觉分享: 一键为页面生成标准微信分享卡片并回写更新配置
	adminParty.Post("/page/generate_share_card", middleware.RequireAdminRole("super_admin", "admin", "editor"), func(ctx iris.Context) {
		var req GenerateShareCardReq
		if err := ctx.ReadJSON(&req); err != nil || req.AppID == "" || req.PageID == "" {
			ctx.StatusCode(iris.StatusBadRequest)
			ctx.JSON(iris.Map{"code": 400, "msg": "请求参数不完整"})
			return
		}

		host := strings.TrimSpace(req.Host)
		if host != "" {
			parsedHost, parseErr := url.Parse(host)
			if parseErr != nil || parsedHost.Scheme != "https" || strings.TrimSpace(parsedHost.Host) == "" ||
				(parsedHost.Path != "" && parsedHost.Path != "/") || parsedHost.RawQuery != "" || parsedHost.Fragment != "" ||
				parsedHost.User != nil {
				ctx.StatusCode(iris.StatusBadRequest)
				ctx.JSON(iris.Map{"code": 400, "msg": "host 必须为合法的 HTTPS 根地址（例如 https://example.com）"})
				return
			}
			host = "https://" + parsedHost.Host
		} else {
			host = ctx.Host()
			if !strings.HasPrefix(host, "http://") && !strings.HasPrefix(host, "https://") {
				scheme := "http://"
				if ctx.Request().TLS != nil {
					scheme = "https://"
				}
				host = scheme + host
			}
		}

		shareCardService := services.NewShareCardService()
		if err := shareCardService.AutoUpdatePageShareConfig(req.AppID, req.PageID, host); err != nil {
			ctx.StatusCode(iris.StatusInternalServerError)
			ctx.JSON(iris.Map{"code": 500, "msg": "生成分享卡片失败: " + err.Error()})
			return
		}

		cardURL := fmt.Sprintf("%s/api/v1/share/card?app_id=%s&page_id=%s&type=app_message", host, req.AppID, req.PageID)
		ctx.JSON(iris.Map{
			"code": 0,
			"msg":  "微信 5:4 分享卡片已自动生成并保存",
			"data": iris.Map{
				"card_url": cardURL,
			},
		})
	})

	// 13. 版本管理: 获取指定动态页面的历史版本快照
	adminParty.Get("/page/revisions", func(ctx iris.Context) {
		appID := ctx.URLParam("app_id")
		pageID := ctx.URLParam("page_id")
		revs, err := sduiService.ListPageRevisions(appID, pageID)
		if err != nil {
			ctx.StatusCode(iris.StatusInternalServerError)
			ctx.JSON(iris.Map{"code": 500, "msg": "获取版本快照列表失败: " + err.Error()})
			return
		}
		ctx.JSON(iris.Map{
			"code": 0,
			"msg":  "success",
			"data": revs,
		})
	})

	// 14. 版本管理: 一键原子回滚至历史版本
	adminParty.Post("/page/rollback", middleware.RequireAdminRole("super_admin", "admin"), func(ctx iris.Context) {
		var req RollbackPageReq
		if err := ctx.ReadJSON(&req); err != nil || req.AppID == "" || req.PageID == "" || req.TargetRevision <= 0 {
			ctx.StatusCode(iris.StatusBadRequest)
			ctx.JSON(iris.Map{"code": 400, "msg": "请求参数不完整"})
			return
		}
		if !req.Confirmed {
			ctx.StatusCode(iris.StatusBadRequest)
			ctx.JSON(iris.Map{"code": 400, "msg": "回滚线上版本必须传入 confirmed=true 二次确认"})
			return
		}

		newPage, err := sduiService.RollbackPageRevision(req.AppID, req.PageID, req.TargetRevision)
		if err != nil {
			ctx.StatusCode(iris.StatusInternalServerError)
			ctx.JSON(iris.Map{"code": 500, "msg": "回滚失败: " + err.Error()})
			return
		}

		ctx.JSON(iris.Map{
			"code": 0,
			"msg":  fmt.Sprintf("页面已成功原子回滚至版本 v%d，新版本已发布生效", req.TargetRevision),
			"data": newPage,
		})
	})

	// 15. 自动化编排: 协议强校验器 (Validate)
	adminParty.Post("/page/validate", func(ctx iris.Context) {
		var page models.DynamicPage
		if err := ctx.ReadJSON(&page); err != nil {
			ctx.StatusCode(iris.StatusBadRequest)
			ctx.JSON(iris.Map{"code": 400, "msg": "协议反序列化失败: " + err.Error()})
			return
		}

		report := services.ValidateDynamicPageForRelease(&page)
		ctx.JSON(iris.Map{
			"code": 0,
			"msg":  "校验完成",
			"data": report,
		})
	})

	// 16. 自动化编排: 受控 JSON Patch 局部更新
	adminParty.Post("/page/patch", middleware.RequireAdminRole("super_admin", "admin", "editor"), func(ctx iris.Context) {
		var req PatchPageReq
		if err := ctx.ReadJSON(&req); err != nil || req.AppID == "" || req.PageID == "" || len(req.Ops) == 0 {
			ctx.StatusCode(iris.StatusBadRequest)
			ctx.JSON(iris.Map{"code": 400, "msg": "请求入参不合法"})
			return
		}

		patchedPage, err := services.PatchDynamicPage(req.AppID, req.PageID, req.Ops)
		if err != nil {
			ctx.StatusCode(iris.StatusInternalServerError)
			ctx.JSON(iris.Map{"code": 500, "msg": "应用补丁失败: " + err.Error()})
			return
		}

		ctx.JSON(iris.Map{
			"code": 0,
			"msg":  "补丁已成功应用到草稿",
			"data": patchedPage,
		})
	})

	// 17. 受控上游连接器配置：读取脱敏后的租户上游配置
	adminParty.Get("/upstreams", func(ctx iris.Context) {
		appID := strings.TrimSpace(ctx.URLParam("app_id"))
		if appID == "" {
			ctx.StatusCode(iris.StatusBadRequest)
			ctx.JSON(iris.Map{"code": 400, "msg": "app_id 不能为空"})
			return
		}
		upstreams, err := services.ListUpstreamsMasked(appID)
		if err != nil {
			ctx.StatusCode(iris.StatusInternalServerError)
			ctx.JSON(iris.Map{"code": 500, "msg": err.Error()})
			return
		}
		ctx.JSON(iris.Map{"code": 0, "msg": "success", "data": upstreams})
	})

	// 18. 受控上游连接器配置：保存租户上游配置（需人工 confirmed=true）
	adminParty.Post("/upstreams", middleware.RequireAdminRole("super_admin", "admin"), func(ctx iris.Context) {
		var req struct {
			AppID     string                                `json:"app_id"`
			Upstreams map[string]services.APIUpstreamConfig `json:"upstreams"`
			Confirmed bool                                  `json:"confirmed"`
		}
		if err := ctx.ReadJSON(&req); err != nil || strings.TrimSpace(req.AppID) == "" {
			ctx.StatusCode(iris.StatusBadRequest)
			ctx.JSON(iris.Map{"code": 400, "msg": "请求参数不完整，app_id 不能为空"})
			return
		}
		if !req.Confirmed {
			ctx.StatusCode(iris.StatusBadRequest)
			ctx.JSON(iris.Map{"code": 400, "msg": "保存上游配置必须传入 confirmed=true 二次确认"})
			return
		}
		operator := ctx.Values().GetString("admin_username")
		if err := services.SaveUpstreams(req.AppID, req.Upstreams, operator); err != nil {
			ctx.StatusCode(iris.StatusBadRequest)
			ctx.JSON(iris.Map{"code": 400, "msg": err.Error()})
			return
		}
		masked, _ := services.ListUpstreamsMasked(req.AppID)
		ctx.JSON(iris.Map{"code": 0, "msg": "上游配置已保存", "data": masked})
	})

	// 19. 租户主题设计令牌配置：读取与保存
	adminParty.Get("/theme-tokens", func(ctx iris.Context) {
		appID := strings.TrimSpace(ctx.URLParam("app_id"))
		if appID == "" {
			ctx.StatusCode(iris.StatusBadRequest)
			ctx.JSON(iris.Map{"code": 400, "msg": "app_id 不能为空"})
			return
		}
		tokens, err := services.GetTenantThemeTokens(appID)
		if err != nil {
			ctx.StatusCode(iris.StatusInternalServerError)
			ctx.JSON(iris.Map{"code": 500, "msg": err.Error()})
			return
		}
		ctx.JSON(iris.Map{"code": 0, "msg": "success", "data": tokens})
	})

	adminParty.Post("/theme-tokens", middleware.RequireAdminRole("super_admin", "admin"), func(ctx iris.Context) {
		var req struct {
			AppID       string            `json:"app_id"`
			ThemeTokens map[string]string `json:"theme_tokens"`
			Confirmed   bool              `json:"confirmed"`
		}
		if err := ctx.ReadJSON(&req); err != nil || strings.TrimSpace(req.AppID) == "" {
			ctx.StatusCode(iris.StatusBadRequest)
			ctx.JSON(iris.Map{"code": 400, "msg": "请求参数不完整，app_id 不能为空"})
			return
		}
		if !req.Confirmed {
			ctx.StatusCode(iris.StatusBadRequest)
			ctx.JSON(iris.Map{"code": 400, "msg": "保存主题令牌必须传入 confirmed=true 二次确认"})
			return
		}
		if err := services.SaveTenantThemeTokens(req.AppID, req.ThemeTokens); err != nil {
			ctx.StatusCode(iris.StatusBadRequest)
			ctx.JSON(iris.Map{"code": 400, "msg": err.Error()})
			return
		}
		ctx.JSON(iris.Map{"code": 0, "msg": "主题令牌已保存", "data": req.ThemeTokens})
	})

	// 20. 租户全局响应拦截器配置：读取与保存
	adminParty.Get("/response-interceptors", func(ctx iris.Context) {
		appID := strings.TrimSpace(ctx.URLParam("app_id"))
		if appID == "" {
			ctx.StatusCode(iris.StatusBadRequest)
			ctx.JSON(iris.Map{"code": 400, "msg": "app_id 不能为空"})
			return
		}
		interceptors, err := services.GetTenantResponseInterceptors(appID)
		if err != nil {
			ctx.StatusCode(iris.StatusInternalServerError)
			ctx.JSON(iris.Map{"code": 500, "msg": err.Error()})
			return
		}
		ctx.JSON(iris.Map{"code": 0, "msg": "success", "data": interceptors})
	})

	adminParty.Post("/response-interceptors", middleware.RequireAdminRole("super_admin", "admin"), func(ctx iris.Context) {
		var req struct {
			AppID                string                       `json:"app_id"`
			ResponseInterceptors []models.ResponseInterceptor `json:"response_interceptors"`
			Confirmed            bool                         `json:"confirmed"`
		}
		if err := ctx.ReadJSON(&req); err != nil || strings.TrimSpace(req.AppID) == "" {
			ctx.StatusCode(iris.StatusBadRequest)
			ctx.JSON(iris.Map{"code": 400, "msg": "请求参数不完整，app_id 不能为空"})
			return
		}
		if !req.Confirmed {
			ctx.StatusCode(iris.StatusBadRequest)
			ctx.JSON(iris.Map{"code": 400, "msg": "保存响应拦截器必须传入 confirmed=true 二次确认"})
			return
		}
		if err := services.SaveTenantResponseInterceptors(req.AppID, req.ResponseInterceptors); err != nil {
			ctx.StatusCode(iris.StatusBadRequest)
			ctx.JSON(iris.Map{"code": 400, "msg": err.Error()})
			return
		}
		ctx.JSON(iris.Map{"code": 0, "msg": "响应拦截器已保存", "data": req.ResponseInterceptors})
	})

	// 21. SDUI 协议单一事实源注册表：返回全部 Block / Action / StyleUtility / Capability 元数据
	adminParty.Get("/registry", func(ctx iris.Context) {
		ctx.JSON(iris.Map{
			"code": 0,
			"msg":  "success",
			"data": services.ExportRegistrySnapshot(),
		})
	})

	// 22. 上游老 VIP 用户身份映射管理：查询与批量幂等导入
	adminParty.Get("/upstream-users", func(ctx iris.Context) {
		appID := strings.TrimSpace(ctx.URLParam("app_id"))
		if appID == "" {
			ctx.StatusCode(iris.StatusBadRequest)
			ctx.JSON(iris.Map{"code": 400, "msg": "app_id 不能为空"})
			return
		}
		upstream := strings.TrimSpace(ctx.URLParam("upstream"))
		limit, _ := ctx.URLParamInt("limit")
		list, err := services.ListUpstreamUserLinks(appID, upstream, limit)
		if err != nil {
			ctx.StatusCode(iris.StatusInternalServerError)
			ctx.JSON(iris.Map{"code": 500, "msg": err.Error()})
			return
		}
		ctx.JSON(iris.Map{"code": 0, "msg": "success", "data": list})
	})

	adminParty.Post("/upstream-users/import", middleware.RequireAdminRole("super_admin", "admin"), func(ctx iris.Context) {
		var req struct {
			AppID     string                         `json:"app_id"`
			Upstream  string                         `json:"upstream"`
			Users     []services.GTTLegacyUserRecord `json:"users"`
			Confirmed bool                           `json:"confirmed"`
		}
		if err := ctx.ReadJSON(&req); err != nil || strings.TrimSpace(req.AppID) == "" {
			ctx.StatusCode(iris.StatusBadRequest)
			ctx.JSON(iris.Map{"code": 400, "msg": "请求参数不完整，app_id 不能为空"})
			return
		}
		if !req.Confirmed {
			ctx.StatusCode(iris.StatusBadRequest)
			ctx.JSON(iris.Map{"code": 400, "msg": "导入老用户映射必须传入 confirmed=true 二次确认"})
			return
		}
		report, err := services.ImportGTTLegacyUsers(req.AppID, req.Upstream, req.Users)
		if err != nil {
			ctx.StatusCode(iris.StatusBadRequest)
			ctx.JSON(iris.Map{"code": 400, "msg": err.Error()})
			return
		}
		ctx.JSON(iris.Map{"code": 0, "msg": "老用户映射导入完成", "data": report})
	})

	// 23. 歌推推 1:1 模板一键初始化/同步：将租户配置与全量 34 页 SDUI 协议幂等写入数据库
	adminParty.Post("/gtt/bootstrap", middleware.RequireAdminRole("super_admin", "admin"), func(ctx iris.Context) {
		var req struct {
			// 小程序 AppID
			AppID string `json:"app_id"`
			// 歌推推上游服务基础地址（可选，留空使用预设地址）
			GTTBaseURL string `json:"gtt_base_url"`
			// 是否覆盖已存在的页面（默认 false，保护已手改页面）
			Overwrite bool `json:"overwrite"`
			// 覆盖已有页面时必须传入 confirmed=true 二次确认
			Confirmed bool `json:"confirmed"`
		}
		if err := ctx.ReadJSON(&req); err != nil || strings.TrimSpace(req.AppID) == "" {
			ctx.StatusCode(iris.StatusBadRequest)
			ctx.JSON(iris.Map{"code": 400, "msg": "请求参数不完整，app_id 不能为空"})
			return
		}
		if req.Overwrite && !req.Confirmed {
			ctx.StatusCode(iris.StatusBadRequest)
			ctx.JSON(iris.Map{"code": 400, "msg": "覆盖已有页面同步模板必须传入 confirmed=true 二次确认"})
			return
		}
		operator := ctx.Values().GetStringDefault("admin_username", "admin")
		report, err := services.BootstrapGTTTenant(operator, req.AppID, req.GTTBaseURL, req.Overwrite)
		if err != nil {
			ctx.StatusCode(iris.StatusBadRequest)
			ctx.JSON(iris.Map{"code": 400, "msg": "歌推推模板初始化失败: " + err.Error()})
			return
		}
		ctx.JSON(iris.Map{
			"code": 0,
			"msg":  fmt.Sprintf("歌推推模板同步完成：新建 %d 页，更新 %d 页，跳过 %d 页", report.CreatedPages, report.UpdatedPages, report.SkippedPages),
			"data": report,
		})
	})

	// 24. 注册歌推推数据中台业务态与灰度切流运营管理后台 API（/api/v1/admin/gtt/*）
	RegisterGTTAdminRoutes(adminParty)
}
