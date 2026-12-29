<script setup lang="ts">
// 家庭财务 · 明细页：主表只展示关键列，完整字段在「详情」抽屉查看；账单导入合并在本页工具栏。
// 数据与动作集中在 useFinanceTransactions，本文件只负责布局与展示；
// 详情抽屉另集成内部划转关联（useTransactionLinks）：查看 / 手动配对 / 解除 / 自动识别。
import {onMounted, watch} from 'vue'
import DataTable from '@/components/DataTable.vue'
import type {DataTableColumn} from '@/components/dataTable/types'
import CompactEmpty from '@/components/CompactEmpty.vue'
import {
    DIRECTION_OPTIONS,
    EFFECTIVE_OPTIONS,
    IMPORT_SOURCE_OPTIONS,
    SOURCE_OPTIONS,
    useFinanceTransactions,
} from './useFinanceTransactions'
import {useTransactionLinks} from './useTransactionLinks'
import {
    amountDisplay,
    directionLabel,
    formatDateValue,
    formatDateTimeValue,
    importSummary,
} from './format'
import type {FinanceTransaction} from './api'

const {
    tableRef,
    filters,
    categoryGroups,
    accountOptions,
    importAccountOptions,
    loadOptions,
    fetchPage,
    triggerSearch,
    resetFilters,
    editVisible,
    editMode,
    editForm,
    saving,
    openCreate,
    openEdit,
    submitEdit,
    detailVisible,
    current,
    openDetail,
    editCurrent,
    removeRow,
    importVisible,
    importSource,
    importBankAccountId,
    importIsBank,
    uploadFiles,
    importResult,
    importing,
    openImport,
    submitImport,
} = useFinanceTransactions()

const links = useTransactionLinks({
    // 关联建立 / 解除后刷新列表，让 IsLinked 标记同步
    onChanged: () => tableRef.value?.refresh(),
})

// 详情抽屉打开 / 切换交易时同步加载划转关联
watch(() => current.value?.ID, (id) => {
    if (id) {
        void links.loadDetail(id)
    } else {
        links.resetDetail()
    }
})

onMounted(() => {
    void loadOptions()
})

// 主表只展示关键字段：日期 / 交易内容 / 分类 / 账户 / 金额 / 状态 / 操作
const columns: DataTableColumn[] = [
    {field: 'TxDate', title: '日期', width: 108, type: 'datetime', datetimeFormat: 'yyyy-MM-dd'},
    {field: 'Counterpart', title: '交易内容', minWidth: 220},
    {field: 'CategoryName', title: '分类', width: 112},
    {field: 'AccountName', title: '账户', minWidth: 136},
    {field: 'Amount', title: '金额', width: 132, align: 'right'},
    {field: 'IsEffective', title: '状态', width: 82},
    {field: '__actions', title: '操作', width: 154, type: 'actions', fixed: 'right'},
]

function detailTitle(): string {
    if (!current.value) return '交易详情'
    return current.value.Counterpart || current.value.Description || '交易详情'
}

function formatTxTime(row: {TxDatetime?: string | null; TxDate?: string | null}): string {
    return row.TxDatetime ? formatDateTimeValue(row.TxDatetime) : formatDateTimeValue(row.TxDate)
}

function failReason(row: {Ok: boolean; Error?: string}): string {
    return row.Ok ? '成功' : (row.Error || '失败')
}

/** 划转关联区的对手描述 */
function counterpartText(tx: FinanceTransaction | null | undefined): string {
    if (!tx) return '—'
    const main = tx.Counterpart || tx.Description || '—'
    const sub = [formatDateValue(tx.TxDate), tx.Source, directionLabel(tx.Direction || (tx.Amount < 0 ? 'expense' : tx.Amount > 0 ? 'income' : 'neutral'))]
    return `${main}（${sub.join(' · ')}）`
}

function candidateText(tx: FinanceTransaction): string {
    return tx.Counterpart || tx.Description || '—'
}

/** 候选表点击行即建立关联 */
function onPickCandidate(row: FinanceTransaction): void {
    void links.submitPair(row.ID)
}
</script>

