<script setup lang="ts">
// 家庭财务 · 账户管理页：账户 CRUD 走 DataTable 内置（accountsApi + fields 配置驱动，零样板），
// 主表只展示关键列，完整字段在内置弹窗查看；业务扩展动作只有「分期」抽屉（信用卡分期跟踪）。
import DataTable from '@/components/DataTable.vue'
import CompactEmpty from '@/components/CompactEmpty.vue'
import type {DataTableColumn, FormField} from '@/components/dataTable/types'
import {accountsApi, type FinanceAccount} from './api'
import {ACCOUNT_TYPE_OPTIONS, useFinanceAccounts} from './useFinanceAccounts'
import {accountTypeLabel, formatYuan, installmentStatusLabel, moneyTone} from './format'

const {
    drawerVisible,
    drawerAccount,
    drawerTitle,
    drawerMode,
    installments,
    installmentsLoading,
    openInstallments,
    instDialogVisible,
    instForm,
    instSaving,
    openCreateInstallment,
    submitInstallment,
    payOne,
    removeOne,
    mountDialogVisible,
    mountForm,
    realAccounts,
    openMount,
    submitMount,
    unbindMount,
} = useFinanceAccounts()

// 主表只展示关键列：账户 / 当前余额 / 额度 / 账单还款日 / 备注 / 归档
const columns: DataTableColumn[] = [
    {
        field: 'Name',
        title: '账户',
        minWidth: 220,
        searchable: true,
        search: {label: '关键词', placeholder: '账户名称 / 银行'},
    },
    {field: 'Balance', title: '余额(推算)', width: 130, align: 'right'},
    {field: 'CreditLimit', title: '信用卡额度', width: 116, align: 'right', formatter: (row) => creditLimitText(row as FinanceAccount)},
    {field: 'BillingDay', title: '账单日/还款日', width: 118, align: 'center', formatter: (row) => billingText(row as FinanceAccount)},
    {field: 'Note', title: '备注', minWidth: 150, formatter: (row, value) => (value ? String(value) : '—')},
    {field: 'Archived', title: '归档', width: 72, type: 'switch'},
    {field: '__actions', title: '操作', width: 190, type: 'actions', fixed: 'right'},
]

// 内置新建 / 编辑弹窗的表单字段；信用卡专属字段仅在选择「信用卡」类型时出现（showIf）。
// 归档开关列未传 switch-handler，DataTable 直接以 update({Archived: next}) 保存。
// 说明：Balance 是推算余额的系统缓存（最新观察点 + 点后净流），不在表单编辑——真实余额去「余额核对」页记观察点。
// Kind：新建默认 real；由 imported 改成 real 时后端自动清空 ParentID（当前账户不再是子通道）。
const fields: FormField[] = [
    {field: 'Name', title: '账户名称', type: 'text', required: true, span: 12, placeholder: '如 微信零钱 / 招商银行信用卡'},
    {field: 'Kind', title: '账户性质', type: 'select', span: 12, defaultValue: 'real', options: [
        {label: '真实账户（手动管理余额观察点）', value: 'real'},
        {label: '导入账户（账单自动识别的通道叫法）', value: 'imported'},
    ], placeholder: '默认真实账户'},
    {field: 'Type', title: '类型', type: 'select', required: true, span: 12, options: ACCOUNT_TYPE_OPTIONS, placeholder: '选择账户类型'},
    {field: 'Bank', title: '银行/机构', type: 'text', span: 12, placeholder: '可选'},
    {field: 'Last4', title: '卡号尾号', type: 'text', span: 12, placeholder: '可选，如 8888'},
    {field: 'CreditLimit', title: '信用卡额度', type: 'number', span: 24, precision: 2, step: 0.01, showIf: {field: 'Type', equals: 'credit'}},
    // 账单日 / 还款日各占半行：span 6 在 label-width 92px + input-number 右侧按钮下宽度会塔成 0，无法输入
    {field: 'BillingDay', title: '账单日', type: 'number', span: 12, min: 1, max: 31, showIf: {field: 'Type', equals: 'credit'}, defaultValue: 1},
    {field: 'DueDay', title: '还款日', type: 'number', span: 12, min: 1, max: 31, showIf: {field: 'Type', equals: 'credit'}, defaultValue: 10},
    {field: 'Archived', title: '归档', type: 'switch', span: 12, defaultValue: false},
    {field: 'Note', title: '备注', type: 'textarea', rows: 2, span: 24, placeholder: '可选'},
]

function creditLimitText(row: FinanceAccount): string {
    return row.Type === 'credit' && row.CreditLimit > 0 ? formatYuan(row.CreditLimit) : '—'
}

function billingText(row: FinanceAccount): string {
    return row.Type === 'credit' ? `${row.BillingDay}日 / ${row.DueDay}日` : '—'
}

function balanceClass(balance: number): string {
    const tone = moneyTone(balance)
    if (tone > 0) return 'amount--income'
    if (tone < 0) return 'amount--expense'
    return ''
}
</script>

