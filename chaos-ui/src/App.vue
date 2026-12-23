<script setup lang="ts">
import {computed, defineAsyncComponent, onErrorCaptured, onMounted, onUnmounted, ref, watch} from 'vue'
import {useRoute, useRouter} from 'vue-router'
import Search from './views/Search.vue'
import CommandPalette from './components/CommandPalette.vue'
import AppSidebar from './components/AppSidebar.vue'
import TerminalFrame from './components/TerminalFrame.vue'
import PendingTaskBadge from './components/PendingTaskBadge.vue'
import ErrorState from './components/ErrorState.vue'
import {resolveErrorMessage} from '@/api/error'
import {centerPanel, closeCenterPanel} from './utils/centerPanel'
import {refreshPendingTasks} from './utils/pendingTasksStore'
import {refreshTaskPlans} from './utils/taskPlansStore'
import {FullScreen, Moon, Sunny} from '@element-plus/icons-vue'
import {theme, toggleTheme} from './theme'
import {useLandscape} from './composables/useLandscape'
import {buildMenu, flattenMenu, groupMenu} from './router'

// 中心面板（预览原文 / 复习）打开时才加载，避免 markdown-it/dompurify 常驻主包
const CenterPreview = defineAsyncComponent(() => import('./components/CenterPreview.vue'))
const ReviewDialog = defineAsyncComponent(() => import('./components/ReviewDialog.vue'))

const route = useRoute()
const router = useRouter()

// 侧边菜单：完全由路由表自动生成（见 router/index.ts），再按分组聚合
const menuItems = computed(() => buildMenu())
const menuGroups = computed(() => groupMenu(menuItems.value))

