<script setup lang="ts">
// 页面标题区：标题 + 一句描述 + 右侧主操作。
// 每个页面只保留一个 primary 主按钮，其余操作使用默认/描边按钮。
defineProps<{
  title: string
  description?: string
}>()
</script>

<template>
  <header class="page-header">
    <div class="page-header__text">
      <h1 class="page-header__title">{{ title }}</h1>
      <p v-if="description || $slots.description" class="page-header__desc">
        <slot name="description">{{ description }}</slot>
      </p>
    </div>
    <div v-if="$slots.actions" class="page-header__actions">
      <slot name="actions"/>
    </div>
  </header>
</template>

<style scoped>
.page-header {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: var(--space-lg);
  flex-wrap: wrap;
  margin-bottom: var(--space-lg);
}

.page-header__text {
  min-width: 0;
}

.page-header__title {
  margin: 0;
  font-size: var(--font-xl);
  font-weight: 600;
  line-height: var(--leading-tight);
  color: var(--el-text-color-primary);
}

.page-header__desc {
  margin: var(--space-xs) 0 0;
  font-size: var(--font-sm);
  color: var(--el-text-color-secondary);
}

.page-header__actions {
  display: flex;
  align-items: center;
  gap: var(--space-sm);
  flex-wrap: wrap;
  flex-shrink: 0;
}
</style>