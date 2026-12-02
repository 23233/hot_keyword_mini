// Package jwtToken jwt.go
package jwtToken

import (
	"errors"
	"fmt"
	"hot_keyword/db"
	"hot_keyword/models"
	"os"
	"time"

	"github.com/23233/ggg/ut"
	golangjwt "github.com/golang-jwt/jwt/v4"
	"github.com/iris-contrib/middleware/jwt"
	"github.com/kataras/iris/v12"
)

// MySecret 用户JWT签名密钥 (优先通过环境变量 JWT_SECRET 注入，非生产环境生成一次性随机安全密钥)
var MySecret = func() []byte {
	if s := os.Getenv("JWT_SECRET"); s != "" {
		return []byte(s)
	}
	fmt.Fprintln(os.Stderr, "【安全提示】环境变量 JWT_SECRET 未配置，已生成运行时一次性随机安全密钥")
	return []byte("sdui_user_jwt_" + ut.RandomStr(32))
}()

// 自定义JWT配置
var jwtConfig = jwt.Config{
	ErrorHandler: func(ctx iris.Context, err error) {
		if err == nil {
			return
		}
		ctx.StopExecution()
		ctx.StatusCode(iris.StatusUnauthorized)
		_ = ctx.JSON(iris.Map{
			"code":   401,
			"detail": err.Error(),
			"msg":    "身份认证失败或凭证已过期",
		})
	},
	ValidationKeyGetter: func(token *jwt.Token) (interface{}, error) {
		return MySecret, nil
	},
	Expiration:          true,
	CredentialsOptional: false,
	SigningMethod:       jwt.SigningMethodHS256,
}

// CustomJwt 默认通过 Authorization Bearer 头提取 JWT
var CustomJwt = jwt.New(jwtConfig)

// CtJwt 通过 Query 参数 c_t 提取 JWT
var CtJwt = jwt.New(jwtConfig)

func init() {
	CtJwt.Config.Extractor = jwt.FromParameter("c_t")
}

// ContextGetClaims 从当前请求上下文中获取 JWT Claims 数据
// ParseTokenString 解析任意 Token 字符串并验证签名算法(强制 HS256)与过期时间(exp 必填)
func ParseTokenString(tokenString string) (golangjwt.MapClaims, error) {
	token, err := golangjwt.Parse(tokenString, func(t *golangjwt.Token) (interface{}, error) {
		if t.Method == nil || t.Method.Alg() != golangjwt.SigningMethodHS256.Alg() {
			return nil, fmt.Errorf("不支持的签名算法: %v", t.Header["alg"])
		}
		return MySecret, nil
	})
	if err != nil || token == nil || !token.Valid {
		return nil, errors.New("无效或过期的访问凭证")
	}
	claims, ok := token.Claims.(golangjwt.MapClaims)
	if !ok {
		return nil, errors.New("无法解析凭证 Claims 数据")
	}
	if !claims.VerifyExpiresAt(time.Now().Unix(), true) {
		return nil, errors.New("访问凭证缺少有效过期时间或已过期")
	}
	return claims, nil
}

func ContextGetClaims(ctx iris.Context) (jwt.MapClaims, error) {
	if ctx.Values().Exists("jwt") {
		if info, ok := ctx.Values().Get("jwt").(*jwt.Token); ok && info != nil {
			if claims, ok := info.Claims.(jwt.MapClaims); ok {
				return claims, nil
			}
		}
	}
	return nil, errors.New("上下文中未获取到有效凭证")
}

// ContextGetOpenId 上下文中获取用户微信 OpenID
func ContextGetOpenId(ctx iris.Context) (string, error) {
	claims, err := ContextGetClaims(ctx)
	if err != nil {
		return "", err
	}
	if openid, ok := claims["openId"].(string); ok {
		return openid, nil
	}
	return "", errors.New("凭证中未包含用户标识")
}

