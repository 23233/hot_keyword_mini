// Package services gtt_cutover_flags.go
package services

import (
	"os"
	"strings"
)

// IsGTTCutoverForceOff 判断是否启用了全局应急强制关闭开关（GTT_CUTOVER_FORCE_OFF=true）。
// 默认 false：数据分析域全量直走本地业务态 + gtt_bk /internal/v1/* 纯数据引擎，不再使用分批灰度开关。
func IsGTTCutoverForceOff() bool {
	return strings.EqualFold(strings.TrimSpace(os.Getenv("GTT_CUTOVER_FORCE_OFF")), "true")
}
