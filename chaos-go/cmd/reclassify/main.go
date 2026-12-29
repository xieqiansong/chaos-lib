// 一次性重分类脚本：用新词表（importMatchCategory + importMatchByName）重扫存量交易的
// 原始分类 / 对方 / 描述，把「未分类（category_id IS NULL）」的交易补上分类。
//
// 用法（在 chaos-go 目录下）：
//
//	go run ./cmd/reclassify        # dry-run：只打印将改动什么，不动库
//	go run ./cmd/reclassify -run   # 实际执行（跳过已有分类的行，仅补 NULL）
//
// 已有分类的交易不动（尊重人工修正过的行）；只处理 is_deleted=0 的行。
package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"os"

	"chaos-go/internal/domain/finance"
	"chaos-go/internal/framework/config"
)

func main() {
	apply := flag.Bool("run", false, "实际执行（缺省 dry-run 只打印）")
	flag.Parse()

	ctx := context.Background()
	if err := run(ctx, *apply); err != nil {
		slog.Error("重分类失败", "err", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, apply bool) error {
	if _, err := config.DB(); err != nil {
		return fmt.Errorf("连接数据库: %w", err)
	}

	result, err := finance.ReclassifyUnassigned(ctx, apply)
	if err != nil {
		return err
	}
	result.Print(apply)
	return nil
}
