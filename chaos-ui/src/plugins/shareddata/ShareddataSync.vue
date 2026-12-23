<script setup lang="ts">
// 数据共享中心（GitHub 条目列表）：状态面板（多 Provider 聚合）+ 消息条目列表 + 平铺广播表单。
// 后端接口走 shareddata 4 个业务接口（broadcast / listLatest / status / deleteTopic）。
// 消息列表展示「主题 / 渠道 / 来源」主行 +「内容摘要 / 节点 / 更新时间」次行，详情与复制放行尾动作。
import {ref, computed} from 'vue'
import {format as formatDate, parseISO} from 'date-fns'
import {useCrudAction} from '@/composables/useCrudAction'
import {useQuery} from '@/composables/useQuery'
import {showWarning, showSuccess, showError} from '@/utils/message'
import DataList from '@/components/DataList.vue'
import type {DataTableColumn} from '@/components/dataTable/types'
import {shareddataApi, type ShareddataStatus, type ProviderStatus, type SharedMessageDTO} from './api'

interface DataListRef {
    refresh: () => void
}

// 状态面板每 5s 轮询：页面隐藏时暂停、恢复可见立即补一次、卸载自动取消（useQuery 统一约定）
const {data: status} = useQuery<ShareddataStatus>({
    key: 'shareddata-status',
    fetcher: (signal) => shareddataApi.status(signal),
    refetchInterval: 5000,
})
// 平铺广播表单
const topic = ref('broadcast')
const payload = ref('')
const {running: sending, run} = useCrudAction()
const tableRef = ref<DataListRef | null>(null)

// ---- 状态面板聚合 ----
const providers = computed<[string, ProviderStatus][]>(() => {
    if (!status.value?.providers) return []
    return Object.entries(status.value.providers)
})
const hasOfflineProvider = computed(() =>
    providers.value.some(([, p]) => p.enabled && !p.connected)
)
const hasPlaintextProvider = computed(() =>
    providers.value.some(([, p]) => p.enabled && !p.encrypt)
)
const enabledProviderCount = computed(() =>
    providers.value.filter(([, p]) => p.enabled).length
)

// ---- 列表搜索字段配置（不渲染表头/列，仅提供搜索项）----
const columns: DataTableColumn[] = [
    {field: 'Topic', title: '主题', searchable: true, search: {placeholder: '搜索主题'}},
    {field: 'Provider', title: '渠道', searchable: true, search: {placeholder: '搜索渠道'}},
    {field: 'NodeID', title: '节点', searchable: true, search: {placeholder: '搜索节点'}},
]

// ---- 详情弹窗 ----
const showDetail = ref(false)
const detailPayload = ref('')
const detailTopic = ref('')

function openDetail(row: SharedMessageDTO) {
    detailPayload.value = tryFormatJson(row.Payload)
    detailTopic.value = row.Topic
    showDetail.value = true
}

function tryFormatJson(text: string): string {
    if (!text) return ''
    const t = text.trim()
    if ((t.startsWith('{') && t.endsWith('}')) || (t.startsWith('[') && t.endsWith(']'))) {
        try {
            return JSON.stringify(JSON.parse(t), null, 2)
        } catch {
            /* 非标准 JSON，原样返回 */
        }
    }
    return text
}

async function copyText(text: string, label = '内容') {
    try {
        await navigator.clipboard.writeText(text)
        showSuccess(`${label}已复制`)
    } catch {
        showError('复制失败，请检查浏览器权限')
    }
}

function truncate(text: string, max = 60): string {
    if (!text) return ''
    return text.length > max ? text.slice(0, max) + '…' : text
}

function fmtUpdated(value: string): string {
    if (!value) return ''
    const d = parseISO(value)
    if (isNaN(d.getTime())) return value
    return formatDate(d, 'yyyy-MM-dd HH:mm')
}

// 广播：走 shareddataApi.broadcast → POST /api/v1/shareddata/broadcast
async function doBroadcast() {
    const body = payload.value.trim()
    if (!body) {
        showWarning('请输入内容')
        return
    }
    await run(() => shareddataApi.broadcast(topic.value.trim() || 'broadcast', body), {
        success: '已广播并记录到本地消息表',
        error: '广播失败',
        onDone: () => {
            payload.value = ''
            tableRef.value?.refresh()
        },
    })
}

// 按 Topic 软删：走 shareddataApi.deleteTopic → POST /api/v1/shareddata/deleteTopic
async function removeTopic() {
    const t = topic.value.trim()
    if (!t) {
        showWarning('请输入要删除的主题')
        return
    }
    await run(() => shareddataApi.deleteTopic(t), {
        confirm: `确认删除主题「${t}」下的全部消息？（仅标记删除）`,
        confirmTitle: '删除确认',
        confirmButtonText: '确认删除',
        type: 'warning',
        success: `已删除主题「${t}」的消息`,
        error: '删除失败',
        onDone: () => tableRef.value?.refresh(),
    })
}

// ---------- Provider 状态徽标辅助 ----------
function providerTagType(p: ProviderStatus): 'success' | 'warning' | 'info' | 'danger' {
    if (!p.enabled) return 'info'
    if (!p.connected) return 'danger'
    return p.encrypt ? 'success' : 'warning'
}
function providerTagText(p: ProviderStatus): string {
    if (!p.enabled) return '禁用'
    if (!p.connected) return '离线'
    return p.encrypt ? '在线·加密' : '在线·明文'
}
</script>

