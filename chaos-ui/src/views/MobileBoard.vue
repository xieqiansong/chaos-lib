<script setup lang="ts">
import {computed, onMounted, onUnmounted, ref, watch} from 'vue'
import {addDays, format, subDays} from 'date-fns'
import {zhCN} from 'date-fns/locale'
import {showError, prompt} from '@/utils/message'
import {useRouter} from 'vue-router'
import {action, buildEnvelope, default as request} from '@/utils/request'
import {useQuery} from '@/composables/useQuery'
import {useMobileBoardScreen} from './useMobileBoardScreen'

const router = useRouter()

const now = ref(new Date())
let timer: ReturnType<typeof setInterval> | undefined

// 标准时钟偏移量（标准时间 - 本地时间），默认 0
const timeOffset = ref(0)

function goBack() {
  router.push('/dashboard')
}

// 全屏切换与屏幕分辨率信息（抽到 useMobileBoardScreen）
const {isFullscreen, screenRes, toggleFullscreen, onScreenClick} = useMobileBoardScreen()

// 今日任务摘要（完成 / 待办 / 逾期）：大屏看板空白区域展示，5 分钟刷新一次
interface BoardStatPoint { date: string; count: number }

const today = computed(() => format(now.value, 'yyyy-MM-dd'))
const activeStart = format(subDays(new Date(), 6), 'yyyy-MM-dd')
const activeEnd = format(addDays(new Date(), 39), 'yyyy-MM-dd')
const {data: taskStats} = useQuery<{daily: BoardStatPoint[]; active: BoardStatPoint[]} | null>({
  key: 'board-task-stats',
  fetcher: async (signal) => {
    const [daily, active] = await Promise.all([
      action<BoardStatPoint[]>('task-plans', 'tasks/dailyStats', {}, {days: 7}, {signal}),
      action<BoardStatPoint[]>('task-plans', 'tasks/activeStats', {}, {start: activeStart, end: activeEnd}, {signal}),
    ])
    return {daily: daily ?? [], active: active ?? []}
  },
  refetchInterval: 5 * 60 * 1000,
})

const todayCompleted = computed<number | null>(() => {
  if (!taskStats.value) return null
  return taskStats.value.daily.find(p => p.date === today.value)?.count ?? 0
})
const todayPending = computed<number | null>(() => {
  if (!taskStats.value) return null
  return taskStats.value.active.find(p => p.date === today.value)?.count ?? 0
})
const overdueCount = computed<number | null>(() => {
  if (!taskStats.value) return null
  return taskStats.value.active.filter(p => p.date < today.value).reduce((s, p) => s + p.count, 0)
})

// 标准时间校准：以后端 Date 头算偏移，本地走秒避免抖动。
// 每小时校准一次（useQuery 统一约定：隐藏暂停、恢复可见立即补一次、卸载取消）。
const {data: timeOffsetData} = useQuery<number | null>({
  key: 'board-time-offset',
  fetcher: async (signal) => {
    // 经由统一 axios 实例（带拦截器）请求 v1 接口，仅取响应 Date 头作为标准时钟。
    const resp = await request.post(
        '/v1/task-plans/tasks/activeStats',
        buildEnvelope('task-plans', 'tasks/activeStats', {}, {}),
        {headers: {'cache': 'no-store'}, signal},
    )
    const dateStr = resp.headers['date']
    if (!dateStr) return null
    const serverMs = new Date(dateStr).getTime()
    return isNaN(serverMs) ? null : serverMs - Date.now()
  },
  refetchInterval: 60 * 60 * 1000,
})
watch(timeOffsetData, (offset) => {
  if (typeof offset !== 'number') return
  timeOffset.value = offset
  now.value = new Date(Date.now() + offset)
})

// 默认位置成都市中心，如支持地理定位则优先使用
const LOC_KEY = 'chaos_board_location'
interface SavedPos { lat: number; lon: number; name: string }
interface GeoPos { lat: number; lon: number; name?: string }

const DEFAULT_POS = {lat: 30.5728, lon: 104.0668}
const weatherRegion = ref<string>('')
const weatherTemp = ref<number | null>(null)
const weatherHumidity = ref<number | null>(null)
const weatherDesc = ref<string>('')

