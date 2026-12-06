// Package main main.go
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"hot_keyword/config"
	"hot_keyword/db"
	"hot_keyword/services"
	"hot_keyword/system"
	"log"
	"os"
	"strings"
	"time"
)

func main() {
	appID := flag.String("app-id", "wx65fe7dea9481f691", "目标小程序 AppID（默认歌推推同 AppID 原地升级）")
	upstream := flag.String("upstream", "gtt_analytics", "目标上游服务别名")
	mongoURI := flag.String("mongo-uri", os.Getenv("GTT_MONGO_URI"), "源 gtt_bk MongoDB 连接 URI")
	mongoDB := flag.String("mongo-db", os.Getenv("GTT_MONGO_DB"), "源 gtt_bk MongoDB 数据库名")
	stepsCSV := flag.String("steps", "", "可选：指定迁移步骤（逗号分隔：users,promotion,contact,favorites,subscriptions,custom_ranks,quotas,artist_shield；留空表示全量）")
	dryRun := flag.Bool("dry-run", false, "演练模式：只读统计源库，不写入 PostgreSQL")
	verifyOnly := flag.Bool("verify-only", false, "对账模式：仅做 MongoDB vs PostgreSQL 配额零差额核对")
	warmCustomRanks := flag.Bool("warm-custom-ranks", false, "迁移定制榜后自动调 gtt_bk /warm 预热缓存")
	syncArtistShield := flag.Bool("sync-shield", false, "迁移歌手盾后自动调 gtt_bk /targets/sync 同步目标")
	timeoutSec := flag.Int("timeout", 300, "迁移与对账总超时时间（秒）")
	flag.Parse()

	opts := services.GTTFullMigrationOptions{
		AppID:            strings.TrimSpace(*appID),
		Upstream:         strings.TrimSpace(*upstream),
		MongoURI:         strings.TrimSpace(*mongoURI),
		MongoDB:          strings.TrimSpace(*mongoDB),
		DryRun:           *dryRun,
		VerifyOnly:       *verifyOnly,
		WarmCustomRanks:  *warmCustomRanks,
		SyncArtistShield: *syncArtistShield,
	}
	if strings.TrimSpace(*stepsCSV) != "" {
		opts.Steps = strings.Split(*stepsCSV, ",")
	}
	if *timeoutSec <= 0 {
		*timeoutSec = 300
	}

	if !opts.DryRun {
		if err := config.LoadConfig(); err != nil {
			log.Fatalf("加载配置失败: %v", err)
		}
		if err := db.InitDB(config.Cfg); err != nil {
			log.Fatalf("初始化 PostgreSQL 失败: %v", err)
		}
		if err := system.Migrate(); err != nil {
			log.Fatalf("执行数据库迁移失败: %v", err)
		}
	}

	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(*timeoutSec)*time.Second)
	defer cancel()

	report, err := services.RunGTTFullMigration(ctx, opts)
	encoded, _ := json.MarshalIndent(report, "", "  ")
	fmt.Println(string(encoded))
	if err != nil {
		log.Fatalf("迁移执行失败: %v", err)
	}
	if !report.ReconciliationOK {
		log.Fatalf("资金/配额零差额对账未通过，请核查上方 quota_reconcile 明细！")
	}
}
