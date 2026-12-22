// 大屏看板的全屏与屏幕分辨率信息（从 MobileBoard.vue 抽出的 composable）。
import {onMounted, onUnmounted, ref} from 'vue'

interface WebKitDocument extends Document {
    webkitFullscreenElement?: Element | null
    webkitExitFullscreen?: () => Promise<void> | void
}

interface WebKitElement extends HTMLElement {
    webkitRequestFullscreen?: () => Promise<void> | void
}

function getFullscreenElement(): Element | null {
    return document.fullscreenElement ||
        (document as WebKitDocument).webkitFullscreenElement ||
        null
}

export function useMobileBoardScreen() {
    const isFullscreen = ref(false)
    const screenRes = ref<string>('')

    async function toggleFullscreen() {
        try {
            const el = getFullscreenElement()
            if (!el) {
                const target = document.documentElement as WebKitElement
                if (target.requestFullscreen) {
                    await target.requestFullscreen()
                } else if (target.webkitRequestFullscreen) {
                    await target.webkitRequestFullscreen()
                }
            } else {
                const doc = document as WebKitDocument
                if (doc.exitFullscreen) {
                    await doc.exitFullscreen()
                } else if (doc.webkitExitFullscreen) {
                    await doc.webkitExitFullscreen()
                }
            }
        } catch {
            // 部分浏览器（如 iOS Safari 普通元素）不支持，静默忽略
        }
    }

    function onFullscreenChange() {
        isFullscreen.value = !!getFullscreenElement()
    }

    // 全屏时点击屏幕任意处退出全屏（按钮已隐藏）
    async function onScreenClick() {
        if (!isFullscreen.value) return
        try {
            const doc = document as WebKitDocument
            if (doc.exitFullscreen) {
                await doc.exitFullscreen()
            } else if (doc.webkitExitFullscreen) {
                await doc.webkitExitFullscreen()
            }
        } catch {
            // 忽略
        }
    }

    function updateScreenRes() {
        const sw = window.screen.width
        const sh = window.screen.height
        const dpr = window.devicePixelRatio || 1
        screenRes.value = `${sw}×${sh} @ ${dpr.toFixed(2)}x`
    }

    onMounted(() => {
        document.addEventListener('fullscreenchange', onFullscreenChange)
        document.addEventListener('webkitfullscreenchange', onFullscreenChange)
        onFullscreenChange()
        updateScreenRes()
    })

    onUnmounted(() => {
        document.removeEventListener('fullscreenchange', onFullscreenChange)
        document.removeEventListener('webkitfullscreenchange', onFullscreenChange)
    })

    return {isFullscreen, screenRes, toggleFullscreen, onScreenClick}
}