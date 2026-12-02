// Package services expr_pipes.go
package services

import (
	"encoding/json"
	"fmt"
	"math"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// ApplyPipe 对单个值应用一条受控只读管道表达式（如 "format_wan"、"default:'暂无'"、"join:'、'"）
func ApplyPipe(value interface{}, pipeExpr string) interface{} {
	trimmed := strings.TrimSpace(pipeExpr)
	if trimmed == "" {
		return value
	}
	name, arg := parsePipeNameAndArg(trimmed)
	switch name {
	case "format_wan":
		return pipeFormatWan(value)
	case "format_number":
		return pipeFormatNumber(value)
	case "format_date":
		return pipeFormatDate(value, arg)
	case "format_duration":
		return pipeFormatDuration(value)
	case "length":
		return pipeLength(value)
	case "join":
		return pipeJoin(value, arg)
	case "default":
		return pipeDefault(value, arg)
	case "map_label":
		return pipeMapLabel(value, arg)
	case "date_diff_days":
		return pipeDateDiffDays(value, arg)
	case "pick_key":
		return pipePickKey(value, arg)
	case "join_field":
		return pipeJoinField(value, arg)
	case "slice":
		return pipeSlice(value, arg)
	case "count":
		return pipeLength(value)
	case "filter_eq":
		return pipeFilterEq(value, arg)
	case "format_currency":
		return pipeFormatCurrency(value, arg)
	case "relative_time":
		return pipeRelativeTime(value, arg)
	case "mask_phone":
		return pipeMaskPhone(value)
	case "trim":
		return pipeTrim(value)
	case "upper":
		return pipeUpper(value)
	case "lower":
		return pipeLower(value)
	case "replace":
		return pipeReplace(value, arg)
	case "add":
		return pipeAdd(value, arg)
	case "sub":
		return pipeSub(value, arg)
	case "mul":
		return pipeMul(value, arg)
	case "div":
		return pipeDiv(value, arg)
	case "sort_by":
		return pipeSortBy(value, arg)
	default:
		// 未注册的管道名安全透传原值，杜绝任何动态执行
		return value
	}
}

// ApplyPipes 按顺序对值依次应用多条管道表达式
func ApplyPipes(value interface{}, pipes []string) interface{} {
	current := value
	for _, p := range pipes {
		current = ApplyPipe(current, p)
	}
	return current
}

// EvaluatePipeExpression 解析并执行受控管道表达式（支持 "{{$data.play_count | format_wan}}" 与多级串联 "a | default:'0' | format_wan"）
func EvaluatePipeExpression(expr string, resolver func(path string) interface{}) interface{} {
	trimmed := strings.TrimSpace(expr)
	if trimmed == "" {
		return ""
	}
	// 剥离外层 Mustache 花括号
	if strings.HasPrefix(trimmed, "{{") && strings.HasSuffix(trimmed, "}}") {
		trimmed = strings.TrimSpace(trimmed[2 : len(trimmed)-2])
	}
	if trimmed == "" {
		return ""
	}

	parts := splitPipeSegments(trimmed)
	if len(parts) == 0 {
		return ""
	}

	basePath := strings.TrimSpace(parts[0])
	var val interface{}
	if resolver != nil {
		val = resolver(basePath)
	}
	if len(parts) == 1 {
		return val
	}
	resolvedPipes := make([]string, 0, len(parts)-1)
	for _, seg := range parts[1:] {
		resolvedPipes = append(resolvedPipes, resolveDynamicPipeArg(seg, resolver))
	}
	return ApplyPipes(val, resolvedPipes)
}

// resolveDynamicPipeArg 若管道参数（或 "field=$path" 等号右侧）以 "$" 开头且提供了 resolver，则先解析为字面量值。
func resolveDynamicPipeArg(pipeExpr string, resolver func(path string) interface{}) string {
	if resolver == nil {
		return pipeExpr
	}
	idx := strings.IndexByte(pipeExpr, ':')
	if idx < 0 {
		return pipeExpr
	}
	name := strings.TrimSpace(pipeExpr[:idx])
	rawArg := strings.TrimSpace(pipeExpr[idx+1:])
	if strings.HasPrefix(rawArg, "$") {
		if resolved := resolver(rawArg); resolved != nil {
			return name + ":" + fmt.Sprint(resolved)
		}
		return name + ":"
	}
	if eq := strings.IndexByte(rawArg, '='); eq > 0 {
		lhs := strings.TrimSpace(rawArg[:eq])
		rhs := strings.TrimSpace(rawArg[eq+1:])
		if strings.HasPrefix(rhs, "$") {
			if resolved := resolver(rhs); resolved != nil {
				return name + ":" + lhs + "=" + fmt.Sprint(resolved)
			}
			return name + ":" + lhs + "="
		}
	}
	return pipeExpr
}

// splitPipeSegments 按顶层管道符 '|' 切分表达式，忽略单引号或双引号内部的 '|'
func splitPipeSegments(expr string) []string {
	var segments []string
	var buf strings.Builder
	var quote rune
	escaped := false

	for _, r := range expr {
		if escaped {
			buf.WriteRune(r)
			escaped = false
			continue
		}
		if r == '\\' && quote != 0 {
			buf.WriteRune(r)
			escaped = true
			continue
		}
		if quote != 0 {
			if r == quote {
				quote = 0
			}
			buf.WriteRune(r)
			continue
		}
		if r == '\'' || r == '"' {
			quote = r
			buf.WriteRune(r)
			continue
		}
		if r == '|' {
			segments = append(segments, strings.TrimSpace(buf.String()))
			buf.Reset()
			continue
		}
		buf.WriteRune(r)
	}
	segments = append(segments, strings.TrimSpace(buf.String()))
	return segments
}

// parsePipeNameAndArg 解析 "name:arg" 形式的管道表达式并剥离参数外层引号
func parsePipeNameAndArg(pipeExpr string) (string, string) {
	idx := strings.IndexByte(pipeExpr, ':')
	if idx < 0 {
		return strings.TrimSpace(pipeExpr), ""
	}
	name := strings.TrimSpace(pipeExpr[:idx])
	rawArg := strings.TrimSpace(pipeExpr[idx+1:])
	return name, unquoteArg(rawArg)
}

// unquoteArg 剥离单引号或双引号包裹的参数，支持基本转义
func unquoteArg(s string) string {
	if len(s) >= 2 {
		first, last := s[0], s[len(s)-1]
		if (first == '\'' && last == '\'') || (first == '"' && last == '"') {
			inner := s[1 : len(s)-1]
			inner = strings.ReplaceAll(inner, `\'`, `'`)
			inner = strings.ReplaceAll(inner, `\"`, `"`)
			return inner
		}
	}
	return s
}

// pipeFormatWan 将数字格式化为万/亿单位：>=1e8 转 X.X亿，>=1e4 转 X.X万（保留 1 位小数并去尾 .0），否则原数字字符串
func pipeFormatWan(value interface{}) interface{} {
	if value == nil {
		return ""
	}
	num, ok := pipeToFloat64(value)
	if !ok {
		return fmt.Sprint(value)
	}
	sign := ""
	if num < 0 {
		sign = "-"
		num = -num
	}
	if num >= 1e8 {
		rounded := math.Round((num/1e8)*10) / 10
		return sign + trimTrailingDotZero(fmt.Sprintf("%.1f", rounded)) + "亿"
	}
	if num >= 1e4 {
		rounded := math.Round((num/1e4)*10) / 10
		return sign + trimTrailingDotZero(fmt.Sprintf("%.1f", rounded)) + "万"
	}
	return sign + formatCompactFloat(num)
}

// pipeFormatNumber 对数字进行千分位格式化（如 1234567 -> "1,234,567"）
func pipeFormatNumber(value interface{}) interface{} {
	if value == nil {
		return ""
	}
	num, ok := pipeToFloat64(value)
	if !ok {
		return fmt.Sprint(value)
	}
	sign := ""
	if num < 0 {
		sign = "-"
		num = -num
	}
	raw := formatCompactFloat(num)
	intPart := raw
	fracPart := ""
	if dot := strings.IndexByte(raw, '.'); dot >= 0 {
		intPart = raw[:dot]
		fracPart = raw[dot:]
	}

	n := len(intPart)
	if n <= 3 {
		return sign + intPart + fracPart
	}
	var b strings.Builder
	b.WriteString(sign)
	rem := n % 3
	if rem > 0 {
		b.WriteString(intPart[:rem])
		if n > rem {
			b.WriteByte(',')
		}
	}
	for i := rem; i < n; i += 3 {
		if i > rem {
			b.WriteByte(',')
		}
		b.WriteString(intPart[i : i+3])
	}
	b.WriteString(fracPart)
	return b.String()
}

// pipeFormatDate 格式化日期时间，支持 RFC3339 / Unix 秒 / Unix 毫秒 / YYYY-MM-DD，默认输出 YYYY-MM-DD
func pipeFormatDate(value interface{}, formatArg string) interface{} {
	if value == nil {
		return ""
	}
	t, ok := parseFlexibleTime(value)
	if !ok {
		return fmt.Sprint(value)
	}
	pattern := formatArg
	if pattern == "" {
		pattern = "YYYY-MM-DD"
	}
	layout := convertDatePatternToGoLayout(pattern)
	return t.Format(layout)
}

// pipeFormatDuration 将秒数转换为 MM:SS 格式（如 225 -> "03:45"）
func pipeFormatDuration(value interface{}) interface{} {
	if value == nil {
		return "00:00"
	}
	num, ok := pipeToFloat64(value)
	if !ok {
		return fmt.Sprint(value)
	}
	totalSec := int64(math.Round(num))
	if totalSec < 0 {
		totalSec = 0
	}
	mins := totalSec / 60
	secs := totalSec % 60
	return fmt.Sprintf("%02d:%02d", mins, secs)
}

// pipeLength 计算数组/切片/Map 长度或字符串的 UTF-8 字符数
func pipeLength(value interface{}) interface{} {
	if value == nil {
		return 0
	}
	if s, ok := value.(string); ok {
		return utf8.RuneCountInString(s)
	}
	rv := reflect.ValueOf(value)
	switch rv.Kind() {
	case reflect.Slice, reflect.Array, reflect.Map:
		return rv.Len()
	default:
		return 0
	}
}

// pipeJoin 将数组/切片拼接为字符串，默认分隔符为 " / "，支持自定义分隔符
func pipeJoin(value interface{}, sepArg string) interface{} {
	if value == nil {
		return ""
	}
	sep := sepArg
	if sep == "" {
		sep = " / "
	}
	rv := reflect.ValueOf(value)
	if rv.Kind() != reflect.Slice && rv.Kind() != reflect.Array {
		return fmt.Sprint(value)
	}
	parts := make([]string, 0, rv.Len())
	for i := 0; i < rv.Len(); i++ {
		elem := rv.Index(i).Interface()
		if elem == nil {
			continue
		}
		parts = append(parts, fmt.Sprint(elem))
	}
	return strings.Join(parts, sep)
}

// pipeDefault 当值为 nil、空字符串或空集合时返回兜底值
func pipeDefault(value interface{}, fallback string) interface{} {
	if isEmptyValue(value) {
		return fallback
	}
	return value
}

// pipeMapLabel 按 "k1=v1,k2=v2" 规则将枚举值映射为展示文本，未命中返回原值
func pipeMapLabel(value interface{}, mappingArg string) interface{} {
	if value == nil || mappingArg == "" {
		return value
	}
	key := fmt.Sprint(value)
	pairs := strings.Split(mappingArg, ",")
	for _, pair := range pairs {
		eq := strings.IndexByte(pair, '=')
		if eq < 0 {
			continue
		}
		k := strings.TrimSpace(pair[:eq])
		v := strings.TrimSpace(pair[eq+1:])
		if k == key {
			return v
		}
	}
	return value
}

// pipeDateDiffDays 计算含两端日期的天数差（如 2026-11-01 到 2026-11-03 返回 3）
func pipeDateDiffDays(value interface{}, arg string) interface{} {
	startVal, endVal, ok := extractDateRange(value, arg)
	if !ok {
		return 0
	}
	tStart, ok1 := parseFlexibleTime(startVal)
	tEnd, ok2 := parseFlexibleTime(endVal)
	if !ok1 || !ok2 {
		return 0
	}
	// 归零到 UTC 日历日，避免夏令时或时分秒偏移影响天数差
	d1 := time.Date(tStart.Year(), tStart.Month(), tStart.Day(), 0, 0, 0, 0, time.UTC)
	d2 := time.Date(tEnd.Year(), tEnd.Month(), tEnd.Day(), 0, 0, 0, 0, time.UTC)
	diff := int(d2.Sub(d1).Hours() / 24)
	if diff < 0 {
		diff = -diff
	}
	return diff + 1
}

// extractDateRange 从输入值或参数中提取起止日期
func extractDateRange(value interface{}, arg string) (interface{}, interface{}, bool) {
	// 1. 若管道参数显式提供结束日期，则 value 作为开始日期
	if arg != "" && value != nil {
		return value, arg, true
	}
	// 2. 支持逗号分隔字符串 "start,end"；单日期字符串默认与当前时间 time.Now() 比较
	if s, ok := value.(string); ok {
		parts := strings.Split(s, ",")
		if len(parts) == 2 {
			return strings.TrimSpace(parts[0]), strings.TrimSpace(parts[1]), true
		}
		if strings.TrimSpace(s) != "" {
			return strings.TrimSpace(s), time.Now(), true
		}
		return nil, nil, false
	}
	// 3. 支持对象 map{"start": ..., "end": ...}
	if m, ok := value.(map[string]interface{}); ok {
		startVal, hasStart := m["start"]
		if !hasStart {
			startVal, hasStart = m["start_date"]
		}
		endVal, hasEnd := m["end"]
		if !hasEnd {
			endVal, hasEnd = m["end_date"]
		}
		if hasStart && hasEnd {
			return startVal, endVal, true
		}
		return nil, nil, false
	}
	// 4. 支持长度为 2 的切片/数组
	if value != nil {
		rv := reflect.ValueOf(value)
		if (rv.Kind() == reflect.Slice || rv.Kind() == reflect.Array) && rv.Len() == 2 {
			return rv.Index(0).Interface(), rv.Index(1).Interface(), true
		}
	}
	return nil, nil, false
}

// parseFlexibleTime 解析多种常见时间格式（time.Time / RFC3339 / YYYY-MM-DD / Unix 秒 / Unix 毫秒）
func parseFlexibleTime(value interface{}) (time.Time, bool) {
	switch v := value.(type) {
	case time.Time:
		return v, !v.IsZero()
	case *time.Time:
		if v == nil || v.IsZero() {
			return time.Time{}, false
		}
		return *v, true
	case int:
		return unixNumberToTime(int64(v)), true
	case int32:
		return unixNumberToTime(int64(v)), true
	case int64:
		return unixNumberToTime(v), true
	case uint:
		return unixNumberToTime(int64(v)), true
	case uint64:
		return unixNumberToTime(int64(v)), true
	case float64:
		return unixNumberToTime(int64(v)), true
	case json.Number:
		if i, err := v.Int64(); err == nil {
			return unixNumberToTime(i), true
		}
		if f, err := v.Float64(); err == nil {
			return unixNumberToTime(int64(f)), true
		}
		return time.Time{}, false
	case string:
		s := strings.TrimSpace(v)
		if s == "" {
			return time.Time{}, false
		}
		// 纯数字字符串按 Unix 时间戳解析
		if ts, err := strconv.ParseInt(s, 10, 64); err == nil {
			return unixNumberToTime(ts), true
		}
		layouts := []string{
			time.RFC3339Nano,
			time.RFC3339,
			"2006-01-02 15:04:05",
			"2006-01-02 15:04",
			"2006-01-02",
			"2006/01/02 15:04:05",
			"2006/01/02",
		}
		for _, layout := range layouts {
			if t, err := time.ParseInLocation(layout, s, time.Local); err == nil {
				return t, true
			}
		}
		return time.Time{}, false
	default:
		return time.Time{}, false
	}
}

// unixNumberToTime 自动区分 Unix 秒与 Unix 毫秒并转换为本地时间
func unixNumberToTime(ts int64) time.Time {
	abs := ts
	if abs < 0 {
		abs = -abs
	}
	if abs >= 1e12 {
		return time.UnixMilli(ts).In(time.Local)
	}
	return time.Unix(ts, 0).In(time.Local)
}

// convertDatePatternToGoLayout 将前端友好的日期占位符转换为 Go time.Format 模板
func convertDatePatternToGoLayout(pattern string) string {
	replacer := strings.NewReplacer(
		"YYYY", "2006",
		"MM", "01",
		"DD", "02",
		"HH", "15",
		"mm", "04",
		"ss", "05",
	)
	return replacer.Replace(pattern)
}

// pipeToFloat64 将常见数值或数字字符串安全转换为 float64
func pipeToFloat64(value interface{}) (float64, bool) {
	switch v := value.(type) {
	case int:
		return float64(v), true
	case int8:
		return float64(v), true
	case int16:
		return float64(v), true
	case int32:
		return float64(v), true
	case int64:
		return float64(v), true
	case uint:
		return float64(v), true
	case uint8:
		return float64(v), true
	case uint16:
		return float64(v), true
	case uint32:
		return float64(v), true
	case uint64:
		return float64(v), true
	case float32:
		return float64(v), true
	case float64:
		return v, true
	case json.Number:
		f, err := v.Float64()
		return f, err == nil
	case string:
		s := strings.TrimSpace(v)
		if s == "" {
			return 0, false
		}
		f, err := strconv.ParseFloat(s, 64)
		return f, err == nil
	default:
		return 0, false
	}
}

// trimTrailingDotZero 去除字符串末尾的 ".0"
func trimTrailingDotZero(s string) string {
	return strings.TrimSuffix(s, ".0")
}

// formatCompactFloat 将浮点数格式化为无多余尾零的字符串
func formatCompactFloat(num float64) string {
	if num == math.Trunc(num) {
		return strconv.FormatInt(int64(num), 10)
	}
	return strconv.FormatFloat(num, 'f', -1, 64)
}

// isEmptyValue 判断值是否为空（nil、空字符串或空切片/数组/Map）
func isEmptyValue(value interface{}) bool {
	if value == nil {
		return true
	}
	if s, ok := value.(string); ok {
		return s == ""
	}
	rv := reflect.ValueOf(value)
	switch rv.Kind() {
	case reflect.Slice, reflect.Array, reflect.Map:
		return rv.Len() == 0
	default:
		return false
	}
}

// isUnsafePipeKey 拦截原型污染敏感键名，保持与前端 Safe Pipes 完全同构。
func isUnsafePipeKey(key string) bool {
	switch key {
	case "__proto__", "constructor", "prototype":
		return true
	default:
		return false
	}
}

// pipePickKey 从对象/Map 中按动态键名安全取出子值（如 pick_key:'飙升榜' 或 pick_key:$state.tab）。
func pipePickKey(value interface{}, keyArg string) interface{} {
	key := strings.TrimSpace(keyArg)
	if value == nil || key == "" || isUnsafePipeKey(key) {
		return nil
	}
	if m, ok := value.(map[string]interface{}); ok {
		return m[key]
	}
	rv := reflect.ValueOf(value)
	if rv.Kind() == reflect.Map && rv.Type().Key().Kind() == reflect.String {
		elem := rv.MapIndex(reflect.ValueOf(key))
		if elem.IsValid() {
			return elem.Interface()
		}
	}
	return nil
}

// getNestedPipeField 安全按点分路径从 map 中取值，拦截原型污染敏感键。
func getNestedPipeField(m map[string]interface{}, path string) (interface{}, bool) {
	if m == nil || path == "" {
		return nil, false
	}
	parts := strings.Split(path, ".")
	var current interface{} = m
	for _, part := range parts {
		key := strings.TrimSpace(part)
		if key == "" || isUnsafePipeKey(key) {
			return nil, false
		}
		curMap, ok := current.(map[string]interface{})
		if !ok {
			return nil, false
		}
		val, exists := curMap[key]
		if !exists {
			return nil, false
		}
		current = val
	}
	return current, true
}

// pipeJoinField 从对象数组中提取指定字段（支持点分嵌套路径）并拼接为字符串（如 join_field:'name' 或 join_field:'artist.name,/'）。
func pipeJoinField(value interface{}, arg string) interface{} {
	if value == nil {
		return ""
	}
	field := strings.TrimSpace(arg)
	sep := " / "
	if idx := strings.IndexByte(arg, ','); idx >= 0 {
		field = strings.TrimSpace(arg[:idx])
		if customSep := arg[idx+1:]; customSep != "" {
			sep = customSep
		}
	}
	if field == "" || isUnsafePipeKey(field) {
		return ""
	}
	rv := reflect.ValueOf(value)
	if rv.Kind() != reflect.Slice && rv.Kind() != reflect.Array {
		return ""
	}
	parts := make([]string, 0, rv.Len())
	for i := 0; i < rv.Len(); i++ {
		elem := rv.Index(i).Interface()
		if elem == nil {
			continue
		}
		if m, ok := elem.(map[string]interface{}); ok {
			if fv, exists := getNestedPipeField(m, field); exists && fv != nil {
				text := strings.TrimSpace(fmt.Sprint(fv))
				if text != "" {
					parts = append(parts, text)
				}
			}
		} else {
			text := strings.TrimSpace(fmt.Sprint(elem))
			if text != "" {
				parts = append(parts, text)
			}
		}
	}
	return strings.Join(parts, sep)
}

// pipeSlice 对数组/切片/字符串执行安全切片截取（支持 "start,end" 或 "end"，如 slice:'0,20' / slice:'20'）。
func pipeSlice(value interface{}, arg string) interface{} {
	if value == nil {
		return nil
	}
	start, end, hasEnd := parseSliceBounds(arg)
	if s, ok := value.(string); ok {
		runes := []rune(s)
		n := len(runes)
		if start < 0 {
			start = 0
		}
		if start > n {
			return ""
		}
		if !hasEnd || end > n {
			end = n
		}
		if end < start {
			return ""
		}
		return string(runes[start:end])
	}
	rv := reflect.ValueOf(value)
	if rv.Kind() != reflect.Slice && rv.Kind() != reflect.Array {
		return value
	}
	n := rv.Len()
	if start < 0 {
		start = 0
	}
	if start > n {
		return []interface{}{}
	}
	if !hasEnd || end > n {
		end = n
	}
	if end < start {
		return []interface{}{}
	}
	out := make([]interface{}, 0, end-start)
	for i := start; i < end; i++ {
		out = append(out, rv.Index(i).Interface())
	}
	return out
}

// parseSliceBounds 解析 slice 参数（"start,end" 或 "end"）。
func parseSliceBounds(arg string) (int, int, bool) {
	trimmed := strings.TrimSpace(arg)
	if trimmed == "" {
		return 0, 0, false
	}
	if idx := strings.IndexByte(trimmed, ','); idx >= 0 {
		s, err1 := strconv.Atoi(strings.TrimSpace(trimmed[:idx]))
		if err1 != nil {
			s = 0
		}
		endStr := strings.TrimSpace(trimmed[idx+1:])
		if endStr == "" {
			return s, 0, false
		}
		e, err2 := strconv.Atoi(endStr)
		if err2 != nil {
			return s, 0, false
		}
		return s, e, true
	}
	e, err := strconv.Atoi(trimmed)
	if err != nil {
		return 0, 0, false
	}
	return 0, e, true
}

// pipeFilterEq 按 "field=value" 或 "field:value" 条件过滤对象数组，支持嵌套路径（如 filter_eq:'user.role=vip'）。
func pipeFilterEq(value interface{}, arg string) interface{} {
	if value == nil {
		return []interface{}{}
	}
	rv := reflect.ValueOf(value)
	if rv.Kind() != reflect.Slice && rv.Kind() != reflect.Array {
		return []interface{}{}
	}
	sepIdx := strings.IndexByte(arg, '=')
	if sepIdx <= 0 {
		sepIdx = strings.IndexByte(arg, ':')
	}
	if sepIdx <= 0 {
		return value
	}
	field := strings.TrimSpace(arg[:sepIdx])
	expected := strings.TrimSpace(arg[sepIdx+1:])
	if field == "" || isUnsafePipeKey(field) {
		return []interface{}{}
	}
	out := make([]interface{}, 0, rv.Len())
	for i := 0; i < rv.Len(); i++ {
		elem := rv.Index(i).Interface()
		m, ok := elem.(map[string]interface{})
		if !ok {
			continue
		}
		actual, exists := getNestedPipeField(m, field)
		if !exists || actual == nil {
			continue
		}
		if strings.EqualFold(strings.TrimSpace(fmt.Sprint(actual)), expected) {
			out = append(out, elem)
		}
	}
	return out
}

// pipeFormatCurrency 货币金额格式化（默认前缀 ¥，保留 2 位小数并带千分位）
func pipeFormatCurrency(value interface{}, arg string) interface{} {
	if value == nil {
		return ""
	}
	num, ok := pipeToFloat64(value)
	if !ok {
		return fmt.Sprint(value)
	}
	symbol := "¥"
	decimals := 2
	if trimmed := strings.TrimSpace(arg); trimmed != "" {
		parts := strings.Split(trimmed, ",")
		if len(parts) >= 1 && strings.TrimSpace(parts[0]) != "" {
			if d, err := strconv.Atoi(strings.TrimSpace(parts[0])); err == nil && len(parts) == 1 {
				decimals = clampDecimals(d)
			} else {
				symbol = unquoteArg(strings.TrimSpace(parts[0]))
			}
		}
		if len(parts) >= 2 {
			if d, err := strconv.Atoi(strings.TrimSpace(parts[1])); err == nil {
				decimals = clampDecimals(d)
			}
		}
	}
	sign := ""
	if num < 0 {
		sign = "-"
		num = -num
	}
	fixed := fmt.Sprintf("%.*f", decimals, num)
	intPart := fixed
	fracPart := ""
	if dot := strings.IndexByte(fixed, '.'); dot >= 0 {
		intPart = fixed[:dot]
		fracPart = fixed[dot:]
	}
	return sign + symbol + addThousandsSeparator(intPart) + fracPart
}

// clampDecimals 将小数位限制在 0..6 范围内。
func clampDecimals(d int) int {
	if d < 0 {
		return 0
	}
	if d > 6 {
		return 6
	}
	return d
}

// addThousandsSeparator 为纯数字整数部分添加千分位逗号。
func addThousandsSeparator(intPart string) string {
	n := len(intPart)
	if n <= 3 {
		return intPart
	}
	var b strings.Builder
	rem := n % 3
	if rem > 0 {
		b.WriteString(intPart[:rem])
		if n > rem {
			b.WriteByte(',')
		}
	}
	for i := rem; i < n; i += 3 {
		if i > rem {
			b.WriteByte(',')
		}
		b.WriteString(intPart[i : i+3])
	}
	return b.String()
}

// pipeRelativeTime 将时间转换为中文相对时间（刚刚/N分钟前/N小时前/N天前，超 30 天回退 YYYY-MM-DD）
func pipeRelativeTime(value interface{}, arg string) interface{} {
	if value == nil {
		return ""
	}
	t, ok := parseFlexibleTime(value)
	if !ok {
		return fmt.Sprint(value)
	}
	now := time.Now()
	if strings.TrimSpace(arg) != "" {
		if parsedNow, okNow := parseFlexibleTime(arg); okNow {
			now = parsedNow
		}
	}
	diffSec := int64(now.Sub(t).Seconds())
	if diffSec < 60 {
		return "刚刚"
	}
	if diffSec < 3600 {
		return fmt.Sprintf("%d分钟前", diffSec/60)
	}
	if diffSec < 86400 {
		return fmt.Sprintf("%d小时前", diffSec/3600)
	}
	days := diffSec / 86400
	if days <= 30 {
		return fmt.Sprintf("%d天前", days)
	}
	return t.Format("2006-01-02")
}

// pipeMaskPhone 手机号脱敏（保留前 3 位与后 4 位，中间替换为 ****）
func pipeMaskPhone(value interface{}) interface{} {
	if value == nil {
		return ""
	}
	runes := []rune(strings.TrimSpace(fmt.Sprint(value)))
	if len(runes) < 7 {
		return string(runes)
	}
	return string(runes[:3]) + "****" + string(runes[len(runes)-4:])
}

// pipeTrim 去除字符串首尾空白
func pipeTrim(value interface{}) interface{} {
	if value == nil {
		return ""
	}
	return strings.TrimSpace(fmt.Sprint(value))
}

// pipeUpper 字符串转大写
func pipeUpper(value interface{}) interface{} {
	if value == nil {
		return ""
	}
	return strings.ToUpper(fmt.Sprint(value))
}

// pipeLower 字符串转小写
func pipeLower(value interface{}) interface{} {
	if value == nil {
		return ""
	}
	return strings.ToLower(fmt.Sprint(value))
}

// pipeReplace 字面量全量替换（无正则注入风险，参数格式 "from,to"）
func pipeReplace(value interface{}, arg string) interface{} {
	if value == nil {
		return ""
	}
	text := fmt.Sprint(value)
	commaIdx := strings.IndexByte(arg, ',')
	if commaIdx < 0 {
		return text
	}
	from := unquoteArg(strings.TrimSpace(arg[:commaIdx]))
	to := unquoteArg(strings.TrimSpace(arg[commaIdx+1:]))
	if from == "" {
		return text
	}
	return strings.ReplaceAll(text, from, to)
}

// pipeAdd 受控数值加法
func pipeAdd(value interface{}, arg string) interface{} {
	a, _ := pipeToFloat64(value)
	b, _ := pipeToFloat64(arg)
	return a + b
}

// pipeSub 受控数值减法
func pipeSub(value interface{}, arg string) interface{} {
	a, _ := pipeToFloat64(value)
	b, _ := pipeToFloat64(arg)
	return a - b
}

// pipeMul 受控数值乘法
func pipeMul(value interface{}, arg string) interface{} {
	a, _ := pipeToFloat64(value)
	b, _ := pipeToFloat64(arg)
	return a * b
}

// pipeDiv 受控数值除法（除数为 0 时安全返回 0）
func pipeDiv(value interface{}, arg string) interface{} {
	a, _ := pipeToFloat64(value)
	b, ok := pipeToFloat64(arg)
	if !ok || b == 0 {
		return float64(0)
	}
	return a / b
}

// pipeSortBy 按指定字段不可变排序数组（支持 "field" / "field,desc" / "-field"）
func pipeSortBy(value interface{}, arg string) interface{} {
	if value == nil {
		return []interface{}{}
	}
	rv := reflect.ValueOf(value)
	if rv.Kind() != reflect.Slice && rv.Kind() != reflect.Array {
		return []interface{}{}
	}
	field := ""
	desc := false
	raw := strings.TrimSpace(arg)
	if raw != "" {
		if idx := strings.IndexByte(raw, ','); idx >= 0 {
			field = unquoteArg(strings.TrimSpace(raw[:idx]))
			desc = strings.EqualFold(unquoteArg(strings.TrimSpace(raw[idx+1:])), "desc")
		} else if strings.HasPrefix(raw, "-") {
			field = strings.TrimSpace(raw[1:])
			desc = true
		} else {
			field = unquoteArg(raw)
		}
	}
	out := make([]interface{}, rv.Len())
	for i := 0; i < rv.Len(); i++ {
		out[i] = rv.Index(i).Interface()
	}
	if field == "" || isUnsafePipeKey(field) {
		return out
	}
	sort.SliceStable(out, func(i, j int) bool {
		var va, vb interface{} = out[i], out[j]
		if ma, ok := out[i].(map[string]interface{}); ok {
			va, _ = getNestedPipeField(ma, field)
		}
		if mb, ok := out[j].(map[string]interface{}); ok {
			vb, _ = getNestedPipeField(mb, field)
		}
		if va == nil && vb == nil {
			return false
		}
		if va == nil {
			return !desc
		}
		if vb == nil {
			return desc
		}
		na, okA := pipeToFloat64(va)
		nb, okB := pipeToFloat64(vb)
		var less bool
		if okA && okB {
			if na == nb {
				return false
			}
			less = na < nb
		} else {
			sa, sb := fmt.Sprint(va), fmt.Sprint(vb)
			if sa == sb {
				return false
			}
			less = sa < sb
		}
		if desc {
			return !less
		}
		return less
	})
	return out
}
