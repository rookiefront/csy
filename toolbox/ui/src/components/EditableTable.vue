<script setup>
// 可折叠的行内编辑表格（csy 工具箱统一表格样式）：
// 编号列 + 表头「操作」旁边的 + 新增一行 + 每行橙色圆形删除 + 右侧折叠箭头。
// 用法示例：
//   <EditableTable v-model="rows" :columns="[{ key: 'name', label: '名称', width: 140 }, ...]"
//                  row-key="_uid" :new-row="newRow" @remove="...">
//     <template #cell-name="{ row }"><el-input v-model="row.name" /></template>
//     <template #actions="{ row }">...</template>
//     <template #expanded="{ row }">...</template>
//   </EditableTable>
import { ref, useSlots } from 'vue'
import { ElMessageBox } from 'element-plus'

const props = defineProps({
  modelValue: { type: Array, default: () => [] },
  // [{ key, label, width?, minWidth?, align? }]
  columns: { type: Array, default: () => [] },
  rowKey: { type: [String, Function], default: '_uid' },
  indexLabel: { type: String, default: '编号' },
  actionsLabel: { type: String, default: '操作' },
  showIndex: { type: Boolean, default: true },
  addable: { type: Boolean, default: true },
  expandable: { type: Boolean, default: true },
  actionsWidth: { type: [Number, String], default: 150 },
  emptyText: { type: String, default: '暂无数据，点表头「操作」旁边的 + 新增一行' },
  // 传字符串 / 函数时自带的删除按钮会先弹确认框；传 false 直接 emit
  deleteConfirm: { type: [Boolean, String, Function], default: false },
  newRow: { type: Function, default: null },
})
const emit = defineEmits(['update:modelValue', 'add', 'remove'])
const slots = useSlots()
// 展开状态按行主键记，增删行不会串行
const expanded = ref(new Set())

function keyOf(row, index) {
  if (typeof props.rowKey === 'function') return props.rowKey(row, index)
  if (typeof props.rowKey === 'string' && props.rowKey) {
    if (row && row[props.rowKey] !== undefined && row[props.rowKey] !== null) return row[props.rowKey]
  }
  if (row && row._uid !== undefined && row._uid !== null) return row._uid
  return index
}

function isOpen(row, index) {
  return expanded.value.has(keyOf(row, index))
}

function toggle(row, index) {
  const next = new Set(expanded.value)
  const key = keyOf(row, index)
  if (next.has(key)) next.delete(key)
  else next.add(key)
  expanded.value = next
}

function addRow() {
  const row = props.newRow ? props.newRow() : {}
  emit('update:modelValue', [...props.modelValue, row])
  if (row && typeof row === 'object' && props.expandable) {
    const key = keyOf(row, props.modelValue.length)
    const next = new Set(expanded.value)
    next.add(key)
    expanded.value = next
  }
  emit('add', row)
}

async function removeRow(row, index) {
  if (props.deleteConfirm) {
    const message = typeof props.deleteConfirm === 'function'
      ? props.deleteConfirm(row, index)
      : (typeof props.deleteConfirm === 'string' ? props.deleteConfirm : `删除第 ${index + 1} 行？`)
    if (message) {
      try {
        await ElMessageBox.confirm(message, '删除', { type: 'warning' })
      } catch (e) {
        return
      }
    }
  }
  const next = new Set(expanded.value)
  next.delete(keyOf(row, index))
  expanded.value = next
  emit('remove', { row, index })
}

function cellValue(row, col) {
  const value = row ? row[col.key] : ''
  return value === undefined || value === null ? '' : value
}

function colStyle(col) {
  const style = {}
  if (col.width) style.width = typeof col.width === 'number' ? `${col.width}px` : col.width
  if (col.minWidth) style.minWidth = typeof col.minWidth === 'number' ? `${col.minWidth}px` : col.minWidth
  if (col.align) style.textAlign = col.align
  return style
}

const actionsStyle = {
  minWidth: typeof props.actionsWidth === 'number' ? `${props.actionsWidth}px` : props.actionsWidth,
}
</script>

