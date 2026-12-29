<script setup lang="ts">
// 任务计划表单（新建 / 添加子任务 / 修改三处复用）。
// 直接绑定父级传入的 formData 响应式对象，字段改动即时回写父级，
// 因此父级的 createPlan / updatePlan 逻辑与校验保持不变。
import {defineModel} from 'vue'
import {
  LEARNING_STATE_OPTIONS,
  PLAN_TYPE_OPTIONS,
  PRIORITY_LEVEL_OPTIONS,
  TASK_DOMAIN_OPTIONS,
  WORK_STATE_OPTIONS,
} from '@/constants'
import type {TaskPlanTree} from '@/plugins/taskplan/api'

// 表单对象通过 v-model:form-data 双向绑定（父级 formData 为响应式对象，字段改动即时回写）
const formData = defineModel<{
  Name: string
  PlanType: string
  Domain: string
  WorkflowState: string
  PriorityLevel: string
  DueAt: string
  Meta: {
    sourceType: string
    nextAction: string
    blocker: string
    workload: string
    archiveRef: string
    dueText: string
    topic: string
    questionRef: string
    answerRef: string
    analysisRef: string
  }
  CronExpr: string
  StartedAt: string
  IntervalDays: number | null
  IntervalHour: number | null
  IntervalMinute: number | null
  Remark: string
  Link: string
  ParentId: number | null
  OrderNum: number | null
  Priority: number | null
}>('formData', {required: true})

defineProps<{
  /** 是否展示「父任务」选择（仅修改模式） */
  showParentSelect?: boolean
  /** 修改模式下父任务树形选项 */
  selectableParents?: TaskPlanTree[]
}>()
</script>

