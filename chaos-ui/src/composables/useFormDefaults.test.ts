import {describe, expect, it} from 'vitest'
import {defaultFieldValue, defaultForm, validateFormFields} from './useFormDefaults'
import type {FormField} from '@/components/dataTable/types'

const fields: FormField[] = [
    {field: 'ServiceKey', title: '服务标识', type: 'text', required: true,
        validate: (v) => /^[a-zA-Z0-9_-]+$/.test(String(v ?? '')) ? null : '只允许字母、数字、下划线、连字符'},
    {field: 'UnifiedPort', title: '统一端口', type: 'number', min: 1, max: 65535, required: true},
    {field: 'Enabled', title: '启用', type: 'switch'},
    {field: 'Remark', title: '备注', type: 'text'},
]

describe('useFormDefaults', () => {
    it('defaultFieldValue / defaultForm 按字段类型推导初始值', () => {
        expect(defaultFieldValue({field: 'a', title: 'A', type: 'switch'})).toBe(true)
        expect(defaultFieldValue({field: 'a', title: 'A', type: 'number'})).toBe(0)
        expect(defaultFieldValue({field: 'a', title: 'A', type: 'datetime'})).toBeNull()
        expect(defaultFieldValue({field: 'a', title: 'A', type: 'text', defaultValue: 'x'})).toBe('x')
        expect(defaultForm(fields)).toEqual({
            ServiceKey: '',
            UnifiedPort: 0,
            Enabled: true,
            Remark: '',
        })
    })

    it('validateFormFields：必填为空报错，0 视为已填', () => {
        expect(validateFormFields(fields, {ServiceKey: '', UnifiedPort: 0})).toBe('服务标识不能为空')
        // UnifiedPort=0 过了必填，后续按自定义规则或后端校验
        expect(validateFormFields(fields, {ServiceKey: 'gitea_http', UnifiedPort: 0})).toBeNull()
    })

    it('validateFormFields：必填通过后执行自定义 validate', () => {
        expect(validateFormFields(fields, {ServiceKey: '非法 值', UnifiedPort: 80})).toBe('只允许字母、数字、下划线、连字符')
        expect(validateFormFields(fields, {ServiceKey: 'gitea_http', UnifiedPort: 80})).toBeNull()
        expect(validateFormFields(fields, {ServiceKey: 'gitea_http', UnifiedPort: null})).toBe('统一端口不能为空')
    })
})