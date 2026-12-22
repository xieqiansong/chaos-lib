<script setup lang="ts">
import {computed, defineAsyncComponent, onMounted, ref} from 'vue'
import {useRouter} from 'vue-router'
import {resolveErrorMessage} from '@/api/error'
import {getDeepSeekBalance, getContributionStats, type ContributionItem} from './api'

// 图表组件按需异步加载：仪表盘壳层先出，图表/echarts 模块随后加载（路由本身已是懒加载）
const ContributionPanel = defineAsyncComponent(() => import('@/components/ContributionPanel.vue'))
const DailyStatsChart = defineAsyncComponent(() => import('@/components/DailyStatsChart.vue'))
const ActiveStatsChart = defineAsyncComponent(() => import('@/components/ActiveStatsChart.vue'))

const router = useRouter()

const balance = ref<string>('')
const loading = ref(false)
const isBalanceNum = computed(() => !isNaN(Number(balance.value)) && balance.value !== '')

// GitHub 风格贡献图：近一年每日完成任务数（按「每日任务」下的子任务分别统计，可切换）
const contributionLoading = ref(false)
const contributionError = ref('')
const contributionRoot = ref('每日任务')
const contributionItems = ref<ContributionItem[]>([])

async function fetchBalance() {
  loading.value = true
  try {
    const data = await getDeepSeekBalance()
    const total = data.balance_infos?.[0]?.total_balance
    balance.value = total ? String(total) : '未获取到余额'
  } catch (e: unknown) {
    balance.value = `查询失败: ${resolveErrorMessage(e, '未知错误')}`
  } finally {
    loading.value = false
  }
}

async function fetchContribution() {
  contributionLoading.value = true
  contributionError.value = ''
  try {
    const data = await getContributionStats()
    contributionRoot.value = data.rootName || '每日任务'
    contributionItems.value = data.items || []
  } catch (e: unknown) {
    contributionError.value = resolveErrorMessage(e, '获取贡献统计失败')
    console.error('获取贡献统计失败:', e)
  } finally {
    contributionLoading.value = false
  }
}

function goBoard() {
  router.push('/board')
}

onMounted(() => {
  fetchBalance()
  fetchContribution()
})
</script>

<template>
  <div class="dashboard">
    <el-row>
      <el-col :span="24">
        <div class="api-balance">
          <span v-if="loading">查询中...</span>
          <span v-else-if="isBalanceNum">
            DeepSeek API 剩余
            <span class="balance-amount">{{ balance }}</span>
            CNY
          </span>
          <span v-else>{{ balance }}</span>
          <el-button class="clock-jump-btn" type="primary" plain size="small" @click="goBoard">
            全屏时钟
          </el-button>
        </div>
      </el-col>
    </el-row>


    <el-row :gutter="8" class="mb-sm">
      <el-col :span="12">
        <div class="chart-section">
          <DailyStatsChart/>
        </div>
      </el-col>
      <el-col :span="12">
        <div class="chart-section">
          <ActiveStatsChart/>
        </div>
      </el-col>
    </el-row>
    <el-row :gutter="8" class="mb-sm">
      <el-col :span="12">
        <div class="chart-section">
          <div v-if="contributionError" class="contrib-placeholder">{{ contributionError }}</div>
          <div v-else-if="contributionLoading" class="contrib-placeholder">加载中...</div>
          <ContributionPanel v-else :root-name="contributionRoot" :items="contributionItems"/>
        </div>
      </el-col>
    </el-row>
  </div>
</template>

<style scoped>
.dashboard {
  max-width: 100%;
}

.api-balance {
  margin-bottom: var(--space-sm);
  font-size: var(--el-font-size-base);
}

.clock-jump-btn {
  margin-left: var(--space-sm);
}

.balance-amount {
  color: var(--el-color-success);
  font-weight: bold;
}

.chart-section {
  background: var(--el-bg-color);
  border-radius: var(--el-border-radius-base);
  padding: var(--space-sm);
  border: 1px solid var(--el-border-color-lighter);
}

.contrib-placeholder {
  height: 144px;
  display: flex;
  align-items: center;
  justify-content: center;
  color: var(--el-text-color-secondary);
}
</style>
