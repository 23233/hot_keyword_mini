// Package services action_endpoint.go
package services

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"hot_keyword/db"
	"hot_keyword/models"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/23233/ggg/ut"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// anonymousRedeemHourlyLimit 匿名访客单小时跨礼包累计领取上限 (防刷库存兜底频控)
const anonymousRedeemHourlyLimit = 5

// ActionEndpointHandler 受控端点处理函数原型
type ActionEndpointHandler func(appID, openID string, payload map[string]interface{}, idempotencyKey string) (interface{}, error)

// ActionEndpointMeta 端点元信息
type ActionEndpointMeta struct {
	// 端点唯一名称 (如 game.redeem)
	Name string
	// 端点描述
	Description string
	// 是否强制要求用户登录态
	RequireAuth bool
	// 执行处理器
	Handler ActionEndpointHandler
}

// ActionEndpointService 受控业务端点调度服务
type ActionEndpointService struct {
	mu        sync.RWMutex
	endpoints map[string]ActionEndpointMeta
}

// NewActionEndpointService 创建受控业务端点调度服务并初始化注册表
func NewActionEndpointService() *ActionEndpointService {
	s := &ActionEndpointService{
		endpoints: make(map[string]ActionEndpointMeta),
	}

	// 注册官方内置受控端点: 游戏礼包兑换码领取与发放（首发允许匿名访问）
	s.RegisterEndpoint(ActionEndpointMeta{
		Name:        "game.redeem",
		Description: "游戏独家礼包兑换码匿名领取与防超发事务",
		RequireAuth: false,
		Handler:     s.handleGameRedeem,
	})

	// 注册官方内置受控端点: 考分与通用数据查询 (支持免登录或受控查询)
	s.RegisterEndpoint(ActionEndpointMeta{
		Name:        "query.score",
		Description: "官方成绩与通用数据受控查询端点",
		RequireAuth: false,
		Handler:     s.handleQueryScore,
	})

	// 注册官方内置受控端点: 商品评价列表 (公开只读，按 sku/product_id 返回统计)
	s.RegisterEndpoint(ActionEndpointMeta{
		Name:        "review.list",
		Description: "读取商品已发布评价、均分与分布",
		RequireAuth: false,
		Handler:     s.handleReviewList,
	})

	// 注册官方内置受控端点: 购物车服务端报价 (公开只读，忽略客户端金额，按商品配置重算)
	s.RegisterEndpoint(ActionEndpointMeta{
		Name:        "cart.quote",
		Description: "按服务端商品配置重算购物车价格与合计",
		RequireAuth: false,
		Handler:     s.handleCartQuote,
	})

	// 注册官方内置受控端点: 受控内网 BFF 上游连接器调用
	s.RegisterEndpoint(ActionEndpointMeta{
		Name:        "upstream.call",
		Description: "通过租户受控上游白名单代理调用内网业务服务",
		RequireAuth: false,
		Handler:     s.handleUpstreamCall,
	})

	// 注册官方内置受控端点: 微信手机号绑定（支持转发上游或本地受控占位）
	s.RegisterEndpoint(ActionEndpointMeta{
		Name:        "user.bind_phone",
		Description: "处理微信小程序手机号授权绑定与上游同步",
		RequireAuth: true,
		Handler:     s.handleUserBindPhone,
	})

	// 通用领域沙箱端点：用于本地协议、Block、MCP 和微信运行时验收。
	// 这些端点只返回受控状态数据，不连接生产支付、资金、即时通讯或物流服务。
	for _, meta := range []ActionEndpointMeta{
		{Name: "chat.send", Description: "发送聊天消息沙箱动作", RequireAuth: true, Handler: s.handlePlatformSandbox},
		{Name: "chat.poll", Description: "轮询聊天消息沙箱动作", RequireAuth: true, Handler: s.handlePlatformSandbox},
		{Name: "chat.mark_read", Description: "标记聊天已读沙箱动作", RequireAuth: true, Handler: s.handlePlatformSandbox},
		{Name: "chat.connect", Description: "建立聊天连接沙箱动作", RequireAuth: true, Handler: s.handlePlatformSandbox},
		{Name: "chat.upload_media", Description: "上传聊天媒体沙箱动作", RequireAuth: true, Handler: s.handlePlatformSandbox},
		{Name: "media.delete", Description: "删除当前用户媒体沙箱动作", RequireAuth: true, Handler: s.handlePlatformSandbox},
		{Name: "order.create", Description: "创建订单沙箱动作", RequireAuth: true, Handler: s.handlePlatformSandbox},
		{Name: "order.confirm", Description: "确认订单沙箱动作", RequireAuth: true, Handler: s.handlePlatformSandbox},
		{Name: "order.cancel", Description: "取消订单沙箱动作", RequireAuth: true, Handler: s.handlePlatformSandbox},
		{Name: "order.confirm_receipt", Description: "确认收货沙箱动作", RequireAuth: true, Handler: s.handlePlatformSandbox},
		{Name: "logistics.refresh", Description: "刷新物流沙箱动作", RequireAuth: true, Handler: s.handlePlatformSandbox},
		{Name: "after_sale.apply", Description: "申请售后沙箱动作", RequireAuth: true, Handler: s.handlePlatformSandbox},
		{Name: "after_sale.upload_evidence", Description: "上传售后证据沙箱动作", RequireAuth: true, Handler: s.handlePlatformSandbox},
		{Name: "service.accept_task", Description: "斗师接受任务沙箱动作", RequireAuth: true, Handler: s.handlePlatformSandbox},
		{Name: "service.reject_task", Description: "斗师拒绝任务沙箱动作", RequireAuth: true, Handler: s.handlePlatformSandbox},
		{Name: "service.submit_quote", Description: "斗师提交报价沙箱动作", RequireAuth: true, Handler: s.handlePlatformSandbox},
		{Name: "service.update_status", Description: "更新服务状态沙箱动作", RequireAuth: true, Handler: s.handlePlatformSandbox},
		{Name: "membership.open", Description: "开通会员沙箱动作", RequireAuth: true, Handler: s.handlePlatformSandbox},
		{Name: "ads.load", Description: "加载受控广告位沙箱动作", RequireAuth: false, Handler: s.handlePlatformSandbox},
		{Name: "wallet.refresh", Description: "刷新钱包沙箱动作", RequireAuth: true, Handler: s.handlePlatformSandbox},
		{Name: "wallet.withdraw", Description: "申请提现沙箱动作", RequireAuth: true, Handler: s.handlePlatformSandbox},
	} {
		s.RegisterEndpoint(meta)
	}
	for _, name := range []string{"domain.list", "order.list", "service.apply", "service.configure", "service.request", "chat.recall", "media.prepare", "address.list", "address.save", "address.delete", "invoice.get", "invoice.save", "review.submit", "coupon.claim", "coupon.list"} {
		s.RegisterEndpoint(ActionEndpointMeta{Name: name, Description: "通用领域持久化操作", RequireAuth: true, Handler: func(appID, openID string, p map[string]interface{}, key string) (interface{}, error) {
			copy := map[string]interface{}{}
			for k, v := range p {
				copy[k] = v
			}
			copy["_endpoint"] = name
			return s.handlePlatformSandbox(appID, openID, copy, key)
		}})
	}

	return s
}

