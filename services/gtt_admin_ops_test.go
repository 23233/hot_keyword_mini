// Package services gtt_admin_ops_test.go
package services

import (
	"hot_keyword/models"
	"testing"
	"time"
)

func TestFormatGTTAdminUserDisplayName(t *testing.T) {
	if got := FormatGTTAdminUserDisplayName("张三", "13800138000", 12); got != "张三" {
		t.Fatalf("优先展示昵称，实际=%q", got)
	}
	if got := FormatGTTAdminUserDisplayName("  ", "13800138000", 12); got != "13800138000" {
		t.Fatalf("无昵称时优先展示手机号，实际=%q", got)
	}
	if got := FormatGTTAdminUserDisplayName("", "", 12); got != "客户 #12" {
		t.Fatalf("兜底应展示客户编号，实际=%q", got)
	}
}

func TestComputeGTTVIPDisplayStatus(t *testing.T) {
	now := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)

	exp3Days := now.Add(72 * time.Hour)
	st, days := ComputeGTTVIPDisplayStatus(true, &exp3Days, now)
	if st != "expiring" || days != 3 {
		t.Fatalf("剩余3天应为 expiring/3，实际=%s/%d", st, days)
	}

	exp30Days := now.Add(30 * 24 * time.Hour)
	st, days = ComputeGTTVIPDisplayStatus(true, &exp30Days, now)
	if st != "active" || days != 30 {
		t.Fatalf("剩余30天应为 active/30，实际=%s/%d", st, days)
	}

	past := now.Add(-24 * time.Hour)
	st, days = ComputeGTTVIPDisplayStatus(false, &past, now)
	if st != "expired" || days != 0 {
		t.Fatalf("历史过期 VIP 应为 expired/0，实际=%s/%d", st, days)
	}

	st, days = ComputeGTTVIPDisplayStatus(false, nil, now)
	if st != "none" || days != 0 {
		t.Fatalf("未开通 VIP 应为 none/0，实际=%s/%d", st, days)
	}
}

func TestComputeGTTArtistShieldEffectiveStatus(t *testing.T) {
	// 配置启用但客户歌手盾权限已过期 -> access_expired 且不计入生效中
	t1 := models.GTTArtistShieldTarget{Enabled: true, CookieStatus: "active"}
	if st, _, eff := ComputeGTTArtistShieldEffectiveStatus(t1, false); st != "access_expired" || eff {
		t.Fatalf("权限过期时应判定 access_expired 且非生效，实际=%s eff=%v", st, eff)
	}

	// 权限有效且启用且 Cookie 正常 -> active 且生效中
	if st, _, eff := ComputeGTTArtistShieldEffectiveStatus(t1, true); st != "active" || !eff {
		t.Fatalf("权限有效且启用时应判定 active 且生效，实际=%s eff=%v", st, eff)
	}

	// 权限有效且启用但 Cookie 过期 -> cookie_expired 且仍属生效中需告警
	t2 := models.GTTArtistShieldTarget{Enabled: true, CookieStatus: "expired"}
	if st, _, eff := ComputeGTTArtistShieldEffectiveStatus(t2, true); st != "cookie_expired" || !eff {
		t.Fatalf("Cookie 异常时应判定 cookie_expired 且保留在生效告警队列，实际=%s eff=%v", st, eff)
	}

	// 手动停用 -> disabled 且非生效
	t3 := models.GTTArtistShieldTarget{Enabled: false, CookieStatus: "active"}
	if st, _, eff := ComputeGTTArtistShieldEffectiveStatus(t3, true); st != "disabled" || eff {
		t.Fatalf("手动停用时应判定 disabled 且非生效，实际=%s eff=%v", st, eff)
	}
}

func TestComputeGTTCustomRankEffectiveStatus(t *testing.T) {
	now := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	expFuture := now.Add(10 * 24 * time.Hour)
	expPast := now.Add(-2 * 24 * time.Hour)

	rValid := models.GTTCustomPlaylistRank{Enabled: true, ExpireTime: &expFuture}
	if st, _, eff, days := ComputeGTTCustomRankEffectiveStatus(rValid, now); st != "valid" || !eff || days != 10 {
		t.Fatalf("有效定制榜预期 valid/true/10，实际=%s/%v/%d", st, eff, days)
	}

	rExpired := models.GTTCustomPlaylistRank{Enabled: true, ExpireTime: &expPast}
	if st, _, eff, days := ComputeGTTCustomRankEffectiveStatus(rExpired, now); st != "expired" || eff || days != 0 {
		t.Fatalf("已过期定制榜预期 expired/false/0，实际=%s/%v/%d", st, eff, days)
	}

	rDisabled := models.GTTCustomPlaylistRank{Enabled: false, ExpireTime: &expFuture}
	if st, _, eff, _ := ComputeGTTCustomRankEffectiveStatus(rDisabled, now); st != "disabled" || eff {
		t.Fatalf("停用定制榜预期 disabled/false，实际=%s/%v", st, eff)
	}
}
