// Package services expr_pipes_test.go
package services

import (
	"testing"
	"time"
)

// TestExprPipes 全面验证 9 个受控只读 Pipe 纯函数及多级管道表达式执行
func TestExprPipes(t *testing.T) {
	t.Run("format_wan", func(t *testing.T) {
		cases := []struct {
			in   interface{}
			want string
		}{
			{150000000, "1.5亿"},
			{200000000, "2亿"},
			{12500, "1.3万"},
			{10000, "1万"},
			{9999, "9999"},
			{"54321", "5.4万"},
			{-120000, "-12万"},
		}
		for _, tc := range cases {
			got := ApplyPipe(tc.in, "format_wan")
			if got != tc.want {
				t.Errorf("format_wan(%v) = %v, want %v", tc.in, got, tc.want)
			}
		}
	})

	t.Run("format_number", func(t *testing.T) {
		cases := []struct {
			in   interface{}
			want string
		}{
			{1234567, "1,234,567"},
			{999, "999"},
			{-1234567.89, "-1,234,567.89"},
			{"1000000", "1,000,000"},
		}
		for _, tc := range cases {
			got := ApplyPipe(tc.in, "format_number")
			if got != tc.want {
				t.Errorf("format_number(%v) = %v, want %v", tc.in, got, tc.want)
			}
		}
	})

	t.Run("format_date", func(t *testing.T) {
		ref := time.Date(2026, 11, 3, 14, 35, 0, 0, time.Local)
		if got := ApplyPipe(ref.Format(time.RFC3339), "format_date"); got != "2026-11-03" {
			t.Errorf("RFC3339 默认格式化失败: got=%v", got)
		}
		if got := ApplyPipe(ref.Unix(), "format_date:'YYYY-MM-DD HH:mm'"); got != "2026-11-03 14:35" {
			t.Errorf("Unix 秒格式化失败: got=%v", got)
		}
		if got := ApplyPipe(ref.UnixMilli(), "format_date:'YYYY-MM-DD HH:mm'"); got != "2026-11-03 14:35" {
			t.Errorf("Unix 毫秒格式化失败: got=%v", got)
		}
		if got := ApplyPipe("2026-11-03", "format_date"); got != "2026-11-03" {
			t.Errorf("YYYY-MM-DD 格式化失败: got=%v", got)
		}
	})

	t.Run("format_duration", func(t *testing.T) {
		cases := []struct {
			in   interface{}
			want string
		}{
			{225, "03:45"},
			{0, "00:00"},
			{65, "01:05"},
			{-10, "00:00"},
		}
		for _, tc := range cases {
			got := ApplyPipe(tc.in, "format_duration")
			if got != tc.want {
				t.Errorf("format_duration(%v) = %v, want %v", tc.in, got, tc.want)
			}
		}
	})

	t.Run("length", func(t *testing.T) {
		if got := ApplyPipe("歌推推Go", "length"); got != 5 {
			t.Errorf("UTF-8 字符串长度错误: got=%v want=5", got)
		}
		if got := ApplyPipe([]string{"a", "b", "c"}, "length"); got != 3 {
			t.Errorf("数组长度错误: got=%v want=3", got)
		}
		if got := ApplyPipe(nil, "length"); got != 0 {
			t.Errorf("nil 长度错误: got=%v want=0", got)
		}
	})

	t.Run("join", func(t *testing.T) {
		tags := []string{"抖音", "快手", "视频号"}
		if got := ApplyPipe(tags, "join"); got != "抖音 / 快手 / 视频号" {
			t.Errorf("默认 join 失败: got=%v", got)
		}
		if got := ApplyPipe(tags, "join:'、'"); got != "抖音、快手、视频号" {
			t.Errorf("自定义分隔符 join 失败: got=%v", got)
		}
	})

	t.Run("default", func(t *testing.T) {
		if got := ApplyPipe(nil, "default:'暂无'"); got != "暂无" {
			t.Errorf("nil 兜底失败: got=%v", got)
		}
		if got := ApplyPipe("", "default:'暂无'"); got != "暂无" {
			t.Errorf("空串兜底失败: got=%v", got)
		}
		if got := ApplyPipe("有效值", "default:'暂无'"); got != "有效值" {
			t.Errorf("非空值不应触发兜底: got=%v", got)
		}
	})

	t.Run("map_label", func(t *testing.T) {
		pipe := "map_label:'active=正常,abnormal=异常'"
		if got := ApplyPipe("active", pipe); got != "正常" {
			t.Errorf("map_label 命中失败: got=%v", got)
		}
		if got := ApplyPipe("abnormal", pipe); got != "异常" {
			t.Errorf("map_label 命中失败: got=%v", got)
		}
		if got := ApplyPipe("unknown", pipe); got != "unknown" {
			t.Errorf("map_label 未命中应返回原值: got=%v", got)
		}
	})

	t.Run("date_diff_days", func(t *testing.T) {
		if got := ApplyPipe("2026-11-01,2026-11-03", "date_diff_days"); got != 3 {
			t.Errorf("字符串日期差失败: got=%v want=3", got)
		}
		obj := map[string]interface{}{"start": "2026-11-01", "end": "2026-11-03"}
		if got := ApplyPipe(obj, "date_diff_days"); got != 3 {
			t.Errorf("对象日期差失败: got=%v want=3", got)
		}
		if got := ApplyPipe("2026-11-01,2026-11-01", "date_diff_days"); got != 1 {
			t.Errorf("同日日期差应为 1: got=%v", got)
		}
	})

	t.Run("EvaluatePipeExpression_串联表达式", func(t *testing.T) {
		data := map[string]interface{}{
			"$data.play_count": 125000,
			"$data.empty_num":  nil,
			"$data.status":     "active",
		}
		resolver := func(path string) interface{} {
			return data[path]
		}

		if got := EvaluatePipeExpression("{{$data.play_count | format_wan}}", resolver); got != "12.5万" {
			t.Errorf("Mustache 单级表达式失败: got=%v", got)
		}
		if got := EvaluatePipeExpression("$data.empty_num | default:'25000' | format_wan", resolver); got != "2.5万" {
			t.Errorf("多级串联表达式失败: got=%v", got)
		}
		if got := EvaluatePipeExpression("{{$data.status | map_label:'active=正常,abnormal=异常' | default:'未知'}}", resolver); got != "正常" {
			t.Errorf("多级枚举映射串联失败: got=%v", got)
		}
	})
}
