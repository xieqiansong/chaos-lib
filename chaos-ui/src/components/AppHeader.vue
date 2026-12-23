<script setup lang="ts">
// GitHub 2026 登录后风格全局顶栏：
// 汉堡抽屉入口 + 品牌标识 + 当前页面标题 + 搜索组合框（/ 提示 + >_ 命令面板）+ 右侧图标组 + 头像。
// 导航数据来自路由表聚合出的菜单分组（见 router/index.ts → groupMenu），统一收进左侧全局抽屉。
import {ref, watch} from 'vue'
import {useRoute, useRouter} from 'vue-router'
import {FullScreen, Moon, Plus, Sunny} from '@element-plus/icons-vue'
import Search from '@/views/Search.vue'
import PendingTaskBadge from '@/components/PendingTaskBadge.vue'
import AppSidebar from '@/components/AppSidebar.vue'
import {theme, toggleTheme} from '@/theme'
import {useLandscape} from '@/composables/useLandscape'
import type {MenuGroup} from '@/router'

defineProps<{
  groups: MenuGroup[]
  title: string
}>()

const emit = defineEmits<{
  (e: 'search-change', value: string): void
  (e: 'open-palette'): void
}>()

const route = useRoute()
const router = useRouter()
const drawerOpen = ref(false)

// GitHub 顶栏「+」快捷入口：快速跳转到各模块的新建页面
const quickLinks = [
  {label: '新建任务计划', path: '/taskPlan'},
  {label: '新建项目', path: '/projectManage'},
  {label: '新建定时任务', path: '/cronJob'},
  {label: '新建个人物品', path: '/items'},
]

function onQuick(item: {path?: string; label: string}) {
  if (item.path) void router.push(item.path)
}

function openDrawer() {
  drawerOpen.value = true
}

watch(() => route.path, () => {
  drawerOpen.value = false
})

const {locked, supported, toggle: toggleLandscape} = useLandscape()
</script>

<template>
  <header class="app-header" role="banner">
    <div class="header-inner">
      <button
          type="button"
          class="header-menu-btn"
          aria-label="打开导航菜单"
          title="打开导航菜单"
          @click="openDrawer"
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

      <span class="header-title" :title="title">{{ title }}</span>

      <div class="header-search">
        <Search @search-change="emit('search-change', $event)"/>
        <button
            type="button"
            class="palette-trigger"
            title="打开命令面板（Ctrl+K）"
            aria-label="打开命令面板"
            @click="emit('open-palette')"
        >
          <svg viewBox="0 0 16 16" width="16" height="16" aria-hidden="true">
            <path fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round" d="M4.5 4.75 8.25 8l-3.75 3.25M9.25 11.25h3.25"/>
          </svg>
        </button>
      </div>

      <button
          type="button"
          class="header-icon-btn header-search-mobile"
          aria-label="搜索或跳转页面"
          title="搜索或跳转页面（Ctrl+K）"
          @click="emit('open-palette')"
      >
        <svg viewBox="0 0 16 16" width="16" height="16" aria-hidden="true">
          <path fill="currentColor" d="M10.68 11.74a6 6 0 0 1-7.922-8.982 6 6 0 0 1 8.982 7.922l3.04 3.04a.749.749 0 0 1-.326 1.275.749.749 0 0 1-.734-.215ZM11.5 7a4.499 4.499 0 1 0-8.997 0A4.499 4.499 0 0 0 11.5 7Z"/>
        </svg>
      </button>

      <div class="header-actions">
        <el-dropdown trigger="click">
          <button
              type="button"
              class="header-icon-btn"
              aria-label="快捷操作"
              title="快捷操作"
          >
            <el-icon :size="16">
              <Plus/>
            </el-icon>
          </button>
          <template #dropdown>
            <el-dropdown-menu>
              <el-dropdown-item
                  v-for="item in quickLinks"
                  :key="item.label"
                  @click="onQuick(item)"
              >
                {{ item.label }}
              </el-dropdown-item>
            </el-dropdown-menu>
          </template>
        </el-dropdown>

        <PendingTaskBadge/>
        <span class="header-divider" aria-hidden="true"/>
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

    <AppSidebar :groups="groups" :open="drawerOpen" @update:open="drawerOpen = $event"/>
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
  padding: 0 var(--space-lg);
}

