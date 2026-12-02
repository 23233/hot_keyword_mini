// Package services wechat_audit.go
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
)

// WechatAuditResult 微信内容安全审核结果。
type WechatAuditResult struct {
	// 审核状态：approved / pending / rejected。
	Status string
	// 微信审核追踪 ID。
	TraceID string
	// 审核判定原因摘要。
	Reason string
}

// WechatAuditService 微信文本与图片内容安全审核适配器。
type WechatAuditService struct {
	client *http.Client
}

// NewWechatAuditService 创建微信内容安全审核服务。
func NewWechatAuditService() *WechatAuditService {
	return &WechatAuditService{client: sharedWechatHTTPClient}
}

func (s *WechatAuditService) accessToken(ctx context.Context, appID string) (string, error) {
	var app models.MiniApp
	if err := db.DB.Where("app_id = ?", appID).First(&app).Error; err != nil {
		return "", errors.New("小程序配置不存在")
	}
	if strings.TrimSpace(app.AppSecret) == "" {
		return "", errors.New("当前小程序未配置 AppSecret，无法调用微信内容审核")
	}
	return GetWechatAccessToken(ctx, appID, app.AppSecret)
}

// CheckText 同步调用微信文本安全审核。
func (s *WechatAuditService) CheckText(ctx context.Context, appID, openID, content string) (*WechatAuditResult, error) {
	token, err := s.accessToken(ctx, appID)
	if err != nil {
		return nil, err
	}
	body, _ := json.Marshal(map[string]interface{}{"content": content, "version": 2, "scene": 2, "openid": openID})
	endpoint := "https://api.weixin.qq.com/wxa/msg_sec_check?access_token=" + url.QueryEscape(token)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("构造微信文本审核请求失败: %s", SanitizeWechatError(err))
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := s.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("请求微信文本审核失败: %s", SanitizeWechatError(err))
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("微信文本审核接口返回异常状态码: %d", resp.StatusCode)
	}
	rawBody, err := io.ReadAll(io.LimitReader(resp.Body, maxWechatAPIResponseBytes+1))
	if err != nil {
		return nil, fmt.Errorf("读取微信文本审核响应失败: %s", SanitizeWechatError(err))
	}
	if len(rawBody) > maxWechatAPIResponseBytes {
		return nil, errors.New("微信文本审核响应体超过安全大小限制")
	}
	var result struct {
		ErrCode int    `json:"errcode"`
		ErrMsg  string `json:"errmsg"`
		TraceID string `json:"trace_id"`
		Result  struct {
			Suggest string `json:"suggest"`
			Label   int    `json:"label"`
		} `json:"result"`
	}
	if err := json.Unmarshal(rawBody, &result); err != nil {
		return nil, errors.New("解析微信文本审核响应失败")
	}
	if result.ErrCode != 0 {
		return nil, fmt.Errorf("微信文本审核失败: %d %s", result.ErrCode, result.ErrMsg)
	}
	status := "rejected"
	if result.Result.Suggest == "pass" {
		status = "approved"
	} else if result.Result.Suggest == "review" {
		status = "pending"
	}
	return &WechatAuditResult{Status: status, TraceID: result.TraceID, Reason: fmt.Sprintf("suggest=%s,label=%d", result.Result.Suggest, result.Result.Label)}, nil
}

// CheckImageAsync 调用微信图片异步安全审核，回调前保持 pending。
func (s *WechatAuditService) CheckImageAsync(ctx context.Context, appID, openID, imageURL string) (*WechatAuditResult, error) {
	token, err := s.accessToken(ctx, appID)
	if err != nil {
		return nil, err
	}
	body, _ := json.Marshal(map[string]interface{}{"media_url": imageURL, "media_type": 2, "version": 2, "scene": 2, "openid": openID})
	endpoint := "https://api.weixin.qq.com/wxa/media_check_async?access_token=" + url.QueryEscape(token)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("构造微信图片审核请求失败: %s", SanitizeWechatError(err))
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := s.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("请求微信图片审核失败: %s", SanitizeWechatError(err))
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("微信图片审核接口返回异常状态码: %d", resp.StatusCode)
	}
	rawBody, err := io.ReadAll(io.LimitReader(resp.Body, maxWechatAPIResponseBytes+1))
	if err != nil {
		return nil, fmt.Errorf("读取微信图片审核响应失败: %s", SanitizeWechatError(err))
	}
	if len(rawBody) > maxWechatAPIResponseBytes {
		return nil, errors.New("微信图片审核响应体超过安全大小限制")
	}
	var result struct {
		ErrCode int    `json:"errcode"`
		ErrMsg  string `json:"errmsg"`
		TraceID string `json:"trace_id"`
	}
	if err := json.Unmarshal(rawBody, &result); err != nil {
		return nil, errors.New("解析微信图片审核响应失败")
	}
	if result.ErrCode != 0 || result.TraceID == "" {
		return nil, fmt.Errorf("微信图片审核失败: %d %s", result.ErrCode, result.ErrMsg)
	}
	return &WechatAuditResult{Status: "pending", TraceID: result.TraceID}, nil
}