// RegisterEndpoint 向注册表登记新的受控端点 (防止开放代理攻击)
func (s *ActionEndpointService) RegisterEndpoint(meta ActionEndpointMeta) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.endpoints[meta.Name] = meta
}

// HasEndpoint 判断受控端点是否已登记；供发布门禁与运行时共用同一份注册表。
func (s *ActionEndpointService) HasEndpoint(name string) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	_, ok := s.endpoints[name]
	return ok
}

// 发布门禁始终复用同一份端点注册表，避免每次校验重复构造处理器。
var (
	actionEndpointRegistryOnce sync.Once
	actionEndpointRegistry     *ActionEndpointService
)

// IsRegisteredActionEndpoint 判断端点名称是否已登记，供协议发布校验使用。
func IsRegisteredActionEndpoint(name string) bool {
	actionEndpointRegistryOnce.Do(func() {
		actionEndpointRegistry = NewActionEndpointService()
	})
	return actionEndpointRegistry.HasEndpoint(name)
}

// sanitizeClientPayload 剥离客户端传入 payload 中所有以 _ 开头的内部保留键，防止伪造服务端内部上下文。
func sanitizeClientPayload(payload map[string]interface{}) map[string]interface{} {
	if payload == nil {
		return map[string]interface{}{}
	}
	clean := make(map[string]interface{}, len(payload))
	for k, v := range payload {
		if strings.HasPrefix(strings.TrimSpace(k), "_") {
			continue
		}
		clean[k] = v
	}
	return clean
}

// ExecuteActionEndpoint 执行受控业务端点（兼容旧签名，委托至 ExecuteActionEndpointWithContext）。
func (s *ActionEndpointService) ExecuteActionEndpoint(appID, openID, endpoint string, payload map[string]interface{}, idempotencyKey string) (interface{}, error) {
	return s.ExecuteActionEndpointWithContext(context.Background(), appID, openID, "", endpoint, payload, idempotencyKey)
}

