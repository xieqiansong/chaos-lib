<script setup lang="ts">
// 家庭财务 · 物品资产页：物品资产 CRUD 走 DataTable 内置（assetsApi + fields 配置驱动），
// 上方汇总卡展示未归档资产的件数 / 购入总值 / 当前价值 / 总贬值（与看板家底同口径）。
// 类目 / 存放位置沿用数据字典 item_category / item_location；管理页同时列出已归档资产，用归档开关恢复。
import {computed} from 'vue'
import DataTable from '@/components/DataTable.vue'
import type {DataTableColumn} from '@/components/dataTable/types'
import {assetsApi, type FinanceAsset} from './api'
import {ASSET_CONDITION_OPTIONS, useFinanceAssets} from './useFinanceAssets'
import {assetConditionLabel, formatYuan} from './format'

const {summary, summaryLoading, categorySearchOptions, accountOptions, fields, loadSummary} = useFinanceAssets()

function conditionTagType(condition: string): 'success' | 'info' | 'warning' | 'danger' {
    switch (condition) {
        case 'in_use':
            return 'success'
        case 'sold':
            return 'warning'
        case 'scrapped':
        case 'lost':
            return 'danger'
        default:
            return 'info'
    }
}

function accountName(accountId: number | null): string {
    if (!accountId) return ''
    return accountOptions.value.find((a) => a.value === accountId)?.label ?? `账户 #${accountId}`
}

const columns = computed<DataTableColumn[]>(() => [
    {
        field: 'Name',
        title: '物品',
        minWidth: 220,
        searchable: true,
        search: {label: '关键词', placeholder: '名称 / 类目 / 位置 / 序列号 / 备注'},
    },
    {
        field: 'Category',
        title: '类目',
        width: 110,
        searchable: true,
        search: {type: 'select', label: '类目', placeholder: '全部类目', options: categorySearchOptions.value},
        formatter: (row) => (row as FinanceAsset).Category || '未分类',
    },
    {
        field: 'Condition',
        title: '状况',
        width: 92,
        searchable: true,
        search: {type: 'select', label: '状况', placeholder: '全部状况', options: ASSET_CONDITION_OPTIONS},
    },
    {
        field: 'PurchaseDate',
        title: '购入日期',
        width: 108,
        sortable: true,
        type: 'datetime',
        datetimeFormat: 'yyyy-MM-dd',
    },
    {
        field: 'PurchasePrice',
        title: '购入价',
        width: 112,
        align: 'right',
        sortable: true,
        formatter: (row) => formatYuan((row as FinanceAsset).PurchasePrice),
    },
    {
        field: 'CurrentValue',
        title: '现值',
        width: 112,
        align: 'right',
        sortable: true,
        formatter: (row) => formatYuan((row as FinanceAsset).CurrentValue),
    },
    {field: 'Depreciation', title: '贬值', width: 126, align: 'right'},
    {
        field: 'YearsHeld',
        title: '持有',
        width: 84,
        align: 'right',
        formatter: (row) => `${(row as FinanceAsset).YearsHeld} 年`,
    },
    {field: 'Location', title: '位置', minWidth: 100, formatter: (row, value) => (value ? String(value) : '—')},
    {field: 'Archived', title: '归档', width: 68, type: 'switch'},
])
</script>

