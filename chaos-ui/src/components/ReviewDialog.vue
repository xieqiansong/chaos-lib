<script setup lang="ts">
// 复习弹窗：只保留模板绑定与评分按钮；状态与动作在 useReviewDialog，AI 面板在 ReviewAiPanel。
import {InfoFilled} from '@element-plus/icons-vue'
import MarkdownPreview from '@/components/MarkdownPreview.vue'
import ReviewAiPanel from '@/components/ReviewAiPanel.vue'
import {FSRS_RATING_OPTIONS} from '@/constants'
import {useReviewDialog} from './useReviewDialog'

const props = defineProps<{
  visible: boolean
  planId: number
  planName: string
}>()

const emit = defineEmits<{
  'update:visible': [boolean]
  done: []
}>()

const {
  visible, loading, rawLink, content, answer, revealed, submitting, selectedRating, aiLoading,
  aiError, aiResult, canAIScore, readyToRate, aiScore, reveal, adoptRating, submit,
} = useReviewDialog({
  visible: () => props.visible,
  planId: () => props.planId,
  planName: () => props.planName,
  onClose: () => emit('update:visible', false),
  onDone: () => emit('done'),
})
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
            <ReviewAiPanel
                :ai-loading="aiLoading"
                :ai-error="aiError"
                :ai-result="aiResult"
                @score="aiScore"
                @adopt="adoptRating"
            />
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
  font-size: var(--font-sm);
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
  font-size: var(--font-xs);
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









.rating-blocked-tip {
  display: flex;
  align-items: center;
  gap: 6px;
  font-size: var(--font-sm);
  color: var(--el-color-warning);
  padding: 4px 0;
}






</style>
