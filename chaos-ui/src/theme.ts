// 主题状态单例：light（GitHub Light，默认）/ dark（GitHub Dark）
import { ref } from 'vue'

export type ThemeName = 'light' | 'dark'

const STORAGE_KEY = 'chaos-ui:theme'

const theme = ref<ThemeName>('light')

function applyTheme(name: ThemeName) {
  theme.value = name
  const root = document.documentElement
  // Primer 官方令牌由 data-color-mode 驱动；Element Plus 暗色变量仍依赖 html.dark
  root.setAttribute('data-color-mode', name)
  root.setAttribute('data-light-theme', 'light')
  root.setAttribute('data-dark-theme', 'dark')
  root.classList.remove('dark', 'light')
  root.classList.add(name)
}

/** 读取已保存的主题；旧版 paper（暖纸）迁移到 light，非法/缺失回退 light */
function loadSavedTheme(): ThemeName {
  try {
    const saved = localStorage.getItem(STORAGE_KEY)
    if (saved === 'dark') return 'dark'
    if (saved === 'paper') return 'light'
  } catch {
    // localStorage 不可用时回退默认主题
  }
  return 'light'
}

/** 启动时调用：读取 localStorage 并应用到 <html> */
export function initTheme() {
  applyTheme(loadSavedTheme())
}

/** 切换主题并持久化 */
export function toggleTheme() {
  const next: ThemeName = theme.value === 'dark' ? 'light' : 'dark'
  applyTheme(next)
  try {
    localStorage.setItem(STORAGE_KEY, next)
  } catch {
    // 忽略持久化失败
  }
  return next
}

export { theme }