<script setup lang="ts">
import {computed, defineAsyncComponent, onMounted, ref} from 'vue'
import {useRouter} from 'vue-router'
import {addDays, format, subDays} from 'date-fns'
import {CircleCheck, Clock, Coin, Warning} from '@element-plus/icons-vue'
import {resolveErrorMessage} from '@/api/error'
import CompactEmpty from '@/components/CompactEmpty.vue'
import {
  getActiveStats,
  getContributionStats,
  getDailyStats,
  getDeepSeekBalance,
  type ContributionItem,
  type TaskStatPoint,
} from './api'

// 图表组件按需异步加载：仪表盘壳层先出，图表/echarts 模块随后加载（路由本身已是懒加载）
const ContributionPanel = defineAsyncComponent(() => import('@/components/ContributionPanel.vue'))
const DailyStatsChart = defineAsyncComponent(() => import('@/components/DailyStatsChart.vue'))
const ActiveStatsChart = defineAsyncComponent(() => import('@/components/ActiveStatsChart.vue'))

const router = useRouter()

// ── 统计窗口（与图表口径一致） ─────────────────────────
const DAILY_DAYS = 44 // 即今天往前共 45 天
const todayKey = format(new Date(), 'yyyy-MM-dd')
const activeStart = format(subDays(new Date(), 6), 'yyyy-MM-dd')
const activeEnd = format(addDays(new Date(), 39), 'yyyy-MM-dd')

// ── DeepSeek 余额 ──────────────────────────────────────
const balance = ref<string>('')
const balanceLoading = ref(false)
const isBalanceNum = computed(() => !isNaN(Number(balance.value)) && balance.value !== '')
const balanceValue = computed(() => {
  if (balanceLoading.value) return '—'
  return isBalanceNum.value ? balance.value : '—'
})
const balanceHint = computed(() => {
  if (balanceLoading.value) return '查询中…'
  if (isBalanceNum.value) return 'DeepSeek API 可用余额 · CNY'
  return '查询失败'
})

async function fetchBalance() {
  balanceLoading.value = true
  try {
    const data = await getDeepSeekBalance()
    const total = data.balance_infos?.[0]?.total_balance
    balance.value = total ? String(total) : '未获取到余额'
  } catch (e: unknown) {
    balance.value = `查询失败: ${resolveErrorMessage(e, '未知错误')}`
  } finally {
    balanceLoading.value = false
  }
}

// ── 任务统计（KPI + 两张图表共用一次请求） ──────────────
const dailyPoints = ref<TaskStatPoint[]>([])
const activePoints = ref<TaskStatPoint[]>([])
const dailyLoading = ref(true)
const activeLoading = ref(true)
const dailyFailed = ref(false)
const activeFailed = ref(false)

async function fetchDaily() {
  dailyLoading.value = true
  dailyFailed.value = false
  try {
    const data = await getDailyStats(DAILY_DAYS)
    dailyPoints.value = data ?? []
  } catch (e: unknown) {
    dailyFailed.value = true
    console.error('获取任务统计失败:', e)
  } finally {
    dailyLoading.value = false
  }
}

async function fetchActive() {
  activeLoading.value = true
  activeFailed.value = false
  try {
    const data = await getActiveStats(activeStart, activeEnd)
    activePoints.value = data ?? []
  } catch (e: unknown) {
    activeFailed.value = true
    console.error('获取待办任务统计失败:', e)
  } finally {
    activeLoading.value = false
  }
}

const dailyTotal = computed(() => dailyPoints.value.reduce((sum, p) => sum + p.count, 0))
const todayCompleted = computed<number | null>(() =>
    dailyFailed.value ? null : (dailyPoints.value.find(p => p.date === todayKey)?.count ?? 0)
)
const todayPending = computed<number | null>(() =>
    activeFailed.value ? null : (activePoints.value.find(p => p.date === todayKey)?.count ?? 0)
)
const overdueCount = computed<number | null>(() =>
    activeFailed.value
        ? null
        : activePoints.value.filter(p => p.date < todayKey).reduce((sum, p) => sum + p.count, 0)
)