<template>
    <div class="finance-page">
        <DataTable
            ref="tableRef"
            :columns="columns"
            :api="fetchPage"
            row-key="ID"
            table-variant="list"
            :page-size="20"
            :page-size-options="[20, 50, 100, 200]"
            empty-text="暂无交易明细，可点击右上角「导入账单」或「新增明细」"
            @reset="resetFilters"
        >
            <template #toolbar>
                <span class="section-title">交易明细</span>
                <el-tooltip content="扫描全部交易，自动配对银行流水 ↔ 钱包到账的内部划转（已配对的不变）" placement="top">
                    <el-button size="small" :loading="links.autoPairing.value" @click="links.autoPair()">自动识别划转</el-button>
                </el-tooltip>
                <el-button size="small" @click="openImport">导入账单</el-button>
                <el-button size="small" type="primary" @click="openCreate">新增明细</el-button>
            </template>

            <template #search-extra>
                <el-form-item label="关键词">
                    <el-input
                        v-model="filters.keyword"
                        clearable
                        size="small"
                        placeholder="交易对方 / 描述 / 备注"
                        style="width: 180px"
                        @keyup.enter="triggerSearch"
                    />
                </el-form-item>
                <el-form-item label="日期">
                    <el-date-picker
                        v-model="filters.dateRange"
                        type="daterange"
                        size="small"
                        value-format="YYYY-MM-DD"
                        start-placeholder="开始"
                        end-placeholder="结束"
                        style="width: 236px"
                    />
                </el-form-item>
                <el-form-item label="来源">
                    <el-select v-model="filters.source" clearable size="small" placeholder="全部" style="width: 108px">
                        <el-option v-for="s in SOURCE_OPTIONS" :key="s" :label="s" :value="s"/>
                    </el-select>
                </el-form-item>
                <el-form-item label="分类">
                    <el-select v-model="filters.categoryId" clearable filterable size="small" placeholder="全部" style="width: 130px">
                        <el-option-group v-for="g in categoryGroups" :key="g.label" :label="g.label">
                            <el-option v-for="o in g.options" :key="o.value" :label="o.label" :value="o.value"/>
                        </el-option-group>
                    </el-select>
                </el-form-item>
                <el-form-item label="账户">
                    <el-select v-model="filters.accountId" clearable filterable size="small" placeholder="全部" style="width: 150px">
                        <el-option v-for="o in accountOptions" :key="o.value" :label="o.label" :value="o.value"/>
                    </el-select>
                </el-form-item>
                <el-form-item label="状态">
                    <el-select v-model="filters.isEffective" clearable size="small" placeholder="全部" style="width: 108px">
                        <el-option v-for="o in EFFECTIVE_OPTIONS" :key="o.value" :label="o.label" :value="o.value"/>
                    </el-select>
                </el-form-item>
            </template>

            <template #Counterpart="{row}">
                <div class="tx-main">
                    {{ row.Counterpart || row.Description || '—' }}
                    <el-tag v-if="row.IsLinked" class="tx-linked-tag" type="success" size="small" effect="plain">内部划转</el-tag>
                </div>
                <div v-if="row.Description && row.Description !== row.Counterpart" class="tx-sub">
                    {{ row.Description }}
                </div>
            </template>

            <template #CategoryName="{row}">
                <span v-if="row.CategoryName">{{ row.CategoryName }}</span>
                <span v-else class="muted">未分类</span>
            </template>

            <template #AccountName="{row}">
                <span v-if="row.AccountName">{{ row.AccountName }}</span>
                <span v-else class="muted">—</span>
            </template>

            <template #Amount="{row}">
                <span class="amount" :class="`amount--${amountDisplay(row).tone}`">{{ amountDisplay(row).text }}</span>
            </template>

            <template #IsEffective="{row}">
                <span class="eff" :class="row.IsEffective ? 'eff--on' : 'eff--off'">{{ row.IsEffective ? '生效' : '不生效' }}</span>
            </template>

            <template #actions="{row}">
                <el-button link type="primary" size="small" @click="openDetail(row)">详情</el-button>
                <el-button link type="primary" size="small" @click="openEdit(row)">编辑</el-button>
                <el-button link type="danger" size="small" @click="removeRow(row)">删除</el-button>
            </template>
        </DataTable>

        <!-- 详情抽屉：查看全部字段 -->
        <el-drawer v-model="detailVisible" :title="detailTitle()" size="520px">
            <template v-if="current">
                <div class="drawer-actions">
                    <el-button size="small" type="primary" plain @click="editCurrent">编辑</el-button>
                    <el-button size="small" type="danger" plain @click="removeRow(current)">删除</el-button>
                </div>

                <!-- 内部划转关联：银行流水腿 × 钱包到账腿，关联后不计入月支出统计 -->
                <div class="link-card">
                    <div class="link-head">内部划转关联</div>
                    <div v-loading="links.detailLoading.value" class="link-body">
                        <template v-if="links.detail.value">
                            <div class="link-status">
                                <el-tag type="success" size="small">{{ links.detail.value.Link.Status === 'manual' ? '已关联（手动）' : '已关联（自动）' }}</el-tag>
                                <span class="link-counterpart">对手交易：{{ counterpartText(links.detail.value.Counterpart) }}</span>
                            </div>
                            <el-button
                                size="small"
                                type="danger"
                                plain
                                :loading="links.unpairing.value"
                                @click="links.unpair(current.ID)"
                            >解除关联</el-button>
                        </template>
                        <template v-else>
                            <span class="link-hint">同一笔在自己名下账户间的转账（如银行卡转微信）应关联，不计入月支出</span>
                            <div class="link-actions">
                                <el-button size="small" type="primary" @click="links.openPicker(current.ID)">标记为内部划转</el-button>
                                <el-button size="small" :loading="links.autoPairing.value" @click="links.autoPair()">自动识别</el-button>
                            </div>
                        </template>
                    </div>
                </div>

                <el-descriptions :column="2" border size="small">
                    <el-descriptions-item label="交易时间">{{ formatTxTime(current) }}</el-descriptions-item>
                    <el-descriptions-item label="方向">{{ directionLabel(current.Direction) }}</el-descriptions-item>
                    <el-descriptions-item label="金额">
                        <span class="amount" :class="`amount--${amountDisplay(current).tone}`">{{ amountDisplay(current).text }}</span>
                    </el-descriptions-item>
                    <el-descriptions-item label="状态">{{ current.IsEffective ? '生效' : '不生效' }}</el-descriptions-item>
                    <el-descriptions-item label="来源">{{ current.Source || '—' }}</el-descriptions-item>
                    <el-descriptions-item label="分类">{{ current.CategoryName || '未分类' }}</el-descriptions-item>
                    <el-descriptions-item label="账户">{{ current.AccountName || '—' }}</el-descriptions-item>
                    <el-descriptions-item label="支付方式">{{ current.PaymentMethod || '—' }}</el-descriptions-item>
                    <el-descriptions-item label="交易对方">{{ current.Counterpart || '—' }}</el-descriptions-item>
                    <el-descriptions-item label="原始分类">{{ current.RawCategory || '—' }}</el-descriptions-item>
                    <el-descriptions-item label="描述" :span="2">{{ current.Description || '—' }}</el-descriptions-item>
                    <el-descriptions-item label="备注" :span="2">{{ current.Note || '—' }}</el-descriptions-item>
                    <el-descriptions-item label="平台状态" :span="2">{{ current.Status || '—' }}</el-descriptions-item>
                    <el-descriptions-item label="交易单号" :span="2">{{ current.TradeNo || '—' }}</el-descriptions-item>
                    <el-descriptions-item label="商户单号" :span="2">{{ current.MerchantNo || '—' }}</el-descriptions-item>
                    <el-descriptions-item label="创建时间">{{ formatDateTimeValue(current.CreatedAt) }}</el-descriptions-item>
                    <el-descriptions-item label="更新时间">{{ formatDateTimeValue(current.UpdatedAt) }}</el-descriptions-item>
                </el-descriptions>
            </template>
        </el-drawer>

        <!-- 新增 / 编辑明细弹窗 -->
        <el-dialog v-model="editVisible" :title="editMode === 'create' ? '新增明细' : '编辑明细'" width="580px">
            <el-form :model="editForm" label-width="86px">
                <el-row :gutter="12">
                    <el-col :span="12">
                        <el-form-item label="交易日期" required>
                            <el-date-picker
                                v-model="editForm.TxDate"
                                type="date"
                                value-format="YYYY-MM-DDTHH:mm:ssZ"
                                placeholder="选择日期"
                                style="width: 100%"
                            />
                        </el-form-item>
                    </el-col>
                    <el-col :span="12">
                        <el-form-item label="方向" required>
                            <el-select v-model="editForm.Direction" style="width: 100%">
                                <el-option v-for="o in DIRECTION_OPTIONS" :key="o.value" :label="o.label" :value="o.value"/>
                            </el-select>
                        </el-form-item>
                    </el-col>
                    <el-col :span="12">
                        <el-form-item label="金额" required>
                            <!-- 与核对页一致：不设 precision，避免初值 0.00 时逐键重格式化打断输入；
                                 提交时由 submitEdit 里的 round 归一为两位小数。 -->
                            <el-input-number
                                v-model="editForm.Amount"
                                :step="1"
                                :controls="false"
                                placeholder="支出自动记为负数"
                                style="width: 100%"
                            />
                        </el-form-item>
                    </el-col>
                    <el-col :span="12">
                        <el-form-item label="分类">
                            <el-select v-model="editForm.CategoryID" clearable filterable placeholder="未分类" style="width: 100%">
                                <el-option-group v-for="g in categoryGroups" :key="g.label" :label="g.label">
                                    <el-option v-for="o in g.options" :key="o.value" :label="o.label" :value="o.value"/>
                                </el-option-group>
                            </el-select>
                        </el-form-item>
                    </el-col>
                    <el-col :span="12">
                        <el-form-item label="账户">
                            <el-select v-model="editForm.AccountID" clearable filterable placeholder="不关联账户" style="width: 100%">
                                <el-option v-for="o in accountOptions" :key="o.value" :label="o.label" :value="o.value"/>
                            </el-select>
                        </el-form-item>
                    </el-col>
                    <el-col :span="12">
                        <el-form-item label="来源">
                            <el-select v-model="editForm.Source" style="width: 100%">
                                <el-option v-for="s in SOURCE_OPTIONS" :key="s" :label="s" :value="s"/>
                            </el-select>
                        </el-form-item>
                    </el-col>
                    <el-col :span="12">
                        <el-form-item label="交易对方">
                            <el-input v-model="editForm.Counterpart" placeholder="可选"/>
                        </el-form-item>
                    </el-col>
                    <el-col :span="12">
                        <el-form-item label="是否生效">
                            <el-switch v-model="editForm.IsEffective"/>
                        </el-form-item>
                    </el-col>
                    <el-col :span="24">
                        <el-form-item label="描述">
                            <el-input v-model="editForm.Description" placeholder="可选"/>
                        </el-form-item>
                    </el-col>
                    <el-col :span="24">
                        <el-form-item label="备注">
                            <el-input v-model="editForm.Note" type="textarea" :rows="2" placeholder="可选"/>
                        </el-form-item>
                    </el-col>
                </el-row>
            </el-form>
            <template #footer>
                <el-button @click="editVisible = false">取消</el-button>
                <el-button type="primary" :loading="saving" @click="submitEdit">保存</el-button>
            </template>
        </el-dialog>

        <!-- 导入账单弹窗：合并到明细页，导入后直接展示结果并刷新列表 -->
        <el-dialog v-model="importVisible" title="导入账单" width="660px">
            <el-form label-width="84px">
                <el-form-item label="默认平台">
                    <div class="import-source">
                        <el-select v-model="importSource" style="width: 140px">
                            <el-option v-for="s in IMPORT_SOURCE_OPTIONS" :key="s" :label="s" :value="s"/>
                        </el-select>
                        <span class="field-hint">按文件名与内容自动识别平台，识别不出时使用默认平台</span>
                    </div>
                </el-form-item>
                <el-form-item v-if="importIsBank" label="绑定账户" required>
                    <el-select
                        v-model="importBankAccountId"
                        filterable
                        placeholder="选择该流水所属的真实银行卡账户"
                        style="width: 280px"
                    >
                        <el-option v-for="o in importAccountOptions" :key="o.value" :label="o.label" :value="o.value"/>
                    </el-select>
                </el-form-item>
                <el-form-item label="账单文件">
                    <el-upload
                        v-model:file-list="uploadFiles"
                        class="import-upload"
                        drag
                        multiple
                        :auto-upload="false"
                        accept=".csv,.txt,.xlsx,.xls"
                    >
                        <div class="upload-tip">拖拽账单文件到此处，或点击选择（支持多选 .xlsx / .csv）</div>
                    </el-upload>
                </el-form-item>
            </el-form>

            <div v-if="importResult" class="import-result">
                <el-alert
                    :title="importSummary(importResult)"
                    :type="importResult.Failed > 0 ? 'warning' : 'success'"
                    :closable="false"
                />
                <el-table :data="importResult.Files" size="small" class="import-files">
                    <el-table-column prop="Filename" label="文件" min-width="150" show-overflow-tooltip/>
                    <el-table-column prop="Source" label="平台" width="76"/>
                    <el-table-column prop="Total" label="总数" width="60"/>
                    <el-table-column prop="Imported" label="成功" width="60"/>
                    <el-table-column prop="Ineffective" label="不生效" width="66"/>
                    <el-table-column prop="Skipped" label="重复跳过" width="76"/>
                    <el-table-column label="结果" min-width="120">
                        <template #default="{row}">
                            <span :class="row.Ok ? 'import-ok' : 'import-fail'">{{ failReason(row) }}</span>
                        </template>
                    </el-table-column>
                </el-table>
            </div>

            <template #footer>
                <el-button @click="importVisible = false">关闭</el-button>
                <el-button type="primary" :loading="importing" @click="submitImport">开始导入</el-button>
            </template>
        </el-dialog>

        <!-- 手动配对弹窗：同额 ±5 天的候选对手，点击行建立关联 -->
        <el-dialog v-model="links.pickerVisible.value" title="标记为内部划转" width="620px">
            <div class="picker-tip">列出与当前交易同额、日期相差 5 天内、未关联的候选对手；点击一行建立关联。没有候选时可用「自动识别」全量扫描。</div>
            <el-table
                v-loading="links.candidatesLoading.value"
                :data="links.candidates.value"
                size="small"
                class="picker-table"
                @row-click="onPickCandidate"
            >
                <template #empty>
                    <CompactEmpty description="无同额候选交易"/>
                </template>
                <el-table-column label="日期" width="100">
                    <template #default="{row}">{{ formatDateValue(row.TxDate) }}</template>
                </el-table-column>
                <el-table-column label="内容" min-width="170">
                    <template #default="{row}">
                        <div>{{ candidateText(row) }}</div>
                        <div class="tx-sub">{{ row.Description || row.RawCategory }}</div>
                    </template>
                </el-table-column>
                <el-table-column label="来源" prop="Source" width="80"/>
                <el-table-column label="账户" width="130">
                    <template #default="{row}">{{ row.AccountName || '—' }}</template>
                </el-table-column>
                <el-table-column label="金额" width="110" align="right">
                    <template #default="{row}">
                        <span class="amount" :class="`amount--${amountDisplay(row).tone}`">{{ amountDisplay(row).text }}</span>
                    </template>
                </el-table-column>
            </el-table>
            <template #footer>
                <el-button :loading="links.autoPairing.value" @click="links.autoPair()">自动识别</el-button>
                <el-button @click="links.pickerVisible.value = false">取消</el-button>
            </template>
        </el-dialog>
    </div>
