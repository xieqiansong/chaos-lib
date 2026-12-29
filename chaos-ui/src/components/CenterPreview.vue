<script setup lang="ts">
import {onMounted, ref} from 'vue'
import {resolveErrorMessage} from '@/api/error'
import {showError} from '@/utils/message'
import {taskflowApi} from '@/plugins/taskflow/api'
import MarkdownPreview from '@/components/MarkdownPreview.vue'

const props = defineProps<{
  taskId: number
  taskName: string
}>()

const loading = ref(false)
const rawLink = ref('')
const content = ref('')

onMounted(async () => {
  loading.value = true
  try {
    const res = await taskflowApi.tasks.getRaw(props.taskId)
    rawLink.value = res?.rawLink ?? ''
    content.value = res?.content ?? ''
  } catch (e: unknown) {
    showError(resolveErrorMessage(e, '获取原文失败'))
  } finally {
    loading.value = false
  }
})
</script>

<template>
  <div class="center-preview" v-loading="loading">
    <MarkdownPreview :raw-link="rawLink" :content="content" centered />
  </div>
</template>

<style scoped>
.center-preview {
  height: 100%;
  overflow: auto;
}
</style>