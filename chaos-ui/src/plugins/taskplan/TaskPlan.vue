<script setup lang="ts">
// 任务计划页面：只负责模板绑定与弹窗布局，状态与动作收敛在 useTaskPlan（./useTaskPlan.ts）。
import TaskPlanForm from '@/components/TaskPlanForm.vue'
import CompactEmpty from '@/components/CompactEmpty.vue'
import RatingDialog from '@/components/RatingDialog.vue'
import {
  LEARNING_STATE_MAP,
  PLAN_TYPE_MAP,
  PLAN_TYPE_OPTIONS,
  TASK_DOMAIN_MAP,
  WORK_STATE_MAP,
} from '@/constants'
import {useTaskPlan} from './useTaskPlan'
import type {TaskPlan} from './api'

const props = defineProps<{
  searchText: string
}>()

const {
  error, treeLoading, allPlans, tableRef, loadChildren, isLeaf, getProgress, statusMap,
  showPlanDialog, planDialogMode, planDialogTitle, formData, selectableParents,
  showRatingDialog, ratingValue, ratingTargetPlan, ratingDialogTitle, submittingRating,
  showBatchDialog, batchTargetPlan, batchTypeEnabled, batchTypeValue, batchPriorityEnabled, batchPriorityValue,
  openCreateRoot, openAddChild, openEditDialog, closePlanDialog, openLink, openBatchDialog,
  startPlan, completePlan, archivePlan, deletePlan, suspendPlan, resumePlan, createPlan, updatePlan,
  submitRatingDialog, submitBatchDialog,
} = useTaskPlan({searchText: () => props.searchText})

function workflowLabel(row: TaskPlan): string {
  if (row.Domain === 'work') return WORK_STATE_MAP[row.WorkflowState || ''] || row.WorkflowState || '-'
  if (row.Domain === 'learning') return LEARNING_STATE_MAP[row.WorkflowState || ''] || row.WorkflowState || '-'
  return '-'
}
</script>