<template>
    <div class="assets-page">
        <div class="asset-summary" v-loading="summaryLoading">
            <div class="summary-card">
                <div class="summary-label">未归档物品</div>
                <div class="summary-value">
                    {{ summary?.TotalCount ?? 0 }} <span class="summary-unit">件</span>
                </div>
            </div>
            <div class="summary-card">
                <div class="summary-label">购入总值</div>
                <div class="summary-value">{{ formatYuan(summary?.TotalPurchase ?? 0) }}</div>
            </div>
            <div class="summary-card">
                <div class="summary-label">当前价值</div>
                <div class="summary-value summary-value--in">{{ formatYuan(summary?.TotalCurrent ?? 0) }}</div>
            </div>
            <div class="summary-card">
                <div class="summary-label">总贬值</div>
                <div class="summary-value summary-value--out">{{ formatYuan(summary?.TotalDepreciation ?? 0) }}</div>
            </div>
        </div>

        <DataTable
            :columns="columns"
            :api="assetsApi"
            :fields="fields"
            title="物品资产"
            row-key="ID"
            table-variant="list"
            :page-size="20"
            :page-size-options="[20, 50, 200]"
            empty-text="暂无物品资产，可点击右上角「新建物品资产」"
            @loaded="loadSummary"
        >
            <template #toolbar>
                <span class="section-title">物品资产</span>
                <span class="section-subtitle">汇总仅统计未归档资产；现值按手工估值计算，已归档仍可在此恢复</span>
            </template>

            <template #Name="{row}">
                <div class="asset-main">
                    <span class="asset-name">{{ row.Name }}</span>
                    <span v-if="row.Archived" class="asset-archived">已归档</span>
                </div>
                <div v-if="row.SerialNo || row.AccountID" class="asset-sub">
                    <template v-if="row.SerialNo">序列号 {{ row.SerialNo }}</template>
                    <template v-if="row.SerialNo && row.AccountID"> · </template>
                    <template v-if="row.AccountID">{{ accountName(row.AccountID) }}</template>
                </div>
            </template>

            <template #Condition="{row}">
                <el-tag :type="conditionTagType(row.Condition)" size="small" effect="plain">
                    {{ assetConditionLabel(row.Condition) }}
                </el-tag>
            </template>

            <template #Depreciation="{row}">
                <span class="dep" :class="row.Depreciation > 0 ? 'dep--loss' : row.Depreciation < 0 ? 'dep--gain' : ''">
                    {{ formatYuan(row.Depreciation) }}
                </span>
                <span v-if="row.DepreciationPct > 0" class="dep-pct">{{ row.DepreciationPct }}%</span>
            </template>
        </DataTable>
    </div>
</template>

<style scoped>
.assets-page {
    display: flex;
    flex-direction: column;
    gap: var(--space-md);
}

.asset-summary {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(170px, 1fr));
    gap: var(--space-sm);
}

.summary-card {
    border: 1px solid var(--el-border-color-lighter);
    border-radius: var(--radius-md);
    background: var(--el-bg-color);
    padding: var(--space-sm) var(--space-md);
}

.summary-label {
    color: var(--el-text-color-secondary);
    font-size: var(--font-sm);
    margin-bottom: 2px;
}

.summary-value {
    font-size: var(--font-lg);
    font-weight: 600;
    font-variant-numeric: tabular-nums;
}

.summary-unit {
    font-size: var(--font-sm);
    font-weight: 400;
    color: var(--el-text-color-secondary);
}

.summary-value--in {
    color: var(--el-color-success);
}

.summary-value--out {
    color: var(--el-color-danger);
}

.asset-main {
    display: flex;
    align-items: center;
    gap: var(--space-sm);
    overflow: hidden;
}

.asset-name {
    font-weight: 500;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
}

.asset-archived {
    flex-shrink: 0;
    font-size: var(--font-sm);
    color: var(--el-text-color-placeholder);
    border: 1px solid var(--el-border-color);
    border-radius: var(--radius-sm, 4px);
    padding: 0 6px;
    line-height: 18px;
}

.asset-sub {
    color: var(--el-text-color-secondary);
    font-size: var(--font-sm);
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
}

.dep {
    font-variant-numeric: tabular-nums;
}

.dep--loss {
    color: var(--el-color-danger);
}

.dep--gain {
    color: var(--el-color-success);
}

.dep-pct {
    margin-left: 4px;
    color: var(--el-text-color-secondary);
    font-size: var(--font-sm);
}
</style>