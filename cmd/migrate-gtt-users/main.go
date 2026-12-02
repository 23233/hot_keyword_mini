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
	appID := flag.String("app-id", "wx65fe7dea9481f691", "目标小程序 AppID（默认歌推推）")
	upstream := flag.String("upstream", "gtt_analytics", "目标上游服务别名")
	filePath := flag.String("file", "", "老用户 JSON 数组或 mongoexport JSONL 文件路径")
	mongoURI := flag.String("mongo-uri", os.Getenv("GTT_MONGO_URI"), "可选：直连歌推推 MongoDB URI（只读拉取 gtt_user）")
	mongoDB := flag.String("mongo-db", os.Getenv("GTT_MONGO_DB"), "可选：歌推推 MongoDB 数据库名")
	vipOnly := flag.Bool("vip-only", false, "仅迁移 VIP 用户")
	phonesCSV := flag.String("phones", "", "可选：仅迁移指定手机号（英文逗号分隔）")
	dryRun := flag.Bool("dry-run", false, "演练模式：仅输出待迁移人数，不写入 PostgreSQL")
	flag.Parse()

	var records []services.GTTLegacyUserRecord
	var err error
	if strings.TrimSpace(*filePath) != "" {
		records, err = services.LoadGTTLegacyUsersFromFile(*filePath)
		if err != nil {
			log.Fatalf("读取老用户文件失败: %v", err)
		}
		records = filterLegacyRecords(records, *vipOnly, *phonesCSV)
	} else if strings.TrimSpace(*mongoURI) != "" && strings.TrimSpace(*mongoDB) != "" {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		var phones []string
		if strings.TrimSpace(*phonesCSV) != "" {
			phones = strings.Split(*phonesCSV, ",")
		}
		records, err = services.FetchGTTLegacyUsersFromMongo(ctx, *mongoURI, *mongoDB, *vipOnly, phones)
		if err != nil {
			log.Fatalf("从 MongoDB 拉取老用户失败: %v", err)
		}
	} else {
		log.Fatalf("请提供 -file 或 -mongo-uri/-mongo-db 参数")
	}

	if *dryRun {
		fmt.Printf("[dry-run] 目标 AppID=%s Upstream=%s，待迁移老用户共 %d 条\n", *appID, *upstream, len(records))
		return
	}

	if err := config.LoadConfig(); err != nil {
		log.Fatalf("加载配置失败: %v", err)
	}
	if err := db.InitDB(config.Cfg); err != nil {
		log.Fatalf("初始化 PostgreSQL 失败: %v", err)
	}
	if err := system.Migrate(); err != nil {
		log.Fatalf("执行数据库迁移失败: %v", err)
	}

	report, err := services.ImportGTTLegacyUsers(*appID, *upstream, records)
	if err != nil {
		log.Fatalf("导入老用户失败: %v", err)
	}
	encoded, _ := json.MarshalIndent(report, "", "  ")
	fmt.Println(string(encoded))
}

// filterLegacyRecords 对文件导入的老用户记录按 -vip-only 与 -phones 条件过滤。
func filterLegacyRecords(records []services.GTTLegacyUserRecord, vipOnly bool, phonesCSV string) []services.GTTLegacyUserRecord {
	phoneSet := make(map[string]struct{})
	if strings.TrimSpace(phonesCSV) != "" {
		for _, p := range strings.Split(phonesCSV, ",") {
			if trimmed := strings.TrimSpace(p); trimmed != "" {
				phoneSet[trimmed] = struct{}{}
			}
		}
	}
	if !vipOnly && len(phoneSet) == 0 {
		return records
	}
	filtered := make([]services.GTTLegacyUserRecord, 0, len(records))
	for _, rec := range records {
		if vipOnly && !rec.IsVIP {
			continue
		}
		if len(phoneSet) > 0 {
			if _, ok := phoneSet[strings.TrimSpace(rec.TelPhone)]; !ok {
				continue
			}
		}
		filtered = append(filtered, rec)
	}
	return filtered
}