// ExecuteActionEndpointWithContext 执行受控业务端点，显式接收请求上下文与经校验的 Authorization 头。
func (s *ActionEndpointService) ExecuteActionEndpointWithContext(ctx context.Context, appID, openID, authHeader, endpoint string, payload map[string]interface{}, idempotencyKey string) (interface{}, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if appID == "" {
		return nil, errors.New("app_id 不能为空")
	}
	if endpoint == "" {
		return nil, errors.New("endpoint 不能为空")
	}

	s.mu.RLock()
	meta, exists := s.endpoints[endpoint]
	s.mu.RUnlock()

	if !exists {
		return nil, fmt.Errorf("非法未登记的受控端点: %s (禁止任意URL代理)", endpoint)
	}

	// 强制要求登录态时校验 openID，拒绝未授权访问
	if meta.RequireAuth {
		if openID == "" || strings.HasPrefix(openID, "guest_") {
			return nil, errors.New("此业务动作必须在微信授权登录后方可执行")
		}
	} else if openID == "" {
		// 仅对明确允许匿名的端点分配只读访客标识
		openID = "guest_" + ut.RandomStr(8)
	}

	if idempotencyKey == "" {
		idempotencyKey = fmt.Sprintf("idem_%s_%d", ut.RandomStr(12), time.Now().UnixNano())
	}

	// 统一剥离客户端 payload 中所有 _ 前缀内部键
	safePayload := sanitizeClientPayload(payload)

	// 上游代理与手机号绑定端点显式传递服务端 ctx 与经校验的 authHeader，杜绝通过 payload 注入内部键
	switch endpoint {
	case "upstream.call":
		return s.handleUpstreamCallWithContext(ctx, appID, openID, authHeader, safePayload, idempotencyKey)
	case "user.bind_phone":
		return s.handleUserBindPhoneWithContext(ctx, appID, openID, authHeader, safePayload, idempotencyKey)
	}

	// 将端点名以内部字段传给通用沙箱处理器，复制 Map 避免污染调用方状态。
	if strings.HasPrefix(endpoint, "chat.") || strings.HasPrefix(endpoint, "media.") || strings.HasPrefix(endpoint, "order.") || strings.HasPrefix(endpoint, "logistics.") || strings.HasPrefix(endpoint, "after_sale.") || strings.HasPrefix(endpoint, "service.") || strings.HasPrefix(endpoint, "membership.") || strings.HasPrefix(endpoint, "ads.") || strings.HasPrefix(endpoint, "wallet.") {
		safePayload["_endpoint"] = endpoint
	}
	return meta.Handler(appID, openID, safePayload, idempotencyKey)
}

// handleGameRedeem 游戏礼包领取事务实现 (行级悲观锁、库存扣减、幂等防刷)
func (s *ActionEndpointService) handleGameRedeem(appID, openID string, payload map[string]interface{}, idempotencyKey string) (interface{}, error) {
	packageID := "pkg_game_novice_888"
	if payload != nil {
		if pid, ok := payload["package_id"].(string); ok && pid != "" {
			packageID = pid
		}
	}

	// 兜底模式: 当数据库未初始化时 (如单元测试环境)
	if db.DB == nil {
		fakeCode := "VIP888-MOCK" + strings.ToUpper(ut.RandomStr(4))
		return map[string]interface{}{
			"package_id": packageID,
			"title":      "绝地突围公测独家礼包",
			"code":       fakeCode,
			"is_mock":    true,
		}, nil
	}

	// 1. 幂等检查: 若相同幂等键曾请求过，直接返回先前生成的兑换码
	var idemRecord models.GameRedeemRecord
	if err := db.DB.Where("app_id = ? AND idempotency_key = ?", appID, idempotencyKey).First(&idemRecord).Error; err == nil {
		return map[string]interface{}{
			"package_id": idemRecord.PackageID,
			"code":       idemRecord.RedeemCode,
			"idempotent": true,
		}, nil
	}

	// 2. 防重检查: 同一访客标识对同一礼包限领一次；匿名访客由上层生成稳定指纹标识。
	var userRecord models.GameRedeemRecord
	if err := db.DB.Where("app_id = ? AND package_id = ? AND open_id = ?", appID, packageID, openID).First(&userRecord).Error; err == nil {
		// 已领过，返回之前领取的兑换码，不额外扣减库存
		return map[string]interface{}{
			"package_id": userRecord.PackageID,
			"code":       userRecord.RedeemCode,
			"already":    true,
			"msg":        "您已领取过该礼包",
		}, nil
	}

	// 2.1 匿名频控: 匿名访客 1 小时内跨礼包累计领取上限，防止轮换礼包或伪造身份刷库存
	if strings.HasPrefix(openID, "guest_") {
		var guestCount int64
		if err := db.DB.Model(&models.GameRedeemRecord{}).
			Where("app_id = ? AND open_id = ? AND claimed_at > ?", appID, openID, time.Now().Add(-time.Hour)).
			Count(&guestCount).Error; err == nil && guestCount >= anonymousRedeemHourlyLimit {
			return nil, errors.New("领取过于频繁，请稍后再试")
		}
	}

	// 3. 开启数据库事务，并采用行级排他锁 (SELECT ... FOR UPDATE) 防超发
	tx := db.DB.Begin()
	defer func() {
		if r := recover(); r != nil {
			tx.Rollback()
		}
	}()

	var pkg models.GameRedeemPackage
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("app_id = ? AND package_id = ?", appID, packageID).
		First(&pkg).Error; err != nil {
		tx.Rollback()
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, fmt.Errorf("礼包套餐 %s 不存在", packageID)
		}
		return nil, fmt.Errorf("查询礼包库存失败: %w", err)
	}

	if pkg.RemainingStock <= 0 {
		tx.Rollback()
		return nil, errors.New("手慢了，该独家礼包已被全部领完")
	}

	// 4. 派生唯一兑换码并扣减库存
	prefix := pkg.CodePrefix
	if prefix == "" {
		prefix = "VIP888-"
	}
	realCode := fmt.Sprintf("%s%s", prefix, strings.ToUpper(ut.RandomStr(6)))

	pkg.RemainingStock -= 1
	if err := tx.Save(&pkg).Error; err != nil {
		tx.Rollback()
		return nil, fmt.Errorf("更新库存失败: %w", err)
	}

	// 5. 写入用户领取记录
	newRecord := models.GameRedeemRecord{
		AppID:          appID,
		PackageID:      packageID,
		OpenID:         openID,
		RedeemCode:     realCode,
		IdempotencyKey: idempotencyKey,
		ClaimedAt:      time.Now(),
	}
	if err := tx.Create(&newRecord).Error; err != nil {
		tx.Rollback()
		return nil, fmt.Errorf("写入领取记录失败: %w", err)
	}

	if err := tx.Commit().Error; err != nil {
		return nil, fmt.Errorf("提交事务失败: %w", err)
	}

	return map[string]interface{}{
		"package_id": packageID,
		"title":      pkg.Title,
		"code":       realCode,
		"remaining":  pkg.RemainingStock,
	}, nil
}

