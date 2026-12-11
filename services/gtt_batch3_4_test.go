// Package services gtt_batch3_4_test.go
package services

import (
	"testing"
)

// TestBuildGTTFavoriteListPayloadKeepsNamedSections 校验收藏列表切流响应不含伪造信封里的 data 字段，
// 且适配后 songs/playlists/artists/user_playlists 四类命名分区齐全。
// 背景：前端 request 动作会把「code 为数字且存在 data」的响应当成未解包信封二次解包，
// 一旦响应里带 data，$data.favorites 会被替换成裸数组，收藏页切换 Tab 后列表全空。
func TestBuildGTTFavoriteListPayloadKeepsNamedSections(t *testing.T) {
	items := []interface{}{
		map[string]interface{}{"type": "song", "song_id": "s1", "song_name": "歌曲一"},
		map[string]interface{}{"type": "song", "song_id": "s2", "song_name": "歌曲二"},
	}

	payload := buildGTTFavoriteListPayload(items)

	if code, ok := payload["code"].(int); !ok || code != 0 {
		t.Fatalf("响应 code 必须为 0，实际: %#v", payload["code"])
	}
	if _, exists := payload["data"]; exists {
		t.Fatalf("响应严禁输出 data 字段，否则前端会把 $data.favorites 覆盖成裸数组: %#v", payload)
	}
	gotItems, ok := payload["items"].([]interface{})
	if !ok || len(gotItems) != len(items) {
		t.Fatalf("响应 items 必须保留全部收藏条目，实际: %#v", payload["items"])
	}

	// 适配后四类命名分区必须同时存在且与 items 一致，供各 Tab 分别绑定
	AdaptGTTAnalyticsResponse("/mini_analysis/u/favorite/list", payload)
	for _, key := range []string{"items", "songs", "playlists", "artists", "user_playlists"} {
		arr, ok := payload[key].([]interface{})
		if !ok || len(arr) != len(items) {
			t.Fatalf("适配后缺少命名分区 %s 或条目数不一致: %#v", key, payload[key])
		}
	}
	if _, exists := payload["data"]; exists {
		t.Fatalf("适配后依然不允许出现 data 字段: %#v", payload)
	}
}

// TestBuildGTTFavoriteListPayloadEmptyList 校验空收藏列表返回空数组而非 null，避免前端 for 绑定拿到 null。
func TestBuildGTTFavoriteListPayloadEmptyList(t *testing.T) {
	payload := buildGTTFavoriteListPayload(nil)
	arr, ok := payload["items"].([]interface{})
	if !ok || arr == nil || len(arr) != 0 {
		t.Fatalf("空收藏列表必须返回空数组，实际: %#v", payload["items"])
	}
}
