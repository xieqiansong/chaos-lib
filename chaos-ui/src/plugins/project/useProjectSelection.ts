// 项目管理：项目组选中态、左右表联动与移动下拉组的加载（从 ProjectManage.vue 抽出的 composable）。
import {ref, type Ref} from 'vue'
import {projectGroupApi, type ProjectGroup} from './projectGroup'

interface RefreshableTable {
    refresh: () => void
}

export function useProjectSelection(projectsTable: Ref<RefreshableTable | null>) {
    const selectedGroupId = ref<number | null>(null)
    const groupsForMove = ref<ProjectGroup[]>([])

    // 点击左侧项目组 → 切换右侧过滤
    function onGroupClick(row: ProjectGroup) {
        selectedGroupId.value = row.ID
        projectsTable.value?.refresh()
    }

    // 左侧项目组首次加载完成 → 默认选中第一个，并拉取右侧项目
    // （右表已用 :enabled 跳过初始空请求，useDataTable 也有 last-write-wins 保护，无需 setTimeout）
    function onGroupsLoaded(rows: unknown[]) {
        const list = rows as ProjectGroup[]
        if (selectedGroupId.value == null && list.length) {
            onGroupClick(list[0])
        }
    }

    // 选中项目组行高亮（浅绿背景）
    function groupRowClass({row}: {row: ProjectGroup}) {
        return row.ID === selectedGroupId.value ? 'group-row-active' : ''
    }

    // 拉取组列表（供移动弹窗下拉选择）。
    // 默认选中第一个组统一由 onGroupsLoaded 处理：此处 fetch 不带排序，
    // res.rows[0] 与左表展示顺序可能不一致，重复选中会覆盖成错误的行。
    async function loadGroupsForMove() {
        try {
            const res = await projectGroupApi.fetch({page: 1, pageSize: 10, search: {}})
            groupsForMove.value = res.rows
        } catch (e) {
            console.error(e)
        }
    }

    return {
        selectedGroupId,
        groupsForMove,
        onGroupClick,
        onGroupsLoaded,
        groupRowClass,
        loadGroupsForMove,
    }
}