<script setup lang="ts">
// GitHub 2026 风格全局导航抽屉：任何尺寸都可由顶栏汉堡按钮唤出。
// 顶部为品牌标识 + 关闭按钮；下方为按路由分组平铺的导航列表，组间用分隔线区分。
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
          <router-link to="/" class="drawer-brand" aria-label="chaos 首页" @click="close">
            <svg viewBox="0 0 24 24" width="32" height="32" aria-hidden="true">
              <path fill="currentColor" d="M12 1.2l2.35 6.08 6.08-2.35-2.35 6.08 6.08 2.35-6.08 2.35 2.35 6.08-6.08-2.35L12 22.8l-2.35-6.08-6.08 2.35 2.35-6.08L0 10.64l6.08-2.35-2.35-6.08 6.08 2.35z"/>
            </svg>
          </router-link>
          <button type="button" class="drawer-close" aria-label="关闭导航菜单" title="关闭" @click="close">
            <el-icon :size="18">
              <Close/>
            </el-icon>
          </button>
        </div>

        <nav class="drawer-nav" aria-label="主导航">
          <template v-for="(group, gi) in groups" :key="group.title">
            <div v-if="gi > 0" class="drawer-divider" role="separator"/>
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

/* 对齐 GitHub 2026 抽屉遮罩：整页浅灰蒙层，突出白色抽屉 */
.drawer-backdrop {
  position: absolute;
  inset: 0;
  background: color-mix(in srgb, var(--fgColor-default) 12%, transparent);
}

.drawer {
  position: absolute;
  inset: 0 auto 0 0;
  width: min(var(--drawer-w), 86vw);
  display: flex;
  flex-direction: column;
  min-height: 0;
  background: var(--overlay-bgColor);
  border-right: 1px solid var(--overlay-borderColor);
  box-shadow: var(--shadow-floating-small);
  outline: none;
  animation: drawer-in 0.18s ease;
}

@keyframes drawer-in {
  from { transform: translateX(-16px); opacity: 0.6; }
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
  padding: 0 var(--space-lg);
}

.drawer-brand {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: var(--header-control-h);
  height: var(--header-control-h);
  border-radius: var(--radius-md);
  color: var(--fgColor-default);
  text-decoration: none;
}

.drawer-brand:hover {
  opacity: 0.75;
}

.drawer-close {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 32px;
  height: 32px;
  padding: 0;
  border: none;
  border-radius: var(--radius-md);
  background: transparent;
  color: var(--fgColor-muted);
  cursor: pointer;
  transition: background var(--ease-fast), color var(--ease-fast);
}

.drawer-close:hover {
  background: var(--menu-item-hover);
  color: var(--fgColor-default);
}

.drawer-close:focus-visible {
  outline: 2px solid var(--el-color-primary);
  outline-offset: 2px;
}

.drawer-nav {
  flex: 1 1 auto;
  min-height: 0;
  overflow-y: auto;
  padding: var(--space-xs) 0 var(--space-lg);
  display: flex;
  flex-direction: column;
  scrollbar-width: thin;
  scrollbar-color: var(--el-border-color) transparent;
}

.drawer-divider {
  margin: var(--space-sm) var(--space-md);
  border-top: 1px solid var(--borderColor-muted);
}

.drawer-group-title {
  padding: var(--space-sm) var(--space-lg) var(--space-05);
  color: var(--fgColor-muted);
  font-size: var(--font-xs);
  font-weight: 600;
  line-height: 1.4;
}

.drawer-item {
  display: flex;
  align-items: center;
  gap: var(--space-sm);
  height: 40px;
  margin: 0 var(--space-sm);
  padding: 0 var(--space-md);
  border-radius: var(--radius-lg);
  color: var(--fgColor-default);
  font-size: var(--font-base);
  font-weight: 500;
  text-decoration: none;
  transition: background var(--ease-fast), color var(--ease-fast);
}

.drawer-item:hover {
  background: var(--menu-item-hover);
}

/* 选中态：浅灰圆角底 + 左边缘 4px 蓝色竖条（对齐截图 Home / Public profile） */
.drawer-item.active {
  background: var(--bgColor-neutral-muted);
  box-shadow: inset 4px 0 0 var(--fgColor-accent);
  font-weight: 600;
}

.drawer-item:focus-visible {
  outline: 2px solid var(--el-color-primary);
  outline-offset: -2px;
}

.drawer-icon {
  flex-shrink: 0;
  font-size: var(--font-md);
  color: var(--fgColor-muted);
}

.drawer-item.active .drawer-icon {
  color: var(--fgColor-default);
}

.drawer-label {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
</style>