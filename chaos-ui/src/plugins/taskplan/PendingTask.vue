<script setup lang="ts">
// 待办任务页：只保留模板与 DataTable 插槽，状态与动作收敛在 usePendingTask（./usePendingTask.ts）。
import {CircleClose} from '@element-plus/icons-vue'
import DataTable from '@/components/DataTable.vue'
import RatingDialog from '@/components/RatingDialog.vue'
import {PLAN_TYPE_MAP} from '@/constants'
import {usePendingTask} from './usePendingTask'

const {
  lastReviewFilters, columns, filterLastReview, dataTableRef, earlyMode, selectedTasks, planTree,
  filterPlanId, filterPlanLabel, planPopoverVisible,
  onPlanNodeClick, clearPlanFilter, onSearchReset, isPostponable, fetchPending, onSelectionChange,
  rowClassName, openReview, openPreview, formatTime, openLink, completeTask, cancelTask,
  submitRatingDialog, postponeTask, batchPostpone, submittingRating, showRatingDialog,
  ratingTargetTask, ratingValue, showPostponeDialog, postponeTargetTask, postponeDays,
  postponePresets, postponeDialogTitle, submitPostponeDialog, reload,
} = usePendingTask()

defineExpose({refresh: reload})
</script>


<template>
  <div class="pending-tasks-wrapper">
    <DataTable
        ref="dataTableRef"
        :columns="columns"
        :api="fetchPending"
        :selection="true"
        :selectable="isPostponable"
        :reserve-selection="true"
        :row-class-name="rowClassName"
        row-key="ID"
        title="待办任务"
        @selection-change="onSelectionChange"
        @reset="onSearchReset"
    >
      <!-- 搜索栏（第一行）：提前查询开关 + 任务计划筛选 + 任务名称（DataTable 自动生成输入框与 查询/重置） -->
      <template #search-extra>
        <el-form-item label="提前查询">
          <el-switch v-model="earlyMode"/>
        </el-form-item>
        <el-form-item label="任务计划">
          <el-popover
              v-model:visible="planPopoverVisible"
              placement="bottom-start"
              :width="260"
              trigger="click"
          >
            <template #reference>
              <el-input
                  :model-value="filterPlanLabel"
                  readonly
                  size="small"
                  class="plan-filter"
                  placeholder="按任务计划筛选"
              >
                <template #suffix>
                  <el-icon
                      v-if="filterPlanId"
                      class="plan-filter-clear"
                      title="清除筛选"
                      @click.stop.prevent="clearPlanFilter"
                  >
                    <CircleClose/>
                  </el-icon>
                </template>
              </el-input>
            </template>
            <el-tree
                :data="planTree"
                node-key="value"
                :current-node-key="filterPlanId ?? undefined"
                :expand-on-click-node="false"
                highlight-current
                @node-click="onPlanNodeClick"
            />
          </el-popover>
        </el-form-item>
        <el-form-item label="上次复习">
          <el-radio-group v-model="filterLastReview" size="small">
            <el-radio-button
                v-for="opt in lastReviewFilters"
                :key="opt.value"
                :label="opt.value"
            >{{ opt.label }}</el-radio-button>
          </el-radio-group>
        </el-form-item>
      </template>

      <!-- 工具栏（第二行，靠左）：批量延期 -->
      <template #toolbar>
        <el-button
            type="primary"
            size="small"
            :disabled="selectedTasks.length === 0"
            @click="batchPostpone"
        >批量延期
        </el-button>
        <span v-if="selectedTasks.length" class="selected-count">已选 {{ selectedTasks.length }} 项</span>
      </template>

      <!-- 类型：标签 -->
      <template #PlanType="{ row }">
        <el-tag size="small" :type="PLAN_TYPE_MAP[row.PlanType]?.type || 'info'">
          {{ PLAN_TYPE_MAP[row.PlanType]?.text || row.PlanType }}
        </el-tag>
      </template>

      <!-- 字数 -->
      <template #ContentSize="{ row }">
        <span v-if="row.ContentSize > 0">{{ row.ContentSize.toLocaleString() }}</span>
        <span v-else class="text-secondary">-</span>
      </template>

      <!-- 复习次数 -->
      <template #FsrsReps="{ row }">
        <span v-if="row.PlanType === 'interval'">{{ row.FsrsReps }}</span>
        <span v-else class="text-secondary">-</span>
      </template>

      <!-- 状态 -->
      <template #Status="{ row }">
        <el-tag v-if="row.IsOverdue" size="small" type="danger">已逾期</el-tag>
        <el-tag v-else size="small" type="primary">待处理</el-tag>
      </template>

      <!-- 上次复习时间 -->
      <template #FsrsLastReview="{ row }">
        <span v-if="row.FsrsLastReview" class="fsrs-review-time">{{ formatTime(row.FsrsLastReview) }}</span>
        <span v-else class="text-secondary">-</span>
      </template>

      <!-- 开始时间 -->
      <template #StartedAt="{ row }">
        {{ formatTime(row.StartedAt) }}
      </template>

      <!-- 行内操作 -->
      <template #actions="{ row }">
        <div class="op-actions">
          <el-button v-if="row.RawLink" size="small" type="info" text @click="openPreview(row)">预览</el-button>
          <el-button v-if="row.RawLink && row.FsrsReps > 0" size="small" type="warning" text @click="openReview(row)">复习</el-button>
          <el-button v-if="row.Link" size="small" type="primary" text @click="openLink(row.Link)">跳转</el-button>
          <el-button v-if="row.PlanType === 'cron'" size="small" type="danger" text @click="cancelTask(row)">取消</el-button>
          <el-button v-if="row.PlanType === 'todo' || row.PlanType === 'interval' || row.PlanType === 'revisit'" size="small" text @click="postponeTask(row)">延期</el-button>
          <el-button size="small" type="success" text @click="completeTask(row)">完成</el-button>
        </div>
      </template>
    </DataTable>

    <RatingDialog
        v-model="showRatingDialog"
        v-model:rating="ratingValue"
        title="完成间隔任务"
        :target-name="ratingTargetTask?.PlanName || ''"
        :loading="submittingRating"
        @submit="submitRatingDialog"
    />

    <el-dialog v-model="showPostponeDialog" :title="postponeDialogTitle" width="420px">
      <div class="postpone-content">
        <p class="text-secondary mb-sm">选择延期天数，任务开始时间将向后顺延。</p>
        <div class="postpone-presets">
          <el-button
              v-for="d in postponePresets"
              :key="d"
              :type="postponeDays === d ? 'primary' : 'default'"
              @click="postponeDays = d"
          >
            {{ d }} 天
          </el-button>
          <el-input-number
              v-model="postponeDays"
              :min="1"
              :max="365"
              placeholder="自定义"
              style="width: 120px"
          />
        </div>
      </div>
      <template #footer>
        <el-button @click="showPostponeDialog = false; postponeTargetTask = null">取消</el-button>
        <el-button type="primary" @click="submitPostponeDialog">确认延期</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<style scoped>