<template>
  <div class="editable-table">
    <div class="et-scroll">
      <table class="et-table">
        <thead>
          <tr>
            <th v-if="showIndex" class="et-idx-col">
              <span class="et-th-label">
                {{ indexLabel }}
                <span class="et-idx-mark" aria-hidden="true">⇅</span>
              </span>
            </th>
            <th v-for="col in columns" :key="col.key" :style="colStyle(col)">{{ col.label }}</th>
            <th class="et-actions-col" :style="actionsStyle">
              <span class="et-actions-head">
                <span>{{ actionsLabel }}</span>
                <button v-if="addable" type="button" class="et-add" title="新增一行" @click="addRow">+</button>
              </span>
            </th>
          </tr>
        </thead>
        <tbody>
          <template v-if="modelValue.length">
            <template v-for="(row, index) in modelValue" :key="keyOf(row, index)">
              <tr class="et-row">
                <td v-if="showIndex" class="et-idx-cell">
                  <div class="et-idx-box">{{ index + 1 }}</div>
                </td>
                <td v-for="col in columns" :key="col.key" :style="colStyle(col)">
                  <slot :name="`cell-${col.key}`" :row="row" :column="col" :index="index">
                    {{ cellValue(row, col) }}
                  </slot>
                </td>
                <td class="et-actions-cell">
                  <div class="et-actions">
                    <slot name="actions" :row="row" :index="index"></slot>
                    <button type="button" class="et-del" title="删除" @click="removeRow(row, index)">
                      <svg viewBox="0 0 24 24" width="14" height="14" fill="none" stroke="currentColor"
                           stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
                        <path d="M3 6h18"/>
                        <path d="M8 6V4h8v2"/>
                        <path d="M19 6l-1 14H6L5 6"/>
                        <path d="M10 11v6M14 11v6"/>
                      </svg>
                    </button>
                    <button v-if="expandable && slots.expanded" type="button" class="et-chev"
                            :title="isOpen(row, index) ? '收起' : '展开'"
                            @click="toggle(row, index)">
                      <svg class="et-chev-icon" :class="{ open: isOpen(row, index) }" viewBox="0 0 24 24"
                           width="16" height="16" fill="none" stroke="currentColor" stroke-width="2"
                           stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
                        <path d="M6 9l6 6 6-6"/>
                      </svg>
                    </button>
                  </div>
                </td>
              </tr>
              <tr v-if="expandable && isOpen(row, index)" class="et-expand-row">
                <td :colspan="(showIndex ? 1 : 0) + columns.length + 1">
                  <slot name="expanded" :row="row" :index="index"></slot>
                </td>
              </tr>
            </template>
          </template>
          <tr v-else>
            <td :colspan="(showIndex ? 1 : 0) + columns.length + 1" class="et-empty">{{ emptyText }}</td>
          </tr>
        </tbody>
      </table>
    </div>
  </div>
</template>

<style scoped>
.editable-table {
  border: 1px solid #ebeef5;
  border-radius: 8px;
  background: #fff;
  overflow: hidden;
}
.et-scroll {
  overflow-x: auto;
}
.et-table {
  width: 100%;
  border-collapse: collapse;
  font-size: 13px;
  color: #303133;
}
.et-table th {
  padding: 10px 12px;
  background: #fafafa;
  border-bottom: 1px solid #ebeef5;
  color: #606266;
  font-weight: 600;
  text-align: left;
  white-space: nowrap;
}
.et-table td {
  padding: 8px 10px;
  border-bottom: 1px solid #f0f2f5;
  vertical-align: middle;
}
.et-table tbody tr:last-child td {
  border-bottom: 0;
}
.et-row:hover td {
  background: #fafcff;
}
.et-idx-col,
.et-idx-cell {
  width: 78px;
  white-space: nowrap;
}
.et-th-label {
  display: inline-flex;
  align-items: center;
  gap: 5px;
}
.et-idx-mark {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 16px;
  height: 16px;
  border-radius: 50%;
  background: #e4e7ed;
  color: #fff;
  font-size: 11px;
  line-height: 1;
}
.et-idx-box {
  display: flex;
  align-items: center;
  justify-content: center;
  height: 32px;
  border: 1px solid #dcdfe6;
  border-radius: 4px;
  background: #fff;
  color: #606266;
  font-variant-numeric: tabular-nums;
}
.et-actions-col,
.et-actions-cell {
  white-space: nowrap;
}
.et-actions-head {
  display: inline-flex;
  align-items: center;
  gap: 8px;
}
.et-actions {
  display: flex;
  align-items: center;
  gap: 8px;
}
.et-add {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 22px;
  height: 22px;
  padding: 0;
  border: 1px solid #dcdfe6;
  border-radius: 50%;
  background: #f5f7fa;
  color: #909399;
  font-size: 16px;
  line-height: 1;
  cursor: pointer;
  transition: all 0.15s;
}
.et-add:hover {
  border-color: #409eff;
  background: #ecf5ff;
  color: #409eff;
}
.et-del {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 28px;
  height: 28px;
  padding: 0;
  border: 0;
  border-radius: 50%;
  background: #f59e0b;
  color: #fff;
  cursor: pointer;
  transition: background 0.15s;
}
.et-del:hover {
  background: #e08900;
}
.et-chev {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 24px;
  height: 28px;
  padding: 0;
  border: 0;
  background: transparent;
  color: #909399;
  cursor: pointer;
}
.et-chev:hover {
  color: #409eff;
}
.et-chev-icon {
  transition: transform 0.15s;
}
.et-chev-icon.open {
  transform: rotate(180deg);
}
.et-expand-row td {
  padding: 12px 16px 14px;
  background: #fafafa;
  border-bottom: 1px solid #ebeef5;
}
.et-empty {
  padding: 26px 12px !important;
  color: #909399;
  text-align: center;
  font-size: 13px;
}
.et-table :deep(.el-input__wrapper),
.et-table :deep(.el-select__wrapper) {
  border-radius: 4px;
}
.et-table :deep(.el-input-number) {
  width: 100%;
}
</style>
