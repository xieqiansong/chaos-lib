<script setup lang="ts">
// GitHub 2026 风格常驻左导航（宽屏显示，对应 Dashboard 左侧 Home / Feed / Top repositories 列）：
// 按路由表聚合出的分组平铺展示，组间小标题区分；激活项为浅灰圆角底 + 左缘 4px 蓝色竖条。
// 窄屏或收起态由 App.vue 改用 AppSidebar 抽屉承载同一份 groups。
import {useRoute} from 'vue-router'
import type {MenuGroup} from '@/router'

defineProps<{
  groups: MenuGroup[]
}>()

const route = useRoute()

function isActive(path: string): boolean {
  if (path === '/') return route.path === '/'
  return route.path === path || route.path.startsWith(`${path}/`)
}
</script>

<template>
  <aside class="app-nav" aria-label="主导航">
    <nav class="app-nav-list">
      <section v-for="group in groups" :key="group.title" class="nav-group">
        <div class="nav-group-title">{{ group.title }}</div>
        <router-link
            v-for="item in group.items"
            :key="item.path"
            :to="item.path"
            class="nav-item"
            :class="{active: isActive(item.path)}"
            :aria-current="isActive(item.path) ? 'page' : undefined"
            :title="item.title"
        >
          <el-icon v-if="item.icon" class="nav-icon">
            <component :is="item.icon"/>
          </el-icon>
          <span class="nav-label">{{ item.title }}</span>
        </router-link>
      </section>
    </nav>
  </aside>
</template>

<style scoped>
.app-nav {
  flex-shrink: 0;
  width: var(--nav-w);
  min-height: 0;
  overflow-y: auto;
  background: var(--canvas-default);
  border-right: 1px solid var(--header-border);
  scrollbar-width: thin;
  scrollbar-color: var(--el-border-color) transparent;
}

.app-nav-list {
  display: flex;
  flex-direction: column;
  gap: var(--space-md);
  padding: var(--space-lg) var(--space-md) var(--space-2xl);
}

.nav-group {
  display: flex;
  flex-direction: column;
  gap: 2px;
}

.nav-group-title {
  padding: 0 var(--space-sm) var(--space-05);
  color: var(--fgColor-muted);
  font-size: var(--font-xs);
  font-weight: 600;
  line-height: 1.4;
}

.nav-item {
  display: flex;
  align-items: center;
  gap: var(--space-sm);
  height: 36px;
  padding: 0 var(--space-sm);
  border-radius: var(--radius-md);
  color: var(--fgColor-default);
  font-size: var(--font-base);
  font-weight: 500;
  text-decoration: none;
  transition: background var(--ease-fast), color var(--ease-fast);
}

.nav-item:hover {
  background: var(--menu-item-hover);
}

/* 选中态：浅灰圆角底 + 左边缘蓝色竖条（对齐 GitHub Dashboard 左侧当前项） */
.nav-item.active {
  background: var(--bgColor-neutral-muted);
  box-shadow: inset 4px 0 0 var(--fgColor-accent);
  font-weight: 600;
}

.nav-item:focus-visible {
  outline: 2px solid var(--el-color-primary);
  outline-offset: -2px;
}

.nav-icon {
  flex-shrink: 0;
  font-size: var(--font-md);
  color: var(--fgColor-muted);
}

.nav-item.active .nav-icon {
  color: var(--fgColor-accent);
}

.nav-label {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
</style>