.pending-tasks-wrapper {
  height: 100%;
}

.fsrs-review-time {
  font-variant-numeric: tabular-nums;
}

.plan-filter {
  width: 224px;
  margin-left: var(--space-sm);
}

.plan-filter-clear {
  cursor: pointer;
  color: var(--el-text-color-placeholder);
}

.plan-filter-clear:hover {
  color: var(--el-text-color-secondary);
}

.selected-count {
  color: var(--el-text-color-secondary);
  font-size: 13.6px;
  margin-left: var(--space-sm);
}

.pending-empty {
  margin-top: var(--space-2xl);
}

.postpone-content {
  padding: var(--space-sm) 0;
}

.postpone-presets {
  display: flex;
  align-items: center;
  gap: var(--space-sm);
  flex-wrap: wrap;
}
</style>

<style>
/* 逾期行高亮（跨 scoped，因 el-table 行 class 生成在组件根外）。
   背景须落在单元格 td 上：el-table 的 td 自带背景色，只改 tr 会被盖住。 */
/* !important：需压过 el-table 斑马纹的 td 背景
   （.el-table--striped .el-table__body tr.el-table__row--striped td.el-table__cell，
   其特异性高于本规则，否则灰底行红底色会被盖住） */
.el-table .pending-overdue-row > td.el-table__cell {
  background-color: rgba(245, 108, 108, 0.12) !important;
}

/* 悬停时保持逾期底色（el-table 默认 hover 背景优先级更高，需显式覆盖） */
.el-table .pending-overdue-row:hover > td.el-table__cell {
  background-color: rgba(245, 108, 108, 0.2) !important;
}
</style>