// handleQueryScore 官方考分与信息查询受控端点处理实现 (支持免登录或受控查询)
func (s *ActionEndpointService) handleQueryScore(appID, openID string, payload map[string]interface{}, idempotencyKey string) (interface{}, error) {
	queryVal := ""
	if payload != nil {
		if v, ok := payload["query_value"].(string); ok && v != "" {
			queryVal = strings.TrimSpace(v)
		} else if v, ok := payload["code"].(string); ok && v != "" {
			queryVal = strings.TrimSpace(v)
		}
	}
	if queryVal == "" {
		return nil, errors.New("查询关键词或准考证号不能为空")
	}

	// 模拟返回结构化考分/信息查询结果
	return map[string]interface{}{
		"query_value": queryVal,
		"status":      "success",
		"title":       "官方成绩查询结果",
		"subject":     "全国统一认证测试",
		"score":       628,
		"rank":        "前 5%",
		"passed":      true,
		"remark":      "成绩合格，恭喜通过！",
		"query_time":  time.Now().Format("2006-01-02 15:04:05"),
	}, nil
}

// handlePlatformSandbox 兼容既有入口；数据库可用时执行真实持久化领域逻辑。
func (s *ActionEndpointService) handlePlatformSandbox(appID, openID string, payload map[string]interface{}, idempotencyKey string) (interface{}, error) {
	endpoint := domainText(payload, "_endpoint")

	// 广告位解析是匿名只读能力，不依赖用户登录，也不能回落到领域写操作。
	if endpoint == "ads.load" {
		if db.DB == nil {
			return ResolveAdSlot(nil, domainText(payload, "slot_id")), nil
		}
		var app models.MiniApp
		if err := db.DB.Where("app_id = ?", appID).First(&app).Error; err != nil {
			return nil, domainError("NOT_FOUND", "租户不存在")
		}
		return ResolveAdSlot(&app, domainText(payload, "slot_id")), nil
	}

	if db.DB == nil {
		status, err := nextPlatformStatus(endpoint, "", payload)
		if err != nil {
			return nil, err
		}
		return platformSandboxResult(appID, openID, endpoint, domainText(payload, "id"), idempotencyKey, payload, status), nil
	}
	var user models.User
	if err := db.DB.Where("app_id = ? AND wechat_openid = ?", appID, openID).First(&user).Error; err != nil {
		return nil, domainError("UNAUTHORIZED", "用户尚未登录")
	}
	clean := make(map[string]interface{}, len(payload))
	for k, v := range payload {
		if k != "_endpoint" {
			clean[k] = v
		}
	}
	return ExecuteDomainOperation(appID, user.ID, openID, endpoint, clean, idempotencyKey, false)
}