let cachedPos: GeoPos | null = null

// 读取浏览器保存的手动位置
function loadSavedPos(): SavedPos | null {
  try {
    const raw = localStorage.getItem(LOC_KEY)
    if (!raw) return null
    const p = JSON.parse(raw)
    if (typeof p.lat === 'number' && typeof p.lon === 'number' && typeof p.name === 'string') {
      return p as SavedPos
    }
  } catch (e) {
    // 解析失败忽略
  }
  return null
}

// 保存手动位置到浏览器（持久化）
function savePos(p: SavedPos) {
  try {
    localStorage.setItem(LOC_KEY, JSON.stringify(p))
  } catch (e) {
    // 忽略
  }
}

// 天气由后端 /api/weather 代理（AK 在后端 .env，前端不持有），规避跨域/ORB 问题
async function getPosition(): Promise<GeoPos> {
  if (cachedPos) return cachedPos
  // 优先使用手动保存的位置
  const saved = loadSavedPos()
  if (saved) {
    const pos: GeoPos = {lat: saved.lat, lon: saved.lon, name: saved.name}
    cachedPos = pos
    return pos
  }
  let pos: GeoPos = {...DEFAULT_POS}
  if (navigator.geolocation) {
    pos = await new Promise<GeoPos>(resolve => {
      navigator.geolocation.getCurrentPosition(
          p => resolve({lat: p.coords.latitude, lon: p.coords.longitude}),
          () => resolve({...DEFAULT_POS}),
          {timeout: 3000},
      )
    })
  }
  cachedPos = pos
  return pos
}

interface WeatherNow {
  temp: number
  rh: number
  text: string
}

interface WeatherLocation {
  name?: string
  city?: string
  province?: string
}

interface WeatherResponse {
  status: number
  result?: {
    now?: WeatherNow
    location?: WeatherLocation
  }
}

// 天气数据：后端代理请求，每 5 分钟刷新一次（失败保留原值，不闪烁）。
const {data: weatherData, refresh: refreshWeather} = useQuery<{pos: GeoPos; data: WeatherResponse} | null>({
  key: 'board-weather',
  fetcher: async (signal) => {
    const pos = await getPosition()
    const data = await action<WeatherResponse>(
        'proxy', 'weather', {}, {lat: pos.lat, lon: pos.lon}, {signal},
    )
    return {pos, data}
  },
  refetchInterval: 5 * 60 * 1000,
})
watch(weatherData, (payload) => {
  if (!payload) return
  const {pos, data} = payload
  if (data.status !== 0 || !data.result || !data.result.now) return
  const wNow = data.result.now
  weatherTemp.value = wNow.temp
  weatherHumidity.value = wNow.rh
  weatherDesc.value = wNow.text
  // 区域名：手动设置（pos.name 存在）时保留；否则用百度返回的区域
  if (pos.name) {
    weatherRegion.value = pos.name
  } else if (data.result.location) {
    const loc = data.result.location
    weatherRegion.value = loc.name || loc.city || loc.province || '本地'
  }
})

function parseCoord(text: string): {lat: number; lon: number} | null {
  const parts = text.split(/[ ,，]+/).filter(Boolean).map(Number)
  if (parts.length !== 2) return null
  const [lat, lon] = parts
  if (!Number.isFinite(lat) || !Number.isFinite(lon)) return null
  if (lat < -90 || lat > 90 || lon < -180 || lon > 180) return null
  return {lat, lon}
}

interface GeoResult {
  latitude: number
  longitude: number
  name?: string
  admin1?: string
}

