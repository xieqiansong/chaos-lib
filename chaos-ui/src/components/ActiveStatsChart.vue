<script setup lang="ts">
import {ref, watch} from 'vue'
import {format} from 'date-fns'
import VChart from 'vue-echarts'
import '../plugins/echarts/register'
import {theme} from '@/theme'
import {
  type CappedItem,
  capTooltip,
  capValues,
  capYAxis,
  localDateKey,
  MAX_VISUAL,
  themeColors,
  type LabelParam,
} from './chartHelpers'
import type {TaskStatPoint} from '@/plugins/dashboard/api'

// 每日待办任务数的直方图：过期（早于今天）标红，未过期标琥珀。
// 数据由 Dashboard 统一拉取后传入，主题切换时仅重算配色、不重复请求。
const props = withDefaults(defineProps<{
  points?: TaskStatPoint[]
}>(), {
  points: () => [],
})

const chartOption = ref({})

function buildOption() {
  const data = props.points
  const today = localDateKey()
  const capped: CappedItem[] = capValues(data.map(d => d.count))
  const colors = themeColors()

  chartOption.value = {
    animation: false,
    tooltip: {
      trigger: 'axis',
      formatter: capTooltip('待办', capped),
      backgroundColor: colors.tooltipBg,
      borderColor: colors.tooltipBorder,
      textStyle: {color: colors.tooltipText, fontSize: 12},
      axisPointer: {lineStyle: {color: colors.grid}},
    },
    xAxis: {
      type: 'category',
      data: data.map(d => format(new Date(d.date), 'MM.dd')),
      axisLabel: {color: colors.text, rotate: 40, interval: 'auto', hideOverlap: true, fontSize: 12},
      axisLine: {lineStyle: {color: colors.grid}},
      axisTick: {show: false},
    },
    yAxis: Object.assign(
        {
          type: 'value',
          minInterval: 1,
          axisLine: {show: false},
          axisTick: {show: false},
          splitLine: {lineStyle: {color: colors.grid, type: 'dashed'}},
        },
        capYAxis(colors.text),
    ),
    series: [
      {
        name: '待办',
        type: 'bar',
        data: capped.map((c, i) => ({
          value: c.visual,
          itemStyle: {
            color: data[i].date < today ? colors.red : colors.amber,
            borderRadius: [3, 3, 0, 0],
          },
        })),
        barMaxWidth: 14,
        label: {
          show: true,
          position: 'top',
          color: colors.text,
          formatter: (p: LabelParam) => {
            const item = capped[p.dataIndex]
            return item && item.raw > MAX_VISUAL ? `${MAX_VISUAL}+` : ''
          },
        },
      },
    ],
    grid: {left: 4, right: 14, top: 28, bottom: 4, containLabel: true},
  }
}

watch([() => props.points, theme], buildOption, {immediate: true, deep: true})
</script>

<template>
  <v-chart :option="chartOption" class="chart-wrapper"/>
</template>

<style scoped>
.chart-wrapper {
  width: 100%;
  height: 280px;
}
</style>