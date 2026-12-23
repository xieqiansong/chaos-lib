<script setup lang="ts">
// GitHub 风格全局顶栏：品牌标识 + 分组下拉导航 + 页内搜索 + 右侧操作区 + 移动端抽屉入口。
// 导航数据完全来自路由表聚合出的菜单分组（见 router/index.ts → groupMenu）。
import {onMounted, onUnmounted, ref, watch} from 'vue'
import {useRoute} from 'vue-router'
import {FullScreen, Moon, Sunny} from '@element-plus/icons-vue'
import Search from '@/views/Search.vue'
import PendingTaskBadge from '@/components/PendingTaskBadge.vue'
import AppSidebar from '@/components/AppSidebar.vue'
import {theme, toggleTheme} from '@/theme'
import {useLandscape} from '@/composables/useLandscape'
import type {MenuGroup} from '@/router'

defineProps<{
  groups: MenuGroup[]
}>()

const emit = defineEmits<{
  (e: 'search-change', value: string): void
  (e: 'open-palette'): void
}>()

const route = useRoute()
const navRef = ref<HTMLElement | null>(null)
const openGroup = ref<string | null>(null)
const mobileOpen = ref(false)

function isActive(path: string): boolean {
  if (path === '/') return route.path === '/'
  return route.path === path || route.path.startsWith(`${path}/`)
}

function isGroupActive(group: MenuGroup): boolean {
  return group.items.some((item) => isActive(item.path))
}

function toggleGroup(title: string) {
  openGroup.value = openGroup.value === title ? null : title
}

function onDocClick(e: MouseEvent) {
  if (!openGroup.value) return
  const target = e.target as Node | null
  if (target && navRef.value?.contains(target)) return
  openGroup.value = null
}

function onDocKeydown(e: KeyboardEvent) {
  if (e.key === 'Escape') {
    openGroup.value = null
    mobileOpen.value = false
  }
}

watch(() => route.path, () => {
  openGroup.value = null
  mobileOpen.value = false
})

onMounted(() => {
  document.addEventListener('click', onDocClick)
  document.addEventListener('keydown', onDocKeydown)
})

onUnmounted(() => {
  document.removeEventListener('click', onDocClick)
  document.removeEventListener('keydown', onDocKeydown)
})

const {locked, supported, toggle: toggleLandscape} = useLandscape()
</script>