<template>
  <div>
    <div class="section-toolbar">
      <div class="section-actions">
        <el-button size="small" type="primary" @click="openCreateRoot">+ 新建任务</el-button>
      </div>
    </div>

    <el-alert
        v-if="error"
        type="error"
        :message="error"
        show-icon
        class="mb-sm"
        @close="error = ''"
    />

    <div v-if="allPlans.length === 0 && !treeLoading" class="empty-wrap">
      <CompactEmpty description="暂无任务计划"/>
    </div>
    <el-table
        v-else
        ref="tableRef"
        :data="allPlans"
        row-key="ID"
        lazy
        :load="loadChildren"
        :tree-props="{ children: 'Children', hasChildren: 'hasChildren' }"
        v-loading="treeLoading"
        class="task-table"
        size="small"
    >
      <el-table-column label="名称" min-width="200">
        <template #default="{ row }">
          <span>{{ row.Name }}</span>
        </template>
      </el-table-column>
      <el-table-column label="分域" width="70">
        <template #default="{ row }">
          <el-tag size="small" :type="TASK_DOMAIN_MAP[row.Domain]?.type || 'info'" effect="plain">
            {{ TASK_DOMAIN_MAP[row.Domain]?.text || '通用' }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column label="ID" width="70">
        <template #default="{ row }">
          <span class="font-mono text-xs text-secondary">{{ row.ID }}</span>
        </template>
      </el-table-column>
      <el-table-column label="类型" width="80">
        <template #default="{ row }">
          <el-tag size="small" :type="PLAN_TYPE_MAP[row.PlanType]?.type || 'info'">
            {{ PLAN_TYPE_MAP[row.PlanType]?.text || row.PlanType }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column label="状态" width="90">
        <template #default="{ row }">
          <el-tag v-if="row.IsSuspended" size="small" type="warning">已挂起</el-tag>
          <el-tag v-else size="small" :type="statusMap[row.Status]?.type || 'info'">
            {{ statusMap[row.Status]?.text || row.Status }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column label="业务状态" width="90">
        <template #default="{ row }">
          <span>{{ workflowLabel(row) }}</span>
        </template>
      </el-table-column>
      <el-table-column label="掌握度" width="70">
        <template #default="{ row }">
          <span v-if="row.Mastery !== null && row.Mastery !== undefined">{{ row.Mastery }}</span>
          <span v-else class="text-secondary">-</span>
        </template>
      </el-table-column>
      <el-table-column label="字数" width="80">
        <template #default="{ row }">
          <span v-if="row.ContentSize > 0">{{ row.ContentSize }}</span>
          <span v-else class="text-secondary">-</span>
        </template>
      </el-table-column>
      <el-table-column label="优先级" width="80">
        <template #default="{ row }">
          <span>{{ row.Priority ?? '-' }}</span>
        </template>
      </el-table-column>
      <el-table-column label="进度" width="140">
        <template #default="{ row }">
          <template v-if="getProgress(row)">
            <span>{{ getProgress(row)!.pct }}({{ getProgress(row)!.completed }}/{{ getProgress(row)!.total }})</span>
          </template>
          <template v-else>
            <span class="text-secondary">-</span>
          </template>
        </template>
      </el-table-column>
      <el-table-column label="操作" width="180" fixed="right">
        <template #default="{ row }">
          <div class="op-actions">
            <el-button size="small" type="primary" text @click="openAddChild(row)">添加</el-button>
            <el-button v-if="row.Status === 'created' && isLeaf(row)" size="small" type="success" text @click="startPlan(row)">开启</el-button>
            <el-button v-if="row.HasLink" size="small" type="primary" text @click="openLink(row.ID)">跳转</el-button>
            <el-dropdown trigger="click" style="margin-left: 4px">
              <el-button size="small" text>更多</el-button>
              <template #dropdown>
                <el-dropdown-menu>
                  <el-dropdown-item v-if="row.Status === 'created' && !isLeaf(row)" @click="startPlan(row)">开启</el-dropdown-item>
                  <el-dropdown-item @click="openEditDialog(row.ID)">修改</el-dropdown-item>
                  <el-dropdown-item @click="openBatchDialog(row)">批量设置</el-dropdown-item>
                  <el-dropdown-item v-if="!row.IsSuspended && row.Status !== 'archived' && row.Status !== 'completed'" @click="suspendPlan(row)">挂起
                  </el-dropdown-item>
                  <el-dropdown-item v-if="row.IsSuspended" @click="resumePlan(row)">恢复</el-dropdown-item>
                  <el-dropdown-item v-if="row.Status === 'started'" @click="completePlan(row)">完成</el-dropdown-item>
                  <el-dropdown-item v-if="row.Status === 'completed'" @click="archivePlan(row)">归档</el-dropdown-item>
                  <el-dropdown-item divided type="danger" @click="deletePlan(row)">删除</el-dropdown-item>
                </el-dropdown-menu>
              </template>
            </el-dropdown>
          </div>
        </template>
      </el-table-column>
    </el-table>

    <el-dialog
        v-model="showPlanDialog"
        :title="planDialogTitle"
        width="500px"
    >
      <TaskPlanForm
          v-model:form-data="formData"
          :show-parent-select="planDialogMode === 'edit'"
          :selectable-parents="selectableParents"
      />
      <template #footer>
        <el-button @click="closePlanDialog">取消</el-button>
        <el-button type="primary" @click="planDialogMode === 'edit' ? updatePlan() : createPlan()">
          {{ planDialogMode === 'edit' ? '保存修改' : '创建' }}
        </el-button>
      </template>
    </el-dialog>
    <RatingDialog
        v-model="showRatingDialog"
        v-model:rating="ratingValue"
        :title="ratingDialogTitle"
        :target-name="ratingTargetPlan?.Name || ''"
        :loading="submittingRating"
        @submit="submitRatingDialog"
    />

    <el-dialog
        v-model="showBatchDialog"
        :title="`批量设置 — ${batchTargetPlan?.Name || ''}`"
        width="460px"
    >
      <div class="batch-content">
        <p class="text-secondary mb-sm">勾选的字段将递归应用到该计划及其所有子任务计划。</p>
        <div class="batch-row">
          <el-checkbox v-model="batchTypeEnabled" label="任务类型"/>
          <el-select
              v-model="batchTypeValue"
              :disabled="!batchTypeEnabled"
              placeholder="请选择类型"
              style="flex: 1"
          >
            <el-option
                v-for="f in PLAN_TYPE_OPTIONS"
                :key="f.value"
                :label="f.label"
                :value="f.value"
            />
          </el-select>
        </div>
        <div class="batch-row">
          <el-checkbox v-model="batchPriorityEnabled" label="优先级"/>
          <el-input-number
              v-model="batchPriorityValue"
              :min="0"
              :max="999"
              :disabled="!batchPriorityEnabled"
              controls-position="right"
              style="flex: 1"
          />
        </div>
      </div>
      <template #footer>
        <el-button @click="showBatchDialog = false; batchTargetPlan = null">取消</el-button>
        <el-button type="primary" @click="submitBatchDialog">确认</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<style scoped>
/* 与通用 DataTable 对齐的 GitHub 列表式表格：无外框、横向分隔线、hover 浅灰 */
.task-table {
  width: 100%;
  border: none;
  border-radius: 0;
  background: transparent;
}

.task-table :deep(.el-table__header th.el-table__cell) {
  padding: 8px 0;
  font-size: var(--font-sm);
  font-weight: 600;
  color: var(--fgColor-muted);
  background: transparent;
  border-bottom: 1px solid var(--borderColor-default);
}

.task-table :deep(.el-table__body td.el-table__cell) {
  padding: 10px 0;
  border-bottom: 1px solid var(--borderColor-muted);
}

.task-table :deep(.el-table__body tr:hover > td.el-table__cell) {
  background: var(--bgColor-neutral-muted);
}

.task-table :deep(.el-table__body tr:last-child td.el-table__cell) {
  border-bottom: none;
}

.batch-content {
  display: flex;
  flex-direction: column;
  gap: 14px;
}

.batch-row {
  display: flex;
  align-items: center;
  gap: 12px;
}

.batch-row :deep(.el-checkbox) {
  width: 84px;
  flex-shrink: 0;
}
</style>