/* 汉堡按钮：40px 圆角方框（对齐 GitHub 2026 顶栏左上角） */
.header-menu-btn {
  flex-shrink: 0;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 40px;
  height: 40px;
  padding: 0;
  border: 1px solid var(--header-border);
  border-radius: var(--radius-lg);
  background: transparent;
  color: var(--header-fg);
  cursor: pointer;
  transition: background var(--ease-fast);
}

.header-menu-btn:hover {
  background: var(--header-item-hover);
}

.header-menu-btn:focus-visible {
  outline: 2px solid var(--el-color-primary);
  outline-offset: 2px;
}

.header-brand {
  flex-shrink: 0;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: var(--header-control-h);
  height: var(--header-control-h);
  margin-left: var(--space-05);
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
  width: 32px;
  height: 32px;
}

/* 当前页面标题：GitHub 2026 把页面名放在 Logo 右侧 */
.header-title {
  min-width: 0;
  margin-left: var(--space-xs);
  color: var(--header-fg);
  font-size: var(--font-md);
  font-weight: 600;
  line-height: 1.25;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

/* 搜索组合框：输入框 + 紧邻的 >_ 命令面板按钮 */
.header-search {
  flex: 1 1 240px;
  display: flex;
  align-items: center;
  max-width: 360px;
  min-width: 0;
  margin-left: auto;
}

.header-search :deep(.el-input__wrapper) {
  border-top-right-radius: 0;
  border-bottom-right-radius: 0;
}

.palette-trigger {
  flex-shrink: 0;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 36px;
  height: var(--header-control-h);
  padding: 0;
  border: 1px solid var(--header-border);
  border-left: none;
  border-radius: 0 var(--radius-md) var(--radius-md) 0;
  background: var(--header-search-bg);
  color: var(--header-muted);
  cursor: pointer;
  transition: color var(--ease-fast), background var(--ease-fast);
}

.palette-trigger:hover {
  color: var(--header-fg);
  background: var(--header-item-hover);
}

.palette-trigger:focus-visible {
  outline: 2px solid var(--el-color-primary);
  outline-offset: 2px;
}

/* 右侧操作图标：32px 细描边方框按钮 */
.header-icon-btn,
.header-actions :deep(.icon-btn) {
  flex-shrink: 0;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: var(--header-control-h);
  height: var(--header-control-h);
  padding: 0;
  border: 1px solid var(--header-border);
  border-radius: var(--radius-md);
  background: transparent;
  color: var(--header-fg);
  cursor: pointer;
  transition: background var(--ease-fast), color var(--ease-fast);
}

.header-icon-btn:hover,
.header-actions :deep(.icon-btn:hover) {
  background: var(--header-item-hover);
}

.header-icon-btn:focus-visible,
.header-actions :deep(.icon-btn:focus-visible) {
  outline: 2px solid var(--el-color-primary);
  outline-offset: 2px;
}

.header-search-mobile {
  display: none;
  margin-left: auto;
}

.header-actions {
  flex-shrink: 0;
  display: flex;
  align-items: center;
  gap: var(--space-05);
}

.header-divider {
  width: 1px;
  height: 24px;
  margin: 0 var(--space-05);
  background: var(--header-border);
}

.header-avatar {
  flex-shrink: 0;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 32px;
  height: 32px;
  margin-left: var(--space-05);
  border-radius: 50%;
  background: var(--avatar-bg);
  color: var(--avatar-fg);
  font-size: var(--font-sm);
  font-weight: 600;
  line-height: 1;
  user-select: none;
}

@media (max-width: 640px) {
  .header-inner {
    gap: var(--space-05);
    padding: 0 var(--space-sm);
  }

  .header-title {
    font-size: var(--font-base);
  }

  .header-search {
    display: none;
  }

  .header-search-mobile {
    display: inline-flex;
  }
}
</style>