// ContextGetUser 从上下文获取当前登录用户信息并验证会话有效性 (支持多租户与会话撤销检测)
func ContextGetUser(ctx iris.Context) (*models.User, error) {
	if db.DB == nil {
		return nil, errors.New("数据库未初始化")
	}
	claims, err := ContextGetClaims(ctx)
	if err != nil {
		return nil, err
	}

	var claimUID int64
	if uidVal, ok := claims[JwtUserId]; ok {
		switch v := uidVal.(type) {
		case float64:
			claimUID = int64(v)
		case int64:
			claimUID = v
		}
	}

	// 1. 若携带 sessionId，执行强校验检测是否已被主动撤销、过期、租户不匹配或用户 ID 不一致
	appId, _ := claims[JwtAppId].(string)
	if sid, ok := claims[JwtSessionId].(string); ok && sid != "" {
		var session models.UserSession
		if err := db.DB.Where("session_id = ?", sid).First(&session).Error; err != nil {
			return nil, errors.New("会话不存在或已过期")
		}
		if session.Revoked {
			return nil, fmt.Errorf("会话已失效 (%s)，请重新登录", session.RevokedReason)
		}
		if time.Now().After(session.ExpiresAt) {
			return nil, errors.New("会话已过期，请重新登录")
		}
		if appId != "" && session.AppID != "" && session.AppID != appId {
			return nil, errors.New("会话租户与凭证租户不匹配")
		}
		if session.UserID <= 0 {
			return nil, errors.New("会话未绑定有效用户 ID")
		}
		if claimUID > 0 && session.UserID != claimUID {
			return nil, errors.New("会话用户与凭证用户不匹配")
		}
		if claimUID == 0 {
			claimUID = session.UserID
		}
	}

	// 2. 根据 userId 或 openid + app_id 查询对应用户实体
	var user models.User
	if claimUID > 0 {
		q := db.DB.Where("id = ?", claimUID)
		if appId != "" {
			q = q.Where("app_id = ?", appId)
		}
		if err := q.First(&user).Error; err != nil {
			return nil, errors.New("未能找到对应的有效用户")
		}
		return &user, nil
	}

	// 降级使用 openid 与 app_id 查询
	openId, _ := claims["openId"].(string)
	query := db.DB.Where("wechat_openid = ?", openId)
	if appId != "" {
		query = query.Where("app_id = ?", appId)
	}
	if err := query.First(&user).Error; err != nil {
		return nil, errors.New("未能找到对应的有效用户")
	}

	return &user, nil
}

// TokenToUserUidMiddleware 登录 token 信息校验并注入请求上下文（强校验租户 app_id 与会话一致性）
func TokenToUserUidMiddleware(ctx iris.Context) {
	claims, err := ContextGetClaims(ctx)
	if err != nil {
		ctx.StopExecution()
		ctx.StatusCode(iris.StatusUnauthorized)
		_ = ctx.JSON(iris.Map{"code": 401, "msg": "未登录或登录态无效"})
		return
	}

	// 强校验租户 app_id 与当前请求上下文租户一致，防跨租户凭证越权
	tokenAppID, _ := claims[JwtAppId].(string)
	reqAppID := ctx.Values().GetString("app_id")
	if reqAppID == "" {
		reqAppID = ctx.GetHeader("X-WX-AppID")
	}
	if tokenAppID == "" {
		ctx.StopExecution()
		ctx.StatusCode(iris.StatusUnauthorized)
		_ = ctx.JSON(iris.Map{"code": 401, "msg": "凭证缺少租户 app_id 信息"})
		return
	}
	if reqAppID != "" && tokenAppID != reqAppID {
		ctx.StopExecution()
		ctx.StatusCode(iris.StatusUnauthorized)
		_ = ctx.JSON(iris.Map{"code": 401, "msg": "多租户凭证越权拦截: 凭证租户与当前请求不匹配"})
		return
	}

	// 强校验必须携带有效 sessionId，杜绝无状态旧 Token 绕过撤销检查
	sid, _ := claims[JwtSessionId].(string)
	if sid == "" {
		ctx.StopExecution()
		ctx.StatusCode(iris.StatusUnauthorized)
		_ = ctx.JSON(iris.Map{"code": 401, "msg": "凭证缺少有效会话 sessionId，请重新登录"})
		return
	}

	user, err := ContextGetUser(ctx)
	if err != nil {
		ctx.StopExecution()
		ctx.StatusCode(iris.StatusUnauthorized)
		_ = ctx.JSON(iris.Map{"code": 401, "msg": err.Error()})
		return
	}
	if reqAppID != "" && user.AppID != "" && user.AppID != reqAppID {
		ctx.StopExecution()
		ctx.StatusCode(iris.StatusUnauthorized)
		_ = ctx.JSON(iris.Map{"code": 401, "msg": "用户所属租户与当前请求不匹配"})
		return
	}

	ctx.Values().Set(JwtUserModel, user)
	ctx.Values().Set(JwtUserId, user.ID)
	ctx.Values().Set(JwtUserOpenId, user.WechatOpenID)
	if tokenAppID != "" {
		ctx.Values().Set(JwtAppId, tokenAppID)
	}
	if sid, ok := claims[JwtSessionId].(string); ok {
		ctx.Values().Set(JwtSessionId, sid)
	}

	ctx.Next()
}