<template>
  <header class="app-header" role="banner">
    <div class="header-inner">
      <button
          type="button"
          class="gh-icon-btn header-menu-btn"
          aria-label="打开导航菜单"
          title="打开导航菜单"
          @click="mobileOpen = true"
      >
        <svg viewBox="0 0 16 16" width="16" height="16" aria-hidden="true">
          <path fill="currentColor" d="M1 2.75A.75.75 0 0 1 1.75 2h12.5a.75.75 0 0 1 0 1.5H1.75A.75.75 0 0 1 1 2.75Zm0 5A.75.75 0 0 1 1.75 7h12.5a.75.75 0 0 1 0 1.5H1.75A.75.75 0 0 1 1 7.75ZM1.75 12h12.5a.75.75 0 0 1 0 1.5H1.75a.75.75 0 0 1 0-1.5Z"/>
        </svg>
      </button>

      <router-link to="/" class="header-brand" aria-label="chaos 首页" title="chaos 首页">
        <svg class="brand-mark" viewBox="0 0 24 24" aria-hidden="true">
          <path fill="currentColor" d="M12 1.2l2.35 6.08 6.08-2.35-2.35 6.08 6.08 2.35-6.08 2.35 2.35 6.08-6.08-2.35L12 22.8l-2.35-6.08-6.08 2.35 2.35-6.08L0 10.64l6.08-2.35-2.35-6.08 6.08 2.35z"/>
        </svg>
      </router-link>

      <nav ref="navRef" class="header-nav" aria-label="主导航">
        <div v-for="group in groups" :key="group.title" class="nav-group">
          <button
              type="button"
              class="nav-trigger"
              :class="{active: isGroupActive(group), open: openGroup === group.title}"
              :aria-expanded="openGroup === group.title"
              aria-haspopup="true"
              @click="toggleGroup(group.title)"
          >
            <span>{{ group.title }}</span>
            <svg class="nav-caret" viewBox="0 0 16 16" width="12" height="12" aria-hidden="true">
              <path fill="currentColor" d="M4.427 6.427 7.823 9.823a.25.25 0 0 0 .354 0l3.396-3.396A.25.25 0 0 0 11.396 6H4.604a.25.25 0 0 0-.177.427Z"/>
            </svg>
          </button>

          <div v-if="openGroup === group.title" class="nav-menu" role="menu" :aria-label="group.title">
            <div class="nav-menu-title">{{ group.title }}</div>
            <router-link
                v-for="item in group.items"
                :key="item.path"
                :to="item.path"
                class="nav-menu-item"
                :class="{active: isActive(item.path)}"
                role="menuitem"
                @click="openGroup = null"
            >
              <el-icon v-if="item.icon" class="nav-menu-icon">
                <component :is="item.icon"/>
              </el-icon>
              <span class="nav-menu-text">
                <span class="nav-menu-label">{{ item.title }}</span>
                <span class="nav-menu-path">{{ item.path }}</span>
              </span>
            </router-link>
          </div>
        </div>
      </nav>

      <div class="header-search">
        <Search @search-change="emit('search-change', $event)"/>
        <button
            type="button"
            class="palette-trigger"
            title="打开命令面板（Ctrl+K）"
            aria-label="打开命令面板"
            @click="emit('open-palette')"
        >
          <kbd>Ctrl</kbd><kbd>K</kbd>
        </button>
      </div>

      <button
          type="button"
          class="gh-icon-btn header-search-mobile"
          aria-label="搜索或跳转页面"
          title="搜索或跳转页面（Ctrl+K）"
          @click="emit('open-palette')"
      >
        <svg viewBox="0 0 16 16" width="16" height="16" aria-hidden="true">
          <path fill="currentColor" d="M10.68 11.74a6 6 0 0 1-7.922-8.982 6 6 0 0 1 8.982 7.922l3.04 3.04a.749.749 0 0 1-.326 1.275.749.749 0 0 1-.734-.215ZM11.5 7a4.499 4.499 0 1 0-8.997 0A4.499 4.499 0 0 0 11.5 7Z"/>
        </svg>
      </button>

      <div class="header-actions">
        <PendingTaskBadge/>
        <button
            type="button"
            class="icon-btn"
            :title="theme === 'light' ? '切换到暗色主题' : '切换到浅色主题'"
            :aria-label="theme === 'light' ? '切换到暗色主题' : '切换到浅色主题'"
            @click="toggleTheme"
        >
          <el-icon :size="16">
            <Moon v-if="theme === 'light'"/>
            <Sunny v-else/>
          </el-icon>
        </button>
        <button
            v-if="supported"
            type="button"
            class="icon-btn"
            :title="locked ? '退出横屏全屏' : '横屏全屏查看'"
            :aria-label="locked ? '退出横屏全屏' : '横屏全屏查看'"
            @click="toggleLandscape"
        >
          <el-icon :size="16">
            <FullScreen/>
          </el-icon>
        </button>
        <span class="header-avatar" title="chaos" aria-hidden="true">C</span>
      </div>
    </div>

    <AppSidebar :groups="groups" :open="mobileOpen" @update:open="mobileOpen = $event"/>
  </header>
</template>

<style scoped>
.app-header {
  flex-shrink: 0;
  background: var(--header-bg);
  border-bottom: 1px solid var(--header-border);
  color: var(--header-fg);
}

.header-inner {
  display: flex;
  align-items: center;
  gap: var(--space-sm);
  height: var(--header-h);
  padding: 0 var(--page-pad-x);
}

/* GitHub 顶栏图标按钮：无边框 32px，悬停给浅底 */
.gh-icon-btn {
  flex-shrink: 0;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: var(--header-control-h);
  height: var(--header-control-h);
  padding: 0;
  border: none;
  border-radius: var(--radius-md);
  background: transparent;
  color: var(--header-muted);
  cursor: pointer;
  transition: color var(--ease-fast), background var(--ease-fast);
}

.gh-icon-btn:hover {
  color: var(--header-fg);
  background: var(--header-item-hover);
}

.gh-icon-btn:focus-visible {
  outline: 2px solid var(--el-color-primary);
  outline-offset: 2px;
}

.header-menu-btn,
.header-search-mobile {
  display: none;
}

.header-brand {
  flex-shrink: 0;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: var(--header-control-h);
  height: var(--header-control-h);
  border-radius: var(--radius-md);
  color: var(--header-fg);
  text-decoration: none;
  transition: opacity var(--ease-fast);
}

.header-brand:hover {
  opacity: 0.75;
}

.header-brand:focus-visible {
  outline: 2px solid var(--el-color-primary);
  outline-offset: 2px;
}

.brand-mark {
  width: 30px;
  height: 30px;
}

.header-nav {
  display: flex;
  align-items: center;
  gap: 2px;
  min-width: 0;
}

.nav-group {
  position: relative;
}

.nav-trigger {
  position: relative;
  display: inline-flex;
  align-items: center;
  gap: 4px;
  height: var(--header-control-h);
  padding: 0 var(--space-sm);
  border: none;
  border-radius: var(--radius-md);
  background: transparent;
  color: var(--header-fg);
  font: inherit;
  font-size: var(--font-base);
  font-weight: 500;
  white-space: nowrap;
  cursor: pointer;
  transition: background var(--ease-fast), color var(--ease-fast);
}

