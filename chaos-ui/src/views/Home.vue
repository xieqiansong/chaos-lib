<script setup lang="ts">
// Home 页：模板绑定；状态与动作收敛在 useHome（./useHome.ts）。
import {Refresh} from '@element-plus/icons-vue'
import BookmarkMenu from '@/components/BookmarkMenu.vue'
import CompactEmpty from '@/components/CompactEmpty.vue'
import PageHeader from '@/components/PageHeader.vue'
import {favicon} from '@/utils/url'
import {useHome} from './useHome'

const props = defineProps<{
  searchText?: string
}>()

const {
  bookmarksLoading, barChildren, openFolderId, frequentLoading, frequentBookmarks, historyLoading,
  displayHistories, toggleFolder, loadFrequent, loadHistory, formatHistoryTime,
  fullHistoryTime, highlight,
} = useHome({searchText: () => props.searchText})
</script>


<template>
  <div class="home">
    <PageHeader title="首页" description="浏览器书签与最近访问"/>
    <!-- 书签栏：直接子节点横向展示（文件夹点击竖向下拉）；不响应顶部搜索 -->
    <div v-loading="bookmarksLoading" class="bm-bar">
      <CompactEmpty v-if="!barChildren.length" description="暂无书签，点击「刷新」同步浏览器书签栏"/>
      <template v-for="node in barChildren" :key="node.id">
        <a
            v-if="node.url"
            class="bm-chip"
            :href="node.url"
            target="_blank"
            rel="noopener"
            :title="node.url"
        >
          <img class="bm-chip-fav" :src="favicon(node.url)" alt="" @error="($event.target as HTMLImageElement).style.visibility = 'hidden'"/>
          <span class="bm-chip-label">{{ node.title || node.url }}</span>
        </a>
        <div
            v-else
            class="bm-chip bm-chip-folder"
            :class="{open: openFolderId === node.id}"
            @click="toggleFolder(node.id)"
        >
          <el-icon class="bm-chip-fav">
            <Folder/>
          </el-icon>
          <span class="bm-chip-label">{{ node.title || '(无标题)' }}</span>
          <span class="bm-chip-caret">▾</span>
          <div v-if="openFolderId === node.id" class="bm-dropdown" @click.stop>
            <BookmarkMenu :nodes="node.children || []"/>
          </div>
        </div>
      </template>
    </div>
    <!-- 下拉打开时，透明遮罩拦截外部点击以关闭 -->
    <div v-if="openFolderId" class="bm-overlay" @click="openFolderId = null"/>

    <!-- 常用书签 + 浏览器历史：左右两列 -->
    <div class="panels-row">
      <!-- 常用书签：按访问频率排序，受顶部搜索影响 -->
      <div class="panel-col data-card is-flush">
        <div class="section-toolbar">
          <span class="text-primary text-base section-title">常用书签</span>
          <span class="section-subtitle">按访问频率 · 前 20 条</span>
          <div class="section-actions">
            <el-button size="small" type="primary" :icon="Refresh" :loading="frequentLoading" @click="loadFrequent()">
              刷新
            </el-button>
          </div>
        </div>

        <div v-loading="frequentLoading" class="hist-list">
          <CompactEmpty v-if="!frequentLoading && !frequentBookmarks.length" description="暂无数据：书签需要有浏览器访问记录（扩展自动备份历史）后才会出现在这里"/>
          <a
              v-for="b in frequentBookmarks"
              :key="b.id"
              class="hist-item"
              :href="b.url"
              target="_blank"
              rel="noopener"
              :title="b.url"
          >
            <img class="hist-favicon" :src="favicon(b.url)" alt="" @error="($event.target as HTMLImageElement).style.visibility = 'hidden'"/>
            <span class="hist-title" v-html="highlight(b.title)"/>
            <span class="hist-count">{{ b.count }} 次</span>
            <span class="hist-time" :title="fullHistoryTime(b.last)">{{ formatHistoryTime(b.last) }}</span>
          </a>
        </div>
      </div>

      <!-- 浏览器历史 -->
      <div class="panel-col data-card is-flush">
        <div class="section-toolbar">
          <span class="text-primary text-base section-title">浏览器历史</span>
          <span class="section-subtitle">最近 20 条</span>
          <div class="section-actions">
            <el-button size="small" type="primary" :icon="Refresh" :loading="historyLoading" @click="loadHistory()">
              刷新
            </el-button>
          </div>
        </div>

        <div v-loading="historyLoading" class="hist-list">
          <CompactEmpty v-if="!historyLoading && !displayHistories.length" description="暂无历史记录，扩展会自动备份浏览器历史"/>
          <a
              v-for="h in displayHistories"
              :key="h.ID"
              class="hist-item"
              :href="h.Url"
              target="_blank"
              rel="noopener"
              :title="h.Url"
          >
            <img class="hist-favicon" :src="favicon(h.Url)" alt="" @error="($event.target as HTMLImageElement).style.visibility = 'hidden'"/>
            <span class="hist-title" v-html="highlight(h.Title || h.Url)"/>
            <span class="hist-time" :title="fullHistoryTime(h.LastVisitTime)">{{ formatHistoryTime(h.LastVisitTime) }}</span>
          </a>
        </div>
      </div>
    </div>
  </div>
</template>

<style scoped>
.home {
  display: flex;
  flex-direction: column;
  gap: var(--space-md);
  max-width: 100%;
}

.mb-sm {
  margin-bottom: var(--space-sm);
}

