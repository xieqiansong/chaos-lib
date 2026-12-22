<script setup lang="ts">
// 任务计划页面：只负责模板绑定与弹窗布局，状态与动作收敛在 useTaskPlan（./useTaskPlan.ts）。
import TaskPlanForm from '@/components/TaskPlanForm.vue'
import RatingDialog from '@/components/RatingDialog.vue'
import {PLAN_TYPE_MAP} from '@/constants'
import {useTaskPlan} from './useTaskPlan'

const props = defineProps<{
  searchText: string
}>()

const {
  error, treeLoading, allPlans, tableRef, loadChildren, isLeaf, getProgress, statusMap,
  showPlanDialog, planDialogMode, planDialogTitle, formData, selectableParents,
  showRatingDialog, ratingValue, ratingTargetPlan, ratingDialogTitle, submittingRating,
  showPriorityDialog, priorityTargetPlan, priorityValue,
  openCreateRoot, openAddChild, openEditDialog, closePlanDialog, openLink, openPriorityDialog,
  startPlan, completePlan, archivePlan, deletePlan, suspendPlan, resumePlan, createPlan, updatePlan,
  submitRatingDialog, submitPriorityDialog,
} = useTaskPlan({searchText: () => props.searchText})
</script>


<template>
  <div>
    <div class="section-toolbar flex items-center justify-between">
      <span class="text-primary text-base section-title">任务计划</span>
      <div class="section-actions">
        <el-button size="small" type="primary" @click="openCreateRoot">
          + 新建任务
        </el-button>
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
      <el-empty description="暂无任务计划"/>
    </div>
    <el-table
        v-else
        ref="tableRef"
        :data="allPlans"
        row-key="ID"
        border
        stripe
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
            <el-button v-if="row.HasLink" size="small" text @click="openLink(row.ID)">跳转</el-button>
            <el-dropdown trigger="click" style="margin-left: 4px">
              <el-button size="small" text>更多</el-button>
              <template #dropdown>
                <el-dropdown-menu>
                  <el-dropdown-item v-if="row.Status === 'created' && !isLeaf(row)" @click="startPlan(row)">开启</el-dropdown-item>
                  <el-dropdown-item @click="openEditDialog(row.ID)">修改</el-dropdown-item>
                  <el-dropdown-item @click="openPriorityDialog(row)">设置优先级</el-dropdown-item>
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
        v-model="showPriorityDialog"
        :title="`设置优先级 — ${priorityTargetPlan?.Name || ''}`"
        width="420px"
    >
      <div class="postpone-content">
        <p class="text-secondary mb-sm">将递归应用到该计划及其所有子任务计划。</p>
        <el-input-number
            v-model="priorityValue"
            :min="0"
            :max="999"
            controls-position="right"
            style="width: 100%"
        />
      </div>
      <template #footer>
        <el-button @click="showPriorityDialog = false; priorityTargetPlan = null">取消</el-button>
        <el-button type="primary" @click="submitPriorityDialog">确认</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<style scoped>
.task-table {
  width: 100%;
}
</style>
