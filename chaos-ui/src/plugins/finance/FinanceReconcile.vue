<script setup lang="ts">
// 家庭财务 · 余额核对页（观察点模型）：
// 「观察点」= 某日日末的账户真实余额快照；推算余额 = 最新观察点 + 点后净流（导入即自动推进），
// 相邻观察点之间的差异即对账缺口（漏导账单 / 退款未覆盖等）。
// 数据与动作集中在 useFinanceReconcile，本文件只负责布局与展示。
import {onMounted} from 'vue'
import ErrorState from '@/components/ErrorState.vue'
import CompactEmpty from '@/components/CompactEmpty.vue'
import {useFinanceReconcile} from './useFinanceReconcile'
import {accountTypeLabel, formatYuan, isYieldAccountName, moneyTone} from './format'
import type {ObservePoint, ReconcileRow} from './api'

const {
    rows,
    loading,
    error,
    errorMessage,
    load,
    summary,
    observeVisible,
    observeTarget,
    observeForm,
    observeSaving,
    openObserve,
    submitObserve,
    historyVisible,
    historyTarget,
    analysis,
    historyLoading,
    openHistory,
    deletePoint,
} = useFinanceReconcile()

onMounted(() => {
    void load()
})

function isLqt(row: ReconcileRow): boolean {
    return isYieldAccountName(row.Name)
}

function accountSub(row: ReconcileRow): string {
    const parts = [row.Bank, row.Last4 ? `尾号${row.Last4}` : ''].filter(Boolean)
    return parts.length ? parts.join(' · ') : '—'
}

