<script setup lang="ts">
// 完成弹窗：由类型元数据（outcome.fields）驱动渲染。
// card 类型额外提供原文预览 + AI 回忆评分（沿用打磨过的评分契约）。
import {computed, ref, watch} from 'vue'
import {useCrudAction} from '@/composables/useCrudAction'
import {showError} from '@/utils/message'
import {FSRS_RATING_OPTIONS} from '@/constants'
import ReviewAiPanel from '@/components/ReviewAiPanel.vue'
import MarkdownPreview from '@/components/MarkdownPreview.vue'
import {taskflowApi, type OccurrenceView, type ReviewScoreResult} from './api'
import {useTaskTypes} from './useTypes'

const props = defineProps<{
  modelValue: boolean
  occurrence: OccurrenceView | null
}>()

const emit = defineEmits<{
  (e: 'update:modelValue', v: boolean): void
  (e: 'submitted'): void
}>()

const {byKind} = useTaskTypes()
const {run, running} = useCrudAction()

const visible = computed({
  get: () => props.modelValue,
  set: (v) => emit('update:modelValue', v),
})

const kindMeta = computed(() => props.occurrence ? byKind.value[props.occurrence.kind] : undefined)
const fields = computed(() => kindMeta.value?.outcome?.fields ?? [])
const isCard = computed(() => props.occurrence?.kind === 'card')

const rating = ref<number | null>(null)
const texts = ref<Record<string, string>>({})

// card 复习辅助
const question = ref('')
const rawContent = ref('')
const rawLoading = ref(false)
const showRaw = ref(false)
const aiLoading = ref(false)
const aiError = ref('')
const aiResult = ref<ReviewScoreResult | null>(null)

watch(() => props.modelValue, async (open) => {
  if (!open || !props.occurrence) return
  rating.value = null
  texts.value = {}
  aiResult.value = null
  aiError.value = ''
  question.value = props.occurrence.taskTitle || ''
  rawContent.value = ''
  showRaw.value = false
  if (isCard.value && props.occurrence.rawLink) {
    rawLoading.value = true
    try {
      const raw = await taskflowApi.tasks.getRaw(props.occurrence.taskId)
      rawContent.value = raw.content
    } catch (e) {
      aiError.value = e instanceof Error ? e.message : '获取原文失败'
    } finally {
      rawLoading.value = false
    }
  }
})

async function scoreAI() {
  if (!props.occurrence) return
  if (!rawContent.value) {
    showError('缺少原文，无法评分')
    return
  }
  aiLoading.value = true
  aiError.value = ''
  try {
    aiResult.value = await taskflowApi.review.score({
      question: question.value,
      original: rawContent.value,
      answer: texts.value['answer'] || '',
      taskId: props.occurrence.taskId,
    })
  } catch (e) {
    aiError.value = e instanceof Error ? e.message : 'AI 评分失败'
  } finally {
    aiLoading.value = false
  }
}

function adoptRating(r: number) {
  rating.value = r
}

function submit() {
  const occ = props.occurrence
  if (!occ) return
  const outcome: Record<string, unknown> = {}
  for (const f of fields.value) {
    if (f.type === 'rating') {
      if (f.required && rating.value == null) {
        showError('请选择评分')
        return
      }
      if (rating.value != null) outcome[f.name] = rating.value
    } else if (f.type === 'ai') {
      if (aiResult.value) outcome[f.name] = aiResult.value
    } else {
      const v = (texts.value[f.name] || '').trim()
      if (f.required && !v) {
        showError(`请填写${f.label}`)
        return
      }
      if (v) outcome[f.name] = v
    }
  }
  run(() => taskflowApi.occurrences.complete(occ.id, outcome), {
    success: '已完成',
    onDone: () => {
      visible.value = false
      emit('submitted')
    },
  })
}
</script>

<template>
  <el-dialog
      v-model="visible"
      :title="`完成 — ${occurrence?.taskTitle || ''}`"
      width="560px"
      top="6vh"
  >
    <template v-if="occurrence">
      <el-alert
          v-if="kindMeta"
          type="info"
          :closable="false"
          show-icon
          :title="`${kindMeta.name}：${kindMeta.description}`"
          class="mb-sm"
      />

      <!-- 评分字段 -->
      <div v-for="f in fields.filter(x => x.type === 'rating')" :key="f.name" class="tf-field">
        <div class="tf-field-label">{{ f.label }}<span v-if="f.required" class="tf-required">*</span></div>
        <div class="rating-group">
          <el-radio-group v-model="rating">
            <el-radio
                v-for="opt in FSRS_RATING_OPTIONS"
                :key="opt.value"
                :value="opt.value"
                :label="opt.value"
            >{{ opt.label }}（{{ opt.desc }}）</el-radio>
          </el-radio-group>
        </div>
      </div>

      <!-- 文本字段 -->
      <div v-for="f in fields.filter(x => x.type === 'text')" :key="f.name" class="tf-field">
        <div class="tf-field-label">{{ f.label }}<span v-if="f.required" class="tf-required">*</span></div>
        <el-input
            v-model="texts[f.name]"
            type="textarea"
            :rows="f.name === 'answer' ? 4 : 3"
            :placeholder="f.name === 'answer' ? '不看原文，写下你的回忆（关键词即可）' : '选填'"
        />
      </div>

      <!-- card：原文 + AI 评分 -->
      <template v-if="isCard && occurrence.rawLink">
        <div class="tf-field">
          <div class="tf-field-label">题目（界定必答范围）</div>
          <el-input v-model="question" placeholder="本次复习要回答的问题"/>
        </div>
        <div class="tf-raw-actions">
          <el-button size="small" :loading="rawLoading" @click="showRaw = !showRaw">
            {{ showRaw ? '收起原文' : '查看原文' }}
          </el-button>
          <el-button size="small" type="warning" :loading="aiLoading" :disabled="!rawContent" @click="scoreAI">
            AI 评分
          </el-button>
        </div>
        <div v-if="showRaw && rawContent" class="tf-raw-body">
          <MarkdownPreview :content="rawContent" :raw-link="occurrence.rawLink"/>
        </div>
        <ReviewAiPanel
            :ai-loading="aiLoading"
            :ai-error="aiError"
            :ai-result="aiResult"
            @score="scoreAI"
            @adopt="adoptRating"
        />
      </template>
    </template>

    <template #footer>
      <el-button @click="visible = false">取消</el-button>
      <el-button type="primary" :loading="running" @click="submit">确认完成</el-button>
    </template>
  </el-dialog>
</template>

<style scoped>
.tf-field {
  margin-bottom: var(--space-sm);
}

.tf-field-label {
  font-size: var(--font-sm);
  color: var(--fgColor-muted);
  margin-bottom: 4px;
}

.tf-required {
  color: var(--el-color-danger);
  margin-left: 2px;
}

.tf-raw-actions {
  display: flex;
  gap: var(--space-sm);
  margin-bottom: var(--space-sm);
}

.tf-raw-body {
  max-height: 30vh;
  overflow: auto;
  border: 1px solid var(--borderColor-muted);
  border-radius: 6px;
  padding: var(--space-sm);
  margin-bottom: var(--space-sm);
}
</style>