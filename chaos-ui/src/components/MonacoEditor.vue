<script setup lang="ts">
// 单栏 Monaco 编辑器封装（笔记编辑用）。主题与 worker 引导沿用 MonacoDiffEditor 既定方式。
import {ref, onMounted, onUnmounted, watch} from 'vue'
import {theme} from '../theme'
import {loadMonaco} from '@/utils/monacoLoader'
import {registerMonacoThemes} from '@/utils/monacoTheme'

const MONACO_PATH = '/assets/monaco/min/vs'

self.MonacoEnvironment = {
  getWorkerUrl(_moduleId: string, _label: string) {
    return `${MONACO_PATH}/base/worker/workerMain.js`
  },
}

const props = withDefaults(defineProps<{
  modelValue: string
  language?: string
  readOnly?: boolean
}>(), {
  language: 'markdown',
  readOnly: false,
})

const emit = defineEmits<{
  'update:modelValue': [value: string]
}>()

const containerRef = ref<HTMLDivElement>()
let editor: MonacoCodeEditor | null = null
let model: MonacoModel | null = null
let isSelfUpdate = false

function currentEditorTheme() {
  return theme.value === 'paper' ? 'chaos-paper' : 'chaos-terminal'
}

function createEditor() {
  if (!containerRef.value) return
  registerMonacoThemes()

  const lang = props.language || 'markdown'
  model = monaco.editor.createModel(props.modelValue, lang)
  editor = monaco.editor.create(containerRef.value, {
    model,
    automaticLayout: true,
    readOnly: props.readOnly,
    minimap: {enabled: false},
    scrollBeyondLastLine: false,
    lineNumbers: 'on',
    fontSize: 13,
    theme: currentEditorTheme(),
    wordWrap: 'on',
  })

  editor.onDidChangeModelContent(() => {
    if (isSelfUpdate || !model) return
    emit('update:modelValue', model.getValue())
  })
}

onMounted(async () => {
  try {
    await loadMonaco()
    createEditor()
  } catch (e) {
    console.error('Monaco 加载失败', e)
  }
})

watch(() => props.modelValue, (val) => {
  if (model && val !== model.getValue()) {
    isSelfUpdate = true
    model.setValue(val)
    isSelfUpdate = false
  }
})

watch(() => props.language, (lang) => {
  if (model) monaco.editor.setModelLanguage(model, lang || 'markdown')
})

watch(theme, () => {
  if (editor) editor.updateOptions({theme: currentEditorTheme()})
})

onUnmounted(() => {
  editor?.dispose()
  model?.dispose()
})
</script>

<template>
  <div ref="containerRef" class="monaco-editor-container"></div>
</template>

<style scoped>
.monaco-editor-container {
  width: 100%;
  height: 100%;
}
</style>
