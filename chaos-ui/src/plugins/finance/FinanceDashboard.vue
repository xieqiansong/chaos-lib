<script setup lang="ts">
// 家庭财务 · 看板页：一个接口（finance-dashboard/overview）拿全量，按四区布局展示——
// ① 基准月切换 + 汇总主卡（净资产 / 总资产 / 总负债 / 上月结余 / 储蓄率）
// ② 月度三图（支出分类环形饼 / 每日支出面积线 / 收入来源饼）
// ③ 下月到期账单（信用卡还款 + 分期合并，按到期日排序，带合计）
// ④ 家底明细（账户卡片栅格 + 分期 / 存款 / 债务 / 物品折叠区）。
// 数据与动作集中在 useFinanceDashboard；账户侧后端已只统计 real 真实账户。
import {computed, onMounted, ref, watch} from 'vue'
import VChart from 'vue-echarts'
import '../echarts/register'
import {theme} from '@/theme'
import {themeColors} from '@/components/chartHelpers'
import ErrorState from '@/components/ErrorState.vue'
import CompactEmpty from '@/components/CompactEmpty.vue'
import {useFinanceDashboard} from './useFinanceDashboard'
import {accountTypeLabel, assetConditionLabel, depositTypeLabel, formatYuan, moneyTone} from './format'
import type {
    DashboardAccount,
    DashboardAsset,
    DashboardDeposit,
    DashboardInstallment,
} from './api'

const {
    data,
    loading,
    error,
    errorMessage,
    load,
    monthValue,
    shiftMonth,
    lastMonthBalance,
    savingRate,
    bills,
    billsTotal,
    paying,
    payOne,
} = useFinanceDashboard()

onMounted(() => {
    void load()
})

// ── 统计月标签（后端 Period = 基准月的上月）──────────────
const periodLabel = computed(() => {
    const p = data.value?.Period
    return p ? `${p.Year}-${String(p.Month).padStart(2, '0')}` : ''
})

/** 上月日均支出（有交易的天不计零天，按月自然日摊） */
const dailyAvgExpense = computed(() => {
    const expense = data.value?.Summary.LastMonthExpense ?? 0
    const p = data.value?.Period
    if (!p) return 0
    const days = new Date(p.Year, p.Month, 0).getDate()
    return days > 0 ? Math.round((expense / days) * 100) / 100 : 0
})

const installmentRemainingTotal = computed(() =>
    (data.value?.ActiveInstallments ?? []).reduce((s, i) => s + (Number(i.RemainingAmount) || 0), 0),
)

const debtRemainingTotal = computed(() =>
    (data.value?.Debts ?? []).reduce((s, d) => s + (Number(d.Remaining) || 0), 0),
)

// ── 展示小工具 ─────────────────────────────────────────
function typeTagType(type: string): 'primary' | 'danger' | 'info' | 'success' {
    switch (type) {
        case 'credit':
            return 'danger'
        case 'savings':
            return 'success'
        case 'investment':
            return 'info'
        default:
            return 'primary'
    }
}

function accountSub(card: DashboardAccount): string {
    const parts = [card.Bank, card.Last4 ? `尾号${card.Last4}` : ''].filter(Boolean)
    return parts.length ? parts.join(' · ') : '—'
}

function billName(bill: {Type: string; Account: string; Bank: string; Title: string}): string {
    if (bill.Type === '信用卡分期') return bill.Title
    return bill.Bank ? `${bill.Account}（${bill.Bank}）` : bill.Account
}

function depositRange(d: DashboardDeposit): string {
    return `${d.StartDate.slice(0, 10)} ~ ${d.EndDate ? d.EndDate.slice(0, 10) : '未定'}`
}

function installmentProgress(i: DashboardInstallment): string {
    return `${i.PaidPeriods} / ${i.TotalPeriods} 期`
}

function assetSub(a: DashboardAsset): string {
    const parts = [a.Category, a.Location, `持有 ${a.YearsHeld} 年`].filter(Boolean)
    return parts.join(' · ')
}

// ── 图表（主题切换时重算配色，数据变更时重建）────────────
const PIE_PALETTE = ['#409eff', '#67c23a', '#e6a23c', '#f56c6c', '#9a6fe0', '#17c3b2', '#909399']

function pageBg(): string {
    return getComputedStyle(document.documentElement).getPropertyValue('--el-bg-color').trim() || '#fff'
}

