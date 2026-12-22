// Monaco AMD 加载器与最小 API 类型声明（仅覆盖前端实际用到的方法，避免宽泛类型）。

interface MonacoDisposable {
    dispose(): void
}

interface MonacoModel extends MonacoDisposable {
    getValue(): string
    setValue(value: string): void
    onDidChangeContent(callback: () => void): MonacoDisposable
}

interface MonacoCodeEditor extends MonacoDisposable {
    onDidChangeModelContent(callback: () => void): MonacoDisposable
    updateOptions(options: Record<string, unknown>): void
}

interface MonacoDiffCodeEditor extends MonacoDisposable {
    setModel(models: { original: MonacoModel; modified: MonacoModel }): void
    updateOptions(options: Record<string, unknown>): void
}

interface MonacoGlobal {
    editor: {
        defineTheme(name: string, theme: Record<string, unknown>): void
        createModel(value: string, language: string): MonacoModel
        create(el: HTMLElement, options: Record<string, unknown>): MonacoCodeEditor
        createDiffEditor(el: HTMLElement, options: Record<string, unknown>): MonacoDiffCodeEditor
        setModelLanguage(model: MonacoModel, language: string): void
    }
}

declare const monaco: MonacoGlobal

interface MonacoEnvironmentConfig {
    getWorkerUrl?: (moduleId: string, label: string) => string
}

interface MonacoAmdRequire {
    (deps: string[], callback: () => void): void
    config(options: {paths?: Record<string, string>}): void
}

interface Window {
    /** Monaco AMD loader 懒加载注入的全局 require（见 utils/monacoLoader.ts） */
    require?: MonacoAmdRequire
    MonacoEnvironment?: MonacoEnvironmentConfig
}