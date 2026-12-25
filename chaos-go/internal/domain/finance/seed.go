package finance

import "context"

// defaultCategories 默认分类种子（首次建库且分类表为空时写入）。
var defaultCategories = map[string][]string{
	CategoryKindExpense: {
		"餐饮美食", "交通出行", "日用百货", "服饰美容", "住房物业",
		"水电网费", "医疗健康", "文教娱乐", "充值游戏", "公益捐赠",
		"保险", "转账退款", "投资理财", "亲属卡支出", "其他支出",
	},
	CategoryKindIncome: {
		"工资薪酬", "奖金", "理财收益", "退款收入", "转账收入", "其他收入",
	},
}

// EnsureDefaultCategories 分类表为空时写入默认分类（幂等）。
func EnsureDefaultCategories(ctx context.Context) error {
	d, err := db(ctx)
	if err != nil {
		return err
	}
	var count int64
	if err := d.Model(&Category{}).Count(&count).Error; err != nil {
		return err
	}
	if count > 0 {
		return nil
	}
	rows := make([]Category, 0, 21)
	for _, kind := range []string{CategoryKindExpense, CategoryKindIncome} {
		for _, name := range defaultCategories[kind] {
			rows = append(rows, Category{Name: name, Kind: kind})
		}
	}
	return d.Create(&rows).Error
}
