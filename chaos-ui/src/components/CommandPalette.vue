<script setup lang="ts">
import {computed, nextTick, ref, watch} from 'vue'
import {Search as SearchIcon} from '@element-plus/icons-vue'

interface CommandItem {
  key: string
  label: string
  alias: string
}

const props = defineProps<{
  visible: boolean
  commands: CommandItem[]
}>()

const emit = defineEmits<{
  (e: 'select', key: string): void
  (e: 'update:visible', v: boolean): void
}>()

const query = ref('')
const activeIndex = ref(0)
const inputRef = ref<HTMLInputElement | null>(null)

const filtered = computed(() => {
  const q = query.value.trim().toLowerCase()
  if (!q) return props.commands
  return props.commands.filter(c =>
    c.key.toLowerCase().includes(q) ||
    c.label.toLowerCase().includes(q) ||
    c.alias.toLowerCase().includes(q)
  )
})

watch(() => props.visible, (v) => {
  if (v) {
    query.value = ''
    activeIndex.value = 0
    nextTick(() => inputRef.value?.focus())
  }
})

watch(filtered, () => { activeIndex.value = 0 })

function pick(i: number) {
  const item = filtered.value[i]
  if (item) emit('select', item.key)
}

function onInputEnter() {
  pick(activeIndex.value)
}

function move(delta: number) {
  const len = filtered.value.length
  if (!len) return
  activeIndex.value = (activeIndex.value + delta + len) % len
}

function onKey(e: KeyboardEvent) {
  if (e.key === 'ArrowDown') { e.preventDefault(); move(1) }
  else if (e.key === 'ArrowUp') { e.preventDefault(); move(-1) }
  else if (e.key === 'Enter') { e.preventDefault(); onInputEnter() }
  else if (e.key === 'Escape') { e.preventDefault(); emit('update:visible', false) }
}
</script>

<template>
  <div v-if="visible" class="cmdpalette-mask" @click.self="emit('update:visible', false)">
    <div class="cmdpalette" role="dialog" aria-modal="true" aria-label="命令面板">
      <div class="cmdpalette__input-row">
        <el-icon class="cmdpalette__search-icon" :size="16">
          <SearchIcon/>
        </el-icon>
        <input
          ref="inputRef"
          v-model="query"
          class="cmdpalette__input"
          placeholder="搜索页面或输入命令…"
          aria-label="命令面板搜索"
          @keydown="onKey"
        />
        <kbd class="cmdpalette__esc">esc</kbd>
      </div>
      <ul class="cmdpalette__list" role="listbox">
        <li
          v-for="(c, i) in filtered"
          :key="c.key"
          :class="['cmdpalette__item', { active: i === activeIndex }]"
          role="option"
          :aria-selected="i === activeIndex"
          @mouseenter="activeIndex = i"
          @click="pick(i)"
        >
          <span class="cmdpalette__label">{{ c.label }}</span>
          <span class="cmdpalette__alias">{{ c.alias }}</span>
        </li>
        <li v-if="!filtered.length" class="cmdpalette__empty">未找到「{{ query }}」相关页面</li>
      </ul>
      <div class="cmdpalette__hint">
        <kbd>↑</kbd><kbd>↓</kbd> 选择
        <kbd>⏎</kbd> 打开
        <kbd>esc</kbd> 关闭
      </div>
    </div>
  </div>
</template>

<style scoped>
.cmdpalette-mask {
  position: fixed;
  inset: 0;
  z-index: 9999;
  display: flex;
  align-items: flex-start;
  justify-content: center;
  padding-top: 12vh;
  background: var(--backdrop);
  backdrop-filter: blur(2px);
}

.cmdpalette {
  display: flex;
  flex-direction: column;
  width: min(640px, 92vw);
  max-height: 70vh;
  overflow: hidden;
  background: var(--canvas-overlay);
  border: 1px solid var(--overlay-border);
  border-radius: var(--radius-xl);
  box-shadow: var(--overlay-shadow);
  font-family: var(--font-sans);
}

.cmdpalette__input-row {
  display: flex;
  align-items: center;
  gap: var(--space-sm);
  padding: var(--space-md) var(--space-lg);
  border-bottom: 1px solid var(--el-border-color-lighter);
}

.cmdpalette__search-icon {
  flex-shrink: 0;
  color: var(--el-text-color-secondary);
}

.cmdpalette__input {
  flex: 1;
  min-width: 0;
  padding: 0;
  border: none;
  outline: none;
  background: transparent;
  color: var(--el-text-color-primary);
  font-family: inherit;
  font-size: var(--font-base);
}

.cmdpalette__input::placeholder {
  color: var(--el-text-color-placeholder);
}

.cmdpalette__esc {
  flex-shrink: 0;
  padding: 2px 6px;
  border: 1px solid var(--el-border-color);
  border-radius: var(--radius-sm);
  background: var(--canvas-subtle);
  color: var(--el-text-color-secondary);
  font-family: var(--font-mono);
  font-size: 11px;
  line-height: 1;
}

.cmdpalette__list {
  flex: 1;
  min-height: 0;
  list-style: none;
  margin: 0;
  padding: var(--space-sm);
  overflow-y: auto;
}

.cmdpalette__item {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-md);
  padding: var(--space-sm) var(--space-md);
  border-radius: var(--radius-md);
  color: var(--el-text-color-regular);
  cursor: pointer;
}

.cmdpalette__item.active {
  background: var(--menu-item-hover);
  color: var(--el-text-color-primary);
}

.cmdpalette__label {
  font-size: var(--font-base);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.cmdpalette__alias {
  flex-shrink: 0;
  color: var(--el-text-color-placeholder);
  font-family: var(--font-mono);
  font-size: var(--font-xs);
}

.cmdpalette__empty {
  padding: var(--space-lg) var(--space-md);
  color: var(--el-text-color-secondary);
  font-size: var(--font-sm);
  text-align: center;
}

.cmdpalette__hint {
  display: flex;
  align-items: center;
  justify-content: flex-end;
  gap: var(--space-xs);
  padding: var(--space-sm) var(--space-md);
  border-top: 1px solid var(--el-border-color-lighter);
  color: var(--el-text-color-secondary);
  font-size: var(--font-xs);
}

.cmdpalette__hint kbd {
  padding: 1px 5px;
  border: 1px solid var(--el-border-color);
  border-radius: var(--radius-sm);
  background: var(--canvas-subtle);
  font-family: var(--font-mono);
  font-size: 11px;
  line-height: 1.4;
}
</style>