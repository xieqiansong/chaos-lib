<script setup lang="ts">
// 应用侧栏：分组菜单 + 可折叠。
// 展开态：220px 图标+标签常驻，顶部为「收起」按钮；
// 收起态：完全收起为左上角单个图标（52px），悬停时浮层展开为完整菜单（不挤压主内容区），
// 顶部显示「固定展开」按钮，移出后自动收起；点击可固定展开。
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
      <button
          v-if="collapsed"
          type="button"
          class="sidebar-reveal"
          aria-label="展开并固定侧栏"
          title="展开并固定侧栏"
          @click="toggle"
      >
        <el-icon :size="18">
          <Expand/>
        </el-icon>
      </button>
      <!-- 顶部展开/收起按钮：展开态与收起态悬停展开时共用同一位置 -->
      <button
          type="button"
          class="sidebar-head-toggle"
          :aria-label="collapsed ? '固定展开侧栏' : '收起侧栏'"
          :title="collapsed ? '固定展开侧栏' : '收起侧栏'"
          @click="toggle"
      >
        <el-icon :size="16">
          <Expand v-if="collapsed"/>
          <Fold v-else/>
        </el-icon>
        <span class="nav-label">{{ collapsed ? '固定展开' : '收起' }}</span>
      </button>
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
          >
            <el-icon v-if="item.icon" class="nav-icon">
              <component :is="item.icon"/>
            </el-icon>
            <span class="nav-label">{{ item.title }}</span>
          </router-link>
        </template>
      </nav>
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
  width: 0;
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
  transition: width var(--ease-fast), height var(--ease-fast), box-shadow var(--ease-fast);
}

/* 收起态未悬停：完全收起为左上角单个图标 */
.app-sidebar.is-collapsed:not(:hover) .sidebar-panel {
  width: var(--sidebar-w-collapsed);
  height: var(--header-h);
  bottom: auto;
  border-right: 1px solid var(--term-border);
  border-bottom: 1px solid var(--term-border);
  border-radius: 0 0 var(--radius-md) 0;
  box-shadow: var(--shadow-1);
}

.sidebar-reveal {
  display: none;
  position: absolute;
  inset: 0;
  z-index: 2;
  align-items: center;
  justify-content: center;
  width: 100%;
  height: 100%;
  padding: 0;
  border: none;
  background: var(--term-bg);
  color: var(--el-text-color-secondary);
  cursor: pointer;
  transition: color var(--ease-fast), background var(--ease-fast);
}

.sidebar-reveal:hover {
  color: var(--el-color-primary);
  background: var(--el-fill-color-light);
}

.sidebar-reveal:focus-visible {
  outline: 2px solid var(--el-color-primary);
  outline-offset: -2px;
}

.app-sidebar.is-collapsed:not(:hover) .sidebar-reveal {
  display: flex;
}

/* 收起态悬停：浮层展开为完整菜单，移出后自动收起 */
.app-sidebar.is-collapsed:hover .sidebar-panel {
  width: var(--sidebar-w);
  height: auto;
  bottom: 0;
  box-shadow: var(--shadow-2);
}

/* 顶部展开/收起按钮（展开态 = 收起；收起态悬停 = 固定展开） */
.sidebar-head-toggle {
  flex-shrink: 0;
  display: flex;
  align-items: center;
  gap: var(--space-sm);
  width: 100%;
  height: var(--header-h);
  padding: 0 var(--space-lg);
  border: none;
  border-bottom: 1px solid var(--term-border);
  background: transparent;
  color: var(--el-text-color-secondary);
  font: inherit;
  font-size: var(--font-sm);
  text-align: left;
  white-space: nowrap;
  cursor: pointer;
  transition: color var(--ease-fast), background var(--ease-fast);
}

.sidebar-head-toggle:hover {
  color: var(--el-color-primary);
  background: var(--el-fill-color-light);
}

.sidebar-head-toggle:focus-visible {
  outline: 2px solid var(--el-color-primary);
  outline-offset: -2px;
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

.nav-item:focus-visible {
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

/* 触屏设备没有可靠的 hover：收起态保持单个图标，点击图标固定展开 */
@media (hover: none) {
  .app-sidebar.is-collapsed:hover .sidebar-panel {
    width: var(--sidebar-w-collapsed);
    height: var(--header-h);
    bottom: auto;
    border-bottom: 1px solid var(--term-border);
    border-radius: 0 0 var(--radius-md) 0;
    box-shadow: var(--shadow-1);
  }

  .app-sidebar.is-collapsed:hover .sidebar-reveal {
    display: flex;
  }
}
</style>