/** 支出分类环形饼：Top 6 + 其他兜底；后端按支出金额降序返回 */
function buildExpensePieOption(): Record<string, unknown> {
    const colors = themeColors()
    const rows = (data.value?.LastMonthExpenseByCategory ?? [])
        .map((r) => ({name: r.Category, value: Math.abs(Number(r.Amount) || 0), count: r.Count}))
        .filter((r) => r.value > 0)
    const TOP = 6
    const items = rows.slice(0, TOP)
    const rest = rows.slice(TOP)
    if (rest.length > 0) {
        items.push({
            name: '其他',
            value: Math.round(rest.reduce((s, r) => s + r.value, 0) * 100) / 100,
            count: rest.reduce((s, r) => s + r.count, 0),
        })
    }
    return {
        animation: false,
        color: PIE_PALETTE,
        tooltip: {
            trigger: 'item',
            formatter: '{b}<br/>¥{c}（{d}%）',
            backgroundColor: colors.tooltipBg,
            borderColor: colors.tooltipBorder,
            textStyle: {color: colors.tooltipText, fontSize: 12},
        },
        legend: {
            bottom: 0,
            type: 'scroll',
            icon: 'circle',
            textStyle: {color: colors.text, fontSize: 12},
            pageIconColor: colors.text,
        },
        series: [
            {
                type: 'pie',
                radius: ['44%', '70%'],
                center: ['50%', '42%'],
                data: items,
                label: {show: false},
                itemStyle: {borderColor: pageBg(), borderWidth: 2},
                emphasis: {label: {show: true, formatter: '{b}\n{d}%', color: colors.tooltipText, fontSize: 13}},
            },
        ],
    }
}

/** 每日支出面积线：整月零填充（无交易日按 0），纵轴取绝对值（花费为正） */
function buildDailyExpenseOption(): Record<string, unknown> {
    const colors = themeColors()
    const stats = data.value
    const byDate = new Map<string, number>()
    for (const row of stats?.LastMonthDailyExpense ?? []) {
        byDate.set(row.Date, Math.abs(Number(row.Amount) || 0))
    }
    const labels: string[] = []
    const values: number[] = []
    const p = stats?.Period
    if (p) {
        const days = new Date(p.Year, p.Month, 0).getDate()
        for (let d = 1; d <= days; d++) {
            const key = `${p.Year}-${String(p.Month).padStart(2, '0')}-${String(d).padStart(2, '0')}`
            labels.push(`${String(p.Month).padStart(2, '0')}.${String(d).padStart(2, '0')}`)
            values.push(byDate.get(key) ?? 0)
        }
    }
    return {
        animation: false,
        tooltip: {
            trigger: 'axis',
            backgroundColor: colors.tooltipBg,
            borderColor: colors.tooltipBorder,
            textStyle: {color: colors.tooltipText, fontSize: 12},
            axisPointer: {lineStyle: {color: colors.grid}},
            valueFormatter: (value: unknown) => `¥${Number(value ?? 0).toFixed(2)}`,
        },
        xAxis: {
            type: 'category',
            data: labels,
            axisLabel: {color: colors.text, rotate: 40, interval: 'auto', hideOverlap: true, fontSize: 11},
            axisLine: {lineStyle: {color: colors.grid}},
            axisTick: {show: false},
        },
        yAxis: {
            type: 'value',
            axisLine: {show: false},
            axisTick: {show: false},
            axisLabel: {color: colors.text, fontSize: 11},
            splitLine: {lineStyle: {color: colors.grid, type: 'dashed'}},
        },
        series: [
            {
                name: '支出',
                type: 'line',
                data: values,
                smooth: true,
                showSymbol: false,
                symbolSize: 5,
                areaStyle: {
                    color: {
                        type: 'linear',
                        x: 0, y: 0, x2: 0, y2: 1,
                        colorStops: [
                            {offset: 0, color: colors.areaTop},
                            {offset: 1, color: colors.areaBottom},
                        ],
                    },
                },
                lineStyle: {color: colors.accent, width: 2},
                itemStyle: {color: colors.accent},
            },
        ],
        grid: {left: 4, right: 14, top: 28, bottom: 4, containLabel: true},
    }
}