</template>

<style scoped>
.tx-main {
    font-weight: 500;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
}

.tx-sub {
    color: var(--el-text-color-secondary);
    font-size: var(--font-sm);
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
}

.muted {
    color: var(--el-text-color-placeholder);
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

.amount--neutral {
    color: var(--el-text-color-secondary);
    font-weight: 400;
}

.eff {
    font-size: var(--font-sm);
}

.eff--on {
    color: var(--el-text-color-secondary);
}

.eff--off {
    color: var(--el-color-warning);
    font-weight: 500;
}

.drawer-actions {
    display: flex;
    gap: var(--space-sm);
    margin-bottom: var(--space-md);
}

.link-card {
    border: 1px solid var(--el-border-color-lighter);
    border-radius: var(--radius-md);
    padding: var(--space-sm) var(--space-md);
    margin-bottom: var(--space-md);
}

.link-head {
    font-weight: 600;
    font-size: var(--font-sm);
    margin-bottom: var(--space-05);
}

.link-body {
    display: flex;
    align-items: center;
    gap: var(--space-sm);
    flex-wrap: wrap;
    min-height: 34px;
}

.link-status {
    display: flex;
    align-items: center;
    gap: var(--space-05);
    flex-wrap: wrap;
    flex: 1;
    min-width: 0;
}

.link-counterpart {
    color: var(--el-text-color-secondary);
    font-size: var(--font-sm);
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
}

.link-hint {
    color: var(--el-text-color-secondary);
    font-size: var(--font-sm);
}

.link-actions {
    display: flex;
    gap: var(--space-sm);
}

.picker-tip {
    color: var(--el-text-color-secondary);
    font-size: var(--font-sm);
    margin-bottom: var(--space-sm);
    line-height: 1.6;
}

.picker-table :deep(tbody tr) {
    cursor: pointer;
}

.tx-linked-tag {
    margin-left: var(--space-05);
    flex-shrink: 0;
}

.import-source {
    display: flex;
    align-items: center;
    gap: var(--space-sm);
    flex-wrap: wrap;
}

.field-hint {
    color: var(--el-text-color-secondary);
    font-size: var(--font-sm);
}

.import-upload {
    width: 100%;
}

.import-upload :deep(.el-upload) {
    width: 100%;
}

.import-upload :deep(.el-upload-dragger) {
    padding: var(--space-md);
}

.upload-tip {
    color: var(--el-text-color-secondary);
    font-size: var(--font-sm);
    line-height: 1.6;
}

.import-result {
    display: flex;
    flex-direction: column;
    gap: var(--space-sm);
    margin-top: var(--space-sm);
}

.import-ok {
    color: var(--el-color-success);
}

.import-fail {
    color: var(--el-color-danger);
}
</style>