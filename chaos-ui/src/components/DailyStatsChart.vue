<script setup lang="ts">
import {ref, watch} from 'vue'
import {format} from 'date-fns'
import VChart from 'vue-echarts'
import '../plugins/echarts/register'
import {theme} from '@/theme'
import {
  MAX_VISUAL,
  capTooltip,
  capValues,
  capYAxis,
  themeColors,
  type CappedItem,
  type LabelParam,
} from './chartHelpers'
import type {TaskStatPoint} from '@/plugins/dashboard/api'

// 近 45 天每日完成任务数的折线图（带面积渐变）。
// 数据由 Dashboard 统一拉取后传入，主题切换时仅重算配色、不重复请求。
const props = withDefaults(defineProps<{
  points?: TaskStatPoint[]
}>(), {
  points: () => [],
})

const chartOption = ref({})

function buildOption() {
  const data = props.points
  const capped: CappedItem[] = capValues(data.map(d => d.count))
  const colors = themeColors()

  chartOption.value = {
    animation: false,
    tooltip: {
      trigger: 'axis',
      formatter: capTooltip('完成', capped),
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
        name: '完成数',
        type: 'line',
        data: capped.map(c => c.visual),
        smooth: true,
        showSymbol: false,
        symbolSize: 5,
        label: {
          show: true,
          position: 'top',
          color: colors.text,
          formatter: (p: LabelParam) => {
            const item = capped[p.dataIndex]
            return item && item.raw > MAX_VISUAL ? `${MAX_VISUAL}+` : ''
          },
        },
        areaStyle: {
          color: {
            type: 'linear',
            x: 0, y: 0, x2: 0, y2: 1,
            colorStops: [
              {offset: 0, color: colors.areaTop},
              {offset: 1, color: colors.areaBottom},
            ],
          },
        },
        lineStyle: {color: colors.accent, width: 2},
        itemStyle: {color: colors.accent},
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