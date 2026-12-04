<script setup lang="ts">
import {computed, onMounted, ref, watch} from 'vue'
import {InfoFilled} from '@element-plus/icons-vue'
import {action} from '@/utils/request'
import {showSuccess, showError, showWarning} from '@/utils/message'
import MarkdownPreview from '@/components/MarkdownPreview.vue'
import {FSRS_RATING_OPTIONS} from '@/constants'

const props = defineProps<{
  visible: boolean
  planId: number
  planName: string
}>()

const emit = defineEmits<{
  'update:visible': [boolean]
  done: []
}>()

const visible = computed({
  get: () => props.visible,
  set: (v: boolean) => emit('update:visible', v),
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
const aiResult = ref<{
  points: { text: string; kind?: string; weight: number; covered: boolean; reason: string; hasError?: boolean }[]
  coverage: number
  weightedCoverage?: number
  suggestedRating: number
  overallReason?: string
  dimensions?: { structure: number; accuracy: number; depth: number; weight: number }
  cache?: { promptTokens: number; hitTokens: number; missTokens: number; hitRate: number }
} | null>(null)

/** 回忆非空才能 AI 评分 */
const canAIScore = computed(() => answer.value.trim().length > 0)
/** 原文已揭开 或 写了回忆 → 才允许评分 */
const readyToRate = computed(() => revealed.value || answer.value.trim().length > 0)

watch(() => props.visible, (v) => {
  if (v) {
    reset()
    loadRaw()
  }
})

onMounted(() => {
  // 内联模式下由父组件控制挂载生命周期：挂载即展示并加载原文
  reset()
  loadRaw()
})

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
    const res = await action('task-plans', 'ai/reviewScore', {
      question: props.planName,
      original: content.value,
      answer: answer.value,
      planId: props.planId,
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
  } catch (e: any) {
    aiError.value = e?.message || 'AI 评分失败'
  } finally {
    aiLoading.value = false
  }
}

// 关键点权重标签
function weightTag(w: number) {
  if (w >= 3) return { label: '骨架', type: 'danger' }
  if (w >= 2) return { label: '补充', type: 'warning' }
  return { label: '细节', type: 'info' }
}

function ratingLabel(v: number): string {
  return FSRS_RATING_OPTIONS.find(o => o.value === v)?.label || 'Good'
}

async function loadRaw() {
  loading.value = true
  try {
    const res = await action('task-plans', 'getRaw', {id: props.planId})
    rawLink.value = res?.rawLink ?? ''
    content.value = res.content || ''
  } catch (e: any) {
    showWarning(e?.message || '获取原文失败')
    content.value = ''
  } finally {
    loading.value = false
  }
}

function reveal() {
  revealed.value = true
}

async function submit() {
  if (selectedRating.value === null) {
    showError('请选择评分')
    return
  }
  submitting.value = true
  try {
    await action('task-plans', 'review', {
      id: props.planId,
      rating: selectedRating.value,
      answer: answer.value, ai: aiResult.value,
    })
    showSuccess('复习完成')
    visible.value = false
    emit('done')
  } catch (e: any) {
    showError(e?.message || '提交失败')
  } finally {
    submitting.value = false
  }
}
</script>

<template>
  <div class="center-review" v-loading="loading">
    <div class="review-layout">
      <div class="review-pane pane-raw">
        <div class="pane-header">
          <span>原文</span>
          <el-tag v-if="revealed" size="small" type="success">已显示</el-tag>
          <el-tag v-else size="small" type="info">已隐藏</el-tag>
        </div>
        <div class="pane-body">
          <MarkdownPreview
              :raw-link="rawLink"
              :content="content"
              :blurred="!revealed"
              class="review-markdown"
          />
          <div v-if="!revealed" class="mask" @click="reveal">
            <el-button type="primary" size="large" @click.stop="reveal">点击显示答案</el-button>
            <p class="mask-tip">先尽量回忆，再对照原文检查完整性</p>
          </div>
        </div>
      </div>

      <div class="review-pane pane-answer">
        <div class="pane-header">
          <span>我的回忆（关键词 / 要点）</span>
          <el-button
              size="small"
              :loading="aiLoading"
              :disabled="!canAIScore"
              @click="aiScore"
          >AI 评分
          </el-button>
        </div>
        <div class="pane-body review-answer-body">
          <div class="answer-half">
            <el-input
                v-model="answer"
                type="textarea"
                resize="none"
                placeholder="写下你能回忆起的内容，可以是关键词、要点或短句…"
                class="answer-input"
            />
          </div>
          <div class="ai-half">
            <div class="ai-block" v-if="aiResult || aiLoading || aiError">
              <div class="ai-head">
                <span class="ai-title">AI 覆盖度评分</span>
                <el-button
                    size="small"
                    :loading="aiLoading"
                    @click="aiScore"
                >重新评分
                </el-button>
              </div>
              <el-alert v-if="aiError" :title="aiError" type="error" show-icon :closable="false"/>
              <template v-else-if="aiResult">
                <!-- 综合理由（最重要） -->
                <div v-if="aiResult.overallReason" class="ai-reason">
                  <el-icon><InfoFilled /></el-icon>
                  <span>{{ aiResult.overallReason }}</span>
                </div>

                <!-- 多维度雷达 -->
                <div v-if="aiResult.dimensions" class="ai-dims">
                  <div class="dim-item">
                    <span class="dim-label">骨架</span>
                    <el-progress :percentage="aiResult.dimensions.structure" :stroke-width="6" :show-text="false"/>
                  </div>
                  <div class="dim-item">
                    <span class="dim-label">准确</span>
                    <el-progress :percentage="aiResult.dimensions.accuracy" :stroke-width="6" :show-text="false" color="#67C23A"/>
                  </div>
                  <div class="dim-item">
                    <span class="dim-label">深度</span>
                    <el-progress :percentage="aiResult.dimensions.depth" :stroke-width="6" :show-text="false" color="#E6A23C"/>
                  </div>
                  <div class="dim-item">
                    <span class="dim-label">加权</span>
                    <el-progress :percentage="aiResult.dimensions.weight" :stroke-width="6" :show-text="false" color="#F56C6C"/>
                  </div>
                </div>

                <div class="ai-summary">
                  <span>覆盖度：<b>{{ aiResult.coverage }}%</b></span>
                  <span v-if="aiResult.weightedCoverage !== undefined">加权覆盖：<b>{{ aiResult.weightedCoverage }}%</b></span>
                  <span v-if="aiResult.cache" title="缓存命中 token / 输入 token">
                    缓存命中：<b>{{ aiResult.cache.hitRate }}%</b>（{{ aiResult.cache.hitTokens }}/{{ aiResult.cache.promptTokens }}）
                  </span>
                  <span>建议：<b>{{ ratingLabel(aiResult.suggestedRating) }}</b></span>
                  <el-button size="small" type="primary" plain @click="selectedRating = aiResult!.suggestedRating">
                    采纳建议
                  </el-button>
                </div>
                <ul class="ai-points">
                  <li v-for="(p, i) in aiResult.points" :key="i">
                    <el-tag v-if="p.kind === 'bonus'" size="small" type="info" effect="plain" class="pt-weight">
                      拓展
                    </el-tag>
                    <el-tag v-else size="small" :type="weightTag(p.weight).type" effect="plain" class="pt-weight">
                      {{ weightTag(p.weight).label }}
                    </el-tag>
                    <el-tag v-if="p.hasError" size="small" type="danger">
                      有误
                    </el-tag>
                    <el-tag v-else-if="p.covered" size="small" type="success">
                      命中
                    </el-tag>
                    <el-tag v-else-if="p.kind === 'bonus'" size="small" type="info">
                      未答
                    </el-tag>
                    <el-tag v-else size="small" type="danger">
                      遗漏
                    </el-tag>
                    <span class="pt-text">{{ p.text }}</span>
                    <span class="pt-reason">{{ p.reason }}</span>
                  </li>
                </ul>
              </template>
            </div>
            <div v-else class="ai-placeholder">点击「AI 评分」对照原文检查覆盖度</div>
          </div>
        </div>
      </div>
    </div>

    <div class="review-footer">
      <div class="rating-area">
        <div v-if="!readyToRate" class="rating-blocked-tip">
          <el-icon><InfoFilled /></el-icon>
          <span>请先写下回忆要点 或 点击显示原文，再进行评分</span>
        </div>
        <div class="rating-buttons">
          <el-button
              v-for="opt in FSRS_RATING_OPTIONS"
              :key="opt.value"
              :type="opt.type"
              :plain="selectedRating !== opt.value"
              :disabled="!readyToRate"
              @click="selectedRating = opt.value"
          >
            {{ opt.label }}
            <span class="rating-desc">{{ opt.desc }}</span>
          </el-button>
        </div>
      </div>
      <div class="footer-actions">
        <el-button @click="visible = false">关闭</el-button>
        <el-button
            type="primary"
            :loading="submitting"
            :disabled="!readyToRate"
            @click="submit"
        >提交评分</el-button>
      </div>
    </div>
  </div>
</template>

<style scoped>
.center-review {
  display: flex;
  flex-direction: column;
  height: 100%;
  min-height: 0;
}

.review-layout {
  display: flex;
  gap: 12px;
  flex: 1;
  min-height: 0;
}

.review-pane {
  flex: 1;
  display: flex;
  flex-direction: column;
  min-width: 0;
}

/* 原文 : 答案 = 2 : 1 */
.review-pane.pane-raw {
  flex: 14;
}

.review-pane.pane-answer {
  flex: 10;
}

.pane-header {
  display: flex;
  align-items: center;
  gap: 8px;
  font-weight: 600;
  margin-bottom: 8px;
}

.pane-body {
  position: relative;
  flex: 1;
  overflow: hidden;
  border: 1px solid var(--el-border-color-lighter);
  border-radius: var(--el-border-radius-base);
}

/* 答案 + AI 评分结果 共用同一区域，上下各占一半 */
.review-answer-body {
  display: flex;
  flex-direction: column;
}

.answer-half {
  flex: 1;
  min-height: 0;
  display: flex;
  overflow: hidden;
}

.ai-half {
  flex: 1;
  min-height: 0;
  overflow: auto;
  border-top: 1px solid var(--el-border-color-lighter);
  padding: 10px 12px;
}

.ai-placeholder {
  height: 100%;
  display: flex;
  align-items: center;
  justify-content: center;
  color: var(--el-text-color-secondary);
  font-size: 13px;
  text-align: center;
}

/* 原文渲染交由 MarkdownPreview 组件负责，其样式在组件内维护 */
/* 复习场景收紧正文左右留白，让原文更贴边显示 */
.review-markdown :deep(.markdown-body) {
  padding-left: var(--space-sm);
  padding-right: var(--space-sm);
}

.mask {
  position: absolute;
  inset: 0;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 12px;
  background: rgba(var(--el-bg-color-rgb, 255, 255, 255), 0.65);
  cursor: pointer;
}

.mask-tip {
  color: var(--el-text-color-secondary);
  font-size: 13px;
  margin: 0;
}

.answer-input {
  flex: 1;
  min-height: 0;
}

.answer-input :deep(.el-textarea),
.answer-input :deep(.el-textarea__inner) {
  height: 100%;
}

.review-footer {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  flex-wrap: wrap;
}

.rating-buttons {
  display: flex;
  gap: 8px;
  flex-wrap: wrap;
}

.rating-desc {
  margin-left: 4px;
  opacity: 0.8;
  font-size: 12px;
}

.footer-actions {
  display: flex;
  gap: 8px;
}

.rating-area {
  display: flex;
  flex-direction: column;
  gap: 10px;
  min-width: 0;
  flex: 1;
}

.ai-block {
  border: 1px solid var(--el-border-color-lighter);
  border-radius: var(--el-border-radius-base);
  padding: 10px 12px;
  background: var(--el-fill-color-light);
}

.ai-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  margin-bottom: 8px;
}

.ai-title {
  font-weight: 600;
}

.ai-summary {
  display: flex;
  align-items: center;
  gap: 16px;
  flex-wrap: wrap;
  margin-bottom: 8px;
}

.ai-points {
  list-style: none;
  margin: 0;
  padding: 0;
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.ai-points li {
  display: flex;
  align-items: baseline;
  gap: 8px;
  font-size: 13px;
  line-height: 1.5;
}

.pt-text {
  font-weight: 500;
}

.pt-reason {
  color: var(--el-text-color-secondary);
  font-size: 12px;
}

.rating-blocked-tip {
  display: flex;
  align-items: center;
  gap: 6px;
  font-size: 13px;
  color: var(--el-color-warning);
  padding: 4px 0;
}

.ai-reason {
  display: flex;
  align-items: flex-start;
  gap: 8px;
  padding: 10px 12px;
  margin-bottom: 10px;
  border-radius: 6px;
  background: var(--el-color-primary-light-9);
  border-left: 3px solid var(--el-color-primary);
  font-size: 13px;
  line-height: 1.6;
}

.ai-reason span {
  flex: 1;
}

.ai-dims {
  display: flex;
  gap: 12px;
  padding: 10px 12px;
  margin-bottom: 10px;
  border-radius: 6px;
  background: var(--el-fill-color-lighter);
}

.dim-item {
  flex: 1;
  display: flex;
  flex-direction: column;
  gap: 4px;
}

.dim-label {
  font-size: 11px;
  color: var(--el-text-color-secondary);
  text-align: center;
}

.pt-weight {
  flex-shrink: 0;
}
</style>
