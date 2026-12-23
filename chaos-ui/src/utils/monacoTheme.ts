// Monaco 自定义主题集中定义：dark（chaos-terminal）/ paper（chaos-paper）。
// 单栏编辑器（MonacoEditor）与对比编辑器（MonacoDiffEditor）共用，避免主题色在多处重复硬编码。
// 颜色与 tokens.css / style.css 中的主题语义色保持一致（GitHub Dark + 暖纸配色）。
export function registerMonacoThemes(): void {
  monaco.editor.defineTheme('chaos-terminal', {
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

  monaco.editor.defineTheme('chaos-paper', {
    base: 'vs',
    inherit: true,
    rules: [
      {token: '', foreground: '3d3629', background: 'fffdf8'},
      {token: 'comment', foreground: '6f6656', fontStyle: 'italic'},
      {token: 'keyword', foreground: 'b8402f', fontStyle: 'bold'},
      {token: 'identifier', foreground: '2c261b'},
      {token: 'string', foreground: '2f5d3a'},
      {token: 'number', foreground: '1d6b8f'},
      {token: 'operator', foreground: 'b8402f'},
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