/** 收入来源饼（金额为正） */
function buildIncomePieOption(): Record<string, unknown> {
    const colors = themeColors()
    const items = (data.value?.LastMonthIncomeBySource ?? [])
        .map((r) => ({name: r.Source || '未注明', value: Math.round((Number(r.Amount) || 0) * 100) / 100}))
        .filter((r) => r.value > 0)
    return {
        animation: false,
        color: PIE_PALETTE,
        tooltip: {
            trigger: 'item',
            formatter: '{b}<br/>¥{c}（{d}%）',
            backgroundColor: colors.tooltipBg,
            borderColor: colors.tooltipBorder,
            textStyle: {color: colors.tooltipText, fontSize: 12},
        },
        legend: {
            bottom: 0,
            type: 'scroll',
            icon: 'circle',
            textStyle: {color: colors.text, fontSize: 12},
            pageIconColor: colors.text,
        },
        series: [
            {
                type: 'pie',
                radius: '62%',
                center: ['50%', '42%'],
                data: items,
                label: {show: false},
                itemStyle: {borderColor: pageBg(), borderWidth: 2},
                emphasis: {label: {show: true, formatter: '{b}\n{d}%', color: colors.tooltipText, fontSize: 13}},
            },
        ],
    }
}

const hasExpenseData = computed(() => (data.value?.LastMonthExpenseByCategory ?? []).some((r) => Math.abs(r.Amount) > 0.005))
const hasDailyData = computed(() => (data.value?.LastMonthDailyExpense ?? []).length > 0)
const hasIncomeData = computed(() => (data.value?.LastMonthIncomeBySource ?? []).some((r) => r.Amount > 0.005))

// 图表 option 容器：watch data / theme 变更重建（配色实时取 CSS 变量，主题切换不重复请求）
const expensePieOption = ref<Record<string, unknown>>({})
const dailyExpenseOption = ref<Record<string, unknown>>({})
const incomePieOption = ref<Record<string, unknown>>({})

function buildCharts(): void {
    expensePieOption.value = buildExpensePieOption()
    dailyExpenseOption.value = buildDailyExpenseOption()
    incomePieOption.value = buildIncomePieOption()
}

watch([data, theme], buildCharts, {immediate: true, deep: true})
</script>

