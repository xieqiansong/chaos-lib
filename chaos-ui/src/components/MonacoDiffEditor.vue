<script setup lang="ts">
import { ref, onMounted, onUnmounted, watch } from 'vue'
import { theme } from '../theme'
import {loadMonaco} from '@/utils/monacoLoader'
import {registerMonacoThemes} from '@/utils/monacoTheme'

const MONACO_PATH = '/assets/monaco/min/vs'

self.MonacoEnvironment = {
  getWorkerUrl(_moduleId: string, _label: string) {
    return `${MONACO_PATH}/base/worker/workerMain.js`
  }
}

const props = withDefaults(defineProps<{
  original: string
  modelValue: string
  language?: string
}>(), {
  language: 'plaintext'
})

const emit = defineEmits<{
  'update:modelValue': [value: string]
}>()

const containerRef = ref<HTMLDivElement>()
let diffEditor: MonacoDiffCodeEditor | null = null
let originalModel: MonacoModel | null = null
let modifiedModel: MonacoModel | null = null
let isSelfUpdate = false

function currentEditorTheme() {
  return theme.value === 'paper' ? 'chaos-paper' : 'chaos-terminal'
}

function createEditor() {
  if (!containerRef.value) return

  registerMonacoThemes()

  const lang = props.language || 'plaintext'

  originalModel = monaco.editor.createModel(props.original, lang)
  modifiedModel = monaco.editor.createModel(props.modelValue, lang)

  diffEditor = monaco.editor.createDiffEditor(containerRef.value, {
    automaticLayout: true,
    readOnly: false,
    originalEditable: false,
    minimap: { enabled: false },
    scrollBeyondLastLine: false,
    lineNumbers: 'on',
    renderSideBySide: true,
    fontSize: 13,
    theme: currentEditorTheme(),
    wordWrap: 'on',
  })

  diffEditor.setModel({
    original: originalModel,
    modified: modifiedModel,
  })

  modifiedModel.onDidChangeContent(() => {
    if (isSelfUpdate || !modifiedModel) return
    const val = modifiedModel.getValue()
    emit('update:modelValue', val)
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

watch(() => props.original, (val) => {
  if (originalModel && val !== originalModel.getValue()) {
    originalModel.setValue(val)
  }
})

watch(() => props.modelValue, (val) => {
  if (modifiedModel && val !== modifiedModel.getValue()) {
    isSelfUpdate = true
    modifiedModel.setValue(val)
    isSelfUpdate = false
  }
})

watch(() => props.language, (lang) => {
  const l = lang || 'plaintext'
  if (originalModel) monaco.editor.setModelLanguage(originalModel, l)
  if (modifiedModel) monaco.editor.setModelLanguage(modifiedModel, l)
})

watch(theme, () => {
  if (diffEditor) {
    diffEditor.updateOptions({theme: currentEditorTheme()})
  }
})

onUnmounted(() => {
  diffEditor?.dispose()
  originalModel?.dispose()
  modifiedModel?.dispose()
})
</script>

<template>
  <div ref="containerRef" class="monaco-diff-container"></div>
</template>

<style scoped>
.monaco-diff-container {
  width: 100%;
  height: 100%;
}
</style>