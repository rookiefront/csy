<script setup>
import { onMounted, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import request from '../../request'

const loading = ref(false)
const proxies = ref([])
const modules = ref([])
const dialog = ref(false)
const saving = ref(false)
const form = reactive({ id: '', name: '', httpProxy: '', httpsProxy: '', noProxy: '', username: '', password: '' })

// 系统全局代理（写 Windows 系统代理 + 系统环境变量）
const globalStatus = reactive({ enabled: false, server: '', override: '', httpProxy: '', httpsProxy: '', noProxy: '' })
const globalProxyId = ref('')
const globalLoading = ref(false)

async function loadGlobal() {
  try {
    const res = await request({ url: '/api/toolbox/proxy/global' })
    if (res.code !== 200) return
    Object.assign(globalStatus, res.data?.status || {})
    globalProxyId.value = res.data?.proxyId || ''
  } catch (e) {
    // 读不到不影响手动操作
  }
}

async function applyGlobal(row) {
  try {
    await ElMessageBox.confirm(
      `把「${row.name}」设为系统全局代理？会写入所有已登录用户的 Internet 设置和系统环境变量，新开的浏览器/程序生效。`,
      '设为全局代理',
      { type: 'warning', confirmButtonText: '设为全局', cancelButtonText: '取消' },
    )
  } catch (e) {
    return
  }
  globalLoading.value = true
  try {
    const res = await request({ url: '/api/toolbox/proxy/global', method: 'post', data: { id: row.id } })
    if (res.code !== 200) {
      ElMessage.error(res.msg || '设置失败')
      return
    }
    ElMessage.success(res.data?.message || '已设为全局代理')
    await loadGlobal()
  } catch (e) {
    ElMessage.error('设置失败：' + (e.message || e))
  } finally {
    globalLoading.value = false
  }
}

async function disableGlobal() {
  globalLoading.value = true
  try {
    const res = await request({ url: '/api/toolbox/proxy/global/disable', method: 'post', data: {} })
    if (res.code !== 200) {
      ElMessage.error(res.msg || '关闭失败')
      return
    }
    ElMessage.success(res.data?.message || '已关闭全局代理')
    await loadGlobal()
  } catch (e) {
    ElMessage.error('关闭失败：' + (e.message || e))
  } finally {
    globalLoading.value = false
  }
}

async function load() {
  loading.value = true
  try {
    const res = await request({ url: '/api/toolbox/proxy/list' })
    if (res.code !== 200) {
      ElMessage.error(res.msg || '读取代理失败')
      return
    }
    proxies.value = res.data?.proxies || []
    modules.value = res.data?.modules || []
    await loadGlobal()
  } catch (e) {
    ElMessage.error('读取代理失败：' + (e.message || e))
  } finally {
    loading.value = false
  }
}

function openDialog(row) {
  form.id = row?.id || ''
  form.name = row?.name || ''
  form.httpProxy = row?.httpProxy || ''
  form.httpsProxy = row?.httpsProxy || ''
  form.noProxy = row?.noProxy || ''
  form.username = row?.username || ''
  form.password = row?.password || ''
  dialog.value = true
}

async function save() {
  if (!form.name.trim()) {
    ElMessage.warning('代理名称必填')
    return
  }
  saving.value = true
  try {
    const res = await request({ url: '/api/toolbox/proxy/save', method: 'post', data: { ...form } })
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
    await ElMessageBox.confirm(`删除代理「${row.name}」？用到它的模块会自动变回「不使用代理」。`, '删除', { type: 'warning' })
  } catch (e) {
    return
  }
  try {
    const res = await request({ url: '/api/toolbox/proxy/delete', method: 'post', data: { id: row.id } })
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

async function bind(module, proxyId) {
  try {
    const res = await request({ url: '/api/toolbox/proxy/module', method: 'post', data: { module, proxyId } })
    if (res.code !== 200) {
      ElMessage.error(res.msg || '保存失败')
      return
    }
    const hit = modules.value.find(m => m.key === module)
    if (hit) hit.proxyId = proxyId
    ElMessage.success('已保存')
  } catch (e) {
    ElMessage.error('保存失败：' + (e.message || e))
  }
}

function fillDefault() {
  form.httpProxy = 'http://127.0.0.1:7890'
  form.httpsProxy = 'http://127.0.0.1:7890'
  form.noProxy = 'localhost,127.0.0.1'
}

function hasURLAuth(raw) {
  try {
    return !!new URL(raw).username
  } catch (e) {
    return false
  }
}

onMounted(load)
</script>

<template>
  <div class="devenv-page">
    <el-card shadow="never" style="margin-bottom: 14px">
      <template #header>
        <div class="head">
          <span>系统全局代理</span>
          <el-button size="small" type="danger" plain :loading="globalLoading" :disabled="!globalStatus.enabled"
                     @click="disableGlobal">关闭全局代理</el-button>
        </div>
      </template>
      <div class="tip">
        当前：
        <b :style="{ color: globalStatus.enabled ? '#67c23a' : '#909399' }">
          {{ globalStatus.enabled ? '已开启' : '未开启' }}
        </b>
        <span v-if="globalStatus.enabled" style="margin-left: 10px">
          {{ globalStatus.server || (globalStatus.httpProxy + ' / ' + globalStatus.httpsProxy) }}
          <span v-if="globalStatus.override">· 例外：{{ globalStatus.override }}</span>
        </span>
        <span style="margin-left: 10px; color: #c0c4cc">
          写入 Windows 系统代理（每个已登录用户）+ 系统环境变量；新开程序生效。
        </span>
      </div>
    </el-card>

    <el-card shadow="never" v-loading="loading">
      <template #header>
        <div class="head">
          <span>代理管理</span>
          <span class="actions">
            <el-button size="small" type="primary" @click="openDialog()">新增代理</el-button>
            <el-button size="small" :loading="loading" @click="load">刷新</el-button>
          </span>
        </div>
      </template>

      <el-alert type="info" :closable="false" show-icon style="margin-bottom: 12px">
        这里配的是「命令行代理」：只注入到面板执行的命令（java / flutter / android 工具）和 JDK 下载，不改系统环境变量。
      </el-alert>

      <el-table :data="proxies" style="width: 100%" empty-text="还没有代理，点右上角「新增代理」">
        <el-table-column prop="name" label="名称" width="160"></el-table-column>
        <el-table-column prop="httpProxy" label="HTTP_PROXY" min-width="210" show-overflow-tooltip></el-table-column>
        <el-table-column prop="httpsProxy" label="HTTPS_PROXY" min-width="210" show-overflow-tooltip></el-table-column>
        <el-table-column prop="noProxy" label="NO_PROXY" min-width="180" show-overflow-tooltip></el-table-column>
        <el-table-column label="认证" width="110">
          <template #default="{ row }">
            <el-tag v-if="row.username" size="small" type="success">{{ row.username }}</el-tag>
            <el-tag v-else-if="hasURLAuth(row.httpProxy) || hasURLAuth(row.httpsProxy)" size="small" type="warning">地址内</el-tag>
            <span v-else style="color: #c0c4cc">无</span>
          </template>
        </el-table-column>
        <el-table-column label="操作" width="210" fixed="right">
          <template #default="{ row }">
            <el-button link type="success" :loading="globalLoading" @click="applyGlobal(row)">设为全局</el-button>
            <el-button link type="primary" @click="openDialog(row)">编辑</el-button>
            <el-button link type="danger" @click="remove(row)">删除</el-button>
          </template>
        </el-table-column>
      </el-table>
    </el-card>

    <el-card shadow="never" style="margin-top: 14px">
      <template #header><span>模块使用哪个代理</span></template>
      <el-table :data="modules" style="width: 100%">
        <el-table-column prop="label" label="模块" width="220"></el-table-column>
        <el-table-column label="代理" min-width="320">
          <template #default="{ row }">
            <el-select :model-value="row.proxyId" placeholder="不使用代理" clearable style="width: 100%"
                       @update:model-value="(val) => bind(row.key, val || '')">
              <el-option label="不使用代理" value=""></el-option>
              <el-option v-for="p in proxies" :key="p.id" :label="p.name" :value="p.id"></el-option>
            </el-select>
          </template>
        </el-table-column>
      </el-table>
      <div class="tip">选「不使用代理」= 这个模块的命令直连；JDK 下载也会按这里选的代理走。</div>
    </el-card>

    <el-dialog v-model="dialog" :title="form.id ? '编辑代理' : '新增代理'" width="560px">
      <el-form label-width="104px">
        <el-form-item label="名称">
          <el-input v-model="form.name" placeholder="例如 本机 Clash"></el-input>
        </el-form-item>
        <el-form-item label="HTTP_PROXY">
          <el-input v-model="form.httpProxy" placeholder="http://127.0.0.1:7890"></el-input>
        </el-form-item>
        <el-form-item label="HTTPS_PROXY">
          <el-input v-model="form.httpsProxy" placeholder="http://127.0.0.1:7890"></el-input>
        </el-form-item>
        <el-form-item label="NO_PROXY">
          <el-input v-model="form.noProxy" placeholder="localhost,127.0.0.1,192.168.0.0/16"></el-input>
        </el-form-item>
        <el-form-item label="账号">
          <el-input v-model="form.username" placeholder="代理认证用户名，没有就留空"></el-input>
        </el-form-item>
        <el-form-item label="密码">
          <el-input v-model="form.password" type="password" show-password placeholder="代理认证密码，没有就留空"></el-input>
        </el-form-item>
        <el-form-item>
          <el-button size="small" @click="fillDefault">填入本机 7890</el-button>
          <span class="tip" style="margin-left: 10px">
            账号密码会拼进 HTTP_PROXY / HTTPS_PROXY；地址里已经带 user:pass 的以地址为准。
            Windows 系统全局代理不支持认证，只对命令行生效。
          </span>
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
.devenv-page .actions { display: flex; gap: 8px; }
.devenv-page .tip { color: #909399; font-size: 12px; margin-top: 8px; }
</style>