func endpointFamily(endpoint string) string {
	if index := strings.IndexByte(endpoint, '.'); index > 0 {
		return endpoint[:index]
	}
	return endpoint
}

func nextPlatformStatus(endpoint, current string, payload map[string]interface{}) (string, error) {
	if strings.HasPrefix(endpoint, "chat.") {
		switch endpoint {
		case "chat.send":
			return "sent", nil
		case "chat.poll":
			return "connected", nil
		case "chat.mark_read":
			return "read", nil
		case "chat.connect":
			return "connected", nil
		default:
			return "uploaded", nil
		}
	}
	if strings.HasPrefix(endpoint, "order.") {
		next := map[string]string{"order.create": "created", "order.confirm": "confirmed", "order.cancel": "cancelled", "order.confirm_receipt": "completed"}[endpoint]
		if next == "" {
			return "accepted", nil
		}
		valid := (endpoint == "order.create" && current == "") || (endpoint == "order.confirm" && current == "created") || (endpoint == "order.cancel" && (current == "created" || current == "confirmed")) || (endpoint == "order.confirm_receipt" && current == "confirmed")
		if !valid && current != next {
			return "", fmt.Errorf("订单状态 %s 不能执行 %s", current, endpoint)
		}
		return next, nil
	}
	switch {
	case endpoint == "logistics.refresh":
		return "ready", nil
	case endpoint == "media.delete":
		return "deleted", nil
	case endpoint == "after_sale.apply":
		if current != "" && current != "completed" {
			return "", errors.New("当前订单状态不允许申请售后")
		}
		return "requested", nil
	case endpoint == "after_sale.upload_evidence":
		if current != "requested" && current != "evidence_required" && current != "evidence_uploaded" {
			return "", errors.New("售后单当前状态不允许上传证据")
		}
		return "evidence_uploaded", nil
	case endpoint == "service.accept_task":
		if current != "" && current != "pending" {
			return "", errors.New("斗师任务当前状态不可接单")
		}
		return "accepted", nil
	case endpoint == "service.reject_task":
		if current != "" && current != "pending" && current != "offered" {
			return "", errors.New("斗师任务当前状态不可拒绝")
		}
		return "rejected", nil
	case endpoint == "service.submit_quote":
		if current != "accepted" && current != "quoted" {
			return "", errors.New("斗师任务必须接单后才能报价")
		}
		if _, ok := payload["price"]; !ok {
			if _, ok = payload["amount"]; !ok {
				return "", errors.New("报价金额不能为空")
			}
		}
		return "quoted", nil
	case endpoint == "service.update_status":
		value := strings.TrimSpace(fmt.Sprint(payload["status"]))
		allowed := map[string]map[string]bool{
			"quoted": {"paid": true}, "paid": {"in_service": true},
			"in_service": {"awaiting_confirmation": true}, "awaiting_confirmation": {"completed": true, "disputed": true},
		}
		if value != "" && allowed[current][value] {
			return value, nil
		}
		return "", fmt.Errorf("斗师任务状态 %s 不能更新为 %s", current, value)
	case endpoint == "membership.open":
		return "pending", nil
	case endpoint == "ads.load":
		return "ready", nil
	case endpoint == "wallet.refresh":
		return "ready", nil
	case endpoint == "wallet.withdraw":
		raw, exists := payload["amount"]
		amount, ok := raw.(float64)
		if !exists || !ok || amount <= 0 {
			return "", errors.New("提现金额必须大于 0")
		}
		return "pending", nil
	default:
		return "accepted", nil
	}
}

func platformSandboxResult(appID, openID, endpoint, entityID, idempotencyKey string, payload map[string]interface{}, status string) map[string]interface{} {
	if status == "" {
		status = "accepted"
	}
	result := map[string]interface{}{"sandbox": true, "app_id": appID, "open_id": openID, "id": entityID, "status": status, "endpoint": endpoint, "idempotency": idempotencyKey, "message": "本地通用能力沙箱已执行", "updated_at": time.Now().Format(time.RFC3339)}
	switch endpoint {
	case "chat.send":
		result["message_id"] = "msg-" + strings.ToLower(ut.RandomStr(8))
	case "logistics.refresh":
		result["tracks"] = []map[string]interface{}{{"status": "已创建物流单", "time": time.Now().Format(time.RFC3339)}}
	case "wallet.refresh":
		result["balance_fen"] = int64(0)
	}
	if len(payload) > 0 {
		result["payload"] = payload
	}
	return result
}

