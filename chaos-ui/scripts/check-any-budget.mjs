import fs from 'node:fs'
import path from 'node:path'
import {fileURLToPath} from 'node:url'

// 存量 any 预算（按「包含 any 单词的行数」计，与 `rg '\bany\b' chaos-ui/src` 口径一致）。
// 只减不增：每次清理存量 any 后同步下调该数字；P3 清零后最终改为 0。
// 新增代码请使用完整类型或 unknown，不要引入新的 any。
const BUDGET = 176

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..')
const srcDir = path.join(root, 'src')
const WORD = /\bany\b/

function walk(dir) {
    const files = []
    for (const entry of fs.readdirSync(dir, {withFileTypes: true})) {
        const full = path.join(dir, entry.name)
        if (entry.isDirectory()) {
            files.push(...walk(full))
        } else if (/\.(ts|vue)$/.test(entry.name)) {
            files.push(full)
        }
    }
    return files
}

let count = 0
const offenders = []
for (const file of walk(srcDir)) {
    const lines = fs.readFileSync(file, 'utf8').split(/\r?\n/)
    let fileCount = 0
    for (const line of lines) {
        if (WORD.test(line)) fileCount++
    }
    if (fileCount > 0) {
        count += fileCount
        offenders.push([path.relative(root, file), fileCount])
    }
}

if (count > BUDGET) {
    console.error(`[any-budget] FAIL: src 中 any 行数 ${count} 超过预算 ${BUDGET}（只减不增，请消除新增 any 或改用明确类型）`)
    offenders.sort((a, b) => b[1] - a[1]).slice(0, 10).forEach(([file, n]) => {
        console.error(`  ${n}\t${file}`)
    })
    process.exit(1)
}
console.log(`[any-budget] OK: ${count}/${BUDGET}`)
if (count < BUDGET) {
    console.log(`[any-budget] 提示：存量已降至 ${count}，可将 scripts/check-any-budget.mjs 的 BUDGET 下调到 ${count}`)
}