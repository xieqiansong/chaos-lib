import {beforeEach, describe, expect, it, vi} from 'vitest'

const hoisted = vi.hoisted(() => ({
    confirm: vi.fn(),
    showSuccess: vi.fn(),
    showError: vi.fn(),
}))

vi.mock('@/utils/message', () => ({
    confirm: hoisted.confirm,
    showSuccess: hoisted.showSuccess,
    showError: hoisted.showError,
}))

import {useDataTableCrud} from './useDataTableCrud'
import type {FormField} from '@/components/dataTable/types'

const fields: FormField[] = [
    {field: 'Name', title: '名称', type: 'text', required: true,
        validate: (v) => /^[a-z]+$/.test(String(v ?? '')) ? null : '只允许小写字母'},
    {field: 'Enabled', title: '启用', type: 'switch'},
]

function setup() {
    const crudApi = {
        create: vi.fn(async () => undefined),
        update: vi.fn(async () => undefined),
        remove: vi.fn(async () => undefined),
    }
    const refresh = vi.fn()
    const crud = useDataTableCrud({
        fields: () => fields,
        rowKey: () => 'ID',
        nameField: () => 'Name',
        switchHandler: () => undefined,
        crudApi: () => crudApi,
        refresh,
    })
    return {crud, crudApi, refresh}
}

describe('useDataTableCrud', () => {
    beforeEach(() => {
        hoisted.confirm.mockReset()
        hoisted.showSuccess.mockReset()
        hoisted.showError.mockReset()
    })

    it('openCreate + save：默认表单通过校验后调用 create，提示并刷新', async () => {
        const {crud, crudApi, refresh} = setup()
        crud.openCreate()
        expect(crud.form).toEqual({Name: '', Enabled: true})
        crud.form.Name = 'abc'
        await crud.save()
        expect(crudApi.create).toHaveBeenCalledWith({Name: 'abc', Enabled: true})
        expect(hoisted.showSuccess).toHaveBeenCalledWith('创建成功')
        expect(refresh).toHaveBeenCalled()
        expect(crud.showDialog.value).toBe(false)
    })

    it('校验失败不调用接口并提示（必填 / 自定义 validate）', async () => {
        const {crud, crudApi} = setup()
        crud.openCreate()
        await crud.save()
        expect(crudApi.create).not.toHaveBeenCalled()
        expect(hoisted.showError).toHaveBeenLastCalledWith('名称不能为空')

        crud.form.Name = '非法'
        await crud.save()
        expect(crudApi.create).not.toHaveBeenCalled()
        expect(hoisted.showError).toHaveBeenLastCalledWith('只允许小写字母')
    })

    it('openEdit + save 调用 update；remove 需确认后调用 remove', async () => {
        const {crud, crudApi, refresh} = setup()
        crud.openEdit({ID: 7, Name: 'abc'})
        expect(crud.dialogMode.value).toBe('edit')
        await crud.save()
        expect(crudApi.update).toHaveBeenCalledWith(7, {Name: 'abc', Enabled: undefined})

        hoisted.confirm.mockResolvedValue('confirm')
        await crud.remove({ID: 7, Name: 'abc'})
        expect(crudApi.remove).toHaveBeenCalledWith(7)
        expect(refresh).toHaveBeenCalled()
    })

    it('onSwitchChange：无 handler 时用 crudApi.update(row.ID, {[field]: next})', async () => {
        const {crud, crudApi} = setup()
        await crud.onSwitchChange({ID: 9, Enabled: false}, 'Enabled', true)
        expect(crudApi.update).toHaveBeenCalledWith(9, {Enabled: true})
        expect(hoisted.showSuccess).toHaveBeenLastCalledWith('状态已更新')
    })
})