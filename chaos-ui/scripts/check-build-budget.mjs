// 构建产物性能预算检查（观察期：超标只告警不阻塞，先看数据再收紧）。
// 指标口径：
//  - 首屏 JS/CSS gzip：dist/index.html 中 <script src> / modulepreload / stylesheet 引用（不含 Monaco 静态资源）；
//  - 最大 JS chunk（gzip）：dist/assets 下所有 JS 文件（echarts 为按需图表分块）；
//  - 产物总大小：dist 目录递归合计（含 public 下 Monaco 静态资源）。
import fs from 'node:fs'
import path from 'node:path'
import zlib from 'node:zlib'
import {fileURLToPath} from 'node:url'

// P4 基线实测后设定（后续收紧时同步下调）：
// 首屏 JS gzip 149.5KB / 首屏合计 163.3KB / 最大 chunk 174.7KB / dist 17.34MB
const BUDGETS = {
    firstScreenJsKb: 170,
    firstScreenTotalKb: 190,
    largestChunkKb: 190,
    distTotalMb: 18.5,
}

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..')
const dist = path.join(root, 'dist')
if (!fs.existsSync(dist)) {
    console.error('[build-budget] 未找到 dist，请先执行 pnpm build')
    process.exit(1)
}

function gzipKb(buf) {
    return zlib.gzipSync(buf).length / 1024
}

function walk(dir) {
    const files = []
    for (const entry of fs.readdirSync(dir, {withFileTypes: true})) {
        const full = path.join(dir, entry.name)
        if (entry.isDirectory()) files.push(...walk(full))
        else files.push(full)
    }
    return files
}

const html = fs.readFileSync(path.join(dist, 'index.html'), 'utf8')
const refs = [...html.matchAll(/(?:src|href)="(\/assets\/[^"]+\.(?:js|css))"/g)]
    .map((m) => m[1])
    .filter((p) => !p.includes('/monaco/'))
let firstJs = 0
let firstCss = 0
for (const ref of refs) {
    const buf = fs.readFileSync(path.join(dist, ref))
    if (ref.endsWith('.js')) firstJs += gzipKb(buf)
    else firstCss += gzipKb(buf)
}

const files = walk(dist)
let largestChunk = 0
let largestName = ''
const assetsDir = path.join(dist, 'assets')
for (const file of files) {
    // 仅统计构建 chunk（dist/assets 直属 JS），排除拷贝进 public/assets/monaco 的静态编辑资源
    if (!file.endsWith('.js') || path.dirname(file) !== assetsDir) continue
    const gz = gzipKb(fs.readFileSync(file))
    if (gz > largestChunk) {
        largestChunk = gz
        largestName = path.basename(file)
    }
}
const distTotalMb = files.reduce((sum, f) => sum + fs.statSync(f).size, 0) / (1024 * 1024)

const rows = [
    {name: '首屏 JS gzip', value: firstJs, unit: 'KB', budget: BUDGETS.firstScreenJsKb},
    {name: '首屏合计 gzip（JS+CSS）', value: firstJs + firstCss, unit: 'KB', budget: BUDGETS.firstScreenTotalKb},
    {name: `最大 chunk gzip（${largestName || '-'}）`, value: largestChunk, unit: 'KB', budget: BUDGETS.largestChunkKb},
    {name: 'dist 产物总大小（含 Monaco）', value: distTotalMb, unit: 'MB', budget: BUDGETS.distTotalMb},
]

let warned = false
for (const row of rows) {
    const ok = row.value <= row.budget
    if (!ok) warned = true
    console.log(`[build-budget] ${ok ? 'OK  ' : 'WARN'} ${row.name}: ${row.value.toFixed(1)} ${row.unit} / 预算 ${row.budget} ${row.unit}`)
}
if (warned) {
    console.warn('[build-budget] 存在超标项（当前为观察期，不阻塞 CI；评估后再收紧预算或优化）')
}
// 观察期：仅告警，始终以 0 退出；收紧时改为非 0 即可阻塞 CI。
process.exit(0)