/* 常用书签 / 浏览器历史：左右两列（窄屏自动堆叠） */
.panels-row {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-sm);
}

.panel-col {
  flex: 1 1 352px;
  min-width: 0;
  display: flex;
  flex-direction: column;
  overflow: hidden;
  /* 背景 / 边框 / 圆角 / 阴影由全局 .data-card 提供 */
}

/* 区块头作为卡片头：去掉外边距，加内边距与底边线 */
.section-toolbar {
  margin-bottom: 0;
  padding: var(--space-sm) var(--space-md);
  border-bottom: 1px solid var(--el-border-color-lighter);
  background: var(--el-fill-color-extra-light);
}

/* 标题前加主色竖条，层级更分明 */
.section-title {
  padding-left: var(--space-05);
  border-left: 3px solid var(--el-color-primary);
  line-height: 1;
}

/* 书签栏：横向换行展示 */
.bm-bar {
  display: flex;
  flex-wrap: wrap;
  align-items: flex-start;
  gap: var(--space-xs);
  min-height: 28px;
}

.bm-chip {
  position: relative;
  display: inline-flex;
  align-items: center;
  gap: var(--space-05);
  padding: var(--space-05) var(--space-md);
  border: 1px solid var(--el-border-color-lighter);
  border-radius: 999px;
  background: var(--el-bg-color);
  text-decoration: none;
  color: var(--el-text-color-regular);
  font-size: var(--el-font-size-small);
  max-width: 192px;
  cursor: pointer;
  transition: border-color 0.15s ease, background 0.15s ease, box-shadow 0.15s ease;
}

.bm-chip:hover {
  border-color: var(--el-color-primary);
  background: var(--el-fill-color-light);
  color: var(--el-text-color-primary);
  box-shadow: var(--el-box-shadow-lighter);
}

/* 文件夹 chip：淡黄底色与网站书签区分 */
.bm-chip-folder {
  background: var(--el-color-warning-light-9);
  border-color: var(--el-color-warning-light-7);
}

.bm-chip-folder:hover {
  border-color: var(--el-color-warning);
  background: var(--el-color-warning-light-8);
}

.bm-chip-fav {
  width: 14px;
  height: 14px;
  flex-shrink: 0;
  border-radius: 2px;
  color: var(--el-color-warning);
}

.bm-chip-label {
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.bm-chip-caret {
  flex-shrink: 0;
  color: var(--el-text-color-secondary);
  font-size: 10px;
  margin-left: 2px;
}

/* 文件夹下拉：竖向下挂在对应文件夹下方 */
.bm-dropdown {
  position: absolute;
  top: calc(100% + 4px);
  left: 0;
  z-index: 20;
  min-width: 224px;
  max-height: 640px;
  overflow-y: auto;
  padding: var(--space-05);
  background: var(--el-bg-color-overlay);
  border: 1px solid var(--el-border-color);
  border-radius: 6px;
  box-shadow: var(--el-box-shadow-light);
}

.bm-overlay {
  position: fixed;
  inset: 0;
  z-index: 10;
}

/* 历史：单行紧凑列表（随视口伸缩、卡片内填充） */
.hist-list {
  display: flex;
  flex-direction: column;
  flex: 1 1 auto;
  min-height: 0;
  max-height: calc(100vh - 240px);
  overflow-y: auto;
  padding: var(--space-05) var(--space-sm) var(--space-sm);
}

/* 自定义滚动条：细且半透明，替代默认粗条 */
.hist-list::-webkit-scrollbar {
  width: 6px;
}
.hist-list::-webkit-scrollbar-thumb {
  border-radius: 3px;
  background: var(--el-border-color-hover);
}
.hist-list::-webkit-scrollbar-thumb:hover {
  background: var(--el-text-color-disabled);
}

.hist-item {
  position: relative;
  display: flex;
  align-items: center;
  gap: var(--space-sm);
  padding: var(--space-sm) var(--space-md) var(--space-sm) calc(var(--space-md) + 2px);
  border-bottom: 1px solid var(--el-border-color-extra-light);
  text-decoration: none;
  color: var(--el-text-color-regular);
  font-size: var(--el-font-size-small);
  transition: background 0.12s ease;
}

.hist-item:last-child {
  border-bottom: none;
}

/* 左侧主色指示条：hover 时出现 */
.hist-item::before {
  content: '';
  position: absolute;
  left: 0;
  top: 0;
  bottom: 0;
  width: 2px;
  background: transparent;
  transition: background 0.12s ease;
}

.hist-item:hover {
  background: var(--el-fill-color-light);
}

.hist-item:hover::before {
  background: var(--el-color-primary);
}

.hist-item:hover .hist-title {
  color: var(--el-color-primary);
}

.hist-favicon {
  width: 16px;
  height: 16px;
  flex-shrink: 0;
  border-radius: 3px;
}

.hist-title {
  flex: 1 1 auto;
  min-width: 0;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.hist-title :deep(mark) {
  background: var(--el-color-warning-light-7);
  color: inherit;
  border-radius: 2px;
  padding: 0 1px;
}

.hist-count {
  flex-shrink: 0;
  padding: 0 6px;
  line-height: 16px;
  border-radius: 8px;
  background: var(--el-color-primary-light-9);
  color: var(--el-color-primary);
  font-size: var(--font-xs);
  font-variant-numeric: tabular-nums;
}

.hist-time {
  flex-shrink: 0;
  color: var(--el-text-color-secondary);
  font-size: var(--font-xs);
  font-variant-numeric: tabular-nums;
  white-space: nowrap;
}
</style>
