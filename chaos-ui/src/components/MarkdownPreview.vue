<script setup lang="ts">
// 统一 Markdown 预览：替代 CenterPreview 与 ReviewDialog 中重复的
// new MarkdownIt / isMarkdown / renderedHtml / .markdown-body 样式定义。
import {computed} from 'vue'
import MarkdownIt from 'markdown-it'
import DOMPurify from 'dompurify'

const props = withDefaults(defineProps<{
  /** 原文链接；以 .md / .markdown 结尾时按 Markdown 渲染，否则按纯文本展示 */
  rawLink?: string
  content: string
  /** 显式格式：优先级高于 rawLink 后缀推断（笔记等无 .md 后缀的接口用它） */
  format?: 'markdown' | 'text'
  /** 纯文本模式是否水平居中（CenterPreview 用，ReviewDialog 用左对齐） */
  centered?: boolean
  /** 复习场景下未「显示答案」前的模糊态 */
  blurred?: boolean
}>(), {
  rawLink: '',
  centered: false,
  blurred: false,
})

const md = new MarkdownIt({html: true, linkify: true, breaks: true})

const isMarkdown = computed(() => {
  if (props.format) {
    return props.format === 'markdown'
  }
  const url = props.rawLink.split(/[?#]/)[0].toLowerCase()
  return url.endsWith('.md') || url.endsWith('.markdown')
})

const renderedHtml = computed(() =>
  isMarkdown.value ? DOMPurify.sanitize(md.render(props.content || '')) : '',
)
</script>

<template>
  <div class="markdown-preview">
    <div
      v-if="isMarkdown"
      class="markdown-body"
      :class="{blurred}"
      v-html="renderedHtml"
    />
    <pre
      v-else
      class="preview-content"
      :class="{blurred, centered}"
    >{{ content || '（空内容）' }}</pre>
  </div>
</template>

<style scoped>
.markdown-preview {
  height: 100%;
  overflow: auto;
}

.preview-content {
  margin: 0;
  white-space: pre-wrap;
  word-break: break-word;
  font-family: var(--el-font-family);
  font-size: var(--el-font-size-base);
  line-height: 1.7;
  color: var(--el-text-color-primary);
  text-align: left;
}

.preview-content.centered {
  text-align: center;
}

/* 版式、标题层级、代码块、引用、表格全部交给 @primer/css 的 .markdown-body 官方样式 */
.markdown-body {
  max-width: 880px;
  margin: 0 auto;
  padding: 0 var(--space-md);
  text-align: left;
  word-break: break-word;
}

/* 模糊态（复习未显示答案前） */
.markdown-body.blurred,
.preview-content.blurred {
  filter: blur(8px);
  user-select: none;
}
</style>
