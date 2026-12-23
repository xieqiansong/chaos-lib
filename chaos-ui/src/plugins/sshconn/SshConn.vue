<script setup lang="ts">
// SSH 连接管理界面（GitHub 条目列表）：保存 SSH 主机与凭据（密码或私钥），供端口转发规则复用。
// 仅声明搜索列 columns 与表单 fields，凭据字段经 showIf 按认证方式切换；测试连接经 #actions 槽自定义。
import {showSuccess, showError} from '@/utils/message'
import {resolveErrorMessage} from '@/api/error'
import DataList from '@/components/DataList.vue'
import type {DataTableColumn, FormField} from '@/components/dataTable/types'
import {sshConnApi, type SshConnection} from './api'

// 列表不渲染表头/列，这里只保留搜索需要的字段配置
const columns: DataTableColumn[] = [
  {field: 'Name', title: '名称', searchable: true, search: {placeholder: '搜索连接名称'}},
  {field: 'Host', title: '主机', searchable: true, search: {placeholder: '搜索主机地址'}},
  {field: 'Remark', title: '备注', searchable: true, search: {placeholder: '搜索备注'}},
]

const fields: FormField[] = [
  {field: 'Name', title: '名称', type: 'text', span: 12, required: true, placeholder: '如：跳板机 / 生产服务器'},
  {field: 'Host', title: 'SSH 主机', type: 'text', span: 12, required: true, placeholder: '如 192.168.1.10 或 example.com'},
  {field: 'Port', title: 'SSH 端口', type: 'number', span: 12, min: 1, defaultValue: 22},
  {field: 'Username', title: '用户名', type: 'text', span: 12, required: true, placeholder: '如 root'},
  {field: 'AuthType', title: '认证方式', type: 'select', span: 12, required: true, defaultValue: 'password',
    options: [{label: '密码', value: 'password'}, {label: '私钥', value: 'key'}]},
  {field: 'Password', title: '密码', type: 'password', span: 12, placeholder: '留空表示不修改',
    showIf: {field: 'AuthType', equals: 'password'}},
  {field: 'PrivateKey', title: '私钥', type: 'textarea', rows: 6, placeholder: '留空表示不修改；粘贴 PEM 私钥内容',
    showIf: {field: 'AuthType', equals: 'key'}},
  {field: 'Passphrase', title: '私钥口令', type: 'password', span: 12, placeholder: '留空表示不修改',
    showIf: {field: 'AuthType', equals: 'key'}},
  {field: 'Remark', title: '备注', type: 'textarea', rows: 2, placeholder: '可选'},
]

// 测试连接：失败由 ApiError 提供可读 message（请求层不再自动弹 toast，这里单点提示）
async function testConn(row: SshConnection) {
  try {
    const res = await sshConnApi.test(row.ID)
    const version = res?.serverVersion ? ` (${res.serverVersion})` : ''
    showSuccess(`连接成功${version}`)
  } catch (e) {
    showError(resolveErrorMessage(e, '测试连接失败'))
  }
}
</script>

<template>
  <div>
    <div class="page-head">
      <div>
        <h1 class="page-title">SSH 连接</h1>
        <p class="page-subtitle">保存 SSH 主机与凭据（密码或私钥），供端口转发规则复用</p>
      </div>
    </div>

    <DataList
        :columns="columns"
        :api="sshConnApi"
        :fields="fields"
        title="SSH 连接"
        row-key="ID"
    >
      <template #row="{ row }">
        <div class="gh-item-title-line">
          <span class="gh-item-name">{{ row.Name }}</span>
          <el-tag size="small" effect="plain" type="info">
            {{ row.AuthType === 'key' ? '私钥认证' : '密码认证' }}
          </el-tag>
        </div>
        <div class="gh-item-meta">
          <span class="font-mono">{{ row.Username }}@{{ row.Host }}:{{ row.Port }}</span>
          <span v-if="row.Remark" class="gh-item-desc">备注：{{ row.Remark }}</span>
        </div>
      </template>

      <template #actions="{ row }">
        <el-button size="small" text @click="testConn(row)">测试</el-button>
      </template>
    </DataList>
  </div>
</template>