<template>
    <div class="finance-page">
        <DataTable
            :columns="columns"
            :api="accountsApi"
            :fields="fields"
            title="账户"
            row-key="ID"
            table-variant="list"
            :page-size="20"
            :page-size-options="[20, 50, 200]"
            empty-text="暂无账户，可点击右上角「新建账户」"
        >
            <template #toolbar>
                <span class="section-title">账户管理</span>
                <span class="section-subtitle">余额为推算值（观察点 + 点后净流），记录真实余额请到「余额核对」页</span>
            </template>

            <template #Name="{row}">
                <div class="acc-main">
                    <span class="acc-name">{{ row.Name }}</span>
                    <span v-if="row.Kind === 'imported'" class="acc-kind acc-kind--imported">导入</span>
                    <span v-else class="acc-kind acc-kind--real">真实</span>
                    <span v-if="row.Archived" class="acc-archived">已归档</span>
                </div>
                <div class="acc-sub">
                    {{ accountTypeLabel(row.Type) }}
                    <template v-if="row.Bank"> · {{ row.Bank }}</template>
                    <template v-if="row.Last4">（尾号 {{ row.Last4 }}）</template>
                    <template v-if="row.Source"> · 来源 {{ row.Source }}</template>
                    <template v-if="row.Kind === 'imported' && !row.ParentID"> · <span class="acc-pending">待挂载</span></template>
                </div>
            </template>

            <template #Balance="{row}">
                <span class="amount" :class="balanceClass(row.Balance)">{{ formatYuan(row.Balance) }}</span>
            </template>

            <template #actions="{row}">
                <el-button link type="primary" size="small" @click="openInstallments(row)">分期</el-button>
                <el-button v-if="row.Kind === 'imported'" link type="warning" size="small" @click="openMount(row)">
                    {{ row.ParentID ? '改挂载' : '挂载' }}
                </el-button>
                <el-button
                    v-if="row.Kind === 'imported' && row.ParentID"
                    link type="danger"
                    size="small"
                    @click="unbindMount(row)"
                >
                    解绑
                </el-button>
            </template>
        </DataTable>

        <!-- 抽屉：分期跟踪 -->
        <el-drawer v-model="drawerVisible" :title="drawerTitle" size="740px">
            <div class="drawer-toolbar">
                <el-button size="small" type="primary" @click="openCreateInstallment">添加分期</el-button>
            </div>
            <el-table v-loading="installmentsLoading" :data="installments" size="small">
                <template #empty>
                    <CompactEmpty description="暂无分期记录"/>
                </template>
                <el-table-column label="标题" min-width="150">
                    <template #default="{row}">
                        <div class="inst-title">{{ row.Title }}</div>
                        <div v-if="row.Note" class="inst-note">{{ row.Note }}</div>
                    </template>
                </el-table-column>
                <el-table-column label="进度" width="86">
                    <template #default="{row}">{{ row.PaidPeriods }}/{{ row.TotalPeriods }} 期</template>
                </el-table-column>
                <el-table-column label="每期金额" width="104" align="right">
                    <template #default="{row}">{{ formatYuan(row.PeriodAmount) }}</template>
                </el-table-column>
                <el-table-column label="剩余" width="128" align="right">
                    <template #default="{row}">
                        {{ formatYuan(row.RemainingAmount) }}
                        <span class="inst-remaining">（{{ row.RemainingPeriods }} 期）</span>
                    </template>
                </el-table-column>
                <el-table-column label="下期到期" width="104">
                    <template #default="{row}">{{ row.NextDueDate || '—' }}</template>
                </el-table-column>
                <el-table-column label="状态" width="76">
                    <template #default="{row}">
                        <span :class="row.Status === 'done' ? 'inst-done' : 'inst-active'">
                            {{ installmentStatusLabel(row.Status) }}
                        </span>
                    </template>
                </el-table-column>
                <el-table-column label="操作" width="128" fixed="right">
                    <template #default="{row}">
                        <el-button v-if="row.Status !== 'done'" link type="primary" size="small" @click="payOne(row)">
                            还一期
                        </el-button>
                        <el-button link type="danger" size="small" @click="removeOne(row)">删除</el-button>
                    </template>
                </el-table-column>
            </el-table>
        </el-drawer>

        <!-- 挂载 / 解绑弹窗 -->
        <el-dialog v-model="mountDialogVisible" title="挂载到真实账户" width="480px" append-to-body>
            <div v-if="drawerAccount" class="inst-account">
                导入账户：{{ drawerAccount.Name }}
                <span v-if="drawerAccount.Source">（来源 {{ drawerAccount.Source }}）</span>
            </div>
            <el-form label-width="92px">
                <el-form-item label="真实账户">
                    <el-select v-model="mountForm.parentId" clearable placeholder="选择要挂载到的真实账户" style="width: 100%">
                        <el-option v-for="a in realAccounts" :key="a.ID" :label="a.Name" :value="a.ID"/>
                    </el-select>
                </el-form-item>
            </el-form>
            <template #footer>
                <el-button @click="mountDialogVisible = false">取消</el-button>
                <el-button type="primary" @click="submitMount">保存</el-button>
            </template>
        </el-dialog>

        <!-- 添加分期弹窗（叠加在抽屉之上，需 append-to-body） -->
        <el-dialog v-model="instDialogVisible" title="添加分期" width="560px" append-to-body>
            <div v-if="drawerAccount" class="inst-account">账户：{{ drawerAccount.Name }}</div>
            <el-form :model="instForm" label-width="92px">
                <el-form-item label="分期标题" required>
                    <el-input v-model="instForm.Title" placeholder="如 iPhone 分期"/>
                </el-form-item>
                <el-row :gutter="12">
                    <el-col :span="12">
                        <el-form-item label="总金额" required>
                            <!-- 不设 precision：避免初值 0.00 时逐键重格式化打断输入，提交时后端 round2 -->
                            <el-input-number v-model="instForm.TotalAmount" :min="0" :step="1" :controls="false" style="width: 100%"/>
                        </el-form-item>
                    </el-col>
                    <el-col :span="12">
                        <el-form-item label="总期数" required>
                            <el-input-number v-model="instForm.TotalPeriods" :min="1" :step="1" style="width: 100%"/>
                        </el-form-item>
                    </el-col>
                    <el-col :span="12">
                        <el-form-item label="已还期数">
                            <el-input-number v-model="instForm.PaidPeriods" :min="0" :step="1" style="width: 100%"/>
                        </el-form-item>
                    </el-col>
                    <el-col :span="12">
                        <el-form-item label="手续费率(%)">
                            <el-input-number v-model="instForm.FeeRate" :min="0" :step="0.1" :controls="false" style="width: 100%"/>
                        </el-form-item>
                    </el-col>
                    <el-col :span="12">
                        <el-form-item label="每期金额">
                            <el-input-number
                                v-model="instForm.PeriodAmount"
                                :min="0"
                                :step="1"
                                :controls="false"
                                placeholder="留空则按 总额÷期数 自动计算"
                                style="width: 100%"
                            />
                        </el-form-item>
                    </el-col>
                    <el-col :span="12">
                        <el-form-item label="开始日期">
                            <el-date-picker
                                v-model="instForm.StartDate"
                                type="date"
                                value-format="YYYY-MM-DDTHH:mm:ssZ"
                                style="width: 100%"
                            />
                        </el-form-item>
                    </el-col>
                </el-row>
                <el-form-item label="备注">
                    <el-input v-model="instForm.Note" type="textarea" :rows="2" placeholder="可选"/>
                </el-form-item>
            </el-form>
            <template #footer>
                <el-button @click="instDialogVisible = false">取消</el-button>
                <el-button type="primary" :loading="instSaving" @click="submitInstallment">保存</el-button>
            </template>
        </el-dialog>
    </div>
