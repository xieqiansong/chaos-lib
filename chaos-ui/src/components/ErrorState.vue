<script setup lang="ts">
// 通用错误态占位：DataTable 取数失败 / 应用级渲染异常共用的兜底展示。
withDefaults(defineProps<{
  title?: string
  message?: string
  retryText?: string
}>(), {
  title: '加载失败',
  message: '',
  retryText: '重试',
})

defineEmits<{ (e: 'retry'): void }>()
</script>

<template>
  <div class="error-state" role="alert">
    <p class="error-state-title">{{ title }}</p>
    <p v-if="message" class="error-state-message">{{ message }}</p>
    <el-button size="small" type="primary" plain @click="$emit('retry')">{{ retryText }}</el-button>
  </div>
</template>

<style scoped>
.error-state {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: var(--space-sm);
  padding: var(--space-2xl) var(--space-lg);
  border: 1px solid color-mix(in srgb, var(--el-color-danger) 32%, var(--el-border-color));
  border-radius: var(--radius-md);
  background: color-mix(in srgb, var(--el-color-danger) 6%, var(--canvas-default));
  color: var(--el-text-color-secondary);
  text-align: center;
}

.error-state-title {
  margin: 0;
  font-size: var(--font-base);
  font-weight: 600;
  color: var(--el-color-danger);
}

.error-state-message {
  margin: 0;
  font-size: var(--font-sm);
  max-width: 560px;
  word-break: break-word;
}
</style>