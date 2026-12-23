<script setup lang="ts">
import {computed, defineAsyncComponent, onErrorCaptured, onMounted, onUnmounted, ref, watch} from 'vue'
import {useRoute, useRouter} from 'vue-router'
import zhCn from 'element-plus/es/locale/lang/zh-cn'
import CommandPalette from './components/CommandPalette.vue'
import AppHeader from './components/AppHeader.vue'
import AppNav from './components/AppNav.vue'
import AppSidebar from './components/AppSidebar.vue'
import ErrorState from './components/ErrorState.vue'
import {resolveErrorMessage} from '@/api/error'
import {centerPanel, closeCenterPanel} from './utils/centerPanel'
import {refreshPendingTasks} from './utils/pendingTasksStore'
import {refreshTaskPlans} from './utils/taskPlansStore'
import {buildMenu, flattenMenu, groupMenu} from './router'

// 中心面板（预览原文 / 复习）打开时才加载，避免 markdown-it/dompurify 常驻主包
const CenterPreview = defineAsyncComponent(() => import('./components/CenterPreview.vue'))
const ReviewDialog = defineAsyncComponent(() => import('./components/ReviewDialog.vue'))

const route = useRoute()
const router = useRouter()

// 顶栏导航：完全由路由表自动生成（见 router/index.ts），再按分组聚合
const menuItems = computed(() => buildMenu())
const menuGroups = computed(() => groupMenu(menuItems.value))

// 左导航形态：宽屏常驻（可用顶栏汉堡按钮折叠），窄屏回落到抽屉 overlay
const mobileQuery = window.matchMedia('(max-width: 1023px)')
const isMobile = ref(mobileQuery.matches)
const drawerOpen = ref(false)
const NAV_COLLAPSED_KEY = 'chaos.ui.nav.collapsed'
const navCollapsed = ref(readNavCollapsed())

function readNavCollapsed(): boolean {
  try {
    return window.localStorage.getItem(NAV_COLLAPSED_KEY) === '1'
  } catch {
    return false
  }
}

function onMobileChange(e: MediaQueryListEvent) {
  isMobile.value = e.matches
  if (!e.matches) drawerOpen.value = false
}

function toggleNav() {
  // 窄屏：汉堡按钮唤出全站抽屉；宽屏：折叠 / 展开常驻左导航
  if (isMobile.value) {
    drawerOpen.value = !drawerOpen.value
    return
  }
  navCollapsed.value = !navCollapsed.value
  try {
    window.localStorage.setItem(NAV_COLLAPSED_KEY, navCollapsed.value ? '1' : '0')
  } catch {
    // 隐私模式等无法写入 localStorage 时忽略
  }
}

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

onMounted(() => {
  window.addEventListener('keydown', onGlobalKeydown)
  mobileQuery.addEventListener('change', onMobileChange)
})
onUnmounted(() => {
  window.removeEventListener('keydown', onGlobalKeydown)
  mobileQuery.removeEventListener('change', onMobileChange)
})

const searchText = ref('')
const handleSearchChange = (value: string) => {
  searchText.value = value
}

// 当前路由：页面标题 / 模块局部导航的唯一依据
const activePath = computed(() => route.path)
const currentTitle = computed(() => (route.meta.title as string) || '首页')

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
  <el-config-provider :locale="zhCn">
    <div v-if="isFullscreen" class="board-layout">
      <ErrorState v-if="routeError" title="页面渲染异常" :message="routeError" @retry="retryRoute"/>
      <router-view v-else/>
    </div>
    <div v-else class="app-shell">
      <AppHeader
          :title="currentTitle"
          :nav-collapsed="isMobile || navCollapsed"
          @search-change="handleSearchChange"
          @open-palette="openPalette"
          @toggle-nav="toggleNav"
      />

      <div class="app-body">
        <AppNav v-if="!isMobile && !navCollapsed" :groups="menuGroups"/>

        <div class="app-main">
          <div class="app-scroll">
            <div class="page-container">
              <div class="page-grid">
                <div class="page-content">
                  <ErrorState v-if="routeError" title="页面渲染异常" :message="routeError" @retry="retryRoute"/>
                  <router-view v-else v-slot="{Component}">
                    <component :is="Component" :search-text="searchText"/>
                  </router-view>
                </div>
              </div>
            </div>
          </div>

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
      </div>

      <AppSidebar :groups="menuGroups" :open="drawerOpen" @update:open="drawerOpen = $event"/>

      <CommandPalette
          v-model:visible="paletteVisible"
          :commands="paletteCommands"
          @select="onPaletteSelect"
      />
    </div>
  </el-config-provider>
</template>

<style scoped>
.app-shell {
  display: flex;
  flex-direction: column;
  height: 100vh;
  overflow: hidden;
  background: var(--canvas-default);
}

.app-body {
  flex: 1;
  display: flex;
  min-height: 0;
  min-width: 0;
  overflow: hidden;
}

.app-main {
  position: relative;
  flex: 1;
  display: flex;
  flex-direction: column;
  min-height: 0;
  min-width: 0;
  overflow: hidden;
  background: var(--canvas-default);
}

.app-scroll {
  flex: 1;
  min-height: 0;
  overflow-y: auto;
}

/* GitHub 内容容器：1280px 居中，窄屏收紧左右留白 */
.page-container {
  width: 100%;
  max-width: calc(var(--page-max-width) + var(--page-pad-x) * 2);
  margin: 0 auto;
  padding: var(--space-xl) var(--page-pad-x) var(--space-3xl);
  box-sizing: border-box;
}

/* 页面内容网格：单一内容列（全局导航由 AppNav / 抽屉承载，不再叠一层模块局部导航） */
.page-grid {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  align-items: start;
}

.page-content {
  min-width: 0;
}

.center-panel {
  position: absolute;
  inset: 0;
  z-index: 10;
  display: flex;
  flex-direction: column;
  background: var(--canvas-default);
}

.center-panel-bar {
  flex-shrink: 0;
  display: flex;
  align-items: center;
  justify-content: space-between;
  height: 56px;
  padding: 0 var(--space-lg);
  border-bottom: 1px solid var(--el-border-color-lighter);
  background: var(--canvas-default);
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
  width: var(--header-control-h);
  height: var(--header-control-h);
  background: transparent;
  border: 1px solid transparent;
  color: var(--el-text-color-secondary);
  font-family: inherit;
  font-size: var(--font-sm);
  cursor: pointer;
  border-radius: var(--radius-md);
  transition: background var(--ease-fast), color var(--ease-fast);
}

.center-panel-close:hover {
  color: var(--el-text-color-primary);
  background: var(--menu-item-hover);
}

.center-panel-close:focus-visible {
  outline: 2px solid var(--el-color-primary);
  outline-offset: 2px;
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

@media (max-width: 720px) {
  .page-container {
    padding-top: var(--space-md);
    padding-bottom: var(--space-2xl);
  }
}
</style>