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
	appID := flag.String("app-id", "wx65fe7dea9481f691", "目标小程序 AppID（默认歌推推原 AppID）")
	upstream := flag.String("upstream", "gtt_analytics", "目标上游服务别名")
	filePath := flag.String("file", "", "老用户 JSON 数组或 mongoexport JSONL 文件路径")
	mongoURI := flag.String("mongo-uri", os.Getenv("GTT_MONGO_URI"), "可选：直连歌推推 MongoDB URI（只读拉取 gtt_user）")
	mongoDB := flag.String("mongo-db", os.Getenv("GTT_MONGO_DB"), "可选：歌推推 MongoDB 数据库名")
	phoneOnly := flag.Bool("phone-only", false, "仅迁移已绑定手机号（tel_phone 非空）的用户（不局限 VIP）")
	vipOnly := flag.Bool("vip-only", false, "仅迁移 VIP 用户")
	phonesCSV := flag.String("phones", "", "可选：仅迁移指定手机号（英文逗号分隔）")
	timeoutSec := flag.Int("timeout", 120, "拉取 MongoDB 老用户超时时间（秒）")
	dryRun := flag.Bool("dry-run", false, "演练模式：仅输出分类统计预演报告，不写入 PostgreSQL")
	flag.Parse()

	fetchOpts := services.GTTLegacyFetchOptions{
		PhoneOnly: *phoneOnly,
		VIPOnly:   *vipOnly,
	}
	if strings.TrimSpace(*phonesCSV) != "" {
		fetchOpts.Phones = strings.Split(*phonesCSV, ",")
	}
	if *timeoutSec <= 0 {
		*timeoutSec = 120
	}

	var records []services.GTTLegacyUserRecord
	var err error
	if strings.TrimSpace(*filePath) != "" {
		records, err = services.LoadGTTLegacyUsersFromFile(*filePath)
		if err != nil {
			log.Fatalf("读取老用户文件失败: %v", err)
		}
		records = services.FilterGTTLegacyUsers(records, fetchOpts)
	} else if strings.TrimSpace(*mongoURI) != "" && strings.TrimSpace(*mongoDB) != "" {
		ctx, cancel := context.WithTimeout(context.Background(), time.Duration(*timeoutSec)*time.Second)
		defer cancel()
		records, err = services.FetchGTTLegacyUsersFromMongoWithOptions(ctx, *mongoURI, *mongoDB, fetchOpts)
		if err != nil {
			log.Fatalf("从 MongoDB 拉取老用户失败: %v", err)
		}
	} else {
		log.Fatalf("请提供 -file 或 -mongo-uri/-mongo-db 参数（或设置 GTT_MONGO_URI / GTT_MONGO_DB 环境变量）")
	}

	if *dryRun {
		preview := services.BuildGTTLegacyMigrationPreview(*appID, *upstream, records)
		encoded, _ := json.MarshalIndent(preview, "", "  ")
		fmt.Println(string(encoded))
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
