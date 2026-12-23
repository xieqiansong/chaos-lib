# 前端界面设计规范（chaos-ui）

> 令牌唯一来源：`chaos-ui/src/tokens.css`（尺寸/字号/字体/圆角/阴影）与 `chaos-ui/src/style.css`（dark / paper 主题色板与 Element Plus 变量映射）。新增组件只消费变量，不在 `.vue` 中散写颜色与字号。

## 1. 主题

| 主题 | class | 定位 | 背景 | 强调色 |
| --- | --- | --- | --- | --- |
| 暗色（默认） | `html.dark` | 终端暗色 + GitHub Dark | `#0d1117` / `#161b22` | `#58a6ff` |
| 暖纸（护眼） | `html.paper` | 暖纸面 | `#f5f1e8` / `#fffdf8` | `#1d6b8f` |

- 切换：顶栏主题按钮，持久化 `localStorage['chaos-ui:theme']`。
- CRT 扫描线：仅暗色显示，透明度 0.018，`z-index: 200`（低于 Element 弹层）；`prefers-reduced-motion` 或 `body.no-crt` 关闭。

## 2. 语义色令牌

| 令牌 | 用途 |
| --- | --- |
| `--surface-0 / 1 / 2` | 页面底 / 卡片与浮层 / 次级块 |
| `--text-1 / 2 / 3`、`--text-faint` | 主文字 / 正文 / 次要文字 |
| `--accent`、`--accent-dim`、`--accent-muted`、`--accent-soft` | 强调色及其变体、浅底 |
| `--term-*` | 终端外壳与图表配色（area/red/amber 等） |

Element Plus 通过 `--el-*` 变量映射到上述语义层（含 `--el-table-*`）；业务组件不要用 `!important` 覆盖 Element 单元格，需要行状态高亮时覆盖行级 `--el-table-tr-bg-color` / `--el-table-row-hover-bg-color`。

## 3. 字体与字号

- UI 正文：`--font-sans`（Inter / Segoe UI / PingFang SC / Microsoft YaHei）。
- 终端、命令面板、代码、路径/ID：`--font-mono`（JetBrains Mono / Cascadia / Consolas），数字可用 `font-variant-numeric: tabular-nums`。
- 阶梯（对齐 Element Plus）：`--font-xs 12` / `--font-sm 13` / `--font-base 14` / `--font-md 16` / `--font-lg 18` / `--font-xl 20` / `--font-2xl 24`。

## 4. 间距 / 圆角 / 尺寸

- 间距：4 / 6 / 8 / 12 / 16 / 24 / 32 / 48（`--space-xs` … `--space-3xl`）。
- 圆角：`--radius-sm 4` / `md 6` / `lg 8` / `xl 12` / `pill`。
- 布局：侧栏 `--sidebar-w 220`，收起仅剩左上角 52×52 图标（悬停浮层展开，移出收起，状态存 `chaos-ui:sidebar-collapsed`）；顶栏 `--header-h 52`；控件 `--control-h 36`。
- 卡片：统一加 `.data-card`（div 自动内边距 16px；贴边通栏加 `.is-flush`）。

## 5. 通用组件约定

- **页面标题**：不再在内容区重复大标题 + 描述；页面名由顶栏面包屑承担（最后一级为主色 600 字重），页面主操作放回各页工具栏（右侧 primary）。
- **DataTable**：首行左工具栏/右筛选开关与「+ 新建」；次行搜索（>2 项或含 `search-extra` 时可折叠）；默认 `border=false` 仅横向分隔线；CRUD 操作列为「编辑（或查看）+ 更多（查看/删除）」；`CompactEmpty` 紧凑空态。
- **CompactEmpty**：24px 图标 + 一行说明 + 可选操作。
- **ErrorState**：加载失败 / 页面渲染异常兜底，带重试。
- **AppSidebar**：分组来自 `router/index.ts` 的 `MENU_GROUP_ORDER` / `MENU_GROUP_BY_PATH`，路由 `meta.group` 可覆盖。
- **CommandPalette**：Ctrl/⌘+K 打开，页面快速跳转。

## 6. 质量检查

```powershell
cd chaos-ui
pnpm lint && pnpm typecheck && pnpm test && pnpm build && pnpm budget
```

视觉验收：dark + paper × 1600×1000 / 1024×768；侧栏展开、收起单图标、悬停展开三态。

> AI生成
