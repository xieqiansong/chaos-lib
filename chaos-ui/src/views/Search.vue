<script lang="ts" setup>
import {computed, ref, watch} from 'vue'
import type {SearchEngine} from './search-engine-dropdown'
import {ALL_ENGINES, ENGINE_CATEGORIES} from './search-engine-dropdown'

const ENGINE_STORAGE_KEY = 'chaos-ui:search-engine'

function loadSavedEngine(): SearchEngine {
  try {
    const name = localStorage.getItem(ENGINE_STORAGE_KEY)
    if (name) {
      const hit = ALL_ENGINES.find(e => e.name === name)
      if (hit) return hit
    }
  } catch {
    // localStorage 不可用时回退默认
  }
  return ALL_ENGINES.find(e => e.name === 'google') || ALL_ENGINES[0]
}

const emit = defineEmits<{
  (e: 'search-change', value: string): void
}>()

const input = ref('')
const selectedEngine = ref<SearchEngine>(loadSavedEngine())
const popoverVisible = ref(false)

const engineLabel = computed(() => selectedEngine.value.aliases?.[0] || selectedEngine.value.name)

watch(input, (newValue) => {
  emit('search-change', newValue)
})

const categorizedEngines = computed(() => {
  return Object.entries(ENGINE_CATEGORIES).map(([category, names]) => ({
    category,
    engines: names
        .map(name => ALL_ENGINES.find(e => e.name === name))
        .filter(Boolean) as SearchEngine[],
  }))
})

const CATEGORY_LABELS: Record<string, string> = {
  AI: 'AI',
  SEARCH: '搜索',
  SOCIAL: '社交',
}

function categoryLabel(category: string): string {
  return CATEGORY_LABELS[category] || category
}

const selectEngine = (engine: SearchEngine) => {
  selectedEngine.value = engine
  try {
    localStorage.setItem(ENGINE_STORAGE_KEY, engine.name)
  } catch {
    // 忽略持久化失败
  }
  popoverVisible.value = false
}

const search = () => {
  if (input.value.trim()) {
    const url = selectedEngine.value.url + encodeURIComponent(input.value.trim())
    window.open(url, '_blank')
  }
}

const handleKeydown = (e: KeyboardEvent) => {
  if (e.key === 'Enter') {
    search()
  }
}
</script>

<template>
  <div class="search-bar">
    <el-input
        v-model="input"
        class="search-input"
        placeholder="过滤当前页，回车搜索网页"
        clearable
        @keydown="handleKeydown"
    >
      <template #prefix>
        <el-popover
            v-model:visible="popoverVisible"
            placement="bottom-start"
            :width="420"
            trigger="click"
            popper-class="engine-popover"
        >
          <template #reference>
            <button
                type="button"
                class="engine-trigger"
                :aria-label="`搜索引擎：${engineLabel}`"
                @click.stop
            >
              {{ engineLabel }}<span class="caret">▾</span>
            </button>
          </template>
          <div class="popover-content">
            <div v-for="group in categorizedEngines" :key="group.category" class="engine-group">
              <div class="engine-group__title">{{ categoryLabel(group.category) }}</div>
              <div class="engine-grid">
                <button
                    v-for="engine in group.engines"
                    :key="engine.name"
                    type="button"
                    :class="['engine-item', { active: selectedEngine.name === engine.name }]"
                    @click="selectEngine(engine)"
                >
                  {{ engine.aliases?.[0] || engine.name }}
                </button>
              </div>
            </div>
          </div>
        </el-popover>
      </template>
    </el-input>
  </div>
</template>

<style scoped>
.search-bar {
  display: flex;
  align-items: center;
  width: 100%;
  min-width: 0;
}

.search-input {
  flex: 1;
  min-width: 0;
}

.search-input :deep(.el-input__wrapper) {
  height: var(--control-h);
  padding-left: var(--space-05);
  border-radius: var(--radius-lg);
}

.engine-trigger {
  display: inline-flex;
  align-items: center;
  gap: 3px;
  padding: 2px 6px;
  border: none;
  border-radius: var(--radius-sm);
  background: transparent;
  color: var(--el-text-color-secondary);
  font: inherit;
  font-size: var(--font-sm);
  cursor: pointer;
  transition: color var(--ease-fast), background var(--ease-fast);
}

.engine-trigger:hover {
  color: var(--el-color-primary);
  background: var(--el-fill-color-light);
}

.engine-trigger:focus-visible {
  outline: 2px solid var(--el-color-primary);
  outline-offset: 1px;
}

.caret {
  font-size: var(--font-xs);
  line-height: 1;
}

.engine-group {
  margin-bottom: var(--space-md);
}

.engine-group:last-child {
  margin-bottom: 0;
}

.engine-group__title {
  margin-bottom: var(--space-xs);
  color: var(--el-text-color-secondary);
  font-size: var(--font-xs);
}

.engine-grid {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-xs);
}

.engine-item {
  padding: var(--space-05) var(--space-sm);
  border: 1px solid transparent;
  border-radius: var(--radius-md);
  background: transparent;
  color: var(--el-text-color-regular);
  font: inherit;
  font-size: var(--font-sm);
  cursor: pointer;
  transition: background var(--ease-fast), color var(--ease-fast), border-color var(--ease-fast);
}

.engine-item:hover {
  background: var(--el-fill-color-light);
}

.engine-item.active {
  border-color: var(--el-color-primary);
  background: var(--el-color-primary-light-9);
  color: var(--el-color-primary);
}
</style>