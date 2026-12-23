<script setup lang="ts">
// 应用侧栏：分组菜单 + 可折叠（220px 图标+标签 ↔ 60px 图标栏，状态持久化）。
// 折叠态悬停时面板浮层展开显示标签，不挤压主内容区。
import {ref} from 'vue'
import {useRoute} from 'vue-router'
import {Expand, Fold} from '@element-plus/icons-vue'
import type {MenuGroup} from '@/router'

defineProps<{
  groups: MenuGroup[]
}>()

const STORAGE_KEY = 'chaos-ui:sidebar-collapsed'
const collapsed = ref(localStorage.getItem(STORAGE_KEY) === '1')
const route = useRoute()

function toggle() {
  collapsed.value = !collapsed.value
  localStorage.setItem(STORAGE_KEY, collapsed.value ? '1' : '0')
}

function isActive(path: string): boolean {
  if (path === '/') return route.path === '/'
  return route.path === path || route.path.startsWith(`${path}/`)
}
</script>

<template>
  <aside class="app-sidebar" :class="{'is-collapsed': collapsed}">
    <div class="sidebar-panel">
      <div class="sidebar-brand" aria-hidden="true">
        <span class="brand-dot"></span>
        <span class="nav-label">chaos@nav</span>
      </div>
      <nav class="sidebar-nav" aria-label="主导航">
        <template v-for="group in groups" :key="group.title">
          <div class="nav-group-title">{{ group.title }}</div>
          <router-link
              v-for="item in group.items"
              :key="item.path"
              :to="item.path"
              class="nav-item"
              :class="{active: isActive(item.path)}"
              :aria-label="item.title"
              :aria-current="isActive(item.path) ? 'page' : undefined"
              :title="collapsed ? item.title : undefined"
          >
            <el-icon v-if="item.icon" class="nav-icon">
              <component :is="item.icon"/>
            </el-icon>
            <span class="nav-label">{{ item.title }}</span>
          </router-link>
        </template>
      </nav>
      <button
          type="button"
          class="sidebar-toggle"
          :aria-label="collapsed ? '展开侧栏' : '折叠侧栏'"
          :title="collapsed ? '展开侧栏' : '折叠侧栏'"
          @click="toggle"
      >
        <el-icon :size="16">
          <Expand v-if="collapsed"/>
          <Fold v-else/>
        </el-icon>
        <span class="nav-label">{{ collapsed ? '展开' : '收起' }}</span>
      </button>
    </div>
  </aside>
</template>

<style scoped>
.app-sidebar {
  position: relative;
  flex-shrink: 0;
  width: var(--sidebar-w);
  min-height: 0;
  transition: width var(--ease-fast);
}

.app-sidebar.is-collapsed {
  width: var(--sidebar-w-collapsed);
}

.sidebar-panel {
  position: absolute;
  inset: 0 auto 0 0;
  z-index: 30;
  width: 100%;
  display: flex;
  flex-direction: column;
  min-height: 0;
  background: var(--term-bg);
  border-right: 1px solid var(--term-border);
  box-shadow: inset 0 0 18px var(--term-scanline);
  overflow: hidden;
  transition: width var(--ease-fast), box-shadow var(--ease-fast);
}

.app-sidebar.is-collapsed .sidebar-panel {
  width: var(--sidebar-w-collapsed);
}

/* 折叠态悬停：浮层展开显示文字，不改变 aside 占位宽度 */
.app-sidebar.is-collapsed:hover .sidebar-panel {
  width: var(--sidebar-w);
  box-shadow: var(--shadow-2);
}

.sidebar-brand {
  flex-shrink: 0;
  display: flex;
  align-items: center;
  gap: var(--space-sm);
  height: var(--header-h);
  padding: 0 var(--space-lg);
  border-bottom: 1px solid var(--term-border);
  color: var(--text-faint);
  font-family: var(--font-mono);
  font-size: var(--font-xs);
  white-space: nowrap;
}

.brand-dot {
  flex-shrink: 0;
  width: 8px;
  height: 8px;
  border-radius: 50%;
  background: var(--accent);
}

.sidebar-nav {
  flex: 1 1 auto;
  min-height: 0;
  overflow-y: auto;
  padding: var(--space-sm);
  display: flex;
  flex-direction: column;
  scrollbar-width: thin;
  scrollbar-color: var(--el-border-color) transparent;
}

.nav-group-title {
  padding: var(--space-sm) var(--space-sm) var(--space-xs);
  color: var(--el-text-color-secondary);
  font-size: var(--font-xs);
  font-weight: 500;
  letter-spacing: 0.04em;
  white-space: nowrap;
}

.nav-item {
  display: flex;
  align-items: center;
  gap: var(--space-sm);
  height: 34px;
  margin: 1px 0;
  padding: 0 var(--space-sm);
  border-radius: var(--radius-md);
  color: var(--el-text-color-regular);
  font-size: var(--font-base);
  text-decoration: none;
  white-space: nowrap;
  transition: background var(--ease-fast), color var(--ease-fast);
}

.nav-item:hover {
  background: var(--el-fill-color-light);
  color: var(--el-text-color-primary);
}

.nav-item.active {
  background: var(--accent-soft);
  color: var(--el-color-primary);
  font-weight: 600;
}

.nav-item:focus-visible,
.sidebar-toggle:focus-visible {
  outline: 2px solid var(--el-color-primary);
  outline-offset: -2px;
}

.nav-icon {
  flex-shrink: 0;
  font-size: var(--font-md);
}

.nav-label {
  overflow: hidden;
  text-overflow: ellipsis;
}

.sidebar-toggle {
  flex-shrink: 0;
  display: flex;
  align-items: center;
  gap: var(--space-sm);
  width: 100%;
  height: 42px;
  padding: 0 var(--space-lg);
  border: none;
  border-top: 1px solid var(--term-border);
  background: transparent;
  color: var(--el-text-color-secondary);
  font: inherit;
  font-size: var(--font-sm);
  text-align: left;
  white-space: nowrap;
  cursor: pointer;
  transition: color var(--ease-fast), background var(--ease-fast);
}

.sidebar-toggle:hover {
  color: var(--el-color-primary);
  background: var(--el-fill-color-light);
}

/* 折叠态（未悬停）：仅显示图标，居中排列 */
.app-sidebar.is-collapsed:not(:hover) .sidebar-brand,
.app-sidebar.is-collapsed:not(:hover) .nav-item,
.app-sidebar.is-collapsed:not(:hover) .sidebar-toggle {
  justify-content: center;
  padding-left: 0;
  padding-right: 0;
}

.app-sidebar.is-collapsed:not(:hover) .sidebar-brand {
  padding: 0;
}

.app-sidebar.is-collapsed:not(:hover) .nav-label,
.app-sidebar.is-collapsed:not(:hover) .nav-group-title {
  display: none;
}

/* 触屏设备没有可靠的 hover：折叠态保持图标栏 */
@media (hover: none) {
  .app-sidebar.is-collapsed:hover .sidebar-panel {
    width: var(--sidebar-w-collapsed);
    box-shadow: none;
  }

  .app-sidebar.is-collapsed:hover .nav-label,
  .app-sidebar.is-collapsed:hover .nav-group-title {
    display: none;
  }
}
</style>