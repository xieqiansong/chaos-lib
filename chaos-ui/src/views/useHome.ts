// Home 页状态与动作：书签栏、常用书签、浏览器历史、顶部搜索防抖（200ms）与卸载清理。
// 页面只保留模板绑定；纯函数在 homeHelpers.ts，接口契约在 plugins/proxy/api.ts。
import {computed, onBeforeUnmount, onMounted, ref, watch} from 'vue'
import {showError} from '@/utils/message'
import {resolveErrorMessage} from '@/api/error'
import {
    getBookmarkTree,
    getBrowserHistories,
    getFrequentBookmarks,
    searchBrowserHistories,
    type BookmarkTreeNode,
    type BrowserHistoryItem,
    type FrequentBookmarkItem,
} from '@/plugins/proxy/api'
import {findBookmarksBar, formatHistoryTime, fullHistoryTime, highlightText} from './homeHelpers'

export function useHome(options: {searchText?: () => string | undefined}) {
    // 当前搜索词（小写、去空格）；空串表示未搜索
    const search = computed(() => (options.searchText?.() || '').trim().toLowerCase())

    // ── 书签栏：浏览器书签栏直接子节点，横向展示（文件夹点击竖向下拉）──
    const bookmarksLoading = ref(false)
    const bookmarksBarChildren = ref<BookmarkTreeNode[]>([])
    // 当前在书签栏上打开下拉的文件夹 id（同一时刻仅一个）
    const openFolderId = ref<string | null>(null)

    // 书签栏直接子节点（含文件夹），始终横向展示，不受顶部搜索影响
    const barChildren = computed<BookmarkTreeNode[]>(() => bookmarksBarChildren.value || [])

    async function loadBookmarks() {
        openFolderId.value = null
        bookmarksLoading.value = true
        try {
            const tree = await getBookmarkTree()
            const bar = findBookmarksBar(tree)
            bookmarksBarChildren.value = bar?.children || []
        } catch (e: unknown) {
            bookmarksBarChildren.value = []
            showError('拉取书签失败：' + resolveErrorMessage(e, String(e)))
        } finally {
            bookmarksLoading.value = false
        }
    }

    function toggleFolder(id: string) {
        openFolderId.value = openFolderId.value === id ? null : id
    }

    // ── 常用书签：独立接口（书签 ∪ 历史访问次数，按访问频率降序），前 20 条，受顶部搜索影响 ──
    const frequentLoading = ref(false)
    const frequentBookmarks = ref<FrequentBookmarkItem[]>([])

    async function loadFrequent(query?: string) {
        frequentLoading.value = true
        try {
            const res = await getFrequentBookmarks(1, 20, query || undefined)
            frequentBookmarks.value = res?.list ?? []
        } catch {
            frequentBookmarks.value = []
        } finally {
            frequentLoading.value = false
        }
    }

    // ── 浏览器历史：最近 20 条（可滑动） ──
    const historyLoading = ref(false)
    const histories = ref<BrowserHistoryItem[]>([])
    // 搜索态：后端按关键词返回的命中结果（不限 20 条）
    const searchHistories = ref<BrowserHistoryItem[]>([])

    const displayHistories = computed<BrowserHistoryItem[]>(() =>
        search.value ? searchHistories.value : histories.value,
    )

    function highlight(text: string): string {
        return highlightText(text, search.value)
    }

    async function loadHistory() {
        historyLoading.value = true
        try {
            histories.value = await getBrowserHistories(20)
        } catch {
            histories.value = []
        } finally {
            historyLoading.value = false
        }
    }

    // 顶栏搜索：历史走后端关键词查询；常用书签随搜索刷新
    // 对后端请求做 200ms 防抖：持续输入时不断顺延，停止输入 200ms 后才真正请求
    let searchTimer: ReturnType<typeof setTimeout> | null = null
    watch(() => options.searchText?.(), (v) => {
        const q = (v || '').trim()
        if (searchTimer) clearTimeout(searchTimer)
        searchTimer = setTimeout(async () => {
            if (q) {
                try {
                    searchHistories.value = await searchBrowserHistories(q)
                } catch {
                    searchHistories.value = []
                }
                await loadFrequent(q)
            } else {
                searchHistories.value = []
                await loadFrequent()
            }
        }, 200)
    })

    onMounted(() => {
        void loadBookmarks()
        void loadFrequent()
        void loadHistory()
    })

    onBeforeUnmount(() => {
        if (searchTimer) clearTimeout(searchTimer)
    })

    return {
        bookmarksLoading,
        barChildren,
        openFolderId,
        frequentLoading,
        frequentBookmarks,
        historyLoading,
        displayHistories,
        loadBookmarks,
        toggleFolder,
        loadFrequent,
        loadHistory,
        formatHistoryTime,
        fullHistoryTime,
        highlight,
    }
}