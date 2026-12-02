// Package services block_walk.go
package services

import (
	"encoding/json"
	"hot_keyword/models"
	"strings"
)

// embeddedActionPropKeys 定义 Props 中可能内嵌动作对象的受控字段名白名单。
var embeddedActionPropKeys = map[string]bool{
	"action":         true,
	"confirm_action": true,
	"change_action":  true,
	"cancel_action":  true,
	"submit_action":  true,
	"locked_action":  true,
	"purchase_action": true,
	"on_success":     true,
	"on_fail":        true,
	"on_error":       true,
	"on_accept":      true,
	"on_reject":      true,
	"on_complete":    true,
}

// WalkBlocks 递归遍历纯 SDUI 2.0 积木树，仅遍历 Children、Slots、Template、EmptyNode 及状态分支（Loading/Empty/Error/Fallback）。
func WalkBlocks(blocks []models.BlockItem, fn func(*models.BlockItem) error) error {
	if fn == nil {
		return nil
	}
	for i := range blocks {
		if err := walkBlockNode(&blocks[i], fn, 0); err != nil {
			return err
		}
	}
	return nil
}

func walkBlockNode(block *models.BlockItem, fn func(*models.BlockItem) error, depth int) error {
	if block == nil || depth > maxNestedBlockDepth {
		return nil
	}
	if err := fn(block); err != nil {
		return err
	}

	// 1. 一等公民 Children
	for i := range block.Children {
		if err := walkBlockNode(&block.Children[i], fn, depth+1); err != nil {
			return err
		}
	}

	// 2. 一等公民 Slots
	for _, slotBlocks := range block.Slots {
		for i := range slotBlocks {
			if err := walkBlockNode(&slotBlocks[i], fn, depth+1); err != nil {
				return err
			}
		}
	}

	// 3. 循环模板、空列表占位与状态分支
	for _, state := range []*models.BlockItem{block.Template, block.EmptyNode, block.Loading, block.Empty, block.Error, block.Fallback} {
		if state != nil {
			if err := walkBlockNode(state, fn, depth+1); err != nil {
				return err
			}
		}
	}
	return nil
}

// WalkBlockActions 递归遍历单个积木及其动作链与 Props 内嵌动作，带最大递归深度上限。
func WalkBlockActions(block *models.BlockItem, fn func(*models.BlockAction) error) error {
	if block == nil || fn == nil {
		return nil
	}
	if block.Action != nil {
		if err := walkActionChain(block.Action, fn, 0); err != nil {
			return err
		}
	}
	for _, actions := range block.Events {
		for i := range actions {
			if err := walkActionChain(&actions[i], fn, 0); err != nil {
				return err
			}
		}
	}
	if block.Props != nil {
		if err := walkPropsActions(block.Props, fn, 0); err != nil {
			return err
		}
	}
	return nil
}

// WalkActions 递归遍历积木树中的所有动作（含 Action、Events、FallbackAction、级联动作链及 Props 内嵌动作）。
func WalkActions(blocks []models.BlockItem, fn func(*models.BlockAction) error) error {
	if fn == nil {
		return nil
	}
	return WalkBlocks(blocks, func(block *models.BlockItem) error {
		return WalkBlockActions(block, fn)
	})
}

// walkPropsActions 递归遍历 Props 中内嵌的动作对象或动作数组，带最大递归深度保护。
func walkPropsActions(value interface{}, fn func(*models.BlockAction) error, depth int) error {
	if value == nil || depth > maxNestedBlockDepth {
		return nil
	}
	switch node := value.(type) {
	case []interface{}:
		for _, item := range node {
			if err := walkPropsActions(item, fn, depth+1); err != nil {
				return err
			}
		}
	case []map[string]interface{}:
		for _, item := range node {
			if err := walkPropsActions(item, fn, depth+1); err != nil {
				return err
			}
		}
	case map[string]interface{}:
		// 显式检查受控嵌入动作字段（如 action / confirm_action / change_action / on_success / on_fail 等）
		for k, v := range node {
			if v == nil {
				continue
			}
			if embeddedActionPropKeys[k] || strings.HasSuffix(k, "_action") {
				if err := walkEmbeddedActionValue(v, fn, depth+1); err != nil {
					return err
				}
				continue
			}
			if err := walkPropsActions(v, fn, depth+1); err != nil {
				return err
			}
		}
	}
	return nil
}

// walkEmbeddedActionValue 将 Props 中的单个动作对象或动作列表解码为 BlockAction 并递归遍历。
func walkEmbeddedActionValue(value interface{}, fn func(*models.BlockAction) error, depth int) error {
	if value == nil || depth > maxActionChainDepth {
		return nil
	}
	switch typed := value.(type) {
	case models.BlockAction:
		if typed.Type != "" {
			return walkActionChain(&typed, fn, depth)
		}
	case *models.BlockAction:
		if typed != nil && typed.Type != "" {
			return walkActionChain(typed, fn, depth)
		}
	case []models.BlockAction:
		for i := range typed {
			if typed[i].Type != "" {
				if err := walkActionChain(&typed[i], fn, depth); err != nil {
					return err
				}
			}
		}
	case []interface{}:
		for _, item := range typed {
			if err := walkEmbeddedActionValue(item, fn, depth+1); err != nil {
				return err
			}
		}
	case []map[string]interface{}:
		for _, item := range typed {
			if err := walkEmbeddedActionValue(item, fn, depth+1); err != nil {
				return err
			}
		}
	case map[string]interface{}:
		if actionType, ok := typed["type"].(string); ok && strings.TrimSpace(actionType) != "" {
			if encoded, err := json.Marshal(typed); err == nil {
				var embedded models.BlockAction
				if json.Unmarshal(encoded, &embedded) == nil && embedded.Type != "" {
					return walkActionChain(&embedded, fn, depth)
				}
			}
		}
	}
	return nil
}

func walkActionChain(action *models.BlockAction, fn func(*models.BlockAction) error, depth int) error {
	if action == nil || depth > maxActionChainDepth {
		return nil
	}
	if err := fn(action); err != nil {
		return err
	}
	if action.FallbackAction != nil {
		if err := walkActionChain(action.FallbackAction, fn, depth+1); err != nil {
			return err
		}
	}
	for i := range action.OnSuccess {
		if err := walkActionChain(&action.OnSuccess[i], fn, depth+1); err != nil {
			return err
		}
	}
	for i := range action.OnError {
		if err := walkActionChain(&action.OnError[i], fn, depth+1); err != nil {
			return err
		}
	}
	for i := range action.OnAccept {
		if err := walkActionChain(&action.OnAccept[i], fn, depth+1); err != nil {
			return err
		}
	}
	for i := range action.OnReject {
		if err := walkActionChain(&action.OnReject[i], fn, depth+1); err != nil {
			return err
		}
	}
	for i := range action.OnComplete {
		if err := walkActionChain(&action.OnComplete[i], fn, depth+1); err != nil {
			return err
		}
	}
	// 兼容遍历挂载在 action.Payload 中的级联动作链（含 on_fail）。
	if action.Payload != nil {
		for _, chainKey := range []string{"on_success", "on_fail", "on_error", "on_accept", "on_reject", "on_complete", "fallback_action"} {
			rawChain, ok := action.Payload[chainKey]
			if !ok || rawChain == nil {
				continue
			}
			if err := walkEmbeddedActionValue(rawChain, fn, depth+1); err != nil {
				return err
			}
		}
	}
	return nil
}