<template>
    <div class="dashboard-page">
        <div class="section-toolbar">
            <span class="section-title">财务看板</span>
            <span class="section-subtitle">
                统计月为所选月的上一月（{{ periodLabel || '…' }}）；家底为当前时点；下月账单为所选月的下一月
            </span>
            <div class="section-actions">
                <el-button size="small" @click="shiftMonth(-1)">上月</el-button>
                <el-date-picker
                    v-model="monthValue"
                    type="month"
                    value-format="YYYY-MM"
                    :clearable="false"
                    style="width: 120px"
                />
                <el-button size="small" @click="shiftMonth(1)">下月</el-button>
                <el-button size="small" :loading="loading" @click="load">刷新</el-button>
            </div>
        </div>

        <ErrorState
            v-if="error"
            title="看板加载失败"
            :message="errorMessage"
            @retry="load"
        />
        <template v-else>
            <!-- ① 汇总主卡 -->
            <div class="stat-cards">
                <div class="stat-card stat-card--hero">
                    <div class="stat-label">净资产</div>
                    <div class="stat-value stat-value--hero" :class="moneyTone(data?.Summary.NetWorth ?? 0) >= 0 ? 'stat-value--in' : 'stat-value--out'">
                        {{ formatYuan(data?.Summary.NetWorth ?? 0) }}
                    </div>
                    <div class="stat-hint">资产 − 负债</div>
                </div>
                <div class="stat-card">
                    <div class="stat-label">总资产</div>
                    <div class="stat-value">{{ formatYuan(data?.Summary.TotalAssets ?? 0) }}</div>
                    <div class="stat-hint">
                        账户余额（借记/储蓄/理财）+ 存款本息
                        {{ formatYuan((data?.Summary.TotalDepositPrincipal ?? 0) + (data?.Summary.TotalDepositInterest ?? 0)) }}
                    </div>
                </div>
                <div class="stat-card">
                    <div class="stat-label">总负债</div>
                    <div class="stat-value stat-value--out">{{ formatYuan(data?.Summary.TotalLiabilities ?? 0) }}</div>
                    <div class="stat-hint">
                        信用卡 {{ formatYuan(data?.Summary.TotalCreditDebt ?? 0) }} · 债务
                        {{ formatYuan(data?.Summary.TotalDebtRemaining ?? 0) }}
                    </div>
                </div>
                <div class="stat-card">
                    <div class="stat-label">上月结余（{{ periodLabel }}）</div>
                    <div class="stat-value" :class="moneyTone(lastMonthBalance) >= 0 ? 'stat-value--in' : 'stat-value--out'">
                        {{ formatYuan(lastMonthBalance, true) }}
                    </div>
                    <div class="stat-hint">
                        收入 {{ formatYuan(data?.Summary.LastMonthIncome ?? 0) }} · 支出
                        {{ formatYuan(data?.Summary.LastMonthExpense ?? 0) }}
                    </div>
                </div>
                <div class="stat-card">
                    <div class="stat-label">上月储蓄率</div>
                    <div class="stat-value" v-if="savingRate !== null" :class="savingRate >= 0 ? 'stat-value--in' : 'stat-value--out'">
                        {{ savingRate.toFixed(1) }}%
                    </div>
                    <div class="stat-value" v-else>—</div>
                    <div class="stat-hint">{{ savingRate !== null ? '结余 ÷ 收入' : '当月无收入，无法计算' }}</div>
                </div>
            </div>

            <!-- ② 月度三图 -->
            <div class="chart-grid" v-loading="loading">
                <div class="data-card chart-card">
                    <div class="block-head">
                        <span class="block-title">上月支出分类</span>
                        <span class="block-sub">{{ periodLabel }} · 共 {{ formatYuan(data?.Summary.LastMonthExpense ?? 0) }}</span>
                    </div>
                    <VChart v-if="hasExpenseData" :option="expensePieOption" class="chart-canvas" autoresize/>
                    <CompactEmpty v-else description="该月暂无支出记录"/>
                </div>
                <div class="data-card chart-card">
                    <div class="block-head">
                        <span class="block-title">上月每日支出</span>
                        <span class="block-sub">{{ periodLabel }} · 日均 {{ formatYuan(dailyAvgExpense) }}</span>
                    </div>
                    <VChart v-if="hasDailyData" :option="dailyExpenseOption" class="chart-canvas" autoresize/>
                    <CompactEmpty v-else description="该月暂无支出记录"/>
                </div>
                <div class="data-card chart-card">
                    <div class="block-head">
                        <span class="block-title">上月收入来源</span>
                        <span class="block-sub">{{ periodLabel }} · 共 {{ formatYuan(data?.Summary.LastMonthIncome ?? 0) }}</span>
                    </div>
                    <VChart v-if="hasIncomeData" :option="incomePieOption" class="chart-canvas" autoresize/>
                    <CompactEmpty v-else description="该月暂无收入记录"/>
                </div>
            </div>

            <!-- ③ 下月到期账单 -->
            <div class="data-card bills-card">
                <div class="block-head">
                    <span class="block-title">下月到期账单</span>
                    <span class="block-sub">信用卡还款 + 分期，含到期日</span>
                    <span class="bills-total" v-if="bills.length">合计 {{ formatYuan(billsTotal) }}</span>
                </div>
                <el-table v-if="bills.length" :data="bills" size="small" class="bills-table">
                    <el-table-column label="类型" width="110">
                        <template #default="{row}">
                            <el-tag :type="row.Type === '信用卡分期' ? 'warning' : 'danger'" size="small" effect="plain">
                                {{ row.Type }}
                            </el-tag>
                        </template>
                    </el-table-column>
                    <el-table-column label="名称" min-width="200" show-overflow-tooltip>
                        <template #default="{row}">{{ billName(row) }}</template>
                    </el-table-column>
                    <el-table-column label="到期日" prop="DueDate" width="120"/>
                    <el-table-column label="金额" width="140" align="right">
                        <template #default="{row}">
                            <span class="num num--strong num--out">{{ formatYuan(row.Amount) }}</span>
                        </template>
                    </el-table-column>
                </el-table>
                <CompactEmpty v-else description="下月暂无到期账单"/>
            </div>

            <!-- ④ 家底明细 -->
            <div class="block-head block-head--section">
                <span class="block-title">家底明细</span>
                <span class="block-sub">账户（real 真实账户）· 分期 · 存款 · 债务 · 物品</span>
            </div>

            <div class="account-grid" v-loading="loading">
                <div v-for="card in data?.Cards ?? []" :key="card.ID" class="account-card">
                    <div class="acc">
                        <div class="acc-name">
                            <span class="acc-title">{{ card.Name }}</span>
                            <el-tag :type="typeTagType(card.Type)" size="small" effect="plain">
                                {{ accountTypeLabel(card.Type) }}
                            </el-tag>
                        </div>
                        <div class="acc-sub">{{ accountSub(card) }}</div>
                    </div>
                    <div class="account-balance">
                        <span class="num num--strong" :class="card.Type === 'credit' ? 'num--out' : 'num--in'">
                            {{ formatYuan(card.Balance) }}
                        </span>
                        <span v-if="card.Type === 'credit' && card.CreditLimit > 0" class="acc-sub">
                            额度 {{ formatYuan(card.CreditLimit) }} · 还款日 {{ card.DueDay }}
                        </span>
                        <span v-else-if="card.Type === 'credit'" class="acc-sub">还款日 {{ card.DueDay }}</span>
                    </div>
                </div>
                <div v-if="!(data?.Cards ?? []).length && !loading" class="account-grid-empty">
                    <CompactEmpty description="暂无账户（账户管理页新建或导入账单后自动创建）"/>
                </div>
            </div>

            <div class="detail-grid">
                <div v-if="(data?.ActiveInstallments ?? []).length" class="data-card detail-card">
                    <div class="block-head">
                        <span class="block-title">进行中分期</span>
                        <span class="block-sub">剩余合计 {{ formatYuan(installmentRemainingTotal) }}</span>
                    </div>
                    <el-table :data="data?.ActiveInstallments ?? []" size="small">
                        <el-table-column label="标题" prop="Title" min-width="140" show-overflow-tooltip/>
                        <el-table-column label="进度" width="96">
                            <template #default="{row}">{{ installmentProgress(row) }}</template>
                        </el-table-column>
                        <el-table-column label="每期" width="110" align="right">
                            <template #default="{row}">{{ formatYuan(row.PeriodAmount) }}</template>
                        </el-table-column>
                        <el-table-column label="剩余" width="110" align="right">
                            <template #default="{row}">{{ formatYuan(row.RemainingAmount) }}</template>
                        </el-table-column>
                        <el-table-column label="下期到期" prop="NextDueDate" width="110"/>
                        <el-table-column label="操作" width="88" align="center" fixed="right">
                            <template #default="{row}">
                                <el-button
                                    link
                                    type="primary"
                                    size="small"
                                    :disabled="paying || row.RemainingPeriods <= 0"
                                    @click="payOne(row.ID, row.Title)"
                                >
                                    还一期
                                </el-button>
                            </template>
                        </el-table-column>
                    </el-table>
                </div>

                <div v-if="(data?.Deposits ?? []).length" class="data-card detail-card">
                    <div class="block-head">
                        <span class="block-title">存款 / 理财</span>
                        <span class="block-sub">
                            本金 {{ formatYuan(data?.Summary.TotalDepositPrincipal ?? 0) }} · 预计收益
                            {{ formatYuan(data?.Summary.TotalDepositInterest ?? 0) }}
                        </span>
                    </div>
                    <el-table :data="data?.Deposits ?? []" size="small">
                        <el-table-column label="名称" prop="Name" min-width="120" show-overflow-tooltip/>
                        <el-table-column label="类型" width="76">
                            <template #default="{row}">{{ depositTypeLabel(row.Type) }}</template>
                        </el-table-column>
                        <el-table-column label="本金" width="110" align="right">
                            <template #default="{row}">{{ formatYuan(row.Principal) }}</template>
                        </el-table-column>
                        <el-table-column label="年化" width="80" align="right">
                            <template #default="{row}">{{ row.IsFloating ? '浮动' : `${row.AnnualRate}%` }}</template>
                        </el-table-column>
                        <el-table-column label="起止" min-width="180">
                            <template #default="{row}">{{ depositRange(row) }}</template>
                        </el-table-column>
                        <el-table-column label="预计收益" width="110" align="right">
                            <template #default="{row}">
                                <span class="num num--in">{{ formatYuan(row.EstimatedInterest) }}</span>
                            </template>
                        </el-table-column>
                        <el-table-column label="本息" width="110" align="right">
                            <template #default="{row}">{{ formatYuan(row.EstimatedTotal) }}</template>
                        </el-table-column>
                    </el-table>
                </div>

                <div v-if="(data?.Debts ?? []).length" class="data-card detail-card">
                    <div class="block-head">
                        <span class="block-title">家庭债务</span>
                        <span class="block-sub">未结清合计 {{ formatYuan(debtRemainingTotal) }}</span>
                    </div>
                    <el-table :data="data?.Debts ?? []" size="small">
                        <el-table-column label="债权人" prop="Creditor" min-width="100" show-overflow-tooltip/>
                        <el-table-column label="说明" prop="Description" min-width="120" show-overflow-tooltip/>
                        <el-table-column label="总额" width="110" align="right">
                            <template #default="{row}">{{ formatYuan(row.TotalAmount) }}</template>
                        </el-table-column>
                        <el-table-column label="已还" width="110" align="right">
                            <template #default="{row}">{{ formatYuan(row.PaidAmount) }}</template>
                        </el-table-column>
                        <el-table-column label="剩余" width="110" align="right">
                            <template #default="{row}">
                                <span class="num num--strong num--out">{{ formatYuan(row.Remaining) }}</span>
                            </template>
                        </el-table-column>
                        <el-table-column label="到期日" prop="DueDate" width="110"/>
                    </el-table>
                </div>

                <div class="data-card detail-card">
                    <div class="block-head">
                        <span class="block-title">物品资产</span>
                        <span class="block-sub">共 {{ data?.AssetsSummary.TotalCount ?? 0 }} 件</span>
                        <router-link to="/finance/assets" class="block-link">管理物品 →</router-link>
                    </div>
                    <div class="asset-stats" v-if="(data?.AssetsSummary.TotalCount ?? 0) > 0">
                        <div class="asset-stat">
                            <div class="asset-stat-label">购入总值</div>
                            <div class="asset-stat-value">{{ formatYuan(data?.AssetsSummary.TotalPurchase ?? 0) }}</div>
                        </div>
                        <div class="asset-stat">
                            <div class="asset-stat-label">当前价值</div>
                            <div class="asset-stat-value asset-stat-value--in">
                                {{ formatYuan(data?.AssetsSummary.TotalCurrent ?? 0) }}
                            </div>
                        </div>
                        <div class="asset-stat">
                            <div class="asset-stat-label">总贬值</div>
                            <div class="asset-stat-value asset-stat-value--out">
                                {{ formatYuan(data?.AssetsSummary.TotalDepreciation ?? 0) }}
                            </div>
                        </div>
                    </div>
                    <el-collapse v-if="(data?.Assets ?? []).length" class="asset-collapse">
                        <el-collapse-item :title="`物品明细（${data?.Assets.length ?? 0} 件）`">
                            <el-table :data="data?.Assets ?? []" size="small">
                                <el-table-column label="物品" min-width="150">
                                    <template #default="{row}">
                                        <div class="acc-title">{{ row.Name }}</div>
                                        <div class="acc-sub">{{ assetSub(row) }}</div>
                                    </template>
                                </el-table-column>
                                <el-table-column label="状况" width="84">
                                    <template #default="{row}">{{ assetConditionLabel(row.Condition) }}</template>
                                </el-table-column>
                                <el-table-column label="购入" width="110" align="right">
                                    <template #default="{row}">{{ formatYuan(row.PurchasePrice) }}</template>
                                </el-table-column>
                                <el-table-column label="现值" width="110" align="right">
                                    <template #default="{row}">{{ formatYuan(row.CurrentValue) }}</template>
                                </el-table-column>
                                <el-table-column label="贬值" width="110" align="right">
                                    <template #default="{row}">
                                        <span class="num num--out">{{ formatYuan(row.Depreciation) }}</span>
                                        <span class="acc-sub" v-if="row.DepreciationPct > 0">{{ row.DepreciationPct }}%</span>
                                    </template>
                                </el-table-column>
                            </el-table>
                        </el-collapse-item>
                    </el-collapse>
                    <CompactEmpty v-else-if="(data?.AssetsSummary.TotalCount ?? 0) === 0" description="暂无物品资产"/>
                </div>
            </div>
        </template>
    </div>