</template>

<style scoped>
.acc-main {
    display: flex;
    align-items: center;
    gap: var(--space-sm);
    overflow: hidden;
}

.acc-name {
    font-weight: 500;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
}

.acc-archived {
    flex-shrink: 0;
    font-size: var(--font-sm);
    color: var(--el-text-color-placeholder);
    border: 1px solid var(--el-border-color);
    border-radius: var(--radius-sm, 4px);
    padding: 0 6px;
    line-height: 18px;
}

.acc-kind {
    flex-shrink: 0;
    font-size: var(--font-sm);
    border-radius: var(--radius-sm, 4px);
    padding: 0 6px;
    line-height: 18px;
}

.acc-kind--real {
    color: var(--el-color-primary);
    border: 1px solid var(--el-color-primary);
}

.acc-kind--imported {
    color: var(--el-color-warning);
    border: 1px solid var(--el-color-warning);
}

.acc-pending {
    color: var(--el-color-warning);
}

.acc-sub {
    color: var(--el-text-color-secondary);
    font-size: var(--font-sm);
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
}

.amount {
    font-variant-numeric: tabular-nums;
    font-weight: 600;
}

.amount--income {
    color: var(--el-color-success);
}

.amount--expense {
    color: var(--el-color-danger);
}

.drawer-toolbar {
    display: flex;
    justify-content: flex-end;
    margin-bottom: var(--space-sm);
}

.inst-title {
    font-weight: 500;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
}

.inst-note {
    color: var(--el-text-color-secondary);
    font-size: var(--font-sm);
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
}

.inst-remaining {
    color: var(--el-text-color-secondary);
    font-size: var(--font-sm);
}

.inst-active {
    color: var(--el-color-primary);
    font-size: var(--font-sm);
}

.inst-done {
    color: var(--el-text-color-secondary);
    font-size: var(--font-sm);
}

.inst-account {
    margin-bottom: var(--space-sm);
    color: var(--el-text-color-secondary);
    font-size: var(--font-sm);
}
</style>
