<script setup>
import { computed, onMounted, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import request from '../../request'

const tab = ref('project')
const loading = ref(false)
const list = ref([])
const dialog = ref(false)
const saving = ref(false)
const form = reactive({ original: '', name: '', value: '', description: '' })
const winLoading = ref(false)
const windows = ref({ user: [], system: [], userPath: [], systemPath: [], error: '' })

const projectCount = computed(() => list.value.length)

async function load() {
  loading.value = true
  try {
    const res = await request({ url: '/api/toolbox/env/list' })
    if (res.code !== 200) {
      ElMessage.error(res.msg || '读取环境变量失败')
      return
    }
    list.value = res.data?.list || []
  } catch (e) {
    ElMessage.error('读取环境变量失败：' + (e.message || e))
  } finally {
    loading.value = false
  }
}

async function loadWindows() {
  winLoading.value = true
  try {
    const res = await request({ url: '/api/toolbox/env/windows' })
    if (res.code === 200) {
      windows.value = {
        user: res.data?.user || [],
        system: res.data?.system || [],
        userPath: res.data?.userPath || [],
        systemPath: res.data?.systemPath || [],
        error: res.data?.error || '',
      }
    }
  } catch (e) {
    windows.value.error = e.message || String(e)
  } finally {
    winLoading.value = false
  }
}

function openDialog(row) {
  form.original = row?.name || ''
  form.name = row?.name || ''
  form.value = row?.value || ''
  form.description = row?.description || ''
  dialog.value = true
}

async function save() {
  if (!form.name.trim()) {
    ElMessage.warning('变量名必填')
    return
  }
  saving.value = true
  try {
    const res = await request({
      url: '/api/toolbox/env/save',
      method: 'post',
      data: { name: form.name.trim(), value: form.value, description: form.description },
    })
    if (res.code !== 200) {
      ElMessage.error(res.msg || '保存失败')
      return
    }
    ElMessage.success('已保存')
    dialog.value = false
    await load()
  } catch (e) {
    ElMessage.error('保存失败：' + (e.message || e))
  } finally {
    saving.value = false
  }
}

async function remove(row) {
  try {
    await ElMessageBox.confirm(`删除环境变量 ${row.name}？`, '删除', { type: 'warning' })
  } catch (e) {
    return
  }
  try {
    const res = await request({ url: '/api/toolbox/env/delete', method: 'post', data: { name: row.name } })
    if (res.code !== 200) {
      ElMessage.error(res.msg || '删除失败')
      return
    }
    ElMessage.success('已删除')
    await load()
  } catch (e) {
    ElMessage.error('删除失败：' + (e.message || e))
  }
}

function refreshAll() {
  load()
  loadWindows()
}

onMounted(refreshAll)
</script>

<template>
  <div class="devenv-page">
    <el-card shadow="never">
      <template #header>
        <div class="head">
          <span>环境变量</span>
          <el-button size="small" :loading="loading || winLoading" @click="refreshAll">刷新</el-button>
        </div>
      </template>

      <el-tabs v-model="tab">
        <el-tab-pane :label="`项目变量（可编辑，${projectCount}）`" name="project">
          <div class="bar">
            <el-button size="small" type="primary" @click="openDialog()">新增变量</el-button>
            <span class="tip">保存在面板数据库，执行命令时注入；同名时优先使用这里的值。</span>
          </div>
          <el-table :data="list" v-loading="loading" max-height="520" style="width: 100%"
                    empty-text="还没有配置项目变量">
            <el-table-column prop="name" label="变量名" width="220"></el-table-column>
            <el-table-column prop="value" label="值" min-width="260" show-overflow-tooltip></el-table-column>
            <el-table-column prop="description" label="说明" min-width="180"></el-table-column>
            <el-table-column prop="updatedAt" label="更新时间" width="170"></el-table-column>
            <el-table-column label="操作" width="140" fixed="right">
              <template #default="{ row }">
                <el-button link type="primary" @click="openDialog(row)">编辑</el-button>
                <el-button link type="danger" @click="remove(row)">删除</el-button>
              </template>
            </el-table-column>
          </el-table>
        </el-tab-pane>

        <el-tab-pane :label="`Windows 用户变量（${windows.user.length}）`" name="user">
          <div class="bar"><span class="tip">来自注册表 HKCU\Environment，只读。</span></div>
          <div class="path-title">Path（{{ windows.userPath.length }} 项）</div>
          <div v-if="!windows.userPath.length" class="tip">没有 Path 变量</div>
          <div v-else class="path-list">
            <div v-for="(item, i) in windows.userPath" :key="'up' + i" class="path-item">
              <span class="path-index">{{ i + 1 }}</span><code>{{ item }}</code>
            </div>
          </div>
          <el-table :data="windows.user" v-loading="winLoading" max-height="420" style="width: 100%; margin-top: 12px">
            <el-table-column prop="name" label="变量名" width="240"></el-table-column>
            <el-table-column prop="value" label="值" min-width="360" show-overflow-tooltip></el-table-column>
          </el-table>
        </el-tab-pane>

        <el-tab-pane :label="`Windows 系统变量（${windows.system.length}）`" name="system">
          <div class="bar"><span class="tip">来自注册表 HKLM\...\Environment，只读。</span></div>
          <div class="path-title">Path（{{ windows.systemPath.length }} 项）</div>
          <div v-if="!windows.systemPath.length" class="tip">没有 Path 变量</div>
          <div v-else class="path-list">
            <div v-for="(item, i) in windows.systemPath" :key="'sp' + i" class="path-item">
              <span class="path-index">{{ i + 1 }}</span><code>{{ item }}</code>
            </div>
          </div>
          <el-table :data="windows.system" v-loading="winLoading" max-height="420" style="width: 100%; margin-top: 12px">
            <el-table-column prop="name" label="变量名" width="240"></el-table-column>
            <el-table-column prop="value" label="值" min-width="360" show-overflow-tooltip></el-table-column>
          </el-table>
        </el-tab-pane>
      </el-tabs>

      <div v-if="windows.error" class="tip" style="margin-top: 10px">读取 Windows 变量失败：{{ windows.error }}</div>
    </el-card>

    <el-dialog v-model="dialog" :title="form.original ? '编辑环境变量' : '新增环境变量'" width="540px">
      <el-form label-width="90px">
        <el-form-item label="变量名">
          <el-input v-model="form.name" :disabled="!!form.original" placeholder="例如 FLUTTER_PATH"></el-input>
        </el-form-item>
        <el-form-item label="值">
          <el-input v-model="form.value" placeholder="例如 C:\flutter\bin\flutter.bat"></el-input>
        </el-form-item>
        <el-form-item label="说明">
          <el-input v-model="form.description" placeholder="可选"></el-input>
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="dialog = false">取消</el-button>
        <el-button type="primary" :loading="saving" @click="save">保存</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<style scoped>
.devenv-page .head { display: flex; align-items: center; justify-content: space-between; }
.devenv-page .bar { display: flex; align-items: center; gap: 10px; margin-bottom: 10px; flex-wrap: wrap; }
.devenv-page .tip { color: #909399; font-size: 12px; }
.devenv-page .path-title { font-weight: 600; margin: 6px 0; }
.devenv-page .path-list { max-height: 260px; overflow: auto; border: 1px solid #ebeef5; border-radius: 8px; }
.devenv-page .path-item { display: flex; align-items: center; gap: 8px; padding: 4px 10px; border-bottom: 1px solid #f5f7fa; }
.devenv-page .path-item:last-child { border-bottom: none; }
.devenv-page .path-item code { font-size: 12px; word-break: break-all; }
.devenv-page .path-index { color: #c0c4cc; font-size: 12px; min-width: 22px; text-align: right; }
</style>