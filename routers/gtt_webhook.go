// Package routers gtt_webhook.go
package routers

import (
	"encoding/json"
	"hot_keyword/config"
	"hot_keyword/services"
	"io"
	"strings"
	"time"

	"github.com/kataras/iris/v12"
)

const maxGTTWebhookBodyBytes = 2 << 20 // 2 MB

// GTTWebhookReceiveHandler 接收 gtt_bk 出站异步事件（POST /internal/webhooks/gtt）。
// 严格执行 ±300s 时间戳防重放、HMAC-SHA256 签名验证与 event_id 幂等去重。
func GTTWebhookReceiveHandler(ctx iris.Context) {
	secret := services.ResolveGTTWebhookSecret()
	if secret == "" && config.Cfg != nil && (config.Cfg.IsProduction() || strings.EqualFold(strings.TrimSpace(config.Cfg.AppEnv), "staging")) {
		ctx.StatusCode(iris.StatusServiceUnavailable)
		_ = ctx.JSON(iris.Map{"code": 503, "error_code": "UNAVAILABLE", "msg": "生产/预发环境未配置 GTT_WEBHOOK_SECRET，已拒绝接收 Webhook"})
		return
	}

	rawBody, err := io.ReadAll(io.LimitReader(ctx.Request().Body, maxGTTWebhookBodyBytes+1))
	if err != nil {
		ctx.StatusCode(iris.StatusBadRequest)
		_ = ctx.JSON(iris.Map{"code": 400, "error_code": "INVALID_ARGUMENT", "msg": "读取 Webhook 请求体失败"})
		return
	}
	if len(rawBody) > maxGTTWebhookBodyBytes {
		ctx.StatusCode(iris.StatusRequestEntityTooLarge)
		_ = ctx.JSON(iris.Map{"code": 413, "error_code": "PAYLOAD_TOO_LARGE", "msg": "Webhook 请求体超过 2 MB 上限"})
		return
	}

	tsHeader := ctx.GetHeader("X-GTT-Timestamp")
	sigHeader := ctx.GetHeader("X-GTT-Signature")
	if _, verifyErr := services.VerifyGTTWebhookRequest(tsHeader, sigHeader, rawBody, secret, time.Now()); verifyErr != nil {
		ctx.StatusCode(iris.StatusUnauthorized)
		_ = ctx.JSON(iris.Map{"code": 401, "error_code": "UNAUTHORIZED", "msg": verifyErr.Error()})
		return
	}

	var env services.GTTWebhookEnvelope
	if decErr := json.Unmarshal(rawBody, &env); decErr != nil {
		ctx.StatusCode(iris.StatusBadRequest)
		_ = ctx.JSON(iris.Map{"code": 400, "error_code": "INVALID_ARGUMENT", "msg": "解析 Webhook JSON 信封失败"})
		return
	}
	if strings.TrimSpace(env.EventID) == "" {
		env.EventID = strings.TrimSpace(ctx.GetHeader("X-GTT-Event-Id"))
	}
	if strings.TrimSpace(env.EventType) == "" {
		env.EventType = strings.TrimSpace(ctx.GetHeader("X-GTT-Event"))
	}

	idempotent, procErr := services.ProcessGTTWebhookEvent(ctx.Request().Context(), env)
	if procErr != nil {
		status, code := actionErrorStatus(procErr)
		ctx.StatusCode(status)
		_ = ctx.JSON(iris.Map{"code": status, "error_code": code, "msg": procErr.Error()})
		return
	}

	_ = ctx.JSON(iris.Map{
		"code":       0,
		"msg":        "ok",
		"event_id":   env.EventID,
		"idempotent": idempotent,
	})
}