.nav-trigger:hover,
.nav-trigger.open {
  background: var(--header-item-hover);
}

.nav-trigger.active {
  font-weight: 600;
}

.nav-trigger.active::after {
  content: '';
  position: absolute;
  left: var(--space-sm);
  right: var(--space-sm);
  bottom: -2px;
  height: 2px;
  border-radius: 2px;
  background: var(--gh-tab-underline);
}

.nav-trigger:focus-visible {
  outline: 2px solid var(--el-color-primary);
  outline-offset: 2px;
}

.nav-caret {
  color: var(--header-muted);
  transition: transform var(--ease-fast);
}

.nav-trigger.open .nav-caret {
  transform: rotate(180deg);
}

.nav-menu {
  position: absolute;
  top: calc(100% + 10px);
  left: 0;
  z-index: 60;
  display: flex;
  flex-direction: column;
  gap: 2px;
  min-width: 272px;
  padding: var(--space-sm);
  background: var(--canvas-overlay);
  border: 1px solid var(--overlay-border);
  border-radius: var(--radius-xl);
  box-shadow: var(--overlay-shadow);
}

.nav-menu-title {
  padding: var(--space-xs) var(--space-sm) var(--space-05);
  color: var(--header-muted);
  font-size: var(--font-xs);
  font-weight: 600;
}

.nav-menu-item {
  display: flex;
  align-items: center;
  gap: var(--space-05);
  padding: var(--space-sm);
  border-radius: var(--radius-md);
  color: var(--el-text-color-regular);
  text-decoration: none;
  transition: background var(--ease-fast), color var(--ease-fast);
}

.nav-menu-item:hover {
  background: var(--menu-item-hover);
  color: var(--el-text-color-primary);
}

.nav-menu-item.active {
  background: var(--accent-soft);
  color: var(--accent);
  font-weight: 600;
}

.nav-menu-item:focus-visible {
  outline: 2px solid var(--el-color-primary);
  outline-offset: -2px;
}

.nav-menu-icon {
  flex-shrink: 0;
  font-size: var(--font-md);
  color: var(--header-muted);
}

.nav-menu-item.active .nav-menu-icon {
  color: var(--accent);
}

.nav-menu-text {
  display: flex;
  flex-direction: column;
  gap: 1px;
  min-width: 0;
}

.nav-menu-label {
  font-size: var(--font-base);
  line-height: 1.3;
}

.nav-menu-path {
  color: var(--text-faint);
  font-family: var(--font-mono);
  font-size: 11px;
  line-height: 1.3;
}

.header-search {
  flex: 1 1 260px;
  display: flex;
  align-items: center;
  gap: var(--space-05);
  max-width: 380px;
  min-width: 0;
  margin-left: auto;
  margin-right: var(--space-sm);
}

.palette-trigger {
  flex-shrink: 0;
  display: inline-flex;
  align-items: center;
  gap: 3px;
  height: var(--header-control-h);
  padding: 0 var(--space-05);
  border: 1px solid var(--header-border);
  border-radius: var(--radius-md);
  background: var(--header-search-bg);
  color: var(--header-muted);
  cursor: pointer;
  transition: border-color var(--ease-fast), color var(--ease-fast);
}

.palette-trigger:hover {
  color: var(--header-fg);
  border-color: var(--el-color-primary);
}

.palette-trigger:focus-visible {
  outline: 2px solid var(--el-color-primary);
  outline-offset: 2px;
}

.palette-trigger kbd {
  font-family: var(--font-mono);
  font-size: 11px;
  line-height: 1;
  padding: 2px 4px;
  border: 1px solid var(--header-border);
  border-radius: 3px;
  background: transparent;
  color: var(--header-muted);
}

.header-actions {
  flex-shrink: 0;
  display: flex;
  align-items: center;
  gap: 2px;
}

.header-avatar {
  flex-shrink: 0;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 24px;
  height: 24px;
  margin-left: var(--space-05);
  border-radius: 50%;
  background: var(--avatar-bg);
  color: var(--avatar-fg);
  font-size: var(--font-xs);
  font-weight: 600;
  line-height: 1;
  user-select: none;
}

@media (max-width: 1080px) {
  .header-menu-btn {
    display: inline-flex;
  }

  .header-nav {
    display: none;
  }

  .header-search {
    max-width: none;
  }
}

@media (max-width: 640px) {
  .header-inner {
    gap: var(--space-xs);
  }

  .header-search {
    display: none;
  }

  .header-search-mobile {
    display: inline-flex;
    margin-left: auto;
  }
}
</style>