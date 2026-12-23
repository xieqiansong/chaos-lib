<script setup lang="ts">
// 个人物品页：模板绑定与弹窗布局；状态与动作收敛在 useItems（./useItems.ts）。
import DataTable from '@/components/DataTable.vue'
import CompactEmpty from '@/components/CompactEmpty.vue'
import DataFormDialog from '@/components/DataFormDialog.vue'
import {ITEM_TYPE_OPTIONS, STATUS_OPTIONS, STATUS_LABEL, RECORD_TYPE_LABEL, itemsApi} from './api'
import {useItems} from './useItems'

const {
  tableRef, columns, fields, categoryOptions, locationOptions, sourceOptions, itemOptions,
  editVisible, editSaving, editForm, openEdit, submitEdit, purchaseVisible, purchaseForm, submitPurchase,
  replenishVisible, replenishForm, openReplenish, submitReplenish,
  asmVisible, asmMode, asmForm, openAsm, submitAsm,
  drawerVisible, current, activeTab, recordRows, hostConfigRows, componentHistoryRows, openDetail, simpleAction,
  queryVisible, queryTitle, queryTab, lowStockRows, warrantyRows, statRows, forecastRows, openQuery,
} = useItems()
</script>


<template>
    <div>
    <div class="page-head">
        <div>
            <h1 class="page-title">个人物品</h1>
            <p class="page-subtitle">管理家庭物品清单，支持购入登记、库存预警、保修到期与补货预测</p>
        </div>
        <div class="section-actions items-actions">
            <el-button type="primary" size="small" @click="purchaseVisible = true">购入新物品</el-button>
            <el-button size="small" @click="openQuery('low')">低库存预警</el-button>
            <el-button size="small" @click="openQuery('warranty')">保修到期</el-button>
            <el-button size="small" @click="openQuery('stat')">分类统计</el-button>
            <el-button size="small" @click="openQuery('forecast')">补货预测</el-button>
        </div>
    </div>

        <DataTable ref="tableRef" :columns="columns" :api="itemsApi" :fields="fields"
                   :enabled-actions="['delete']" title="个人物品" row-key="ID">
            <template #actions="{row}">
                <el-button link type="primary" @click="openEdit(row)">修改</el-button>
                <el-button link type="primary" @click="openDetail(row)">详情</el-button>
            </template>
        </DataTable>

        <!-- 修改对话框（复用内置表单字段配置） -->
        <DataFormDialog
            v-model="editVisible"
            title="修改物品"
            mode="edit"
            :fields="fields"
            :form="editForm"
            :saving="editSaving"
            @save="submitEdit"
        />

        <!-- 购入对话框 -->
        <el-dialog v-model="purchaseVisible" title="购入新物品" width="800px">
            <el-form label-width="110px">
                <el-row :gutter="12">
                    <el-col :span="12"><el-form-item label="名称" required><el-input v-model="purchaseForm.Name"/></el-form-item></el-col>
                    <el-col :span="12"><el-form-item label="类型">
                        <el-select v-model="purchaseForm.ItemType"><el-option v-for="o in ITEM_TYPE_OPTIONS" :key="o.value" :label="o.label" :value="o.value"/></el-select>
                    </el-form-item></el-col>
                    <el-col :span="12"><el-form-item label="分类">
                        <el-select v-model="purchaseForm.CategoryID" clearable placeholder="可空">
                            <el-option v-for="c in categoryOptions" :key="c.value" :label="c.label" :value="c.value"/>
                        </el-select>
                    </el-form-item></el-col>
                    <el-col :span="12"><el-form-item label="位置">
                        <el-select v-model="purchaseForm.LocationID" clearable placeholder="可空">
                            <el-option v-for="l in locationOptions" :key="l.value" :label="l.label" :value="l.value"/>
                        </el-select>
                    </el-form-item></el-col>
                    <el-col :span="12"><el-form-item label="品牌"><el-input v-model="purchaseForm.Brand"/></el-form-item></el-col>
                    <el-col :span="12"><el-form-item label="型号"><el-input v-model="purchaseForm.Model"/></el-form-item></el-col>
                    <el-col :span="12"><el-form-item label="规格"><el-input v-model="purchaseForm.Spec"/></el-form-item></el-col>
                    <el-col :span="12"><el-form-item label="颜色"><el-input v-model="purchaseForm.Color"/></el-form-item></el-col>
                    <el-col :span="12"><el-form-item label="序列号"><el-input v-model="purchaseForm.SerialNo"/></el-form-item></el-col>
                    <el-col :span="12"><el-form-item label="购入来源">
                        <el-select v-model="purchaseForm.PurchaseChannel" clearable filterable allow-create default-first-option placeholder="可空/自定义">
                            <el-option v-for="o in sourceOptions" :key="o.value" :label="o.label" :value="o.value"/>
                        </el-select>
                    </el-form-item></el-col>
                    <el-col :span="12"><el-form-item label="单位"><el-input v-model="purchaseForm.Unit"/></el-form-item></el-col>
                    <el-col :span="12"><el-form-item label="数量"><el-input-number v-model="purchaseForm.Quantity" :min="0" :step="1" controls-position="right"/></el-form-item></el-col>
                    <el-col :span="12"><el-form-item label="低库存阈值"><el-input-number v-model="purchaseForm.MinQuantity" :min="0" controls-position="right"/></el-form-item></el-col>
                    <el-col :span="12"><el-form-item label="状态">
                        <el-select v-model="purchaseForm.Status"><el-option v-for="o in STATUS_OPTIONS" :key="o.value" :label="o.label" :value="o.value"/></el-select>
                    </el-form-item></el-col>
                    <el-col :span="12"><el-form-item label="购买价"><el-input-number v-model="purchaseForm.PurchasePrice" :min="0" :precision="2" controls-position="right"/></el-form-item></el-col>
                    <el-col :span="12"><el-form-item label="购买日期"><el-date-picker v-model="purchaseForm.PurchaseDate" type="date" value-format="YYYY-MM-DDTHH:mm:ssZ" placeholder="可空"/></el-form-item></el-col>
                    <el-col :span="12"><el-form-item label="保修到期"><el-date-picker v-model="purchaseForm.WarrantyEnd" type="date" value-format="YYYY-MM-DDTHH:mm:ssZ" placeholder="可空"/></el-form-item></el-col>
                    <el-col :span="12"><el-form-item label="保质期"><el-date-picker v-model="purchaseForm.ExpireDate" type="date" value-format="YYYY-MM-DDTHH:mm:ssZ" placeholder="可空"/></el-form-item></el-col>
                    <el-col :span="12"><el-form-item label="购入日期"><el-date-picker v-model="purchaseForm.RecordDate" type="date" value-format="YYYY-MM-DDTHH:mm:ssZ"/></el-form-item></el-col>
                    <el-col :span="12"><el-form-item label="标签"><el-input v-model="purchaseForm.Tags" placeholder="逗号分隔"/></el-form-item></el-col>
                    <el-col :span="24"><el-form-item label="备注"><el-input v-model="purchaseForm.Remark" type="textarea" :rows="2"/></el-form-item></el-col>
                </el-row>
            </el-form>
            <template #footer>
                <el-button @click="purchaseVisible = false">取消</el-button>
                <el-button type="primary" @click="submitPurchase">确认购入</el-button>
            </template>
        </el-dialog>

        <!-- 补货对话框 -->
        <el-dialog v-model="replenishVisible" title="消耗品补货" width="460px">
            <el-form label-width="100px">
                <el-form-item label="补货数量"><el-input-number v-model="replenishForm.Qty" :min="0" :step="1" controls-position="right"/></el-form-item>
                <el-form-item label="金额"><el-input-number v-model="replenishForm.Amount" :min="0" :precision="2" controls-position="right"/></el-form-item>
                <el-form-item label="补货日期"><el-date-picker v-model="replenishForm.RecordDate" type="date" value-format="YYYY-MM-DDTHH:mm:ssZ"/></el-form-item>
                <el-form-item label="清空旧库存"><el-switch v-model="replenishForm.ConsumeOld"/></el-form-item>
                <el-form-item label="备注"><el-input v-model="replenishForm.Note" type="textarea" :rows="2"/></el-form-item>
            </el-form>
            <template #footer>
                <el-button @click="replenishVisible = false">取消</el-button>
                <el-button type="primary" @click="submitReplenish">确认补货</el-button>
            </template>
        </el-dialog>

        <!-- 装配 / 拆下对话框 -->
        <el-dialog v-model="asmVisible" :title="asmMode === 'install' ? '装入主机' : '从主机拆下'" width="460px">
            <el-form label-width="100px">
                <el-form-item :label="asmMode === 'install' ? '主机' : '主机（可空）'">
                    <el-select v-model="asmForm.HostID" clearable filterable
                               :placeholder="asmMode === 'install' ? '请选择主机' : '留空表示任意主机'">
                        <el-option v-for="o in itemOptions" :key="o.value" :label="o.label" :value="o.value"/>
                    </el-select>
                </el-form-item>
                <el-form-item v-if="asmMode === 'install'" label="槽位">
                    <el-input v-model="asmForm.Slot" placeholder="可空，如 内存槽1"/>
                </el-form-item>
                <el-form-item v-if="asmMode === 'install'" label="数量">
                    <el-input-number v-model="asmForm.Qty" :min="1" controls-position="right"/>
                </el-form-item>
            </el-form>
            <template #footer>
                <el-button @click="asmVisible = false">取消</el-button>
                <el-button type="primary" @click="submitAsm">{{ asmMode === 'install' ? '确认装入' : '确认拆下' }}</el-button>
            </template>
        </el-dialog>

        <!-- 详情抽屉 -->
        <el-drawer v-model="drawerVisible" :title="current ? current.Name : '详情'" size="560px">
            <template v-if="current">
                <el-descriptions :column="2" border size="small">
                    <el-descriptions-item label="类型">{{ current.ItemType === 1 ? '耐用品' : '消耗品' }}</el-descriptions-item>
                    <el-descriptions-item label="状态">{{ STATUS_LABEL[current.Status] || current.Status }}</el-descriptions-item>
                    <el-descriptions-item label="数量">{{ current.Quantity }} {{ current.Unit }}</el-descriptions-item>
                    <el-descriptions-item label="序列号">{{ current.SerialNo || '-' }}</el-descriptions-item>
                    <el-descriptions-item label="品牌/型号">{{ current.Brand || '-' }} {{ current.Model || '' }}</el-descriptions-item>
                    <el-descriptions-item label="保修到期">{{ current.WarrantyEnd || '-' }}</el-descriptions-item>
                </el-descriptions>

                <div class="drawer-actions">
                    <el-button size="small" @click="openReplenish" v-if="current.ItemType === 2">补货</el-button>
                    <el-button size="small" @click="simpleAction('consume')">消耗</el-button>
                    <el-button size="small" @click="simpleAction('lend')">借出</el-button>
                    <el-button size="small" @click="simpleAction('return')">归还</el-button>
                    <el-button size="small" @click="simpleAction('repair')">维修</el-button>
                    <el-button size="small" @click="simpleAction('inventory')">盘点</el-button>
                    <el-button size="small" @click="openAsm('install')">装配</el-button>
                    <el-button size="small" @click="openAsm('remove')">拆下</el-button>
                    <el-button size="small" type="danger" plain @click="simpleAction('dispose')">处置</el-button>
                </div>

                <el-tabs v-model="activeTab">
                    <el-tab-pane label="变动流水" name="records">
                        <el-table :data="recordRows" size="small" border>
                            <el-table-column prop="RecordType" label="类型" width="90">
                                <template #default="{row}">{{ RECORD_TYPE_LABEL[row.RecordType] || row.RecordType }}</template>
                            </el-table-column>
                            <el-table-column prop="Quantity" label="数量" width="80"/>
                            <el-table-column prop="Amount" label="金额" width="90"/>
                            <el-table-column prop="RecordDate" label="日期" width="120"/>
                            <el-table-column prop="Note" label="备注" min-width="120"/>
                        </el-table>
                    </el-tab-pane>
                    <el-tab-pane label="装配（作为主机）" name="host">
                        <el-table :data="hostConfigRows" size="small" border>
                            <el-table-column prop="Name" label="配件" min-width="120"/>
                            <el-table-column prop="Slot" label="槽位" width="100"/>
                            <el-table-column prop="Quantity" label="数量" width="70"/>
                            <el-table-column prop="InstalledAt" label="装入日期" width="120"/>
                        </el-table>
                        <CompactEmpty v-if="!hostConfigRows.length" description="暂无在位配件"/>
                    </el-tab-pane>
                    <el-tab-pane label="流转（作为配件）" name="history">
                        <el-table :data="componentHistoryRows" size="small" border>
                            <el-table-column prop="HostName" label="主机" min-width="120"/>
                            <el-table-column prop="Slot" label="槽位" width="100"/>
                            <el-table-column prop="InstalledAt" label="装入" width="120"/>
                            <el-table-column prop="RemovedAt" label="拆下" width="120"/>
                            <el-table-column prop="State" label="状态" width="80"/>
                        </el-table>
                        <CompactEmpty v-if="!componentHistoryRows.length" description="暂无流转记录"/>
                    </el-tab-pane>
                </el-tabs>
            </template>
        </el-drawer>

        <!-- 派生查询弹窗 -->
        <el-dialog v-model="queryVisible" :title="queryTitle" width="720px">
            <el-table v-if="queryTab === 'low'" :data="lowStockRows" size="small" border>
                <el-table-column prop="Name" label="名称" min-width="140"/>
                <el-table-column prop="Quantity" label="当前" width="80"/>
                <el-table-column prop="Unit" label="单位" width="70"/>
                <el-table-column prop="MinQuantity" label="阈值" width="80"/>
            </el-table>
            <el-table v-else-if="queryTab === 'warranty'" :data="warrantyRows" size="small" border>
                <el-table-column prop="Name" label="名称" min-width="140"/>
                <el-table-column prop="WarrantyEnd" label="到期日" width="130"/>
                <el-table-column prop="Brand" label="品牌" width="100"/>
            </el-table>
            <el-table v-else-if="queryTab === 'stat'" :data="statRows" size="small" border>
                <el-table-column label="分类" min-width="140"><template #default="{row}">{{ row.CategoryName || '未分类' }}</template></el-table-column>
                <el-table-column prop="Count" label="数量" width="90"/>
                <el-table-column prop="TotalValue" label="总价值" width="120"/>
            </el-table>
            <el-table v-else :data="forecastRows" size="small" border>
                <el-table-column prop="ItemName" label="物品" min-width="140"/>
                <el-table-column prop="Cycles" label="周期数" width="80"/>
                <el-table-column prop="AvgCycleDays" label="平均天数" width="100"/>
                <el-table-column prop="LastBuy" label="上次补货" width="130"/>
                <el-table-column prop="NextBuyEstimate" label="预计下次" width="130"/>
            </el-table>
            <CompactEmpty v-if="(queryTab==='low'&&!lowStockRows.length)||(queryTab==='warranty'&&!warrantyRows.length)" description="无数据"/>
        </el-dialog>
    </div>
</template>

<style scoped>
.items-actions {
  flex-wrap: wrap;
  justify-content: flex-end;
}
.drawer-actions { margin: 12px 0; display: flex; gap: 8px; flex-wrap: wrap; }
</style>
