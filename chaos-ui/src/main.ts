import {createApp} from 'vue';
// 全量引入 GitHub Primer CSS：官方令牌（随 data-color-mode 切换）+ 全部组件/基础样式
import '@primer/css/dist/primer.css';
import 'element-plus/theme-chalk/dark/css-vars.css';
// ElMessage / ElMessageBox 为 JS 函数式调用且各处均为显式 import，
// unplugin 按需解析器不会为它们注入样式，必须在入口手动引入
import 'element-plus/es/components/message/style/css';
import 'element-plus/es/components/message-box/style/css';
import './tokens.css';
import './style.css';
import App from './App.vue';
import router from './router';
import {collectIcons, installPlugins} from '@/plugins/registry';
import {ROUTE_ICONS} from '@/utils/icons';
import {initTheme} from './theme';
import {getHostname} from '@/plugins/proxy/api';
import {handleUncaughtError} from './utils/errorHandler';
import {Buffer} from 'buffer';

declare global {
    interface Window {
        /** polyform-tools CSV 解析依赖的浏览器 Buffer polyfill（见下方注入） */
        Buffer?: typeof Buffer;
    }
}

// polyform-tools 的 CSV 解析器依赖 Buffer（浏览器无内置），在此注入浏览器实现
window.Buffer = Buffer;

initTheme();

const app = createApp(App);

// 全局兜底：组件内未捕获异常（async setup / 生命周期 / 监听器）统一提示一次，避免白屏无反馈
app.config.errorHandler = (err, _instance, info) => {
    console.error('[chaos-ui] Vue 组件异常', info, err);
    handleUncaughtError(err, '页面');
};

// 未处理的 Promise rejection（多为 fire-and-forget 的接口调用）统一兜底提示
window.addEventListener('unhandledrejection', (event) => {
    if (handleUncaughtError(event.reason, '请求')) {
        event.preventDefault();
    }
});

// 全局注册路由菜单用到的 Element Plus 图标（显式映射，避免全量导入整包图标）
for (const [name, component] of Object.entries(ROUTE_ICONS)) {
    app.component(name, component);
}

// 自检：插件新增了未登记到 ROUTE_ICONS 的 meta.icon 时给出告警（开发期提示，不阻塞启动）
const missingIcons = collectIcons().filter((name) => !(name in ROUTE_ICONS))
if (missingIcons.length > 0) {
    console.warn('[chaos-ui] 路由图标未在 src/utils/icons.ts 中显式注册：', missingIcons.join(', '))
}

// 触发各插件的 install 钩子（如 echarts 按需注册组件），须在挂载前完成。
installPlugins(app);

app.use(router);
app.mount('#app');

// 用后端返回的主机名覆盖浏览器标签标题（默认占位为 index.html 中的 "Chaos"）
getHostname()
    .then(info => {
        if (info && info.hostname) {
            const title = 'chaos(' + info.username + '@' + info.hostname + ")";
            document.title = title.trim();
        }
    })
    .catch(() => {
        // 获取失败时保留默认标题
    });