function displayCount(v: number | null): string {
  return v === null ? '—' : v.toLocaleString('zh-CN')
}

// ── GitHub 风格贡献图：近一年每日完成任务数（按「每日任务」下的子任务分别统计，可切换） ──
const contributionLoading = ref(false)
const contributionError = ref('')
const contributionRoot = ref('每日任务')
const contributionItems = ref<ContributionItem[]>([])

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
  fetchDaily()
  fetchActive()
  fetchContribution()
})
</script>

<template>
  <div class="dashboard">
    <div class="dashboard-actions">
      <el-button type="primary" plain size="small" @click="goBoard">全屏时钟</el-button>
    </div>

    <!-- KPI 卡片 -->
    <div class="kpi-grid">
      <section class="data-card kpi-card">
        <div class="kpi-card__head">
          <span class="kpi-card__label">今日完成</span>
          <span class="kpi-card__icon is-success">
            <el-icon :size="16"><CircleCheck/></el-icon>
          </span>
        </div>
        <div class="kpi-card__value">{{ displayCount(todayCompleted) }}</div>
        <div class="kpi-card__hint">
          {{ dailyFailed ? '统计接口暂不可用' : `近 45 天累计完成 ${dailyTotal} 项` }}
        </div>
      </section>

      <section class="data-card kpi-card">
        <div class="kpi-card__head">
          <span class="kpi-card__label">今日待办</span>
          <span class="kpi-card__icon is-primary">
            <el-icon :size="16"><Clock/></el-icon>
          </span>
        </div>
        <div class="kpi-card__value">{{ displayCount(todayPending) }}</div>
        <div class="kpi-card__hint">
          {{ activeFailed ? '统计接口暂不可用' : '今天到期的待办任务' }}
        </div>
      </section>

      <section class="data-card kpi-card">
        <div class="kpi-card__head">
          <span class="kpi-card__label">逾期任务</span>
          <span class="kpi-card__icon is-danger">
            <el-icon :size="16"><Warning/></el-icon>
          </span>
        </div>
        <div class="kpi-card__value">{{ displayCount(overdueCount) }}</div>
        <div class="kpi-card__hint">
          {{ activeFailed ? '统计接口暂不可用' : '早于今天且仍未完成的待办' }}
        </div>
      </section>

      <section
          class="data-card kpi-card"
          :title="isBalanceNum || balanceLoading ? undefined : balance"
      >
        <div class="kpi-card__head">
          <span class="kpi-card__label">DeepSeek 余额</span>
          <span class="kpi-card__icon is-warning">
            <el-icon :size="16"><Coin/></el-icon>
          </span>
        </div>
        <div class="kpi-card__value">
          {{ balanceValue }}<span v-if="isBalanceNum" class="kpi-card__unit"> CNY</span>
        </div>
        <div class="kpi-card__hint">{{ balanceHint }}</div>
      </section>
    </div>

    <!-- 两张趋势图 -->
    <div class="chart-grid">
      <section class="data-card chart-card">
        <header class="chart-card__head">
          <div>
            <h2 class="chart-card__title">每日完成任务</h2>
            <p class="chart-card__sub">近 45 天 · 累计完成 {{ dailyTotal }} 项</p>
          </div>
        </header>
        <DailyStatsChart v-if="dailyPoints.length" :points="dailyPoints"/>
        <CompactEmpty v-else-if="!dailyLoading" description="暂无完成统计数据"/>
        <div v-else class="chart-placeholder">加载中…</div>
      </section>

      <section class="data-card chart-card">
        <header class="chart-card__head">
          <div>
            <h2 class="chart-card__title">待办负载</h2>
            <p class="chart-card__sub">
              今日待办 {{ displayCount(todayPending) }} 项 · 逾期 {{ displayCount(overdueCount) }} 项
            </p>
          </div>
        </header>
        <ActiveStatsChart v-if="activePoints.length" :points="activePoints"/>
        <CompactEmpty v-else-if="!activeLoading" description="暂无待办统计数据"/>
        <div v-else class="chart-placeholder">加载中…</div>
      </section>
    </div>

    <!-- 年度贡献日历（全宽） -->
    <section class="data-card chart-card">
      <header class="chart-card__head">
        <div>
          <h2 class="chart-card__title">完成贡献</h2>
          <p class="chart-card__sub">近一年每日完成任务数 · 统计范围「{{ contributionRoot }}」</p>
        </div>
      </header>
      <div v-if="contributionError" class="chart-placeholder">{{ contributionError }}</div>
      <div v-else-if="contributionLoading" class="chart-placeholder">加载中…</div>
      <ContributionPanel v-else :root-name="contributionRoot" :items="contributionItems"/>
    </section>
  </div>
