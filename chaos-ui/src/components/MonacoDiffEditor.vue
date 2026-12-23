<script setup lang="ts">
import { ref, onMounted, onUnmounted, watch } from 'vue'
import { theme } from '../theme'
import {loadMonaco} from '@/utils/monacoLoader'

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

function defineTerminalTheme() {
  monaco.editor.defineTheme('chaos-terminal', {
    base: 'vs-dark',
    inherit: true,
    rules: [
      { token: '', foreground: 'c9d1d9', background: '0d1117' },
      { token: 'comment', foreground: '8b949e', fontStyle: 'italic' },
      { token: 'keyword', foreground: 'ff7b72', fontStyle: 'bold' },
      { token: 'identifier', foreground: 'f0f6fc' },
      { token: 'string', foreground: 'a5d6ff' },
      { token: 'number', foreground: '79c0ff' },
      { token: 'operator', foreground: 'ff7b72' },
    ],
    colors: {
      'editor.background': '#0d1117',
      'editor.foreground': '#c9d1d9',
      'editorLineNumber.foreground': '#6e7681',
      'editorLineNumber.activeForeground': '#f0f6fc',
      'editor.selectionBackground': '#264f78',
      'editor.lineHighlightBackground': '#161b22',
      'editorCursor.foreground': '#58a6ff',
      'editor.inactiveSelectionBackground': '#264f7855',
      'editorSuggestWidget.background': '#161b22',
      'editorSuggestWidget.border': '#30363d',
      'editorSuggestWidget.foreground': '#c9d1d9',
      'editorSuggestWidget.highlightForeground': '#58a6ff',
      'editorSuggestWidget.selectedBackground': '#21262d',
      'diffEditor.insertedTextBackground': '#23863655',
      'diffEditor.removedTextBackground': '#f8514955',
      'diffEditor.insertedLineBackground': '#122814',
      'diffEditor.removedLineBackground': '#3d1216',
    },
  })
}

function definePaperTheme() {
  monaco.editor.defineTheme('chaos-paper', {
    base: 'vs',
    inherit: true,
    rules: [
      { token: '', foreground: '3d3629', background: 'fffdf8' },
      { token: 'comment', foreground: '6f6656', fontStyle: 'italic' },
      { token: 'keyword', foreground: 'b8402f', fontStyle: 'bold' },
      { token: 'identifier', foreground: '2c261b' },
      { token: 'string', foreground: '2f5d3a' },
      { token: 'number', foreground: '1d6b8f' },
      { token: 'operator', foreground: 'b8402f' },
    ],
    colors: {
      'editor.background': '#fffdf8',
      'editor.foreground': '#3d3629',
      'editorLineNumber.foreground': '#8a8172',
      'editorLineNumber.activeForeground': '#2c261b',
      'editor.selectionBackground': '#93c2d6',
      'editor.lineHighlightBackground': '#f1ece0',
      'editorCursor.foreground': '#1d6b8f',
      'editor.inactiveSelectionBackground': '#93c2d655',
      'editorSuggestWidget.background': '#fffdf8',
      'editorSuggestWidget.border': '#d8cfbd',
      'editorSuggestWidget.foreground': '#3d3629',
      'editorSuggestWidget.highlightForeground': '#1d6b8f',
      'editorSuggestWidget.selectedBackground': '#ece6da',
      'diffEditor.insertedTextBackground': '#3d7a3a22',
      'diffEditor.removedTextBackground': '#b8402f22',
      'diffEditor.insertedLineBackground': '#e3f0dc',
      'diffEditor.removedLineBackground': '#f7e4df',
    },
  })
}

function currentEditorTheme() {
  return theme.value === 'paper' ? 'chaos-paper' : 'chaos-terminal'
}

function createEditor() {
  if (!containerRef.value) return

  defineTerminalTheme()
  definePaperTheme()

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