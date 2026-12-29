<script setup lang="ts">
// 任务统计：完成趋势 / 排期负载 / 贡献榜，全部由实例与事件派生。
import {onMounted, ref} from 'vue'
import {format, subDays} from 'date-fns'
import {showError} from '@/utils/message'
import DailyStatsChart from '@/components/DailyStatsChart.vue'
import ActiveStatsChart from '@/components/ActiveStatsChart.vue'
import {taskflowApi, type ContributionStats, type DailyPoint} from './api'

const dailyPoints = ref<DailyPoint[]>([])
const activePoints = ref<DailyPoint[]>([])
const contribution = ref<ContributionStats | null>(null)
const loading = ref(false)

async function load() {
  loading.value = true
  try {
    const end = new Date()
    const start = subDays(end, 13)
    const [daily, active, contrib] = await Promise.all([
      taskflowApi.stats.daily(45),
      taskflowApi.stats.active(format(start, 'yyyy-MM-dd'), format(end, 'yyyy-MM-dd')),
      taskflowApi.stats.contribution({days: 90}),
    ])
    dailyPoints.value = daily ?? []
    activePoints.value = active ?? []
    contribution.value = contrib
  } catch (e) {
    showError(e instanceof Error ? e.message : '加载统计失败')
  } finally {
    loading.value = false
  }
}

onMounted(load)
</script>

<template>
  <div class="tf-stats" v-loading="loading">
    <el-row :gutter="16">
      <el-col :span="12">
        <el-card shadow="never">
          <template #header>近 45 天完成数</template>
          <DailyStatsChart :points="dailyPoints"/>
        </el-card>
      </el-col>
      <el-col :span="12">
        <el-card shadow="never">
          <template #header>近 14 天待办负载</template>
          <ActiveStatsChart :points="activePoints"/>
        </el-card>
      </el-col>
    </el-row>

    <el-card shadow="never" class="mt-md">
      <template #header>近 90 天贡献榜（按任务）</template>
      <el-table v-if="contribution && contribution.items.length" :data="contribution.items" size="small">
        <el-table-column label="任务" prop="name" min-width="240"/>
        <el-table-column label="完成次数" prop="total" width="100" sortable/>
        <el-table-column label="活跃天数" width="100">
          <template #default="{row}">{{ row.days.length }}</template>
        </el-table-column>
        <el-table-column label="最近完成" width="140">
          <template #default="{row}">
            {{ row.days.length ? row.days[row.days.length - 1].date : '-' }}
          </template>
        </el-table-column>
      </el-table>
      <el-empty v-else description="暂无完成记录" :image-size="60"/>
    </el-card>
  </div>
</template>

<style scoped>
.tf-stats {
  display: flex;
  flex-direction: column;
  gap: var(--space-md);
}

.mt-md {
  margin-top: 0;
}
</style>