// 环境变量页面纯函数工具：子项拆分、关键字过滤与排序（Path 优先、值/名排序）。
export function splitEnvItems(value: string): string[] {
    return value ? value.split(';') : []
}

export function filterEnvEntries(
    section: Record<string, string> | undefined,
    query: string,
): [string, string][] {
    if (!section) return []
    const q = query.trim().toLowerCase()
    return Object.entries(section)
        .filter(([k, v]) => !q || k.toLowerCase().includes(q) || v.toLowerCase().includes(q))
        .sort(([a, av], [b, bv]) => {
            const aPath = a === 'Path'
            const bPath = b === 'Path'
            if (aPath !== bPath) return aPath ? -1 : 1
            const vCmp = av.localeCompare(bv)
            if (vCmp !== 0) return vCmp
            return a.localeCompare(b)
        })
}