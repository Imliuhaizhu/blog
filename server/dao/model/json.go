package model

import (
	"encoding/json"
	"strconv"
)

// EncodeInt64JSON 把 int64 列表编码为 JSON 数组文本，空列表编码为 "[]"。
func EncodeInt64JSON(ids []int64) string {
	if ids == nil {
		ids = []int64{}
	}
	b, err := json.Marshal(ids)
	if err != nil {
		return "[]"
	}
	return string(b)
}

// ParseInt64JSON 解析 JSON 整数数组，空值或非法内容返回空切片。
func ParseInt64JSON(raw string) []int64 {
	list := make([]int64, 0)
	if raw == "" {
		return list
	}
	_ = json.Unmarshal([]byte(raw), &list)
	if list == nil {
		list = make([]int64, 0)
	}
	return list
}

// ContainsInt64 判断整数切片中是否包含目标值。
func ContainsInt64(list []int64, target int64) bool {
	for _, item := range list {
		if item == target {
			return true
		}
	}
	return false
}

// JSONContainsArg 生成 MySQL JSON_CONTAINS 的第二参数：JSON 数字文本。
func JSONContainsArg(id int64) string {
	return strconv.FormatInt(id, 10)
}
