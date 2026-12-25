<script setup lang="ts">
// 家庭财务 · 余额核对页：逐账户展示期间变动，填入当前真实余额即可实时倒推期初余额；
// 零钱通账户额外支持录入累计收益（微信账单不含该项）。
// 数据与动作集中在 useFinanceReconcile，本文件只负责布局与展示。
import {onMounted} from 'vue'
import ErrorState from '@/components/ErrorState.vue'
import CompactEmpty from '@/components/CompactEmpty.vue'
import {useFinanceReconcile} from './useFinanceReconcile'
import {accountTypeLabel, formatYuan, moneyTone} from './format'
import type {ReconcileRowModel} from './useFinanceReconcile'

const {
    rows,
    loading,
    error,
    errorMessage,
    load,
    onBalanceChange,
    onBalanceBlur,
    onYieldChange,
    onYieldBlur,
    saveRow,
    saving,
    summary,
    dirtyCount,
} = useFinanceReconcile()

onMounted(() => {
    void load()
})

function isLqt(row: ReconcileRowModel): boolean {
    return row.Name.includes('零钱通')
}

function accountSub(row: ReconcileRowModel): string {
    const parts = [row.Bank, row.Last4 ? `尾号${row.Last4}` : ''].filter(Boolean)
    return parts.length ? parts.join(' · ') : '—'
}