// handleReviewList 公开读取商品评价；product_id 缺失时按 sku 解析当前租户商品。
func (s *ActionEndpointService) handleReviewList(appID, openID string, payload map[string]interface{}, idempotencyKey string) (interface{}, error) {
	if db.DB == nil {
		return nil, domainError("UNAVAILABLE", "数据库未初始化")
	}
	productID, _ := domainNumber(payload, "product_id")
	if productID <= 0 {
		sku := domainText(payload, "sku")
		if sku == "" {
			return nil, domainError("INVALID_ARGUMENT", "product_id 或 sku 不能为空")
		}
		var product models.Product
		if err := db.DB.Where("app_id = ? AND sku = ? AND status = ?", appID, sku, models.ProductStatusActive).First(&product).Error; err != nil {
			return nil, domainError("NOT_FOUND", "商品不存在或已下架")
		}
		productID = product.ID
	}
	limit := 20
	if value, err := domainNumber(payload, "limit"); err == nil && value > 0 {
		limit = int(value)
	}
	offset := 0
	if value, err := domainNumber(payload, "offset"); err == nil && value > 0 {
		offset = int(value)
	}
	return ListProductReviews(appID, productID, limit, offset)
}

// handleCartQuote 公开购物车报价；只接受 sku 与数量，金额一律由服务端商品配置计算。
func (s *ActionEndpointService) handleCartQuote(appID, openID string, payload map[string]interface{}, idempotencyKey string) (interface{}, error) {
	rawItems, ok := payload["items"].([]interface{})
	if !ok || len(rawItems) == 0 {
		return nil, domainError("INVALID_ARGUMENT", "购物车不能为空")
	}
	items := make([]map[string]interface{}, 0, len(rawItems))
	for _, raw := range rawItems {
		item, ok := raw.(map[string]interface{})
		if !ok {
			return nil, domainError("INVALID_ARGUMENT", "购物车条目格式无效")
		}
		items = append(items, item)
	}
	return QuoteCart(appID, items)
}

// handleUpstreamCall 受控上游连接器动作端点（兼容注册表签名）。
func (s *ActionEndpointService) handleUpstreamCall(appID, openID string, payload map[string]interface{}, idempotencyKey string) (interface{}, error) {
	return s.handleUpstreamCallWithContext(context.Background(), appID, openID, "", payload, idempotencyKey)
}

// handleUpstreamCallWithContext 受控上游连接器动作端点，按租户白名单代理调用内网服务。
func (s *ActionEndpointService) handleUpstreamCallWithContext(ctx context.Context, appID, openID, authHeader string, payload map[string]interface{}, idempotencyKey string) (interface{}, error) {
	if payload == nil {
		return nil, domainError("INVALID_ARGUMENT", "upstream.call 缺少参数载荷")
	}
	upstream := strings.TrimSpace(domainText(payload, "upstream"))
	path := strings.TrimSpace(domainText(payload, "path"))
	method := strings.TrimSpace(domainText(payload, "method"))
	if upstream == "" || path == "" {
		return nil, domainError("INVALID_ARGUMENT", "upstream 与 path 不能为空")
	}

	var queryMap map[string]interface{}
	if q, ok := payload["query"].(map[string]interface{}); ok {
		queryMap = q
	}
	var bodyMap map[string]interface{}
	if b, ok := payload["body"].(map[string]interface{}); ok {
		bodyMap = b
	}

	var userID int64
	if db.DB != nil && openID != "" && !strings.HasPrefix(openID, "guest_") {
		var user models.User
		if err := db.DB.Where("app_id = ? AND wechat_openid = ?", appID, openID).First(&user).Error; err == nil {
			userID = user.ID
		}
	}

	res, err := ExecuteUpstreamCall(ctx, appID, userID, openID, authHeader, UpstreamCallRequest{
		Upstream: upstream,
		Path:     path,
		Method:   method,
		Query:    queryMap,
		Body:     bodyMap,
	})
	if err != nil {
		return nil, err
	}
	return map[string]interface{}{
		"status_code": res.StatusCode,
		"latency_ms":  res.LatencyMS,
		"data":        res.Data,
	}, nil
}

// extractBoundPhoneFromUpstreamData 从上游绑定响应中递归提取手机号字段。
func extractBoundPhoneFromUpstreamData(data interface{}) string {
	obj, ok := data.(map[string]interface{})
	if !ok {
		return ""
	}
	for _, key := range []string{"phone", "phone_number", "tel_phone", "mobile"} {
		if raw, exists := obj[key].(string); exists && strings.TrimSpace(raw) != "" {
			return strings.TrimSpace(raw)
		}
	}
	if nested, ok := obj["data"].(map[string]interface{}); ok {
		return extractBoundPhoneFromUpstreamData(nested)
	}
	return ""
}

