// Monaco 自定义主题集中定义：dark（chaos-dark，GitHub Dark）/ light（chaos-light，GitHub Light）。
// 单栏编辑器（MonacoEditor）与对比编辑器（MonacoDiffEditor）共用，避免主题色在多处重复硬编码。
// 颜色与 style.css 中的 GitHub Primer 主题语义色保持一致。
export function registerMonacoThemes(): void {
  monaco.editor.defineTheme('chaos-dark', {
    base: 'vs-dark',
    inherit: true,
    rules: [
      {token: '', foreground: 'c9d1d9', background: '0d1117'},
      {token: 'comment', foreground: '8b949e', fontStyle: 'italic'},
      {token: 'keyword', foreground: 'ff7b72', fontStyle: 'bold'},
      {token: 'identifier', foreground: 'f0f6fc'},
      {token: 'string', foreground: 'a5d6ff'},
      {token: 'number', foreground: '79c0ff'},
      {token: 'operator', foreground: 'ff7b72'},
    ],
    colors: {
      'editor.background': '#0d1117',
      'editor.foreground': '#c9d1d9',
      'editorLineNumber.foreground': '#6e7681',
      'editorLineNumber.activeForeground': '#f0f6fc',
      'editor.selectionBackground': '#264f78',
      'editor.lineHighlightBackground': '#161b22',
      'editorCursor.foreground': '#4493f8',
      'editor.inactiveSelectionBackground': '#264f7855',
      'editorSuggestWidget.background': '#161b22',
      'editorSuggestWidget.border': '#30363d',
      'editorSuggestWidget.foreground': '#c9d1d9',
      'editorSuggestWidget.highlightForeground': '#4493f8',
      'editorSuggestWidget.selectedBackground': '#21262d',
      'diffEditor.insertedTextBackground': '#23863655',
      'diffEditor.removedTextBackground': '#f8514955',
      'diffEditor.insertedLineBackground': '#122814',
      'diffEditor.removedLineBackground': '#3d1216',
    },
  })

  monaco.editor.defineTheme('chaos-light', {
    base: 'vs',
    inherit: true,
    rules: [
      {token: '', foreground: '1f2328', background: 'ffffff'},
      {token: 'comment', foreground: '6e7781', fontStyle: 'italic'},
      {token: 'keyword', foreground: 'cf222e', fontStyle: 'bold'},
      {token: 'identifier', foreground: '1f2328'},
      {token: 'string', foreground: '0a3069'},
      {token: 'number', foreground: '0550ae'},
      {token: 'operator', foreground: 'cf222e'},
    ],
    colors: {
      'editor.background': '#ffffff',
      'editor.foreground': '#1f2328',
      'editorLineNumber.foreground': '#6e7781',
      'editorLineNumber.activeForeground': '#1f2328',
      'editor.selectionBackground': '#b6e3ff',
      'editor.lineHighlightBackground': '#f6f8fa',
      'editorCursor.foreground': '#0969da',
      'editor.inactiveSelectionBackground': '#b6e3ff88',
      'editorSuggestWidget.background': '#ffffff',
      'editorSuggestWidget.border': '#d0d7de',
      'editorSuggestWidget.foreground': '#1f2328',
      'editorSuggestWidget.highlightForeground': '#0969da',
      'editorSuggestWidget.selectedBackground': '#f6f8fa',
      'diffEditor.insertedTextBackground': '#1a7f3722',
      'diffEditor.removedTextBackground': '#cf222e22',
      'diffEditor.insertedLineBackground': '#dafbe1',
      'diffEditor.removedLineBackground': '#ffebe9',
    },
  })
}