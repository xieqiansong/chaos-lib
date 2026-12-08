// 插件聚合入口：自动扫描 src/plugins/*/index.ts，以副作用导入的方式触发各插件的
// registerPlugin（插件的自注册在各自 index.ts 中完成，与后端各包 init() 调
// plugin.Register 对齐）。router/index.ts 会在使用 collectRoutes 之前导入本文件，
// 确保登记先于路由汇总完成。
//
// 新增插件只需在 src/plugins/ 下建目录并放 index.ts（内部调 registerPlugin），
// 无需再手动改本文件。Vite 的 import.meta.glob 在构建时静态展开，零运行时开销。

const modules = import.meta.glob('./*/index.ts', { eager: true })
for (const path in modules) {
    void path // 遍历是为了让 TS 不警告 modules 未使用；副作用 import 已被 eager 触发
}
