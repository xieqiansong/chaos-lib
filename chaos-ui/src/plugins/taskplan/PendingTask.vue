<script setup lang="ts">
// 待办任务页：只保留模板与 DataList 插槽，状态与动作收敛在 usePendingTask（./usePendingTask.ts）。
import {CircleClose} from '@element-plus/icons-vue'
import DataList from '@/components/DataList.vue'
import RatingDialog from '@/components/RatingDialog.vue'
import {LEARNING_STATE_MAP, PLAN_TYPE_MAP, TASK_DOMAIN_MAP, WORK_STATE_MAP} from '@/constants'
import {usePendingTask} from './usePendingTask'

const {
  lastReviewFilters, domainFilters, filterDomain,
  columns, filterLastReview, dataTableRef, earlyMode, selectedTasks, planTree,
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
    <DataList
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
        <el-form-item label="分域">
          <el-radio-group v-model="filterDomain" size="small">
            <el-radio-button
                v-for="opt in domainFilters"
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

      <!-- 任务条目：主行（状态点 + 任务名称 + 类型标签 + 逾期/待处理），次行（开始时间 / 字数 / 复习信息） -->
      <template #row="{ row }">
        <div class="gh-item-title-line">
          <span class="status-dot" :class="row.IsOverdue ? 'is-danger' : 'is-primary'"></span>
          <span class="gh-item-name">{{ row.PlanName }}</span>
          <el-tag size="small" :type="PLAN_TYPE_MAP[row.PlanType]?.type || 'info'" effect="plain">
            {{ PLAN_TYPE_MAP[row.PlanType]?.text || row.PlanType }}
          </el-tag>
          <el-tag v-if="row.Domain && row.Domain !== 'general'" size="small" :type="TASK_DOMAIN_MAP[row.Domain]?.type || 'info'" effect="plain">
            {{ TASK_DOMAIN_MAP[row.Domain]?.text || row.Domain }}
          </el-tag>
          <el-tag v-if="row.WorkflowState" size="small" type="info" effect="plain">
            {{ row.Domain === 'work' ? (WORK_STATE_MAP[row.WorkflowState] || row.WorkflowState) : (LEARNING_STATE_MAP[row.WorkflowState] || row.WorkflowState) }}
          </el-tag>
          <span class="gh-status">{{ row.IsOverdue ? '已逾期' : '待处理' }}</span>
        </div>
        <div class="gh-item-meta">
          <span>开始 {{ formatTime(row.StartedAt) }}</span>
          <span v-if="row.Mastery !== null && row.Mastery !== undefined">掌握度 {{ row.Mastery }}/5</span>
          <span v-if="row.Meta?.nextAction">下一步 {{ row.Meta.nextAction }}</span>
          <span v-if="row.Meta?.blocker && row.Meta.blocker !== '—'">阻塞 {{ row.Meta.blocker }}</span>
          <span v-if="row.ContentSize > 0">字数 {{ row.ContentSize.toLocaleString() }}</span>
          <template v-if="row.PlanType === 'interval'">
            <span>复习 {{ row.FsrsReps }} 次</span>
            <span v-if="row.FsrsLastReview">上次复习 {{ formatTime(row.FsrsLastReview) }}</span>
            <span v-else>未复习</span>
          </template>
        </div>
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
    </DataList>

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
  font-size: var(--font-sm);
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
/* 逾期条目高亮（DataList 行自带 datalist-row 类）。
   通过浅红底色提示逾期，随 light / dark 主题自适应。 */
.datalist-row.pending-overdue-row {
  background: color-mix(in srgb, var(--fgColor-danger) 10%, var(--bgColor-default));
}

.datalist-row.pending-overdue-row:hover {
  background: color-mix(in srgb, var(--fgColor-danger) 16%, var(--bgColor-default));
}
</style>