// 手动设置位置：直接输入「纬度,经度」（如 30.57,104.07），也兼容输入城市名
async function setCity() {
  try {
    const {value} = await prompt(
        '输入经纬度，例如：30.57,104.07\n（也可直接输入城市名，如：北京）',
        {
          title: '设置位置',
          inputValue: cachedPos ? `${cachedPos.lat}, ${cachedPos.lon}` : '',
          confirmButtonText: '确定',
          cancelButtonText: '取消',
        },
    )
    const text = (value || '').trim()
    if (!text) return

    // 先尝试按「纬度,经度」解析
    const coord = parseCoord(text)

    let pos: GeoPos
    if (coord) {
      pos = {...coord, name: '手动设置'}
    } else {
      // 否则当作城市名，用 Open-Meteo 地理编码解析
      const url = `https://geocoding-api.open-meteo.com/v1/search?name=${encodeURIComponent(text)}&language=zh&count=1`
      const data = await (await fetch(url)).json() as {results?: GeoResult[]}
      const r = data.results?.[0]
      if (!r) {
        showError('未找到该城市，请换个名称或输入经纬度')
        return
      }
      const name = (r.admin1 && r.name !== r.admin1) ? `${r.name}·${r.admin1}` : (r.name || text)
      pos = {lat: r.latitude, lon: r.longitude, name}
    }

    cachedPos = pos
    const posName = pos.name ?? ''
    savePos({lat: pos.lat, lon: pos.lon, name: posName})
    weatherRegion.value = posName
    void refreshWeather()
  } catch (e) {
    // 取消或失败，忽略
  }
}

onMounted(() => {
  now.value = new Date(Date.now() + timeOffset.value)
  // 本地每秒走字（基于校准偏移）；请求类轮询（时间校准 / 天气）由 useQuery 管理
  timer = setInterval(() => {
    now.value = new Date(Date.now() + timeOffset.value)
  }, 1000)
})

onUnmounted(() => {
  if (timer) clearInterval(timer)
})
</script>

<template>
  <div class="board-screen" @click="onScreenClick">
    <button v-if="!isFullscreen" class="back-btn" @click="goBack" aria-label="返回">←</button>
    <button v-if="!isFullscreen" class="fs-btn" @click="toggleFullscreen" :title="isFullscreen ? '退出全屏' : '全屏'">
      {{ isFullscreen ? '退出' : '全屏' }}
    </button>



    <div class="clock-time">
      <span class="hm">{{ format(now, 'HH:mm') }}</span><span class="sec">:{{ format(now, 'ss') }}</span>
    </div>
    <div class="clock-date">{{ format(now, 'yyyy-MM-dd EEEE', {locale: zhCN}) }}</div>

    <div class="stat-row">
      <div class="stat-card weather">
        <span class="w-region" @click.stop="setCity" title="点击设置城市">{{ weatherRegion || '定位中…' }}</span>
        <span class="w-set" @click.stop="setCity" title="点击设置城市">✎</span>
        <span class="w-temp">{{ weatherTemp != null ? weatherTemp + '°' : '—' }}</span>
        <span class="w-desc">{{ weatherDesc || '天气' }}</span>
        <span class="w-hum" v-if="weatherHumidity != null">湿度 {{ weatherHumidity }}%</span>
      </div>
      <div class="stat-card today-summary">
        <div class="sum-item">
          <span class="sum-label">今日完成</span>
          <span class="sum-value">{{ todayCompleted ?? '—' }}</span>
        </div>
        <span class="sum-divider"/>
        <div class="sum-item">
          <span class="sum-label">今日待办</span>
          <span class="sum-value">{{ todayPending ?? '—' }}</span>
        </div>
        <span class="sum-divider"/>
        <div class="sum-item is-danger">
          <span class="sum-label">逾期</span>
          <span class="sum-value">{{ overdueCount ?? '—' }}</span>
        </div>
      </div>
    </div>



    <div class="rotate-hint">请将手机横屏以获得最佳体验</div>
    <div class="screen-res">{{ screenRes }}</div>
  </div>
</template>

<style scoped>
.board-screen {
  position: fixed;
  inset: 0;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  background: var(--board-bg);
  color: var(--board-fg);
  width: 100vw;
  height: 100vh;
  overflow: hidden;
  user-select: none;
}

.back-btn {
  position: absolute;
  top: 16px;
  left: 16px;
  width: 48px;
  height: 48px;
  border: none;
  border-radius: 50%;
  background: var(--board-surface);
  color: var(--board-fg);
  font-size: var(--board-back-size);
  line-height: 1;
  cursor: pointer;
  display: flex;
  align-items: center;
  justify-content: center;
  transition: background 0.2s;
}