function typeTagType(row: ReconcileRow): 'primary' | 'danger' | 'info' | 'success' {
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

/** 点后期间描述：无观察点 = 全部历史（零基线） */
function sincePeriod(row: ReconcileRow): string {
    if (!row.SinceFirstTxDate) return '—'
    return `${row.SinceFirstTxDate} ~ ${row.SinceLastTxDate}`
}

/** 差异着色：≈0 对平（灰），正向（多出）绿，负向（缺口）红 */
function diffClass(diff: number | null): string {
    if (diff === null || Math.abs(diff) < 0.005) return 'diff--ok'
    return diff > 0 ? 'diff--surplus' : 'diff--gap'
}

function diffText(diff: number | null): string {
    if (diff === null) return '—'
    if (Math.abs(diff) < 0.005) return '对平'
    return formatYuan(diff, true)
}

function pointDateText(p: ObservePoint): string {
    // 基线显示原始日期即可（后端给 YYYY-MM-DD）
    return p.ObservedAt.slice(0, 10)
}
</script>

<template>
    <div class="reconcile-page">
        <div class="section-toolbar">
            <span class="section-title">余额核对</span>
            <span class="section-subtitle">
                观察点 = 某日日末的真实余额；推算余额 = 最新观察点 + 点后净流，导入账单自动推进；相邻观察点差异即对账缺口
            </span>
            <div class="section-actions">
                <el-button size="small" :loading="loading" @click="load">刷新</el-button>
            </div>
        </div>

        <div v-if="rows.length" class="stat-cards">
            <div class="stat-card">
                <div class="stat-label">借记卡推算余额</div>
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
            <div v-if="summary.unobservedCount > 0" class="stat-card stat-card--hint">
                <div class="stat-label">无观察点账户</div>
                <div class="stat-value">{{ summary.unobservedCount }} 个</div>
                <div class="stat-hint">余额从 0 基线推算，建议尽快录入首个观察点</div>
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

                <el-table-column label="账户" min-width="190">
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

                <el-table-column label="最新观察点" width="128">
                    <template #default="{row}">
                        <template v-if="row.HasObserve">
                            <div class="num">{{ row.LatestObserveDate }}</div>
                            <div class="cell-sub">{{ formatYuan(row.LatestObserveBalance) }}</div>
                        </template>
                        <el-tag v-else type="warning" size="small" effect="plain">未设观察点</el-tag>
                    </template>
                </el-table-column>

                <el-table-column label="点后净流" width="180" align="right">
                    <template #default="{row}">
                        <div class="num num--in" v-if="row.SinceIncome > 0">收 {{ formatYuan(row.SinceIncome) }}</div>
                        <div class="num num--out" v-if="row.SinceExpense > 0">支 {{ formatYuan(row.SinceExpense) }}</div>
                        <div class="cell-sub" v-if="row.SinceTransferIn > 0 || row.SinceTransferOut > 0">
                            划入 {{ formatYuan(row.SinceTransferIn) }} / 划出 {{ formatYuan(row.SinceTransferOut) }}
                        </div>
                        <span
                            class="num num--strong"
                            :class="moneyTone(row.SinceNetChange) >= 0 ? 'num--in' : 'num--out'"
                        >{{ formatYuan(row.SinceNetChange, true) }}</span>
                    </template>
                </el-table-column>

                <el-table-column label="点后期间" width="150">
                    <template #default="{row}">
                        <div>{{ sincePeriod(row) }}</div>
                        <div class="cell-sub">{{ row.SinceTxCount }} 笔<template v-if="row.SinceIneffective > 0">（不生效 {{ row.SinceIneffective }}）</template></div>
                    </template>
                </el-table-column>

                <el-table-column label="推算余额" width="130" align="right">
                    <template #default="{row}">
                        <span class="num num--strong" :class="moneyTone(row.ComputedBalance) >= 0 ? 'num--in' : 'num--out'">
                            {{ formatYuan(row.ComputedBalance) }}
                        </span>
                    </template>
                </el-table-column>

                <el-table-column label="最近对账差异" width="116" align="right">
                    <template #default="{row}">
                        <span class="num" :class="diffClass(row.LastDiff)">{{ diffText(row.LastDiff) }}</span>
                    </template>
                </el-table-column>

                <el-table-column label="操作" width="152" align="center" fixed="right">
                    <template #default="{row}">
                        <el-button link type="primary" size="small" @click="openObserve(row)">记观察点</el-button>
                        <el-button link type="primary" size="small" @click="openHistory(row)">历史</el-button>
                    </template>
                </el-table-column>
            </el-table>
        </div>

        <!-- 记观察点弹窗：某日日末的真实余额 -->
        <el-dialog v-model="observeVisible" title="记录观察点" width="460px">
            <template v-if="observeTarget">
                <div class="obs-account">
                    {{ observeTarget.Name }}
                    <span class="obs-account-sub">
                        （当前推算 {{ formatYuan(observeTarget.ComputedBalance) }}，照实填写即可）
                    </span>
                </div>
                <el-form label-width="96px">
                    <el-form-item label="观察日期" required>
                        <el-date-picker
                            v-model="observeForm.ObservedAt"
                            type="date"
                            value-format="YYYY-MM-DD"
                            placeholder="当日的日末余额"
                            style="width: 100%"
                        />
                    </el-form-item>
                    <el-form-item label="日末余额" required>
                        <!-- 不设 precision：避免逐键重格式化打断输入，提交时 moneyRound 归一 -->
                        <el-input-number
                            v-model="observeForm.Balance"
                            :controls="false"
                            placeholder="该日结束时 App 里显示的余额"
                            style="width: 100%"
                        />
                    </el-form-item>
                        <el-form-item v-if="observeTarget && isLqt(observeTarget)" label="累计收益">
                        <el-input-number
                            v-model="observeForm.LqtYield"
                            :min="0"
                            :controls="false"
                            placeholder="可选，仅记录展示"
                            style="width: 100%"
                        />
                    </el-form-item>
                    <el-form-item label="备注">
                        <el-input v-model="observeForm.Note" placeholder="可选，如 月末盘点"/>
                    </el-form-item>
                </el-form>
            </template>
            <template #footer>
                <el-button @click="observeVisible = false">取消</el-button>
                <el-button type="primary" :loading="observeSaving" @click="submitObserve">保存</el-button>
            </template>
        </el-dialog>

        <!-- 观察点历史抽屉：逐区间净流 / 期望 / 差异 -->
        <el-drawer v-model="historyVisible" :title="historyTarget ? `观察点 · ${historyTarget.Name}` : '观察点'" size="780px">
            <div v-loading="historyLoading" class="history-body">
                <template v-if="analysis">
                    <el-table :data="analysis.Points" size="small">
                        <template #empty>
                            <CompactEmpty description="尚无观察点"/>
                        </template>
                        <el-table-column label="日期" width="104">
                            <template #default="{row}">
                                <span :class="row.ID === 0 ? 'point-baseline' : ''">{{ pointDateText(row) }}</span>
                            </template>
                        </el-table-column>
                        <el-table-column label="日末余额" width="110" align="right">
                            <template #default="{row}">
                                <div>{{ formatYuan(row.Balance) }}</div>
                                <div v-if="row.LqtYield !== null" class="cell-sub">收益 {{ formatYuan(row.LqtYield) }}</div>
                            </template>
                        </el-table-column>
                        <el-table-column label="区间净流" width="106" align="right">
                            <template #default="{row}">
                                <span v-if="row.NetFlow !== null" class="num" :class="moneyTone(row.NetFlow) >= 0 ? 'num--in' : 'num--out'">
                                    {{ formatYuan(row.NetFlow, true) }}
                                </span>
                                <span v-else class="num--muted">—</span>
                            </template>
                        </el-table-column>
                        <el-table-column label="期望余额" width="110" align="right">
                            <template #default="{row}">
                                <div v-if="row.Expected !== null" class="num num--muted">{{ formatYuan(row.Expected) }}</div>
                                <div v-else class="num--muted">—</div>
                                <div v-if="row.YieldDelta !== 0" class="cell-sub">含收益 {{ formatYuan(row.YieldDelta, true) }}</div>
                            </template>
                        </el-table-column>
                        <el-table-column label="差异" width="100" align="right">
                            <template #default="{row}">
                                <span class="num" :class="diffClass(row.Diff)">{{ diffText(row.Diff) }}</span>
                            </template>
                        </el-table-column>
                        <el-table-column label="笔数" width="60" align="center">
                            <template #default="{row}">{{ row.TxCount || '—' }}</template>
                        </el-table-column>
                        <el-table-column label="备注" min-width="110" show-overflow-tooltip>
                            <template #default="{row}">
                                <span :class="row.Note ? '' : 'num--muted'">{{ row.Note || (row.ID === 0 ? '零基线' : '—') }}</span>
                            </template>
                        </el-table-column>
                        <el-table-column label="操作" width="72" fixed="right">
                            <template #default="{row}">
                                <el-button v-if="row.ID !== 0" link type="danger" size="small" @click="deletePoint(row.ID)">
                                    删除
                                </el-button>
                            </template>
                        </el-table-column>
                    </el-table>
                    <div class="history-trailing">
                        <span>最新观察点后净流：</span>
                        <span class="num" :class="moneyTone(analysis.SinceNetChange) >= 0 ? 'num--in' : 'num--out'">
                            {{ formatYuan(analysis.SinceNetChange, true) }}
                        </span>
                        <span>（{{ analysis.SinceTxCount }} 笔）</span>
                        <span class="history-balance">推算余额 {{ formatYuan(analysis.ComputedBalance) }}</span>
                    </div>
                </template>
                <CompactEmpty v-else-if="!historyLoading" description="加载中…"/>
            </div>
        </el-drawer>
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

.stat-hint {
    color: var(--el-text-color-secondary);
    font-size: var(--font-sm);
    margin-top: var(--space-05);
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

.diff--ok {
    color: var(--el-text-color-secondary);
}

.diff--surplus {
    color: var(--el-color-success);
    font-weight: 600;
}

.diff--gap {
    color: var(--el-color-danger);
    font-weight: 600;
}

.obs-account {
    font-weight: 500;
    margin-bottom: var(--space-md);
}

.obs-account-sub {
    color: var(--el-text-color-secondary);
    font-size: var(--font-sm);
    font-weight: 400;
}

.history-body {
    min-height: 120px;
}

.history-trailing {
    display: flex;
    align-items: baseline;
    gap: var(--space-05);
    padding: var(--space-md) 0 0;
    color: var(--el-text-color-secondary);
    font-size: var(--font-sm);
}

.history-balance {
    margin-left: auto;
    font-size: var(--font-md);
    font-weight: 600;
    color: var(--el-text-color-primary);
}

.point-baseline {
    color: var(--el-text-color-placeholder);
}

.yield-field {
    width: 100%;
}

.yield-hint {
    color: var(--el-text-color-secondary);
    font-size: var(--font-sm);
    line-height: 1.5;
    margin-top: var(--space-05);
}
</style>