// 命令面板（Ctrl+K）：页面快速跳转
const paletteVisible = ref(false)
const paletteCommands = computed(() =>
    flattenMenu(menuItems.value).map((n) => ({key: n.path, label: n.title, alias: n.path.replace(/^\//, '')}))
)

function openPalette() {
  paletteVisible.value = true
}

function onPaletteSelect(path: string) {
  paletteVisible.value = false
  void router.push(path)
}

function onGlobalKeydown(e: KeyboardEvent) {
  if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 'k') {
    e.preventDefault()
    paletteVisible.value = !paletteVisible.value
  } else if (e.key === 'Escape') {
    paletteVisible.value = false
  }
}

onMounted(() => window.addEventListener('keydown', onGlobalKeydown))
onUnmounted(() => window.removeEventListener('keydown', onGlobalKeydown))

// 横屏全屏查看（仅 Android 等支持 orientation.lock 的设备显示入口）
const {locked, supported, toggle: toggleLandscape} = useLandscape()

const searchText = ref('')

const handleSearchChange = (value: string) => {
  searchText.value = value
}

// 当前路由：菜单高亮 / 标题 / 面包屑的唯一依据
const activePath = computed(() => route.path)
const currentTitle = computed(() => route.meta.title || 'main')

// 面包屑：由 route.matched 的 meta.title 自动生成（支持多级路由）
const breadcrumbs = computed(() =>
    route.matched
        .filter(r => r.meta?.title && r.path !== '/')
        .map(r => ({path: r.path, title: r.meta.title as string}))
)

// 全屏路由（大屏看板）脱离常规布局
const isFullscreen = computed(() => route.meta.fullscreen === true)

// 路由级渲染兜底：子页面渲染/异步 setup 抛错时展示错误态，切换路由或点击重试后恢复
const routeError = ref('')
onErrorCaptured((err) => {
  console.error('[chaos-ui] 页面渲染异常:', err)
  routeError.value = resolveErrorMessage(err, '页面渲染失败')
  return false
})

function retryRoute() {
  routeError.value = ''
}

// 切换路由时收起中心面板并清除上一页的错误态
watch(activePath, () => {
  closeCenterPanel()
  routeError.value = ''
})

// 中心面板（预览 / 复习）完成后刷新待办并关闭
function onCenterReviewDone() {
  refreshPendingTasks()
  refreshTaskPlans()
  closeCenterPanel()
}
</script>

<template>
  <div v-if="isFullscreen" class="board-layout">
    <ErrorState v-if="routeError" title="页面渲染异常" :message="routeError" @retry="retryRoute"/>
    <router-view v-else/>
  </div>
  <div v-else class="app-layout">
    <AppSidebar :groups="menuGroups"/>

    <div class="app-main">
      <TerminalFrame :title="currentTitle" prompt="chaos@main" hide-titlebar>
        <header class="app-header">
          <div class="header-title">
            <el-breadcrumb separator="/" class="header-crumbs">
              <el-breadcrumb-item :to="{path: '/'}">首页</el-breadcrumb-item>
              <el-breadcrumb-item v-for="crumb in breadcrumbs" :key="crumb.path">
                {{ crumb.title }}
              </el-breadcrumb-item>
            </el-breadcrumb>
          </div>
          <div class="search-wrapper">
            <Search @search-change="handleSearchChange"/>
            <button
                type="button"
                class="kbd-hint"
                title="打开命令面板（Ctrl+K）"
                aria-label="打开命令面板"
                @click="openPalette"
            >
              <kbd>Ctrl</kbd><kbd>K</kbd>
            </button>
          </div>
          <div class="header-actions">
            <PendingTaskBadge/>
            <button
                type="button"
                class="icon-btn"
                :title="theme === 'paper' ? '切换到暗色主题' : '切换到暖纸主题'"
                :aria-label="theme === 'paper' ? '切换到暗色主题' : '切换到暖纸主题'"
                @click="toggleTheme"
            >
              <el-icon :size="16">
                <Moon v-if="theme === 'paper'"/>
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
          </div>
        </header>
        <main class="app-content">
          <ErrorState v-if="routeError" title="页面渲染异常" :message="routeError" @retry="retryRoute"/>
          <router-view v-else v-slot="{Component}">
            <component :is="Component" :search-text="searchText"/>
          </router-view>
        </main>
      </TerminalFrame>
      <div v-if="centerPanel" class="center-panel">
        <div class="center-panel-bar">
          <span class="center-panel-title">
            {{ centerPanel.type === 'preview' ? '预览原文' : '复习' }} — {{ centerPanel.planName }}
          </span>
          <button class="center-panel-close" title="关闭" aria-label="关闭" @click="closeCenterPanel">✕</button>
        </div>
        <div class="center-panel-body" :class="{'is-review': centerPanel.type === 'review'}">
          <CenterPreview
              v-if="centerPanel.type === 'preview'"
              :key="centerPanel.planId"
              :plan-id="centerPanel.planId"
              :plan-name="centerPanel.planName"
          />
          <ReviewDialog
              v-else
              :key="centerPanel.planId"
              :plan-id="centerPanel.planId"
              :plan-name="centerPanel.planName"
              :visible="true"
              @update:visible="closeCenterPanel"
              @done="onCenterReviewDone"
          />
        </div>
      </div>
    </div>

    <CommandPalette
        v-model:visible="paletteVisible"
        :commands="paletteCommands"
        @select="onPaletteSelect"
    />
  </div>
</template>

<style scoped>
.app-layout {
  display: flex;
  height: 100vh;
  overflow: hidden;
}

.app-header {
  display: flex;
  align-items: center;
  gap: var(--space-lg);
  height: var(--header-h);
  padding: 0 var(--space-lg);
  border-bottom: 1px solid var(--term-border);
  background: var(--el-bg-color);
  flex-shrink: 0;
}

/* 侧栏收起为左上角图标时：主区域占满宽度，header 左侧留出图标位避免面包屑被遮挡 */
.app-layout:has(.app-sidebar.is-collapsed) .app-header {
  padding-left: calc(var(--sidebar-w-collapsed) + var(--space-lg));
}

.header-title {
  display: flex;
  align-items: center;
  flex-shrink: 0;
  min-width: 0;
  max-width: 280px;
}

.header-crumbs {
  font-size: var(--font-base);
  line-height: 1.2;
}

.header-crumbs :deep(.el-breadcrumb__inner) {
  color: var(--el-text-color-secondary);
  font-weight: 400;
}

.header-crumbs :deep(.el-breadcrumb__separator) {
  margin: 0 var(--space-05);
}

.header-crumbs :deep(.el-breadcrumb__item:last-child .el-breadcrumb__inner) {
  color: var(--el-text-color-primary);
  font-weight: 600;
}

.search-wrapper {
  flex: 1;
  max-width: 560px;
  min-width: 240px;
  margin: 0 auto;
  display: flex;
  align-items: center;
  gap: var(--space-sm);
}

.kbd-hint {
  flex-shrink: 0;
  display: inline-flex;
  align-items: center;
  gap: 3px;
  height: var(--control-h);
  padding: 0 var(--space-sm);
  border: 1px solid var(--el-border-color);
  border-radius: var(--radius-lg);
  background: var(--el-fill-color-light);
  color: var(--el-text-color-secondary);
  font-family: inherit;
  cursor: pointer;
  transition: color var(--ease-fast), border-color var(--ease-fast);
}

.kbd-hint:hover {
  color: var(--el-color-primary);
  border-color: var(--el-color-primary);
}

.kbd-hint:focus-visible {
  outline: 2px solid var(--el-color-primary);
  outline-offset: 2px;
}

.kbd-hint kbd {
  font-family: var(--font-mono);
  font-size: var(--font-xs);
  line-height: 1;
  padding: 2px 4px;
  border: 1px solid var(--el-border-color);
  border-radius: 3px;
  background: var(--el-bg-color);
  color: var(--el-text-color-regular);
}

.header-actions {
  flex-shrink: 0;
  display: flex;
  align-items: center;
  gap: var(--space-sm);
}

.app-main {
  position: relative;
  flex: 1;
  display: flex;
  flex-direction: column;
  min-width: 0;
  overflow: hidden;
  padding: 0;
}

.center-panel {
  position: absolute;
  inset: 0;
  z-index: 10;
  display: flex;
  flex-direction: column;
  background: var(--el-bg-color);
}

.center-panel-bar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  height: var(--header-h);
  padding: 0 var(--space-lg);
  border-bottom: 1px solid var(--term-border);
  background: var(--el-bg-color);
  flex-shrink: 0;
}

.center-panel-title {
  font-size: var(--font-md);
  font-weight: 600;
  color: var(--el-text-color-primary);
}

.center-panel-close {
  flex-shrink: 0;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 32px;
  height: 32px;
  background: transparent;
  border: 1px solid var(--term-border);
  color: var(--text-faint);
  font-family: inherit;
  font-size: var(--font-xs);
  cursor: pointer;
  border-radius: var(--radius-md);
}

.center-panel-close:hover {
  color: var(--accent);
  border-color: var(--accent-dim);
}

.center-panel-body {
  flex: 1;
  min-height: 0;
  padding: var(--space-xl);
  overflow: hidden;
}

/* 复习视图：收紧左右留白（预览视图保持原间距） */
.center-panel-body.is-review {
  padding-left: var(--space-md);
  padding-right: var(--space-md);
}

.app-content {
  flex: 1;
  overflow-y: auto;
  padding: var(--space-lg);
}

@media (max-width: 960px) {
  .header-title {
    max-width: 160px;
  }

  .header-crumbs {
    display: none;
  }

  .search-wrapper {
    margin: 0;
  }

  .kbd-hint {
    display: none;
  }
}

@media (max-width: 720px) {
  .header-title {
    display: none;
  }

  .app-header {
    gap: var(--space-sm);
    padding: 0 var(--space-md);
  }

  .app-content {
    padding: var(--space-md);
  }
}
</style>