<script setup lang="ts">
// GitHub 风格移动端导航抽屉（屏幕宽度 < 1080px 时由顶栏汉堡按钮唤出）。
// 桌面端导航以顶栏分组下拉呈现，不常驻侧栏。
import {nextTick, onMounted, onUnmounted, ref, watch} from 'vue'
import {useRoute} from 'vue-router'
import {Close} from '@element-plus/icons-vue'
import type {MenuGroup} from '@/router'

const props = defineProps<{
  groups: MenuGroup[]
  open: boolean
}>()

const emit = defineEmits<{
  (e: 'update:open', value: boolean): void
}>()

const route = useRoute()
const panelRef = ref<HTMLElement | null>(null)

function close() {
  emit('update:open', false)
}

function isActive(path: string): boolean {
  if (path === '/') return route.path === '/'
  return route.path === path || route.path.startsWith(`${path}/`)
}

function onKeydown(e: KeyboardEvent) {
  if (e.key === 'Escape' && props.open) close()
}

watch(() => props.open, (v) => {
  if (v) nextTick(() => panelRef.value?.focus())
})

watch(() => route.path, () => {
  if (props.open) close()
})

onMounted(() => document.addEventListener('keydown', onKeydown))
onUnmounted(() => document.removeEventListener('keydown', onKeydown))
</script>

<template>
  <Teleport to="body">
    <div v-if="open" class="drawer-layer">
      <div class="drawer-backdrop" @click="close"/>
      <aside
          ref="panelRef"
          class="drawer"
          role="dialog"
          aria-modal="true"
          aria-label="导航菜单"
          tabindex="-1"
      >
        <div class="drawer-head">
          <span class="drawer-title">导航</span>
          <button type="button" class="icon-btn" aria-label="关闭导航菜单" title="关闭" @click="close">
            <el-icon :size="16">
              <Close/>
            </el-icon>
          </button>
        </div>
        <nav class="drawer-nav" aria-label="主导航">
          <template v-for="group in groups" :key="group.title">
            <div class="drawer-group-title">{{ group.title }}</div>
            <router-link
                v-for="item in group.items"
                :key="item.path"
                :to="item.path"
                class="drawer-item"
                :class="{active: isActive(item.path)}"
                :aria-label="item.title"
                :aria-current="isActive(item.path) ? 'page' : undefined"
                @click="close"
            >
              <el-icon v-if="item.icon" class="drawer-icon">
                <component :is="item.icon"/>
              </el-icon>
              <span class="drawer-label">{{ item.title }}</span>
              <span class="drawer-path">{{ item.path }}</span>
            </router-link>
          </template>
        </nav>
      </aside>
    </div>
  </Teleport>
</template>

<style scoped>
.drawer-layer {
  position: fixed;
  inset: 0;
  z-index: 1000;
}

.drawer-backdrop {
  position: absolute;
  inset: 0;
  background: var(--backdrop);
}

.drawer {
  position: absolute;
  inset: 0 auto 0 0;
  width: min(var(--drawer-w), 85vw);
  display: flex;
  flex-direction: column;
  min-height: 0;
  background: var(--canvas-overlay);
  border-right: 1px solid var(--overlay-border);
  box-shadow: var(--overlay-shadow);
  outline: none;
  animation: drawer-in 0.15s ease;
}

@keyframes drawer-in {
  from { transform: translateX(-12px); opacity: 0.6; }
  to { transform: translateX(0); opacity: 1; }
}

@media (prefers-reduced-motion: reduce) {
  .drawer { animation: none; }
}

.drawer-head {
  flex-shrink: 0;
  display: flex;
  align-items: center;
  justify-content: space-between;
  height: var(--header-h);
  padding: 0 var(--space-md) 0 var(--space-lg);
  border-bottom: 1px solid var(--el-border-color-lighter);
}

.drawer-title {
  color: var(--el-text-color-primary);
  font-size: var(--font-md);
  font-weight: 600;
}

.drawer-nav {
  flex: 1 1 auto;
  min-height: 0;
  overflow-y: auto;
  padding: var(--space-sm);
  display: flex;
  flex-direction: column;
  scrollbar-width: thin;
  scrollbar-color: var(--el-border-color) transparent;
}

.drawer-group-title {
  padding: var(--space-md) var(--space-sm) var(--space-xs);
  color: var(--el-text-color-secondary);
  font-size: var(--font-xs);
  font-weight: 600;
}

.drawer-item {
  display: flex;
  align-items: center;
  gap: var(--space-sm);
  height: 36px;
  padding: 0 var(--space-sm);
  border-radius: var(--radius-md);
  color: var(--el-text-color-regular);
  font-size: var(--font-base);
  text-decoration: none;
  transition: background var(--ease-fast), color var(--ease-fast);
}

.drawer-item:hover {
  background: var(--menu-item-hover);
  color: var(--el-text-color-primary);
}

.drawer-item.active {
  background: var(--accent-soft);
  color: var(--accent);
  font-weight: 600;
}

.drawer-item:focus-visible {
  outline: 2px solid var(--el-color-primary);
  outline-offset: -2px;
}

.drawer-icon {
  flex-shrink: 0;
  font-size: var(--font-md);
  color: var(--el-text-color-secondary);
}

.drawer-item.active .drawer-icon {
  color: var(--accent);
}

.drawer-label {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.drawer-path {
  margin-left: auto;
  flex-shrink: 0;
  color: var(--el-text-color-placeholder);
  font-family: var(--font-mono);
  font-size: 11px;
}
</style>