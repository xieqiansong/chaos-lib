import {defineConfig} from 'wxt';

// See https://wxt.dev/api/config.html
export default defineConfig({
    modules: ['@wxt-dev/module-vue'],
    // popup 含 Element Plus，单 chunk 约 980 kB；调高默认 500 kB 告警阈值，与 chaos-ui/vite.config.js 口径一致
    vite: () => ({
        build: {
            chunkSizeWarningLimit: 1200
        }
    }),
    manifest: {
        permissions: ['history', 'bookmarks', 'alarms', 'tabs', 'storage'],
        host_permissions: [
            "http://localhost:8080/*",
            "http://localhost:1234/*",
            "http://localhost:30030/*",
        ],
        // 允许网页（chaos-ui）经 chrome.runtime 直接向本扩展发消息，实现「即时命令」直连通道。
        // 开发期用 http://localhost/* 覆盖任意 localhost 端口；生产请改为你的实际域名。
        externally_connectable: {
            matches: ["http://localhost/*"],
        },
    },
});