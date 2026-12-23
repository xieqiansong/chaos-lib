<script setup lang="ts">
// 紧凑空态：24px 线框图标 + 一行说明 + 可选操作，替代 el-empty 默认大插画。
// 用法：<CompactEmpty description="暂无任务"><el-button ...>新建</el-button></CompactEmpty>
import {Box} from '@element-plus/icons-vue'

withDefaults(defineProps<{
  description?: string
}>(), {
  description: '暂无数据',
})
</script>

<template>
  <div class="compact-empty">
    <el-icon class="compact-empty__icon" :size="24">
      <Box/>
    </el-icon>
    <p class="compact-empty__text">{{ description }}</p>
    <div v-if="$slots.default" class="compact-empty__action">
      <slot/>
    </div>
  </div>
</template>

<style scoped>
.compact-empty {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: var(--space-sm);
  padding: var(--space-xl) var(--space-lg);
  color: var(--el-text-color-secondary);
  text-align: center;
}

.compact-empty__icon {
  color: var(--el-text-color-placeholder);
  opacity: 0.7;
}

.compact-empty__text {
  margin: 0;
  max-width: 420px;
  font-size: var(--font-sm);
  line-height: var(--leading-base);
}

.compact-empty__action {
  margin-top: var(--space-xs);
}
</style>