</template>

<style scoped>
.dashboard-page {
    display: flex;
    flex-direction: column;
    gap: var(--space-md);
}

.stat-cards {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(190px, 1fr));
    gap: var(--space-sm);
}

.stat-card {
    border: 1px solid var(--el-border-color-lighter);
    border-radius: var(--radius-md);
    background: var(--el-bg-color);
    padding: var(--space-md) var(--space-lg);
}

.stat-card--hero {
    grid-column: span 1;
}

.stat-label {
    color: var(--el-text-color-secondary);
    font-size: var(--font-sm);
    margin-bottom: var(--space-05);
}

.stat-value {
    font-size: var(--font-lg);
    font-weight: 600;
    font-variant-numeric: tabular-nums;
}

.stat-value--hero {
    font-size: var(--font-xl, 24px);
}

.stat-value--in {
    color: var(--el-color-success);
}

.stat-value--out {
    color: var(--el-color-danger);
}

.stat-hint {
    color: var(--el-text-color-secondary);
    font-size: var(--font-sm);
    margin-top: var(--space-05);
}

.chart-grid {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(300px, 1fr));
    gap: var(--space-sm);
}

.chart-card {
    display: flex;
    flex-direction: column;
    min-width: 0;
}

.chart-canvas {
    width: 100%;
    height: 280px;
}

