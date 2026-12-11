// Package services sdui2_dsl.go
package services

import "hot_keyword/models"

// S2Builder 提供 SDUI 2.0 原子原语的极简流式 Go Builder，用于声明式组装无样式原语树。
type S2Builder struct {
	block models.BlockItem
}

// newS2Builder 创建内部 Builder 实例。
func newS2Builder(id, blockType, tw string) *S2Builder {
	return &S2Builder{
		block: models.BlockItem{
			ID:   id,
			Type: blockType,
			TW:   tw,
		},
	}
}

// S2View 创建 SDUI 2.0 view 万能容器原语。
func S2View(id, tw string, children ...models.BlockItem) *S2Builder {
	b := newS2Builder(id, "view", tw)
	if len(children) > 0 {
		b.block.Children = append(b.block.Children, children...)
	}
	return b
}

// S2Text 创建 SDUI 2.0 text 纯文本/富文本原语。
func S2Text(id, content, tw string) *S2Builder {
	b := newS2Builder(id, "text", tw)
	b.block.Props = map[string]interface{}{
		"content": content,
	}
	return b
}

// S2Image 创建 SDUI 2.0 image 图片原语。
func S2Image(id, src, tw string) *S2Builder {
	b := newS2Builder(id, "image", tw)
	b.block.Props = map[string]interface{}{
		"src": src,
	}
	return b
}

// S2Icon 创建 SDUI 2.0 icon 内置矢量/几何图标原语。
func S2Icon(id, name, tw string) *S2Builder {
	b := newS2Builder(id, "icon", tw)
	b.block.Props = map[string]interface{}{
		"name": name,
	}
	return b
}

// S2Scroll 创建 SDUI 2.0 scroll 横向或纵向滚动容器原语（direction 为 "x" 或 "y"）。
func S2Scroll(id, direction, tw string, children ...models.BlockItem) *S2Builder {
	b := newS2Builder(id, "scroll", tw)
	b.block.Props = map[string]interface{}{
		"direction": direction,
	}
	if len(children) > 0 {
		b.block.Children = append(b.block.Children, children...)
	}
	return b
}

// S2For 创建 SDUI 2.0 for 声明式循环渲染原语。
func S2For(id, items, tw string, template models.BlockItem) *S2Builder {
	b := newS2Builder(id, "for", tw)
	b.block.Props = map[string]interface{}{
		"items": items,
	}
	tplCopy := template
	b.block.Template = &tplCopy
	return b
}

// S2ForVirtual 创建 SDUI 2.0 for_virtual 虚拟滚动循环渲染原语（仅新壳申报 for_virtual 能力时下发）。
func S2ForVirtual(id, items, tw string, template models.BlockItem) *S2Builder {
	b := newS2Builder(id, "for_virtual", tw)
	b.block.Props = map[string]interface{}{
		"items": items,
	}
	tplCopy := template
	b.block.Template = &tplCopy
	return b
}

// S2Input 创建 SDUI 2.0 input 微信原生输入框原语。
func S2Input(id, stateKey, placeholder, tw string) *S2Builder {
	b := newS2Builder(id, "input", tw)
	b.block.Props = map[string]interface{}{
		"state_key":   stateKey,
		"placeholder": placeholder,
	}
	return b
}

// S2Picker 创建 SDUI 2.0 picker 微信原生选择器原语（mode 支持 selector/date/region）。
func S2Picker(id, mode, stateKey, tw string, children ...models.BlockItem) *S2Builder {
	b := newS2Builder(id, "picker", tw)
	b.block.Props = map[string]interface{}{
		"mode":      mode,
		"state_key": stateKey,
	}
	if len(children) > 0 {
		b.block.Children = append(b.block.Children, children...)
	}
	return b
}

// S2Button 创建 SDUI 2.0 button 微信原生按钮原语。
func S2Button(id, label, tw string) *S2Builder {
	b := newS2Builder(id, "button", tw)
	b.block.Props = map[string]interface{}{
		"label": label,
	}
	return b
}

// S2Modal 创建 SDUI 2.0 modal 居中弹窗/底部抽屉原语。
func S2Modal(id, visibleKey, tw string, children ...models.BlockItem) *S2Builder {
	b := newS2Builder(id, "modal", tw)
	b.block.Props = map[string]interface{}{
		"visible_key": visibleKey,
	}
	if len(children) > 0 {
		b.block.Children = append(b.block.Children, children...)
	}
	return b
}

// S2Chart 创建 SDUI 2.0 chart 通用图表原语。
func S2Chart(id, chartType, tw string) *S2Builder {
	b := newS2Builder(id, "chart", tw)
	b.block.Props = map[string]interface{}{
		"chart_type": chartType,
	}
	return b
}

