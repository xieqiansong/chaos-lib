// 家庭财务 · 物品资产页的状态与配置：汇总卡数据、类目 / 位置字典下拉、关联账户选项与内置表单字段。
import {computed, onMounted, ref} from 'vue'
import type {FormField} from '@/components/dataTable/types'
import {listDictOptions} from '@/plugins/datadict/api'
import {resolveErrorMessage} from '@/api/error'
import {showError} from '@/utils/message'
import {ASSET_CONDITION_LABELS, todayPickerValue} from './format'
import {getAssetSummary, listAccounts, type AssetSummary} from './api'

export interface AssetOption {
    label: string
    value: string
}

/** 物品状况下拉选项（与后端 AssetCondition 枚举一致） */
export const ASSET_CONDITION_OPTIONS: AssetOption[] = Object.entries(ASSET_CONDITION_LABELS).map(([value, label]) => ({
    label,
    value,
}))

export function useFinanceAssets() {
    const summary = ref<AssetSummary | null>(null)
    const summaryLoading = ref(false)
    const categoryOptions = ref<AssetOption[]>([])
    const locationOptions = ref<AssetOption[]>([])
    const accountOptions = ref<{ label: string; value: number }[]>([])

    /** 汇总卡数据：仅统计未归档资产（与看板「家底」口径一致） */
    async function loadSummary(): Promise<void> {
        summaryLoading.value = true
        try {
            summary.value = await getAssetSummary()
        } catch (e: unknown) {
            showError(resolveErrorMessage(e, '加载资产汇总失败'))
        } finally {
            summaryLoading.value = false
        }
    }

    /** 下拉选项：物品分类 / 存放位置沿用数据字典（原个人物品模块的字典），关联账户取财务账户 */
    async function loadOptions(): Promise<void> {
        try {
            const [cats, locs, accounts] = await Promise.all([
                listDictOptions('item_category'),
                listDictOptions('item_location'),
                listAccounts(),
            ])
            const toOptions = (rows: {Label: string; Value: string}[]): AssetOption[] => {
                const seen = new Set<string>()
                const out: AssetOption[] = []
                for (const row of rows) {
                    const value = (row.Label || row.Value || '').trim()
                    if (!value || seen.has(value)) continue
                    seen.add(value)
                    out.push({label: value, value})
                }
                return out
            }
            categoryOptions.value = toOptions(cats)
            locationOptions.value = toOptions(locs)
            accountOptions.value = accounts.map((a) => ({
                label: a.Bank ? `${a.Name}（${a.Bank}）` : a.Name,
                value: a.ID,
            }))
        } catch (e: unknown) {
            showError(resolveErrorMessage(e, '加载物品资产下拉选项失败'))
        }
    }

    /** 类目搜索选项：字典类目 + 已存在资产类目（兼容自定义类目） */
    const categorySearchOptions = computed<AssetOption[]>(() => {
        const names = new Set<string>()
        for (const opt of categoryOptions.value) names.add(opt.value)
        for (const name of Object.keys(summary.value?.ByCategory ?? {})) {
            if (name && name !== '其他') names.add(name)
        }
        return [...names].sort((a, b) => a.localeCompare(b, 'zh-CN')).map((name) => ({label: name, value: name}))
    })

    /** 内置新建 / 编辑弹窗表单字段（与后端 Asset 模型字段一致） */
    const fields = computed<FormField[]>(() => [
        {field: 'Name', title: '物品名称', type: 'text', required: true, span: 12, placeholder: '如 iPhone 15 / 笔记本电脑'},
        {
            field: 'Category',
            title: '类目',
            type: 'select',
            span: 12,
            options: categoryOptions.value,
            allowCreate: true,
            placeholder: '选择或输入类目',
        },
        {field: 'Condition', title: '状况', type: 'select', span: 12, options: ASSET_CONDITION_OPTIONS, defaultValue: 'in_use'},
        {
            field: 'PurchaseDate',
            title: '购入日期',
            type: 'datetime',
            span: 12,
            defaultValue: todayPickerValue(),
        },
        {field: 'PurchasePrice', title: '购入价', type: 'number', span: 12, min: 0, precision: 2, step: 0.01, defaultValue: 0},
        {field: 'CurrentValue', title: '当前估值', type: 'number', span: 12, min: 0, precision: 2, step: 0.01, defaultValue: 0},
        {field: 'UsedSince', title: '开始使用', type: 'datetime', span: 12},
        {
            field: 'Location',
            title: '存放位置',
            type: 'select',
            span: 12,
            options: locationOptions.value,
            allowCreate: true,
            placeholder: '选择或输入位置',
        },
        {
            field: 'AccountID',
            title: '关联账户',
            type: 'select',
            span: 12,
            options: accountOptions.value,
            defaultValue: null,
            placeholder: '可选，如购买账户',
        },
        {field: 'SerialNo', title: '序列号', type: 'text', span: 12},
        {field: 'Archived', title: '归档', type: 'switch', span: 12, defaultValue: false},
        {field: 'Note', title: '备注', type: 'textarea', rows: 2, span: 24},
    ])

    onMounted(() => {
        void loadOptions()
        void loadSummary()
    })

    return {
        summary,
        summaryLoading,
        categorySearchOptions,
        accountOptions,
        fields,
        loadSummary,
    }
}