</template>

<style scoped>
.dashboard {
  max-width: 1600px;
  margin: 0 auto;
}

.dashboard-actions {
  display: flex;
  justify-content: flex-end;
  margin-bottom: var(--space-sm);
}

.kpi-grid {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: var(--space-md);
  margin-bottom: var(--space-md);
}

.kpi-card {
  display: flex;
  flex-direction: column;
  gap: var(--space-sm);
  min-width: 0;
}

.kpi-card__head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-sm);
}

.kpi-card__label {
  color: var(--el-text-color-secondary);
  font-size: var(--font-sm);
}

.kpi-card__icon {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 30px;
  height: 30px;
  border-radius: var(--radius-md);
  background: var(--el-fill-color-light);
  color: var(--el-text-color-secondary);
  flex-shrink: 0;
}

.kpi-card__icon.is-success {
  color: var(--el-color-success);
  background: color-mix(in srgb, var(--el-color-success) 12%, transparent);
}

.kpi-card__icon.is-primary {
  color: var(--el-color-primary);
  background: color-mix(in srgb, var(--el-color-primary) 12%, transparent);
}

.kpi-card__icon.is-danger {
  color: var(--el-color-danger);
  background: color-mix(in srgb, var(--el-color-danger) 12%, transparent);
}

.kpi-card__icon.is-warning {
  color: var(--el-color-warning);
  background: color-mix(in srgb, var(--el-color-warning) 12%, transparent);
}

.kpi-card__value {
  color: var(--el-text-color-primary);
  font-size: var(--font-2xl);
  font-weight: 600;
  line-height: 1.2;
  font-variant-numeric: tabular-nums;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.kpi-card__unit {
  color: var(--el-text-color-secondary);
  font-size: var(--font-sm);
  font-weight: 400;
}

.kpi-card__hint {
  color: var(--el-text-color-secondary);
  font-size: var(--font-xs);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.chart-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: var(--space-md);
  margin-bottom: var(--space-md);
}

.chart-card {
  display: flex;
  flex-direction: column;
  gap: var(--space-md);
  min-width: 0;
}

.chart-card__head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: var(--space-sm);
}

.chart-card__title {
  margin: 0;
  color: var(--el-text-color-primary);
  font-size: var(--font-md);
  font-weight: 600;
  line-height: var(--leading-tight);
}

.chart-card__sub {
  margin: var(--space-xs) 0 0;
  color: var(--el-text-color-secondary);
  font-size: var(--font-xs);
}

.chart-placeholder {
  min-height: 280px;
  display: flex;
  align-items: center;
  justify-content: center;
  color: var(--el-text-color-secondary);
  font-size: var(--font-sm);
  text-align: center;
  word-break: break-word;
}

@media (max-width: 1100px) {
  .kpi-grid {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }

  .chart-grid {
    grid-template-columns: 1fr;
  }
}

@media (max-width: 560px) {
  .kpi-grid {
    grid-template-columns: 1fr;
  }
}
</style>