<template>
  <el-form label-position="top">
    <el-form-item v-if="showParentSelect" label="父任务">
      <el-tree-select
        v-model="formData.ParentId"
        :data="selectableParents"
        :props="{ label: 'Name', value: 'ID', children: 'Children' }"
        node-key="ID"
        check-strictly
        clearable
        placeholder="根节点（无父任务）"
        style="width: 100%"
      />
    </el-form-item>
    <el-form-item label="任务名称">
      <el-input v-model="formData.Name" placeholder="请输入任务名称"/>
    </el-form-item>
    <el-form-item label="分域">
      <el-select v-model="formData.Domain">
        <el-option v-for="d in TASK_DOMAIN_OPTIONS" :key="d.value" :label="d.label" :value="d.value"/>
      </el-select>
    </el-form-item>
    <el-form-item label="任务类型">
      <el-select v-model="formData.PlanType">
        <el-option v-for="f in PLAN_TYPE_OPTIONS" :key="f.value" :label="f.label" :value="f.value"/>
      </el-select>
    </el-form-item>
    <el-form-item v-if="formData.PlanType === 'cron'" label="Cron 表达式">
      <el-input v-model="formData.CronExpr" placeholder="如: 0 8 * * * (每天8:00)"/>
    </el-form-item>
    <el-form-item v-if="formData.PlanType === 'todo'" label="开始时间">
      <el-date-picker
        v-model="formData.StartedAt"
        type="datetime"
        format="YYYY-MM-DD HH:mm:ss"
        value-format="YYYY-MM-DD[T]HH:mm:ssZ"
        placeholder="选择开始时间"
        style="width: 100%"
      />
    </el-form-item>
    <el-form-item v-if="formData.PlanType === 'revisit'" label="重读间隔">
      <div class="interval-row">
        <el-input-number v-model="formData.IntervalDays" :min="0" :controls="false" placeholder="天" :step="1"/>
        <span class="interval-unit">天</span>
        <el-input-number v-model="formData.IntervalHour" :min="0" :controls="false" placeholder="时" :step="1"/>
        <span class="interval-unit">时</span>
        <el-input-number v-model="formData.IntervalMinute" :min="0" :controls="false" placeholder="分" :step="1"/>
        <span class="interval-unit">分</span>
      </div>
      <div class="interval-hint">全部留空或为 0 时，默认每 30 天重读一次。完成后按此间隔生成下一次。</div>
    </el-form-item>
    <template v-if="formData.Domain === 'work'">
      <el-form-item label="工作状态">
        <el-select v-model="formData.WorkflowState">
          <el-option v-for="s in WORK_STATE_OPTIONS" :key="s.value" :label="s.label" :value="s.value"/>
        </el-select>
      </el-form-item>
      <el-form-item label="工作优先级">
        <el-select v-model="formData.PriorityLevel">
          <el-option label="不指定（使用数值优先级）" value=""/>
          <el-option v-for="p in PRIORITY_LEVEL_OPTIONS" :key="p.value" :label="p.label" :value="p.value"/>
        </el-select>
      </el-form-item>
      <el-form-item label="期望完成时间">
        <el-date-picker
          v-model="formData.DueAt"
          type="datetime"
          format="YYYY-MM-DD HH:mm"
          value-format="YYYY-MM-DD[T]HH:mm:ssZ"
          placeholder="可选，决定是否逾期"
          style="width: 100%"
        />
      </el-form-item>
      <div class="form-row">
        <el-form-item label="来源类型">
          <el-input v-model="formData.Meta.sourceType" placeholder="正式需求 / 会议待办 / 等待他人"/>
        </el-form-item>
        <el-form-item label="工作量">
          <el-input v-model="formData.Meta.workload" placeholder="如 2h"/>
        </el-form-item>
      </div>
      <el-form-item label="下一步">
        <el-input v-model="formData.Meta.nextAction" placeholder="下一步动作"/>
      </el-form-item>
      <el-form-item label="阻塞点">
        <el-input v-model="formData.Meta.blocker" placeholder="阻塞点，没有可留空"/>
      </el-form-item>
    </template>
    <template v-if="formData.Domain === 'learning'">
      <el-form-item label="学习状态">
        <el-select v-model="formData.WorkflowState">
          <el-option v-for="s in LEARNING_STATE_OPTIONS" :key="s.value" :label="s.label" :value="s.value"/>
        </el-select>
      </el-form-item>
      <el-form-item label="知识点">
        <el-input v-model="formData.Meta.topic" placeholder="如 JVM 垃圾回收"/>
      </el-form-item>
      <el-form-item label="题目 / 回答 / 批改依据引用">
        <el-input v-model="formData.Meta.questionRef" placeholder="题目文件相对路径"/>
        <el-input v-model="formData.Meta.answerRef" placeholder="原始回答相对路径" style="margin-top: 6px"/>
        <el-input v-model="formData.Meta.analysisRef" placeholder="批改结论相对路径（掌握度依据）" style="margin-top: 6px"/>
      </el-form-item>
    </template>
    <div class="form-row">
      <el-form-item v-if="formData.Domain !== 'work'" label="优先级">
        <el-input-number v-model="formData.Priority" :min="0" :controls="false" placeholder="数值越大越优先" style="width: 100%"/>
      </el-form-item>
      <el-form-item label="排序">
        <el-input-number v-model="formData.OrderNum" :min="0" :controls="false" placeholder="控制显示顺序" style="width: 100%"/>
      </el-form-item>
    </div>
    <el-form-item label="关联链接">
      <el-input v-model="formData.Link" placeholder="可选"/>
    </el-form-item>
    <el-form-item label="备注">
      <el-input v-model="formData.Remark" type="textarea" :rows="2" placeholder="可选备注"/>
    </el-form-item>
  </el-form>
</template>

<style scoped>
.form-row {
  display: flex;
  gap: var(--space-md);
}

.form-row .el-form-item {
  flex: 1;
  margin-bottom: 18px;
}

.interval-row {
  display: flex;
  align-items: center;
  gap: 6px;
  width: 100%;
}

.interval-row :deep(.el-input-number) {
  width: 84px;
}

.interval-unit {
  color: var(--el-text-color-secondary);
}

.interval-hint {
  margin-top: 6px;
  font-size: var(--font-xs);
  color: var(--el-text-color-secondary);
  line-height: 1.4;
}
</style>
