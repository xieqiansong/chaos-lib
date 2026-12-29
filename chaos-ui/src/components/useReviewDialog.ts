// 复习弹窗（ReviewDialog.vue）的状态与动作：原文加载、AI 覆盖度评分、提交复习。
// 页面只保留模板绑定与评分按钮；AI 结果面板拆为 ReviewAiPanel.vue；接口契约在 plugins/taskflow/api.ts。
import {computed, onMounted, ref, watch} from 'vue'
import {resolveErrorMessage} from '@/api/error'
import {showSuccess, showError, showWarning} from '@/utils/message'
import {taskflowApi, type ReviewScoreResult} from '@/plugins/taskflow/api'

interface UseReviewDialogOptions {
    visible: () => boolean
    taskId: () => number
    taskName: () => string
    onClose: () => void
    onDone: () => void
}

export function useReviewDialog(options: UseReviewDialogOptions) {
    const visible = computed({
        get: () => options.visible(),
        set: (v: boolean) => { if (!v) options.onClose() },
    })

    const loading = ref(false)
    const rawLink = ref('')
    const content = ref('')
    const answer = ref('')

    const revealed = ref(false)
    const submitting = ref(false)
    const selectedRating = ref<number | null>(null)

    const aiLoading = ref(false)
    const aiError = ref('')
    const aiResult = ref<ReviewScoreResult | null>(null)

    /** 回忆非空才能 AI 评分 */
    const canAIScore = computed(() => answer.value.trim().length > 0)
    /** 原文已揭开 或 写了回忆 → 才允许评分 */
    const readyToRate = computed(() => revealed.value || answer.value.trim().length > 0)

    function reset() {
        loading.value = false
        content.value = ''
        answer.value = ''
        revealed.value = false
        selectedRating.value = null
        submitting.value = false
        aiLoading.value = false
        aiError.value = ''
        aiResult.value = null
    }

    async function aiScore() {
        if (!content.value.trim()) {
            showWarning('尚无原文内容，无法评分')
            return
        }
        aiLoading.value = true
        aiError.value = ''
        aiResult.value = null
        try {
            const res = await taskflowApi.review.score({
                question: options.taskName(),
                original: content.value,
                answer: answer.value,
                taskId: options.taskId(),
            })
            aiResult.value = {
                points: res.points || [],
                coverage: res.coverage ?? 0,
                weightedCoverage: res.weightedCoverage,
                suggestedRating: res.suggestedRating ?? 3,
                overallReason: res.overallReason,
                dimensions: res.dimensions,
                cache: res.cache,
            }
        } catch (e: unknown) {
            aiError.value = resolveErrorMessage(e, 'AI 评分失败')
        } finally {
            aiLoading.value = false
        }
    }

    async function loadRaw() {
        loading.value = true
        try {
            const res = await taskflowApi.tasks.getRaw(options.taskId())
            rawLink.value = res?.rawLink ?? ''
            content.value = res.content || ''
        } catch (e: unknown) {
            showWarning(resolveErrorMessage(e, '获取原文失败'))
            content.value = ''
        } finally {
            loading.value = false
        }
    }

    function reveal() {
        revealed.value = true
    }

    function adoptRating(rating: number) {
        selectedRating.value = rating
    }

    async function submit() {
        if (selectedRating.value === null) {
            showError('请选择评分')
            return
        }
        submitting.value = true
        try {
            // 复习提交 = 完成该任务当前的待做实例（含提前做）
            const page = await taskflowApi.occurrences.pending({
                taskId: options.taskId(), page: 1, page_size: 1, early: 1,
            })
            const occ = page?.list?.[0]
            if (!occ) {
                showError('该任务当前没有待做实例')
                return
            }
            await taskflowApi.occurrences.complete(occ.id, {
                rating: selectedRating.value,
                answer: answer.value,
                ai: aiResult.value,
            })
            showSuccess('复习完成')
            visible.value = false
            options.onDone()
        } catch (e: unknown) {
            showError(resolveErrorMessage(e, '提交失败'))
        } finally {
            submitting.value = false
        }
    }

    watch(() => options.visible(), (v) => {
        if (v) {
            reset()
            void loadRaw()
        }
    })

    onMounted(() => {
        // 内联模式下由父组件控制挂载生命周期：挂载即展示并加载原文
        reset()
        void loadRaw()
    })

    return {
        visible,
        loading,
        rawLink,
        content,
        answer,
        revealed,
        submitting,
        selectedRating,
        aiLoading,
        aiError,
        aiResult,
        canAIScore,
        readyToRate,
        aiScore,
        reveal,
        adoptRating,
        submit,
    }
}