.block-head {
    display: flex;
    align-items: baseline;
    gap: var(--space-sm);
    flex-wrap: wrap;
    margin-bottom: var(--space-sm);
}

.block-head--section {
    margin: var(--space-sm) 0 0;
}

.block-title {
    font-weight: 600;
    font-size: var(--font-md);
}

.block-sub {
    color: var(--el-text-color-secondary);
    font-size: var(--font-sm);
}

.block-link {
    margin-left: auto;
    font-size: var(--font-sm);
    color: var(--el-color-primary);
    text-decoration: none;
    white-space: nowrap;
}

.block-link:hover {
    text-decoration: underline;
}

.bills-card {
    border-color: color-mix(in srgb, var(--el-color-danger) 24%, var(--el-border-color-lighter));
}

.bills-total {
    margin-left: auto;
    font-size: var(--font-md);
    font-weight: 600;
    color: var(--el-color-danger);
    font-variant-numeric: tabular-nums;
}

.bills-table {
    width: 100%;
}

.account-grid {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(240px, 1fr));
    gap: var(--space-sm);
    position: relative;
}

.account-grid-empty {
    grid-column: 1 / -1;
}

.account-card {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: var(--space-sm);
    border: 1px solid var(--el-border-color-lighter);
    border-radius: var(--radius-md);
    background: var(--el-bg-color);
    padding: var(--space-sm) var(--space-md);
}