<template>
  <div>
    <div class="page-head">
      <div>
        <h1 class="page-title">数据共享</h1>
        <p class="page-subtitle">多 Provider 集群状态、各主题最新消息与广播</p>
      </div>
    </div>

    <div class="metric-strip mb-md">
      <div class="metric-chip">
        <span class="metric-label">服务</span>
        <el-tag :type="status?.enabled ? 'success' : 'info'" size="small">
          {{ status?.enabled ? '已启用' : '未启用' }}
        </el-tag>
      </div>
      <div class="metric-chip">
        <span class="metric-label">节点</span>
        <code>{{ status?.node_id || '-' }}</code>
      </div>
      <div class="metric-chip">
        <span class="metric-label">渠道</span>
        <code>{{ enabledProviderCount }} / {{ providers.length }}</code>
      </div>
      <!-- 每个 Provider 的状态卡 -->
      <template v-for="[name, p] in providers" :key="name">
        <div class="metric-chip">
          <span class="metric-label">{{ name }}</span>
          <el-tag :type="providerTagType(p)" size="small" effect="light">
            {{ providerTagText(p) }}
          </el-tag>
        </div>
      </template>
    </div>

    <!-- 全局告警 -->
    <el-alert
        v-if="!status?.enabled"
        class="mb-sm"
        type="info"
        show-icon
        :closable="false"
        title="数据共享未启用：请在 config.yaml 的对应 provider 下设置 enabled: true 并重启"
    />
    <el-alert
        v-if="status?.enabled && hasOfflineProvider"
        class="mb-sm"
        type="warning"
        show-icon
        :closable="false"
        title="部分渠道离线：广播消息可能仅本地落库，无法送达"
    />
    <el-alert
        v-if="status?.enabled && hasPlaintextProvider"
        class="mb-sm"
        type="warning"
        show-icon
        :closable="false"
        title="部分渠道未加密：encrypt_key 缺失或无效，消息以明文传输"
    />

    <DataList
        ref="tableRef"
        :columns="columns"
        :api="shareddataApi"
        title="消息"
        row-key="ID"
        :enabled-actions="[]"
        :page-size="1000"
        :persist-page-size="false"
        :default-filters-open="false"
    >
      <!-- 平铺广播表单 -->
      <template #toolbar>
        <div class="broadcast-form">
          <el-input
              v-model="topic"
              placeholder="主题（默认 broadcast）"
              size="small"
              clearable
              class="broadcast-channel"
          />
          <el-input
              v-model="payload"
              placeholder="内容，广播到所有已启用的渠道并记录到本地消息表"
              size="small"
              clearable
              class="broadcast-payload"
              @keyup.enter="doBroadcast"
          />
          <el-button type="primary" size="small" :loading="sending" @click="doBroadcast">广播</el-button>
          <el-button type="danger" size="small" plain @click="removeTopic">删除该主题消息</el-button>
        </div>
      </template>

      <template #row="{ row }">
        <div class="gh-item-title-line">
          <span class="gh-item-name">{{ row.Topic }}</span>
          <el-tag size="small" effect="plain" type="info">{{ row.Provider || '-' }}</el-tag>
          <el-tag size="small" effect="plain" :type="row.IsSelf ? 'success' : 'info'">
            {{ row.IsSelf ? '本机' : '对端' }}
          </el-tag>
          <span v-if="row.Count > 1" class="msg-count">×{{ row.Count }}</span>
        </div>
        <div class="gh-item-meta">
          <span v-if="row.Payload" class="gh-item-desc msg-payload" :title="row.Payload">
            {{ truncate(row.Payload, 96) }}
          </span>
          <span v-else class="gh-item-desc">（空内容）</span>
          <span class="font-mono">{{ row.NodeID }}</span>
          <span v-if="row.UpdatedAt" :title="row.UpdatedAt">{{ fmtUpdated(row.UpdatedAt) }}</span>
        </div>
      </template>

      <template #actions="{ row }">
        <el-button size="small" text @click="openDetail(row)">详情</el-button>
        <el-button size="small" text @click="copyText(row.Payload, row.Topic)">复制</el-button>
      </template>
    </DataList>

    <!-- 消息详情弹窗 -->
    <el-dialog
        v-model="showDetail"
        :title="`消息详情 · ${detailTopic}`"
        width="640px"
        destroy-on-close
    >
      <pre class="detail-content">{{ detailPayload }}</pre>
      <template #footer>
        <el-button @click="copyText(detailPayload, '详情')">复制全部</el-button>
        <el-button type="primary" @click="showDetail = false">关闭</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<style scoped>
.metric-strip {
  flex: 1;
  min-width: 0;
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-md);
}
.metric-chip {
  display: flex;
  align-items: center;
  gap: var(--space-05);
  min-width: 0;
  white-space: nowrap;
}
.metric-label {
  color: var(--el-text-color-secondary);
  font-size: var(--el-font-size-small);
  flex-shrink: 0;
}
code {
  background: var(--el-fill-color-light);
  padding: 2px 6px;
  border-radius: 4px;
  font-family: 'Consolas', 'Courier New', monospace;
  font-size: var(--el-font-size-small);
}
.mb-sm { margin-bottom: var(--space-sm); }
.broadcast-form {
  display: flex;
  align-items: center;
  gap: var(--space-sm);
  width: 100%;
}
.broadcast-channel { width: 200px; flex: 0 0 auto; }
.broadcast-payload { flex: 1 1 auto; min-width: 200px; }
.msg-count {
  color: var(--fgColor-muted);
  font-size: var(--font-sm);
}
.msg-payload {
  max-width: 560px;
}
.detail-content {
  background: var(--el-fill-color-light);
  padding: var(--space-md);
  border-radius: var(--el-border-radius-base);
  font-family: 'Consolas', 'Courier New', monospace;
  font-size: var(--el-font-size-small);
  max-height: 50vh;
  overflow: auto;
  white-space: pre-wrap;
  word-break: break-all;
  margin: 0;
}
</style>