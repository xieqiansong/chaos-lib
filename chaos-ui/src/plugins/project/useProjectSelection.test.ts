import {describe, expect, it, vi} from 'vitest'
import {ref} from 'vue'

vi.mock('@/utils/request', () => ({action: vi.fn()}))

import {useProjectSelection} from './useProjectSelection'
import type {ProjectGroup} from './projectGroup'

function group(id: number, name = `g-${id}`): ProjectGroup {
    return {ID: id, Name: name, OrderNum: 0, AbsolutePath: `/code/${name}`, Remark: null, CreatedAt: '', UpdatedAt: ''}
}

describe('useProjectSelection（项目管理 onLoaded/选中联动）', () => {
    it('onGroupsLoaded：首次加载默认选中第一个组并刷新右表，后续加载不再覆盖用户选择', () => {
        const refresh = vi.fn()
        const projectsTable = ref<{refresh: () => void} | null>({refresh})
        const sel = useProjectSelection(projectsTable)

        sel.onGroupsLoaded([group(2), group(3)])
        expect(sel.selectedGroupId.value).toBe(2)
        expect(refresh).toHaveBeenCalledTimes(1)

        sel.onGroupsLoaded([group(3)])
        expect(sel.selectedGroupId.value).toBe(2)
        expect(refresh).toHaveBeenCalledTimes(1)
    })

    it('onGroupsLoaded：空列表不选中；onGroupClick 切换组并刷新右表', () => {
        const refresh = vi.fn()
        const sel = useProjectSelection(ref({refresh}))
        sel.onGroupsLoaded([])
        expect(sel.selectedGroupId.value).toBeNull()
        expect(refresh).not.toHaveBeenCalled()

        sel.onGroupClick(group(8))
        expect(sel.selectedGroupId.value).toBe(8)
        expect(refresh).toHaveBeenCalledTimes(1)
    })

    it('groupRowClass 仅在选中组返回高亮 class', () => {
        const sel = useProjectSelection(ref(null))
        sel.selectedGroupId.value = 2
        expect(sel.groupRowClass({row: group(2)})).toBe('group-row-active')
        expect(sel.groupRowClass({row: group(3)})).toBe('')
        expect(sel.selectedGroupId.value).toBe(2)
    })
})