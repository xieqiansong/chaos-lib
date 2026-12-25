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

// defaultWalletAccounts 预置平台钱包真实账户（首次建库时写入，幂等按名字跳过）。
// 这些是「真实账户」，余额观察点挂这里；导入时微信零钱 / 零钱通 / 支付宝余额 / 余额宝 / QQ钱包
// 自动识别的 imported 账户挂载到这里。银行卡（工行 / 建行等）由用户手动新建 real 账户。
var defaultWalletAccounts = []Account{
	{Name: "微信零钱", Bank: "微信", Kind: AccountKindReal, Type: AccountTypeDebit, Note: "预置平台钱包"},
	{Name: "微信零钱通", Bank: "微信", Kind: AccountKindReal, Type: AccountTypeDebit, Note: "预置平台钱包"},
	{Name: "支付宝余额", Bank: "支付宝", Kind: AccountKindReal, Type: AccountTypeDebit, Note: "预置平台钱包"},
	{Name: "余额宝", Bank: "支付宝", Kind: AccountKindReal, Type: AccountTypeDebit, Note: "预置平台钱包"},
	{Name: "QQ钱包余额", Bank: "QQ", Kind: AccountKindReal, Type: AccountTypeDebit, Note: "预置平台钱包"},
}

// EnsureDefaultWalletAccounts 账户表中不存在预置钱包时写入（幂等，按名字逐个检查）。
func EnsureDefaultWalletAccounts(ctx context.Context) error {
	d, err := db(ctx)
	if err != nil {
		return err
	}
	for i := range defaultWalletAccounts {
		w := defaultWalletAccounts[i]
		var count int64
		if err := d.Model(&Account{}).Where("name = ?", w.Name).Count(&count).Error; err != nil {
			return err
		}
		if count > 0 {
			continue
		}
		if err := d.Create(&w).Error; err != nil {
			return err
		}
	}
	return nil
}