function typeTagType(row: ReconcileRowModel): 'primary' | 'danger' | 'info' | 'success' {
    switch (row.Type) {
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
</script>

<template>
    <div class="reconcile-page">
        <div class="section-toolbar">
            <span class="section-title">余额核对</span>
            <span class="section-subtitle">
                填入各账户当前真实余额并保存，系统按期间净变动倒推期初余额；信用卡余额为负数（欠款）
            </span>
            <div class="section-actions">
                <el-button size="small" :loading="loading" @click="load">刷新</el-button>
            </div>
        </div>

        <div v-if="rows.length" class="stat-cards">
            <div class="stat-card">
                <div class="stat-label">借记卡余额合计</div>
                <div class="stat-value stat-value--in">{{ formatYuan(summary.totalDebit) }}</div>
            </div>
            <div class="stat-card">
                <div class="stat-label">信用卡欠款合计</div>
                <div class="stat-value stat-value--out">{{ formatYuan(summary.totalCredit) }}</div>
            </div>
            <div class="stat-card">
                <div class="stat-label">净资产</div>
                <div class="stat-value" :class="summary.netWorth >= 0 ? 'stat-value--in' : 'stat-value--out'">
                    {{ formatYuan(summary.netWorth) }}
                </div>
            </div>
            <div v-if="dirtyCount > 0" class="stat-card stat-card--hint">
                <div class="stat-label">未保存修改</div>
                <div class="stat-value">{{ dirtyCount }} 个账户</div>
            </div>
        </div>

        <ErrorState
            v-if="error"
            title="余额核对加载失败"
            :message="errorMessage"
            @retry="load"
        />
        <div v-else class="data-card is-flush reconcile-card">
            <el-table v-loading="loading" :data="rows" class="reconcile-table" size="small">
                <template #empty>
                    <CompactEmpty description="暂无账户（导入账单后自动创建）"/>
                </template>

                <el-table-column label="账户" min-width="200">
                    <template #default="{row}">
                        <div class="acc">
                            <div class="acc-name">
                                <span class="acc-title">{{ row.Name }}</span>
                                <el-tag :type="typeTagType(row)" size="small" effect="plain">
                                    {{ accountTypeLabel(row.Type) }}
                                </el-tag>
                            </div>
                            <div class="acc-sub">{{ accountSub(row) }}</div>
                        </div>
                    </template>
                </el-table-column>

                <el-table-column label="交易笔数" width="92" align="center">
                    <template #default="{row}">
                        <div>{{ row.TxCount }}</div>
                        <div v-if="row.IneffectiveCount > 0" class="cell-sub">不生效 {{ row.IneffectiveCount }}</div>
                    </template>
                </el-table-column>

                <el-table-column label="期间支出" width="108" align="right">
                    <template #default="{row}">
                        <span class="num num--out">{{ formatYuan(row.TotalExpense) }}</span>
                    </template>
                </el-table-column>

                <el-table-column label="期间收入" width="108" align="right">
                    <template #default="{row}">
                        <div class="num num--in">{{ formatYuan(row.TotalIncome) }}</div>
                        <div v-if="row.LqtYield > 0" class="cell-sub">含收益 {{ formatYuan(row.LqtYield) }}</div>
                    </template>
                </el-table-column>

                <el-table-column label="内部转入 / 转出" width="132" align="right">
                    <template #default="{row}">
                        <div class="num num--in">入 {{ formatYuan(row.TransferIn) }}</div>
                        <div class="num num--out">出 {{ formatYuan(row.TransferOut) }}</div>
                    </template>
                </el-table-column>

                <el-table-column label="净变动" width="110" align="right">
                    <template #default="{row}">
                        <span class="num num--strong" :class="moneyTone(row.NetChange) >= 0 ? 'num--in' : 'num--out'">
                            {{ formatYuan(row.NetChange, true) }}
                        </span>
                    </template>
                </el-table-column>

                <el-table-column label="期初余额(倒推)" width="124" align="right">
                    <template #default="{row}">
                        <span class="num num--muted">{{ formatYuan(row.EstimatedInitial) }}</span>
                    </template>
                </el-table-column>

                <el-table-column label="当前余额" width="150" align="center">
                    <template #default="{row}">
                        <!-- 不设 `:precision`：初始值 0.00 时组件会在每敲一键后强制格式化重写，
                             光标被重置导致无法正常输入（如键入 66.66 变 0.67）；
                             两位小数在失焦时由 onBalanceChange 里的 moneyRound 归一。 -->
                        <el-input-number
                            v-model="row.CurrentBalance"
                            :controls="false"
                            size="small"
                            class="cell-input"
                            @change="onBalanceChange(row)"
                            @blur="onBalanceBlur(row)"
                        />
                    </template>
                </el-table-column>

                <el-table-column label="零钱通累计收益" width="150" align="center">
                    <template #default="{row}">
                        <!-- 同上：不带 precision，失焦时由 moneyRound 归一为两位小数。 -->
                        <el-input-number
                            v-if="isLqt(row)"
                            v-model="row.LqtYield"
                            :min="0"
                            :controls="false"
                            size="small"
                            class="cell-input"
                            @change="onYieldChange(row)"
                            @blur="onYieldBlur(row)"
                        />
                        <span v-else class="num--muted">—</span>
                    </template>
                </el-table-column>

                <el-table-column label="操作" width="88" align="center" fixed="right">
                    <template #default="{row}">
                        <el-button
                            size="small"
                            type="primary"
                            text
                            :disabled="!row.Dirty"
                            :loading="saving"
                            @click="saveRow(row)"
                        >
                            保存
                        </el-button>
                    </template>
                </el-table-column>
            </el-table>
        </div>
    </div>
</template>

<style scoped>
.stat-cards {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(200px, 1fr));
    gap: var(--space-sm);
    margin-bottom: var(--space-md);
}

.stat-card {
    border: 1px solid var(--el-border-color-lighter);
    border-radius: var(--radius-md);
    background: var(--el-bg-color);
    padding: var(--space-md) var(--space-lg);
}

.stat-card--hint {
    border-style: dashed;
    border-color: var(--el-color-warning);
    background: color-mix(in srgb, var(--el-color-warning) 6%, var(--el-bg-color));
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

.stat-value--in {
    color: var(--el-color-success);
}

.stat-value--out {
    color: var(--el-color-danger);
}

.reconcile-card {
    overflow-x: auto;
}

.reconcile-table {
    width: 100%;
}

.reconcile-table :deep(.el-table__header th.el-table__cell) {
    color: var(--el-table-header-text-color);
    background: var(--el-table-header-bg-color);
}

.reconcile-table :deep(.el-table__body td.el-table__cell) {
    border-bottom: 1px solid var(--el-border-color-lighter);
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

.num--muted {
    color: var(--el-text-color-secondary);
}

.cell-sub {
    color: var(--el-text-color-secondary);
    font-size: var(--font-sm);
    margin-top: 2px;
}

.cell-input {
    width: 120px;
}
</style>