// Monaco AMD loader 懒加载：仅在编辑器组件挂载时注入 loader.js 并加载 editor.main，
// 不再由 index.html 首屏无条件加载，避免非编辑器路由承担 Monaco 的体积与请求。
const MONACO_PATH = '/assets/monaco/min/vs'

interface MonacoAmdRequire {
    (deps: string[], callback: () => void): void
    config(options: {paths?: Record<string, string>}): void
}

let loadingPromise: Promise<void> | null = null

function getAmdRequire(): MonacoAmdRequire | undefined {
    if (typeof window === 'undefined') return undefined
    return (window as unknown as {require?: MonacoAmdRequire}).require
}

export function loadMonaco(): Promise<void> {
    if (loadingPromise) return loadingPromise
    loadingPromise = new Promise<void>((resolve, reject) => {
        const start = () => {
            const amdRequire = getAmdRequire()
            if (!amdRequire) {
                reject(new Error('Monaco loader 未注入全局 require'))
                return
            }
            amdRequire.config({paths: {vs: MONACO_PATH}})
            amdRequire(['vs/editor/editor.main'], () => resolve())
        }
        const existing = getAmdRequire()
        if (existing) {
            start()
            return
        }
        const script = document.createElement('script')
        script.src = `${MONACO_PATH}/loader.js`
        script.onload = start
        script.onerror = () => {
            loadingPromise = null
            reject(new Error('Monaco loader 加载失败'))
        }
        document.head.appendChild(script)
    })
    return loadingPromise
}