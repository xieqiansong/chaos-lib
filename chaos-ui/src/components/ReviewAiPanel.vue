<script setup lang="ts">
// 复习弹窗的 AI 覆盖度评分面板（从 ReviewDialog.vue 拆出的展示子组件）。
import {InfoFilled} from '@element-plus/icons-vue'
import {FSRS_RATING_OPTIONS} from '@/constants'
import type {ReviewScoreResult} from '@/plugins/taskplan/api'

defineProps<{
  aiLoading: boolean
  aiError: string
  aiResult: ReviewScoreResult | null
}>()

const emit = defineEmits<{
  score: []
  adopt: [rating: number]
}>()

// 关键点权重标签
function weightTag(w: number) {
  if (w >= 3) return { label: '骨架', type: 'danger' }
  if (w >= 2) return { label: '补充', type: 'warning' }
  return { label: '细节', type: 'info' }
}

function ratingLabel(v: number): string {
  return FSRS_RATING_OPTIONS.find(o => o.value === v)?.label || 'Good'
}
</script>

<template>
  <div class="ai-block" v-if="aiResult || aiLoading || aiError">
    <div class="ai-head">
      <span class="ai-title">AI 覆盖度评分</span>
      <el-button size="small" :loading="aiLoading" @click="emit('score')">重新评分</el-button>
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
        <el-button size="small" type="primary" plain @click="emit('adopt', aiResult.suggestedRating)">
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
          <el-tag v-if="p.hasError" size="small" type="danger">有误</el-tag>
          <el-tag v-else-if="p.covered" size="small" type="success">命中</el-tag>
          <el-tag v-else-if="p.kind === 'bonus'" size="small" type="info">未答</el-tag>
          <el-tag v-else size="small" type="danger">遗漏</el-tag>
          <span class="pt-text">{{ p.text }}</span>
          <span class="pt-reason">{{ p.reason }}</span>
        </li>
      </ul>
    </template>
  </div>
  <div v-else class="ai-placeholder">点击「AI 评分」对照原文检查覆盖度</div>
</template>

<style scoped>
.ai-placeholder {
  height: 100%;
  display: flex;
  align-items: center;
  justify-content: center;
  color: var(--el-text-color-secondary);
  font-size: var(--font-sm);
  text-align: center;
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
  font-size: var(--font-sm);
  line-height: 1.5;
}

.pt-text {
  font-weight: 500;
}

.pt-reason {
  color: var(--el-text-color-secondary);
  font-size: var(--font-xs);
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
  font-size: var(--font-sm);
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
  font-size: var(--font-xs);
  color: var(--el-text-color-secondary);
  text-align: center;
}

.pt-weight {
  flex-shrink: 0;
}
</style>