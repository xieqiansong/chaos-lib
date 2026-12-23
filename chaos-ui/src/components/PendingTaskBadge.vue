<script setup lang="ts">
import {computed, watch} from 'vue'
import {useRouter} from 'vue-router'
import {Clock} from '@element-plus/icons-vue'
import {action} from '@/utils/request'
import type {PageResult} from '@/api/types'
import {useQuery} from '@/composables/useQuery'
import {pendingTasksVersion} from '@/utils/pendingTasksStore'

// 页头「待办任务」入口：红色数量角标（同消息未读样式），点击进入待办任务页。
// 数量取 /tasks/pending 分页响应的 total（与待办页同一口径，不含「提前查询」的未到点任务），
// 30s 轮询兜底（页面隐藏时暂停、恢复可见立即补一次）；
// 完成 / 取消 / 延期 / 评分后由全局刷新信号即时同步，无需等下一轮轮询。
const POLL_INTERVAL = 30000
const MAX_DISPLAY = 99

const router = useRouter()

const {data, refresh} = useQuery<PageResult<unknown>>({
  key: 'pending-task-count',
  fetcher: (signal) => action<PageResult<unknown>>(
      'task-plans', 'tasks/pending', undefined, undefined, {signal},
  ),
  refetchInterval: POLL_INTERVAL,
})
const count = computed(() => data.value?.pagination?.total ?? 0)

function openPendingTasks() {
  router.push('/pendingTask')
}

watch(pendingTasksVersion, () => {
  void refresh()
})
</script>

<template>
  <button
      class="icon-btn pending-badge-btn"
      :title="count > 0 ? `待办任务（${count}）` : '待办任务'"
      :aria-label="count > 0 ? `待办任务（${count}）` : '待办任务'"
      @click="openPendingTasks"
  >
    <el-icon :size="16">
      <Clock/>
    </el-icon>
    <span v-if="count > 0" class="pending-badge">{{ count > MAX_DISPLAY ? `${MAX_DISPLAY}+` : count }}</span>
  </button>
</template>

<style scoped>
/* 尺寸/主题色/悬停态由全局 .icon-btn 提供，这里只负责角标定位 */
.pending-badge-btn {
  position: relative;
}

/* 未读式红色角标：仅有待办时出现，位置在图标右上角（不超出容器，避免被外壳 overflow 裁掉） */
.pending-badge {
  position: absolute;
  top: -5px;
  right: -5px;
  min-width: 16px;
  height: 16px;
  padding: 0 4px;
  box-sizing: border-box;
  border-radius: var(--radius-pill);
  background: var(--term-red);
  color: #fff;
  font-family: var(--font-sans);
  font-size: var(--font-xs);
  font-weight: 600;
  line-height: 16px;
  text-align: center;
  pointer-events: none;
}
</style>