// GenAccessToken 生成短期访问令牌 Access Token (2小时)
func GenAccessToken(openId, appId, sessionId string, userId int64) (string, time.Time) {
	expireTime := time.Now().Add(AccessTokenExpired)
	token := jwt.NewTokenWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"openId":     openId,
		JwtAppId:     appId,
		JwtSessionId: sessionId,
		JwtUserId:    userId,
		"version":    2,
		"loginTime":  time.Now().Format("2006-01-02 15:04:05"),
		"exp":        expireTime.Unix(),
	})
	tokenString, _ := token.SignedString(MySecret)
	return tokenString, expireTime
}

// ValidateTokenSessionAndTenant 解析并严密校验访问凭证、所属租户匹配性与用户会话有效性
// 杜绝已登出、已轮换撤销或跨小程序租户的凭据越权访问
func ValidateTokenSessionAndTenant(tokenStr string, expectedAppID string) (*models.UserSession, *models.User, golangjwt.MapClaims, error) {
	if tokenStr == "" {
		return nil, nil, nil, errors.New("缺少身份访问凭证")
	}

	claims, err := ParseTokenString(tokenStr)
	if err != nil || claims == nil {
		return nil, nil, nil, fmt.Errorf("凭证无效或已过期: %w", err)
	}

	// 1. 强校验多租户隔离: 凭证内嵌入的 appId 必须存在且与当前请求的 expectedAppID 完全一致
	tokenAppID, _ := claims[JwtAppId].(string)
	if tokenAppID == "" {
		return nil, nil, nil, errors.New("凭据格式不合规: 缺少 appId 租户信息，禁止未隔离访问")
	}
	if expectedAppID != "" && tokenAppID != expectedAppID {
		return nil, nil, nil, fmt.Errorf("多租户凭证越权拦截: 凭据签发给 %s，无法访问租户 %s", tokenAppID, expectedAppID)
	}

	// 2. 强校验会话状态与生命周期 (杜绝已登出、被踢或重放攻击吊销后继续使用)
	sid, _ := claims[JwtSessionId].(string)
	if sid == "" {
		return nil, nil, nil, errors.New("凭据格式不合规: 缺少 sessionId 会话信息，禁止无状态绕过撤销检查")
	}
	var session models.UserSession
	if db.DB != nil {
		if err := db.DB.Where("session_id = ?", sid).First(&session).Error; err != nil {
			return nil, nil, nil, errors.New("会话不存在或已失效")
		}
		if session.Revoked {
			return nil, nil, nil, fmt.Errorf("会话已被注销或吊销 (%s)，请重新登录", session.RevokedReason)
		}
		if time.Now().After(session.ExpiresAt) {
			return nil, nil, nil, errors.New("会话已过期，请重新登录")
		}
		if expectedAppID != "" && session.AppID != "" && session.AppID != expectedAppID {
			return nil, nil, nil, fmt.Errorf("会话租户不匹配: 会话绑定 %s", session.AppID)
		}
	}

	// 3. 提取关联用户（严禁吞错，session.UserID <= 0 时直接报错并校验用户租户一致性）
	var user models.User
	if db.DB != nil {
		if session.UserID <= 0 {
			return nil, nil, nil, errors.New("会话未绑定有效用户 ID")
		}
		if err := db.DB.Where("id = ?", session.UserID).First(&user).Error; err != nil {
			return nil, nil, nil, fmt.Errorf("查询关联用户失败: %w", err)
		}
		if user.AppID != "" && user.AppID != tokenAppID {
			return nil, nil, nil, errors.New("用户所属租户与凭证租户不匹配")
		}
	}

	return &session, &user, claims, nil
}