// S2WebView 创建 SDUI 2.0 webview 受控网页承载原语。
func S2WebView(id, urlKey, tw string) *S2Builder {
	b := newS2Builder(id, "webview", tw)
	b.block.Props = map[string]interface{}{
		"url_key": urlKey,
	}
	return b
}

// WithAction 绑定节点的交互动作。
func (b *S2Builder) WithAction(action *models.BlockAction) *S2Builder {
	b.block.Action = action
	return b
}

// WithVisibleWhen 绑定节点的条件显隐表达式。
func (b *S2Builder) WithVisibleWhen(cond map[string]interface{}) *S2Builder {
	b.block.VisibleWhen = cond
	return b
}

// WithActiveTW 设置节点点击按下态的 Mini-Tailwind 样式类名。
func (b *S2Builder) WithActiveTW(tw string) *S2Builder {
	b.block.ActiveTW = tw
	return b
}

// WithCondTW 追加一条条件叠加 Mini-Tailwind 样式规则。
func (b *S2Builder) WithCondTW(when *models.ConditionRule, tw string) *S2Builder {
	b.block.ConditionalTW = append(b.block.ConditionalTW, models.ConditionalTW{
		When: when,
		TW:   tw,
	})
	return b
}

// WithProps 合并附加属性到节点的 Props 字典中。
func (b *S2Builder) WithProps(props map[string]interface{}) *S2Builder {
	if len(props) == 0 {
		return b
	}
	if b.block.Props == nil {
		b.block.Props = make(map[string]interface{}, len(props))
	}
	for k, v := range props {
		b.block.Props[k] = v
	}
	return b
}

// WithEmptyNode 为 for 循环原语设置空列表占位节点。
func (b *S2Builder) WithEmptyNode(node models.BlockItem) *S2Builder {
	nodeCopy := node
	b.block.EmptyNode = &nodeCopy
	return b
}

// WithFallback 设置块级降级子树：旧壳未申报该原语能力时，服务端能力协商会下发此子树替换。
func (b *S2Builder) WithFallback(node models.BlockItem) *S2Builder {
	nodeCopy := node
	b.block.Fallback = &nodeCopy
	return b
}

// WithLoading 为块级节点设置加载态占位组件（配合 PageDataSource.TargetBlocks 生效）。
func (b *S2Builder) WithLoading(node models.BlockItem) *S2Builder {
	nodeCopy := node
	b.block.Loading = &nodeCopy
	return b
}

// WithError 为块级节点设置异常态降级组件（配合 PageDataSource.TargetBlocks 生效）。
func (b *S2Builder) WithError(node models.BlockItem) *S2Builder {
	nodeCopy := node
	b.block.Error = &nodeCopy
	return b
}

// WithChildren 追加子节点列表。
func (b *S2Builder) WithChildren(children ...models.BlockItem) *S2Builder {
	if len(children) > 0 {
		b.block.Children = append(b.block.Children, children...)
	}
	return b
}

// Build 完成构建并返回独立的 BlockItem 值拷贝。
func (b *S2Builder) Build() models.BlockItem {
	return b.block
}

// S2SubscribeAction 构造微信一次性订阅消息动作，支持按用户接受、拒绝及完成分支编排后续动作链。
func S2SubscribeAction(tmplIDs []string, onAccept, onReject, onComplete []models.BlockAction, silent bool) *models.BlockAction {
	ids := make([]string, len(tmplIDs))
	copy(ids, tmplIDs)
	return &models.BlockAction{
		Type: "subscribe_message",
		Payload: map[string]interface{}{
			"tmpl_ids": ids,
			"silent":   silent,
		},
		OnAccept:   onAccept,
		OnReject:   onReject,
		OnComplete: onComplete,
	}
}

// S2PiggybackSubscribe 将原业务主动作包装为“搭便车静默订阅”动作链：
// 先同步触发微信订阅消息授权弹窗（silent:true），用户接受时静默 POST /api/v1/data/query 转发 gtt_analytics 累加授权次数 +1，
// 无论用户接受或拒绝，均在 on_complete 中继续执行原 mainAction。
func S2PiggybackSubscribe(tmplID, addAuthPath string, mainAction *models.BlockAction) *models.BlockAction {
	var onAccept []models.BlockAction
	if addAuthPath != "" {
		onAccept = []models.BlockAction{
			{
				Type: "request",
				Url:  "/api/v1/data/query",
				Payload: map[string]interface{}{
					"url":    "/api/v1/data/query",
					"method": "POST",
					"silent": true,
					"data": map[string]interface{}{
						"upstream": "gtt_analytics",
						"path":     addAuthPath,
						"method":   "POST",
						"body": map[string]interface{}{
							"tmpl_id": tmplID,
						},
					},
				},
			},
		}
	}
	var onComplete []models.BlockAction
	if mainAction != nil {
		onComplete = []models.BlockAction{*mainAction}
	}
	return S2SubscribeAction([]string{tmplID}, onAccept, nil, onComplete, true)
}