.account-balance {
    text-align: right;
    flex-shrink: 0;
}

.detail-grid {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(420px, 1fr));
    gap: var(--space-sm);
    align-items: start;
}

.detail-card {
    min-width: 0;
    overflow-x: auto;
}

.asset-stats {
    display: grid;
    grid-template-columns: repeat(3, 1fr);
    gap: var(--space-sm);
    margin-bottom: var(--space-sm);
}

.asset-stat {
    border: 1px solid var(--el-border-color-lighter);
    border-radius: var(--radius-md);
    padding: var(--space-sm) var(--space-md);
}

.asset-stat-label {
    color: var(--el-text-color-secondary);
    font-size: var(--font-sm);
    margin-bottom: 2px;
}

.asset-stat-value {
    font-weight: 600;
    font-variant-numeric: tabular-nums;
}

.asset-stat-value--in {
    color: var(--el-color-success);
}

.asset-stat-value--out {
    color: var(--el-color-danger);
}

.asset-collapse :deep(.el-collapse-item__header) {
    font-size: var(--font-sm);
    color: var(--el-text-color-secondary);
}

.acc {
    min-width: 0;
}

.acc-name {
    display: flex;
    align-items: center;
    gap: var(--space-05);
}

.acc-title {
    font-weight: 500;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
}

.acc-sub {
    color: var(--el-text-color-secondary);
    font-size: var(--font-sm);
    margin-top: 2px;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
}

.num {
    font-variant-numeric: tabular-nums;
}

.num--strong {
    font-weight: 600;
}

.num--in {
    color: var(--el-color-success);
}

.num--out {
    color: var(--el-color-danger);
}
</style>
