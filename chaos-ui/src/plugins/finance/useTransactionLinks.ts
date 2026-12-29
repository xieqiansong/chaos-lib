// 交易明细 · 跨账单源内部划转关联：详情抽屉里查看 / 建立 / 解除关联，
// 候选对手（同额 ±5 天）自动拉取，另提供全量「自动识别」入口。
// 关联是纯元数据：不动交易行、不影响对账，只让看板毛支出把两侧同时排除。
import {ref} from 'vue'
import {useCrudAction} from '@/composables/useCrudAction'
import {resolveErrorMessage} from '@/api/error'
import {showError, showSuccess} from '@/utils/message'
import {
    autoPairLinks,
    getTransactionLink,
    listTransactionLinkCandidates,
    pairTransactions,
    unpairTransaction,
    type FinanceTransaction,
    type TransactionLinkDetail,
} from './api'
import type {EntityID} from '@/api/types'

export interface UseTransactionLinksOptions {
    /** 关联建立 / 解除后回调（刷新明细列表的 IsLinked 标记） */
    onChanged?: () => void
}

export function useTransactionLinks(options: UseTransactionLinksOptions = {}) {
    const detail = ref<TransactionLinkDetail | null>(null)
    const detailLoading = ref(false)

    const candidates = ref<FinanceTransaction[]>([])
    const candidatesLoading = ref(false)
    const pickerVisible = ref(false)
    const pickerTargetId = ref<EntityID | null>(null)

    const {running: pairing, run: runPair} = useCrudAction()
    const {running: unpairing, run: runUnpair} = useCrudAction()
    const {running: autoPairing, run: runAutoPair} = useCrudAction()

    /** 详情抽屉打开时加载当前交易的关联（null = 未关联） */
    async function loadDetail(txId: EntityID): Promise<void> {
        detailLoading.value = true
        try {
            detail.value = await getTransactionLink(txId)
        } catch (e: unknown) {
            detail.value = null
            showError(resolveErrorMessage(e, '加载划转关联失败'))
        } finally {
            detailLoading.value = false
        }
    }

    function resetDetail(): void {
        detail.value = null
        candidates.value = []
        pickerVisible.value = false
        pickerTargetId.value = null
    }

    /** 打开手动配对弹窗：拉取同额 ±5 天的候选对手 */
    async function openPicker(txId: EntityID): Promise<void> {
        pickerTargetId.value = txId
        pickerVisible.value = true
        candidatesLoading.value = true
        try {
            candidates.value = await listTransactionLinkCandidates(txId)
        } catch (e: unknown) {
            candidates.value = []
            showError(resolveErrorMessage(e, '加载候选交易失败'))
        } finally {
            candidatesLoading.value = false
        }
    }

    /** 与某笔候选对手建立关联 */
    async function submitPair(counterpartId: EntityID): Promise<void> {
        const txId = pickerTargetId.value
        if (!txId) return
        await runPair(() => pairTransactions(txId, counterpartId), {
            success: '已标记为内部划转',
            error: '关联失败',
            onDone: () => {
                pickerVisible.value = false
                void loadDetail(txId)
                options.onChanged?.()
            },
        })
    }

    /** 解除当前交易（或指定交易）的关联 */
    async function unpair(txId: EntityID): Promise<void> {
        await runUnpair(() => unpairTransaction(txId), {
            confirm: '确认解除这笔内部划转关联？解除后该交易将重新计入月支出统计。',
            confirmTitle: '解除关联',
            confirmButtonText: '解除',
            type: 'warning',
            success: '已解除关联',
            error: '解除失败',
            onDone: () => {
                void loadDetail(txId)
                options.onChanged?.()
            },
        })
    }

    /** 全量自动识别（幂等）：新导入的银行 / 钱包划转腿自动配对，提示新增对数 */
    async function autoPair(): Promise<void> {
        await runAutoPair(async () => {
            const res = await autoPairLinks()
            showSuccess(res.Paired > 0 ? `自动识别新增 ${res.Paired} 对内部划转` : '没有新的可自动配对的划转')
        }, {
            error: '自动识别失败',
            onDone: () => {
                options.onChanged?.()
            },
        })
    }

    return {
        detail,
        detailLoading,
        candidates,
        candidatesLoading,
        pickerVisible,
        pickerTargetId,
        pairing,
        unpairing,
        autoPairing,
        loadDetail,
        resetDetail,
        openPicker,
        submitPair,
        unpair,
        autoPair,
    }
}
