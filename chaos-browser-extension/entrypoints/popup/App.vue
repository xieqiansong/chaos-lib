<script lang="ts" setup>
import {ref} from 'vue'
import {saveBrowserHistory} from "../background/browser-history-backup";
import {saveBookmarks} from "@/entrypoints/background/bookmark-backup";
import {action} from "@/utils/request";

const syncing = ref(false)
const codeLoading = ref(false)
const codeResult = ref<{ text: string; copied: boolean; time: string } | null>(null)
const codeError = ref('')

async function syncHistory() {
  syncing.value = true
  try {
    await saveBrowserHistory()
  } catch (e) {
    console.error('syncHistory failed', e)
  } finally {
    syncing.value = false
  }
}

async function syncBookmarks() {
  try {
    await saveBookmarks()
  } catch (e) {
    console.error('syncBookmarks failed', e)
  } finally {
    syncing.value = false
  }
}

// ---------- 验证码快捷获取 ----------
interface SharedMessage {
  Topic: string
  Payload: string
  UpdatedAt: string
}

// 时间格式化：同时返回相对时间（"刚刚"/"5分钟前"）+ 简洁绝对时间（"19:06:29"）
function formatTime(iso: string): string {
  const d = new Date(iso)
  if (isNaN(d.getTime())) return iso
  const diff = Date.now() - d.getTime()
  const abs = `${String(d.getHours()).padStart(2, '0')}:${String(d.getMinutes()).padStart(2, '0')}:${String(d.getSeconds()).padStart(2, '0')}`
  let rel: string
  if (diff < 60_000) rel = '刚刚'
  else if (diff < 3600_000) rel = `${Math.floor(diff / 60_000)}分钟前`
  else if (diff < 86400_000) rel = `${Math.floor(diff / 3600_000)}小时前`
  else rel = `${Math.floor(diff / 86400_000)}天前`
  return `${rel} · ${abs}`
}

// 从验证码 payload 里提取 4-8 位数字
function extractCode(payload: string): string | null {
  // 优先匹配 "验证码xxx" / "验证码为xxx" / "验证码：xxx" 等明确语义
  const semantic = payload.match(/验证码(?:[为是:：]|[\s，,])*(\d{4,8})/)
  if (semantic) return semantic[1]
  // 兜底：提取第一个 4-8 位连续数字（避免长串手机号被截，用边界限定）
  const fallback = payload.match(/(?<!\d)(\d{4,8})(?!\d)/)
  return fallback ? fallback[1] : null
}

async function fetchAndCopyCode() {
  codeLoading.value = true
  codeError.value = ''
  codeResult.value = null
  try {
    const msgs = await action<SharedMessage[]>('shareddata', 'listLatest', {Prefix: 'alerts/verification-code'})
    if (!msgs || msgs.length === 0) {
      codeError.value = '还没有收到验证码消息'
      return
    }
    // 按 UpdatedAt 取最新的
    const sorted = msgs.sort((a, b) => new Date(b.UpdatedAt).getTime() - new Date(a.UpdatedAt).getTime())
    const latest = sorted[0]
    const code = extractCode(latest.Payload)
    if (!code) {
      codeError.value = `未从消息中提取到数字验证码：${latest.Payload.slice(0, 50)}...`
      return
    }
    // 复制到剪贴板
    try {
      await navigator.clipboard.writeText(code)
    } catch {
      // Chrome 扩展 popup 内 clipboard API 在某些场景下需要 fallback
      const ta = document.createElement('textarea')
      ta.value = code
      document.body.appendChild(ta)
      ta.select()
      document.execCommand('copy')
      document.body.removeChild(ta)
    }
    codeResult.value = {
      text: code,
      copied: true,
      time: formatTime(latest.UpdatedAt),
    }
  } catch (e: any) {
    codeError.value = String(e?.message || e)
  } finally {
    codeLoading.value = false
  }
}
</script>

<template>
  <div class="popup-container">
    <div class="code-section">
      <el-button type="success" :loading="codeLoading" @click="fetchAndCopyCode">
        获取验证码
      </el-button>
      <div v-if="codeResult" class="code-result">
        <span class="code-value">{{ codeResult.text }}</span>
        <span class="code-copied">已复制</span>
        <span class="code-time">{{ codeResult.time }}</span>
      </div>
      <div v-if="codeError" class="code-error">{{ codeError }}</div>
    </div>
    <div class="divider"></div>
    <el-button type="primary" :loading="syncing" @click="syncHistory">
      同步历史记录
    </el-button>
    <el-button type="primary" :loading="syncing" @click="syncBookmarks">
      同步书签
    </el-button>
  </div>
</template>

<style scoped>
.popup-container {
  width: 220px;
  padding: 16px;
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 12px;
}

.popup-container :deep(.el-button) {
  width: 100%;
  margin-left: 0;
}

.code-section {
  width: 100%;
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 8px;
}

.code-result {
  width: 100%;
  text-align: center;
  padding: 8px;
  background: #f0f9eb;
  border: 1px solid #e1f3d8;
  border-radius: 6px;
  display: flex;
  flex-direction: column;
  gap: 2px;
}

.code-value {
  font-size: 22px;
  font-weight: 700;
  letter-spacing: 4px;
  color: #67c23a;
  font-family: 'Consolas', 'Courier New', monospace;
}

.code-copied {
  font-size: 11px;
  color: #67c23a;
}

.code-time {
  font-size: 10px;
  color: #909399;
}

.code-error {
  font-size: 12px;
  color: #f56c6c;
  text-align: center;
  padding: 4px 8px;
  background: #fef0f0;
  border-radius: 4px;
  word-break: break-all;
}

.divider {
  width: 100%;
  height: 1px;
  background: #ebeef5;
  margin: 4px 0;
}
</style>
