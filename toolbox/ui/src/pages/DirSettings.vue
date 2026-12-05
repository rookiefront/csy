<script setup>
import { reactive, ref, watch } from 'vue'
import { ElMessage } from 'element-plus'
import request from '../request'

// items: [{ key, label, value, effective, default, placeholder }]
const props = defineProps({ items: { type: Array, default: () => [] } })
const emit = defineEmits(['saved'])

const form = reactive({})
const saving = ref(false)

function sync() {
  for (const key of Object.keys(form)) delete form[key]
  for (const item of props.items) form[item.key] = item.value || ''
}
watch(() => props.items, sync, { immediate: true, deep: true })

async function save() {
  saving.value = true
  try {
    for (const item of props.items) {
      const next = (form[item.key] ?? '').trim()
      const prev = (item.value || '').trim()
      if (next === prev) continue
      const res = next === ''
        ? await request({ url: '/api/toolbox/env/delete', method: 'post', data: { name: item.key } })
        : await request({ url: '/api/toolbox/env/save', method: 'post', data: { name: item.key, value: next, description: '开发环境目录设置' } })
      if (res.code !== 200) {
        ElMessage.error(`${item.label} 保存失败：${res.msg || ''}`)
        return
      }
    }
    ElMessage.success('目录设置已保存')
    emit('saved')
  } catch (e) {
    ElMessage.error('保存失败：' + (e.message || e))
  } finally {
    saving.value = false
  }
}

async function reset(item) {
  form[item.key] = ''
  try {
    const res = await request({ url: '/api/toolbox/env/delete', method: 'post', data: { name: item.key } })
    if (res.code !== 200) {
      ElMessage.error(res.msg || '恢复默认失败')
      return
    }
    ElMessage.success('已恢复默认')
    emit('saved')
  } catch (e) {
    ElMessage.error('恢复默认失败：' + (e.message || e))
  }
}
</script>

<template>
  <el-card shadow="never" class="dir-settings">
    <template #header>
      <div class="head">
        <span>目录设置</span>
        <el-button size="small" type="primary" :loading="saving" @click="save">保存</el-button>
      </div>
    </template>
    <el-form label-width="140px">
      <el-form-item v-for="item in items" :key="item.key" :label="item.label">
        <div class="row">
          <el-input v-model="form[item.key]" :placeholder="item.placeholder || item.default || item.key"
                    clearable style="max-width: 620px"></el-input>
          <el-button link type="primary" @click="reset(item)">恢复默认</el-button>
        </div>
        <div class="hint">
          当前生效：<code>{{ item.effective || '（未找到）' }}</code>
          <span v-if="item.default">· 默认：<code>{{ item.default }}</code></span>
          <span>· 对应变量：<code>{{ item.key }}</code>（留空 = 用默认）</span>
        </div>
      </el-form-item>
    </el-form>
  </el-card>
</template>

<style scoped>
.dir-settings .head { display: flex; align-items: center; justify-content: space-between; }
.dir-settings .row { display: flex; align-items: center; gap: 10px; width: 100%; }
.dir-settings .hint { color: #909399; font-size: 12px; line-height: 1.8; word-break: break-all; }
.dir-settings .hint code { background: #f5f7fa; padding: 0 4px; border-radius: 4px; }
</style>