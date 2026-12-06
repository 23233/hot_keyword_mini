// Package models jsonb.go
package models

import (
	"database/sql/driver"
	"encoding/json"
	"fmt"
	"strings"
)

// NormalizeJSONBObject 将空字符串或空白串归一化为合法的 JSON 对象 "{}"，避免 PostgreSQL jsonb 写入报 22P02。
// NormalizeJSONBObject 将空字符串、空白串或 JSON null 归一化为合法的 JSON 对象 "{}"，避免 PostgreSQL jsonb 写入报 22P02 或残留 null。
func NormalizeJSONBObject(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || strings.EqualFold(trimmed, "null") {
		return "{}"
	}
	return trimmed
}

// NormalizeJSONBArray 将空字符串、空白串或 JSON null 归一化为合法的 JSON 数组 "[]"，避免 PostgreSQL jsonb 写入报 22P02 或残留 null。
func NormalizeJSONBArray(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || strings.EqualFold(trimmed, "null") {
		return "[]"
	}
	return trimmed
}

// JSONBObject 表示 PostgreSQL 原生 jsonb 对象列受控类型，默认归一化为 "{}"。
type JSONBObject string

// Value 实现 driver.Valuer 接口，确保写入 PostgreSQL jsonb 列时始终为合法 JSON 对象。
func (j JSONBObject) Value() (driver.Value, error) {
	normalized := NormalizeJSONBObject(string(j))
	if !json.Valid([]byte(normalized)) {
		return nil, fmt.Errorf("JSONBObject 包含非法 JSON: %s", normalized)
	}
	return normalized, nil
}

// Scan 实现 sql.Scanner 接口，从 PostgreSQL 读取 jsonb 字节或字符串。
func (j *JSONBObject) Scan(src interface{}) error {
	val, err := scanJSONBString(src, "{}")
	if err != nil {
		return err
	}
	*j = JSONBObject(val)
	return nil
}

// GormDataType 声明 GORM 迁移与查询时的原生 PostgreSQL 字段类型。
func (JSONBObject) GormDataType() string {
	return "jsonb"
}

// JSONBArray 表示 PostgreSQL 原生 jsonb 数组列受控类型，默认归一化为 "[]"。
type JSONBArray string

// Value 实现 driver.Valuer 接口，确保写入 PostgreSQL jsonb 列时始终为合法 JSON 数组。
func (j JSONBArray) Value() (driver.Value, error) {
	normalized := NormalizeJSONBArray(string(j))
	if !json.Valid([]byte(normalized)) {
		return nil, fmt.Errorf("JSONBArray 包含非法 JSON: %s", normalized)
	}
	return normalized, nil
}

// Scan 实现 sql.Scanner 接口，从 PostgreSQL 读取 jsonb 字节或字符串。
func (j *JSONBArray) Scan(src interface{}) error {
	val, err := scanJSONBString(src, "[]")
	if err != nil {
		return err
	}
	*j = JSONBArray(val)
	return nil
}

// GormDataType 声明 GORM 迁移与查询时的原生 PostgreSQL 字段类型。
func (JSONBArray) GormDataType() string {
	return "jsonb"
}

// JSONBValue 表示通用 PostgreSQL 原生 jsonb 任意 JSON 值（对象、数组、标量或 null）。
type JSONBValue json.RawMessage

// Value 实现 driver.Valuer 接口，空值时归一化为 "null"。
func (j JSONBValue) Value() (driver.Value, error) {
	trimmed := strings.TrimSpace(string(j))
	if trimmed == "" {
		return "null", nil
	}
	if !json.Valid([]byte(trimmed)) {
		return nil, fmt.Errorf("JSONBValue 包含非法 JSON: %s", trimmed)
	}
	return trimmed, nil
}

// Scan 实现 sql.Scanner 接口，从 PostgreSQL 读取任意 jsonb 数据。
func (j *JSONBValue) Scan(src interface{}) error {
	val, err := scanJSONBString(src, "null")
	if err != nil {
		return err
	}
	*j = JSONBValue(val)
	return nil
}

// GormDataType 声明 GORM 迁移与查询时的原生 PostgreSQL 字段类型。
func (JSONBValue) GormDataType() string {
	return "jsonb"
}

// scanJSONBString 统一将数据库驱动返回的 []byte / string / nil 转换为规范化 JSON 字符串。
func scanJSONBString(src interface{}, fallback string) (string, error) {
	if src == nil {
		return fallback, nil
	}
	switch v := src.(type) {
	case []byte:
		trimmed := strings.TrimSpace(string(v))
		if trimmed == "" {
			return fallback, nil
		}
		return trimmed, nil
	case string:
		trimmed := strings.TrimSpace(v)
		if trimmed == "" {
			return fallback, nil
		}
		return trimmed, nil
	default:
		return "", fmt.Errorf("无法将类型 %T 扫描为 jsonb 字符串", src)
	}
}
