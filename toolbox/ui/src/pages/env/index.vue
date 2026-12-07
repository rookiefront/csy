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
const platform = ref('')
const pathSeparator = ref(';')

// 命令行代理：和「代理管理」页共用同一份代理配置（每个开发环境单独选）
const proxies = ref([])
const modules = ref([])
const proxyLoading = ref(false)
const proxyError = ref('')
const proxySaving = ref('')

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
      platform.value = res.data?.platform || ''
      pathSeparator.value = res.data?.pathSeparator || ';'
    }
  } catch (e) {
    windows.value.error = e.message || String(e)
  } finally {
    winLoading.value = false
  }
}

async function loadProxy() {
  proxyLoading.value = true
  proxyError.value = ''
  try {
    const res = await request({ url: '/api/toolbox/proxy/list' })
    if (res.code !== 200) {
      proxyError.value = res.msg || '读取代理配置失败'
      return
    }
    proxies.value = res.data?.proxies || []
    modules.value = res.data?.modules || []
  } catch (e) {
    proxyError.value = e.message || String(e)
  } finally {
    proxyLoading.value = false
  }
}

async function bindProxy(module, proxyId) {
  proxySaving.value = module
  try {
    const res = await request({
      url: '/api/toolbox/proxy/module',
      method: 'post',
      data: { module, proxyId: proxyId || '' },
    })
    if (res.code !== 200) {
      ElMessage.error(res.msg || '保存失败')
      return
    }
    const hit = modules.value.find(m => m.key === module)
    if (hit) hit.proxyId = proxyId || ''
    ElMessage.success('已保存')
  } catch (e) {
    ElMessage.error('保存失败：' + (e.message || e))
  } finally {
    proxySaving.value = ''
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

async function copyPath(paths) {
  const text = (paths || []).join(pathSeparator.value || ';')
  try {
    await navigator.clipboard.writeText(text)
    ElMessage.success('Path 已复制')
  } catch (e) {
    const textarea = document.createElement('textarea')
    textarea.value = text
    document.body.appendChild(textarea)
    textarea.select()
    document.execCommand('copy')
    document.body.removeChild(textarea)
    ElMessage.success('Path 已复制')
  }
}

function refreshAll() {
  load()
  loadWindows()
  loadProxy()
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

        <el-tab-pane name="user">
          <template #label>
            <span>Windows 用户变量（{{ windows.user.length }}） <el-tag size="small" type="info">只读</el-tag></span>
          </template>
          <div class="bar"><span class="tip">来自注册表 HKCU\Environment，只读，不做修改。</span></div>

          <div class="path-section">
            <div class="path-head">
              <div class="path-title">
                Path
                <el-tag size="small" type="warning">共 {{ windows.userPath.length }} 项</el-tag>
              </div>
              <el-button link type="primary" size="small" @click="copyPath(windows.userPath)">复制全部</el-button>
            </div>
            <div v-if="!windows.userPath.length" class="tip">没有 Path 变量</div>
            <div v-else class="path-list">
              <div v-for="(item, i) in windows.userPath" :key="'up' + i" class="path-item">
                <span class="path-index">{{ i + 1 }}</span><code>{{ item }}</code>
              </div>
            </div>
          </div>

          <div class="path-title" style="margin: 14px 0 8px">其他用户变量</div>
          <el-table :data="windows.user" v-loading="winLoading" max-height="420" style="width: 100%"
                    empty-text="没有读取到用户变量">
            <el-table-column prop="name" label="变量名" width="240"></el-table-column>
            <el-table-column prop="value" label="值" min-width="360" show-overflow-tooltip></el-table-column>
          </el-table>
        </el-tab-pane>

        <el-tab-pane name="system">
          <template #label>
            <span>Windows 系统变量（{{ windows.system.length }}） <el-tag size="small" type="info">只读</el-tag></span>
          </template>
          <div class="bar"><span class="tip">来自注册表 HKLM\SYSTEM\CurrentControlSet\Control\Session Manager\Environment，只读，不做修改。</span></div>

          <div class="path-section">
            <div class="path-head">
              <div class="path-title">
                Path
                <el-tag size="small" type="warning">共 {{ windows.systemPath.length }} 项</el-tag>
              </div>
              <el-button link type="primary" size="small" @click="copyPath(windows.systemPath)">复制全部</el-button>
            </div>
            <div v-if="!windows.systemPath.length" class="tip">没有 Path 变量</div>
            <div v-else class="path-list">
              <div v-for="(item, i) in windows.systemPath" :key="'sp' + i" class="path-item">
                <span class="path-index">{{ i + 1 }}</span><code>{{ item }}</code>
              </div>
            </div>
          </div>

          <div class="path-title" style="margin: 14px 0 8px">其他系统变量</div>
          <el-table :data="windows.system" v-loading="winLoading" max-height="420" style="width: 100%"
                    empty-text="没有读取到系统变量">
            <el-table-column prop="name" label="变量名" width="240"></el-table-column>
            <el-table-column prop="value" label="值" min-width="360" show-overflow-tooltip></el-table-column>
          </el-table>
        </el-tab-pane>

        <el-tab-pane name="proxy">
          <template #label>
            <span>全局代理 <el-tag size="small" type="info">命令行</el-tag></span>
          </template>
          <div class="bar">
            <span class="tip">
              只注入到本面板执行的本地命令（Java / Flutter / 安卓工具、JDK 下载），不改系统环境变量。
              这里用的是「代理管理」页保存的同一份代理记录，每个开发环境单独选择。
            </span>
          </div>

          <div v-if="proxyError" class="tip">读取代理配置失败：{{ proxyError }}</div>
          <template v-else>
            <el-table :data="modules" v-loading="proxyLoading" style="width: 100%"
                      empty-text="当前面板没有可分配代理的模块">
              <el-table-column prop="label" label="模块" width="220"></el-table-column>
              <el-table-column label="代理" min-width="320">
                <template #default="{ row }">
                  <el-select :model-value="row.proxyId" placeholder="不使用代理" clearable style="width: 100%"
                             :loading="proxySaving === row.key"
                             @update:model-value="(val) => bindProxy(row.key, val || '')">
                    <el-option label="不使用代理" value=""></el-option>
                    <el-option v-for="p in proxies" :key="p.id" :label="p.name" :value="p.id"></el-option>
                  </el-select>
                </template>
              </el-table-column>
            </el-table>
            <div class="bar" style="margin-top: 10px">
              <span class="tip">还没有代理记录？去</span>
              <router-link to="/proxy" class="nav-link">代理管理</router-link>
              <span class="tip">新增 / 编辑。</span>
            </div>
          </template>
        </el-tab-pane>
      </el-tabs>

      <div v-if="platform && platform !== 'windows'" class="tip" style="margin-top: 10px">
        当前系统是 {{ platform }}，没有 Windows 用户/系统变量。
      </div>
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
.devenv-page .path-section { margin-bottom: 4px; }
.devenv-page .path-head { display: flex; align-items: center; justify-content: space-between; gap: 10px; }
.devenv-page .path-title { font-weight: 600; margin: 6px 0; }
.devenv-page .path-list { max-height: 260px; overflow: auto; border: 1px solid #ebeef5; border-radius: 8px; }
.devenv-page .path-item { display: flex; align-items: center; gap: 8px; padding: 4px 10px; border-bottom: 1px solid #f5f7fa; }
.devenv-page .path-item:last-child { border-bottom: none; }
.devenv-page .path-item code { font-size: 12px; word-break: break-all; }
.devenv-page .path-index { color: #c0c4cc; font-size: 12px; min-width: 22px; text-align: right; }
.devenv-page .nav-link { color: #409eff; font-size: 12px; text-decoration: none; }
.devenv-page .nav-link:hover { text-decoration: underline; }
</style>