// handleUserBindPhone 处理手机号绑定动作（兼容注册表签名）。
func (s *ActionEndpointService) handleUserBindPhone(appID, openID string, payload map[string]interface{}, idempotencyKey string) (interface{}, error) {
	return s.handleUserBindPhoneWithContext(context.Background(), appID, openID, "", payload, idempotencyKey)
}

// fetchWechatPhoneNumberByCode 使用租户 AppID/AppSecret 调用微信官方接口解密真实手机号。
func fetchWechatPhoneNumberByCode(ctx context.Context, appID, appSecret, code string) (string, error) {
	if strings.TrimSpace(appID) == "" || strings.TrimSpace(appSecret) == "" || strings.Contains(strings.ToLower(appSecret), "placeholder") {
		return "", errors.New("租户未配置有效的微信 AppSecret")
	}

	accessToken, err := GetWechatAccessToken(ctx, appID, appSecret)
	if err != nil {
		return "", err
	}

	phoneURL := "https://api.weixin.qq.com/wxa/business/getuserphonenumber?access_token=" + url.QueryEscape(accessToken)
	bodyBytes, _ := json.Marshal(map[string]string{"code": code})
	phoneReq, err := http.NewRequestWithContext(ctx, http.MethodPost, phoneURL, bytes.NewReader(bodyBytes))
	if err != nil {
		return "", fmt.Errorf("构造微信手机号解密请求失败: %s", SanitizeWechatError(err))
	}
	phoneReq.Header.Set("Content-Type", "application/json")
	phoneResp, err := sharedWechatHTTPClient.Do(phoneReq)
	if err != nil {
		return "", fmt.Errorf("请求微信手机号解密接口失败: %s", SanitizeWechatError(err))
	}
	defer phoneResp.Body.Close()

	if phoneResp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("微信手机号解密接口返回异常状态码: %d", phoneResp.StatusCode)
	}

	rawBody, err := io.ReadAll(io.LimitReader(phoneResp.Body, maxWechatAPIResponseBytes+1))
	if err != nil {
		return "", fmt.Errorf("读取微信手机号解密响应失败: %s", SanitizeWechatError(err))
	}
	if len(rawBody) > maxWechatAPIResponseBytes {
		return "", errors.New("微信手机号解密响应体超过安全大小限制")
	}

	var phoneResult struct {
		ErrCode   int    `json:"errcode"`
		ErrMsg    string `json:"errmsg"`
		PhoneInfo struct {
			PhoneNumber     string `json:"phoneNumber"`
			PurePhoneNumber string `json:"purePhoneNumber"`
		} `json:"phone_info"`
	}
	if err := json.Unmarshal(rawBody, &phoneResult); err != nil {
		return "", errors.New("解析微信手机号解密响应失败")
	}
	if phoneResult.ErrCode != 0 {
		return "", fmt.Errorf("微信手机号解密失败: %d %s", phoneResult.ErrCode, phoneResult.ErrMsg)
	}
	phone := strings.TrimSpace(phoneResult.PhoneInfo.PurePhoneNumber)
	if phone == "" {
		phone = strings.TrimSpace(phoneResult.PhoneInfo.PhoneNumber)
	}
	if phone == "" {
		return "", errors.New("微信未返回有效手机号")
	}
	return phone, nil
}

// EnsureTenantCapabilityEnabled 校验租户是否有效且未被禁用指定能力（如 bind_phone）。
func EnsureTenantCapabilityEnabled(appID, capability string) error {
	if strings.TrimSpace(appID) == "" {
		return domainError("INVALID_ARGUMENT", "app_id 不能为空")
	}
	if db.DB == nil {
		return nil
	}
	var app models.MiniApp
	if err := db.DB.Where("app_id = ?", appID).First(&app).Error; err != nil {
		return domainError("NOT_FOUND", "当前小程序租户不存在")
	}
	if strings.TrimSpace(capability) != "" {
		allowed, err := EnsureAppCapability(appID, []string{capability})
		if err != nil {
			return domainError("CAPABILITY_CHECK_FAILED", "能力状态检查失败")
		}
		if !allowed {
			return domainError("CAPABILITY_DISABLED", "当前小程序未启用 "+capability+" 能力")
		}
	}
	return nil
}

// isUpstreamBindResponseOK 校验受信任上游绑定响应必须同时满足 status_code == 200 且业务 code == 0。
func isUpstreamBindResponseOK(resMap map[string]interface{}) bool {
	if resMap == nil {
		return false
	}
	statusCode, ok := resMap["status_code"].(int)
	if !ok || statusCode != http.StatusOK {
		return false
	}
	dataObj, ok := resMap["data"].(map[string]interface{})
	if !ok {
		return false
	}
	rawCode, exists := dataObj["code"]
	if !exists || rawCode == nil {
		return false
	}
	return normalizeCodeString(rawCode) == "0"
}

