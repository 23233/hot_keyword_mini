// Package services gtt_scheduler.go
package services

import (
	"context"
	"fmt"
	"log"
	"sync"
	"time"
)

var gttSchedulerOnce sync.Once

// StartGTTScheduler 启动歌推推业务态后台定时调度器（幂等只启动一次，所有任务均带分布式锁防多副本重复执行）：
// 1. 每日 11:00 CST：VIP 收藏日报汇总与微信推送（Batch 3）
// 2. 每日 07:05 ~ 18:05 每小时：活跃定制歌单榜缓存预热（Batch 4）
// 3. 每 2 分钟：异步长任务终态兜底轮询与失败自动退额（Batch 5）
// 4. 每小时整点：歌手盾过期权限目标自动停用同步（Batch 6）
func StartGTTScheduler(stopCh <-chan struct{}) {
	gttSchedulerOnce.Do(func() {
		go runGTTSchedulerLoop(stopCh)
	})
}

func runGTTSchedulerLoop(stopCh <-chan struct{}) {
	cst := time.FixedZone("CST", 8*3600)
	// 采用 20 秒心跳 + 窗口去重键，防止 GC 停顿或时钟轻微抖动跳过单分钟精确时刻导致整天任务漏跑
	ticker := time.NewTicker(20 * time.Second)
	defer ticker.Stop()

	var (
		lastPollWindow      string
		lastDailyReportDate string
		lastWarmWindow      string
		lastShieldWindow    string
		lastLockCleanupDate string
	)

	for {
		select {
		case <-stopCh:
			return
		case now := <-ticker.C:
			// 全局紧急回切开关开启时，彻底静默后台定时任务，确保对 gtt_bk 零写入、零干扰
			if IsGTTCutoverForceOff() {
				continue
			}
			cstNow := now.In(cst)
			day := cstNow.Format("2006-01-02")
			hour := cstNow.Hour()
			minute := cstNow.Minute()

			// 1. 每 2 分钟执行一次异步长任务兜底轮询（按 2 分钟桶进程内去重）
			pollWindow := fmt.Sprintf("%s:%02d:%02d", day, hour, minute/2)
			if pollWindow != lastPollWindow {
				lastPollWindow = pollWindow
				go func() {
					ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
					defer cancel()
					PollPendingGTTAsyncJobs(ctx)
				}()
			}

			// 2. 每日 11:00 ~ 11:05 CST 窗口内触发 VIP 收藏日报定时推送（配合分布式锁与 deliveryKey 保证当日不漏不重）
			if hour == 11 && minute <= 5 && lastDailyReportDate != day {
				lastDailyReportDate = day
				go func() {
					ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
					defer cancel()
					RunGTTDailyReportBroadcast(ctx)
				}()
			}

			// 3. 每日 07:05 ~ 18:05 每小时窗口预热已启用 Batch 4 租户的活跃定制歌单排行榜缓存
			warmWindow := fmt.Sprintf("%s:%02d", day, hour)
			if hour >= 7 && hour <= 18 && minute >= 5 && minute <= 9 && lastWarmWindow != warmWindow {
				lastWarmWindow = warmWindow
				go func(h int, d string) {
					ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
					defer cancel()
					lockKey := fmt.Sprintf("gtt:cron:custom_rank_warm:%s:%02d", d, h)
					if !acquireGTTCronLock(ctx, lockKey, 45*time.Minute) {
						return
					}
					warmed, err := WarmGTTActiveCustomRanks(ctx, "")
					if err != nil {
						log.Printf("[GTTScheduler] 定制榜预热失败: %v", err)
					} else if warmed > 0 {
						log.Printf("[GTTScheduler] 定制榜预热完成: conditions=%d", warmed)
					}
				}(hour, day)
			}

			// 4. 每小时整点窗口（00~04 分）巡检歌手盾过期权限并同步停用采集目标
			shieldWindow := fmt.Sprintf("%s:%02d", day, hour)
			if minute <= 4 && lastShieldWindow != shieldWindow {
				lastShieldWindow = shieldWindow
				go func() {
					ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
					defer cancel()
					ReconcileExpiredArtistShieldTargets(ctx)
				}()
			}

			// 5. 每日凌晨 03:10 ~ 03:14 CST 清理超过 7 天的无 Redis 降级 cron_lock 记录，防止 gtt_webhook_events 表膨胀
			if hour == 3 && minute >= 10 && minute <= 14 && lastLockCleanupDate != day {
				lastLockCleanupDate = day
				go func(d string) {
					ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
					defer cancel()
					if !acquireGTTCronLock(ctx, "gtt:cron:lock_cleanup:"+d, 12*time.Hour) {
						return
					}
					if deleted := CleanupExpiredGTTCronLocks(ctx, 7*24*time.Hour); deleted > 0 {
						log.Printf("[GTTScheduler] 清理过期 PG 兜底锁记录完成: deleted=%d", deleted)
					}
				}(day)
			}
		}
	}
}