.back-btn:hover {
  background: var(--board-surface-hover);
}

.fs-btn {
  position: absolute;
  top: 16px;
  right: 16px;
  height: 48px;
  padding: 0 16px;
  border: none;
  border-radius: 24px;
  background: var(--board-surface);
  color: var(--board-fg);
  font-size: var(--board-btn-size);
  line-height: 1;
  cursor: pointer;
  display: flex;
  align-items: center;
  justify-content: center;
  transition: background 0.2s;
}

.fs-btn:hover {
  background: var(--board-surface-hover);
}

.clock-time {
  display: flex;
  align-items: baseline;
  font-family: 'DSEG7-Classic', 'Courier New', monospace;
  font-weight: 700;
  font-variant-numeric: tabular-nums;
  line-height: 1;
  letter-spacing: 0.02em;
  color: var(--board-fg-strong);
  text-shadow: none;
}

.clock-time .hm {
  font-size: min(15.84vw, 31.68vh);
}

.clock-time .sec {
  font-size: min(7.92vw, 15.84vh);
  margin-left: 0.08em;
  opacity: 0.8;
}

.clock-date {
  margin-top: 1.5vh;
  font-size: min(4.5vw, 5.5vh);
  color: var(--board-fg-muted);
}

.stat-row {
  margin-top: 3vh;
  display: flex;
  justify-content: center;
  align-items: stretch;
  gap: 2vw;
  flex-wrap: wrap;
  padding: 0 16px;
}

.stat-card {
  display: flex;
  align-items: baseline;
  gap: 2.5vw;
  flex-wrap: nowrap;
  padding: 2vh 4vw;
  border-radius: 16px;
  white-space: nowrap;
}

.stat-card.weather {
  background: var(--board-weather-bg);
}

.stat-card.today-summary {
  align-items: center;
  gap: 2.2vw;
  background: var(--board-surface);
  color: var(--board-fg);
}

.sum-item {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 0.6vh;
}

.sum-label {
  font-size: min(2.6vw, 3.2vh);
  color: var(--board-fg-mid);
}

.sum-value {
  font-size: min(5.4vw, 9vh);
  font-weight: 700;
  line-height: 1;
  font-variant-numeric: tabular-nums;
}

.sum-item.is-danger .sum-value {
  color: var(--board-danger);
}

.sum-divider {
  width: 1px;
  height: 5vh;
  background: var(--board-surface-hover);
}

.w-region {
  font-size: min(4vw, 5vh);
  color: var(--board-fg-soft);
  cursor: pointer;
  text-decoration: underline dotted var(--board-underline);
  text-underline-offset: 4px;
}

.w-region:hover {
  color: var(--board-fg-bright);
}

.w-set {
  font-size: min(3.4vw, 4vh);
  color: var(--board-fg-faint);
  cursor: pointer;
  margin-left: -1.6vw;
}

.w-set:hover {
  color: var(--board-fg-hover);
}

.w-temp {
  font-size: min(6.75vw, 12vh);
  font-weight: 700;
  font-variant-numeric: tabular-nums;
  line-height: 1;
}

.w-desc {
  font-size: min(4vw, 5vh);
  color: var(--board-fg-hover);
}

.w-hum {
  font-size: min(3.4vw, 4.2vh);
  color: var(--board-fg-mid);
}

.rotate-hint {
  display: none;
}

.screen-res {
  position: absolute;
  bottom: 12px;
  left: 50%;
  transform: translateX(-50%);
  font-size: min(2.8vw, 3.2vh);
  color: var(--board-fg-subtle);
  font-variant-numeric: tabular-nums;
  letter-spacing: 0.05em;
  white-space: nowrap;
}

/* 竖屏时提示用户横屏 */
@media (orientation: portrait) {
  .rotate-hint {
    display: block;
    position: absolute;
    bottom: 24px;
    font-size: 4vw;
    color: var(--board-fg-subtle);
  }
}
</style>