// handleUserBindPhoneWithContext 处理手机号绑定动作：禁止客户端自由指定 upstream/path，
// 优先使用当前租户 AppID/AppSecret 调用微信官方接口解密真实手机号，落库 users.phone_number 后触发老 VIP 映射认领。
func (s *ActionEndpointService) handleUserBindPhoneWithContext(ctx context.Context, appID, openID, authHeader string, payload map[string]interface{}, idempotencyKey string) (interface{}, error) {
	if payload == nil {
		return nil, domainError("INVALID_ARGUMENT", "手机号绑定参数不能为空")
	}
	if strings.TrimSpace(domainText(payload, "upstream")) != "" || strings.TrimSpace(domainText(payload, "path")) != "" {
		return nil, domainError("FORBIDDEN", "禁止客户端自由指定手机号绑定上游地址")
	}
	code := strings.TrimSpace(domainText(payload, "code"))
	if code == "" {
		code = strings.TrimSpace(domainText(payload, "phone_code"))
	}
	if code == "" {
		return nil, domainError("INVALID_ARGUMENT", "微信手机号授权 code 不能为空")
	}
	if openID == "" || strings.HasPrefix(openID, "guest_") {
		return nil, domainError("UNAUTHORIZED", "请先完成微信登录后再绑定手机号")
	}

	var boundPhone string
	targetUpstream := "gtt_analytics"

	// 1. 优先使用当前租户 AppID/AppSecret 调用微信官方 getuserphonenumber 解密真实手机号
	if db.DB != nil {
		var app models.MiniApp
		if err := db.DB.Where("app_id = ?", appID).First(&app).Error; err == nil {
			if strings.TrimSpace(app.AppSecret) != "" && !strings.Contains(strings.ToLower(app.AppSecret), "placeholder") {
				phone, err := fetchWechatPhoneNumberByCode(ctx, app.AppID, app.AppSecret, code)
				if err != nil {
					return nil, domainError("UPSTREAM_ERROR", err.Error())
				}
				boundPhone = phone
			}
		}
	}

	// 2. 若租户未配置真实 AppSecret，仅当租户配置了受信任绑定上游且上游返回 status_code==200 && code==0 时才采信
	if boundPhone == "" && db.DB != nil {
		configs, err := loadTenantUpstreams(appID)
		if err == nil {
			if cfg, ok := configs[targetUpstream]; ok && cfg.Enabled {
				forwardPayload := map[string]interface{}{
					"upstream": targetUpstream,
					"path":     "/mini/u/bind_phone",
					"method":   "POST",
					"body": map[string]interface{}{
						"code":            code,
						"open_id":         openID,
						"idempotency_key": idempotencyKey,
					},
				}
				result, callErr := s.handleUpstreamCallWithContext(ctx, appID, openID, authHeader, forwardPayload, idempotencyKey)
				if callErr != nil {
					return nil, callErr
				}
				resMap, _ := result.(map[string]interface{})
				if !isUpstreamBindResponseOK(resMap) {
					return nil, domainError("UPSTREAM_ERROR", "受信任上游手机号绑定校验未通过")
				}
				boundPhone = extractBoundPhoneFromUpstreamData(resMap["data"])
			}
		}
	}

	if boundPhone == "" {
		return nil, domainError("UNAVAILABLE", "当前租户未配置有效的微信手机号解密能力")
	}

	// 3. 落库 users.phone_number 并触发 ResolveOrClaimUpstreamUserLink 认领老 VIP 映射
	var claimedUpstreamUID string
	if db.DB != nil {
		var user models.User
		if err := db.DB.Where("app_id = ? AND wechat_openid = ?", appID, openID).First(&user).Error; err != nil {
			return nil, domainError("NOT_FOUND", "当前登录用户不存在")
		}
		if err := db.DB.Model(&user).Updates(map[string]interface{}{
			"phone_number": boundPhone,
			"updated_at":   time.Now(),
		}).Error; err != nil {
			return nil, domainError("INTERNAL_ERROR", "保存绑定手机号失败")
		}
		if link, err := ResolveOrClaimUpstreamUserLink(appID, targetUpstream, user.ID, openID); err == nil && link != nil {
			claimedUpstreamUID = link.UpstreamUID
		}
	}

	return map[string]interface{}{
		"bound":           true,
		"app_id":          appID,
		"open_id":         openID,
		"phone_number":    boundPhone,
		"upstream_uid":    claimedUpstreamUID,
		"idempotency_key": idempotencyKey,
		"message":         "手机号绑定成功",
	}, nil
}
