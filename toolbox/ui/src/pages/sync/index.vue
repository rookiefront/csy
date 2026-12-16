<script setup>
// 远程同步：远端主机管理 + 把本地目录推到远端（或拉回来），
// 增量逻辑和接口都在 csy 的 csy_remote_sync_util / toolbox 里。
import { computed, onMounted, onUnmounted, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import request from '../../request'

// ---------------- 远端主机 ----------------
const hosts = ref([])
const hostsLoading = ref(false)
const dialog = ref(false)
const saving = ref(false)
const editing = ref('')
const form = reactive({
  name: '', host: '', port: 22, user: 'root',
  password: '', privateKey: '', passphrase: '', knownHosts: '', timeoutSec: 15, remark: '',
})

async function loadHosts() {
  hostsLoading.value = true
  try {
    const res = await request({ url: 'api/sync/hosts' })
    if (res.code !== 200) {
      ElMessage.error(res.msg || '读取远端主机失败')
      return
    }
    hosts.value = res.data?.list || []
    if (!run.host && hosts.value.length) run.host = hosts.value[0].name
  } catch (e) {
    ElMessage.error('读取远端主机失败：' + (e.message || e))
  } finally {
    hostsLoading.value = false
  }
}

function openDialog(row) {
  editing.value = row ? row.name : ''
  Object.assign(form, {
    name: row?.name || '', host: row?.host || '', port: row?.port || 22, user: row?.user || 'root',
    password: '', privateKey: row?.privateKey || '', passphrase: '',
    knownHosts: row?.knownHosts || '', timeoutSec: row?.timeoutSec || 15, remark: row?.remark || '',
  })
  dialog.value = true
}

async function saveHost() {
  if (!form.name.trim()) {
    ElMessage.warning('名称必填')
    return
  }
  if (!form.host.trim()) {
    ElMessage.warning('远端地址必填')
    return
  }
  saving.value = true
  try {
    const res = await request({ url: 'api/sync/hosts/save', method: 'post', data: { ...form } })
    if (res.code !== 200) {
      ElMessage.error(res.msg || '保存失败')
      return
    }
    ElMessage.success('已保存')
    dialog.value = false
    hosts.value = res.data?.hosts || []
    if (!run.host && hosts.value.length) run.host = hosts.value[0].name
  } catch (e) {
    ElMessage.error('保存失败：' + (e.message || e))
  } finally {
    saving.value = false
  }
}

async function removeHost(row) {
  try {
    await ElMessageBox.confirm(`删除远端主机 ${row.name}？`, '删除', { type: 'warning' })
  } catch (e) {
    return
  }
  try {
    const res = await request({ url: 'api/sync/hosts/delete', method: 'post', data: { name: row.name } })
    if (res.code !== 200) {
      ElMessage.error(res.msg || '删除失败')
      return
    }
    ElMessage.success('已删除')
    hosts.value = res.data?.hosts || []
    if (run.host === row.name) run.host = hosts.value[0]?.name || ''
  } catch (e) {
    ElMessage.error('删除失败：' + (e.message || e))
  }
}

// ---------------- 同步任务 ----------------
const run = reactive({
  host: '', direction: 'push', localDir: '', remoteDir: '',
  ignore: '*.log\ntmp/**\nnode_modules\n.git',
  delete: false, force: false, dryRun: true, concurrency: 4,
})
const starting = ref(false)
const stopping = ref(false)

const status = reactive({
  running: false, state: 'idle', host: '', direction: 'push',
  localDir: '', remoteDir: '', dryRun: false,
  phase: '', path: '', index: 0, total: 0, bytes: 0, totalBytes: 0,
  uploaded: 0, downloaded: 0, skipped: 0, deleted: 0, error: '', startedAt: '', finishedAt: '',
  log: [], files: [],
})
let timer = null

const stateText = computed(() => ({
  idle: '未开始', scanning: '扫描中', syncing: '同步中',
  deleting: '删除中', done: '完成', canceled: '已取消', error: '失败',
}[status.state] || status.state))

const stateTag = computed(() => {
  if (status.state === 'done') return 'success'
  if (status.state === 'error') return 'danger'
  if (status.state === 'canceled') return 'info'
  if (status.running) return 'warning'
  return 'info'
})

const directionText = computed(() => ({
  push: '本地 → 远端', pull: '远端 → 本地', both: '双向',
}[status.direction] || status.direction))

const percent = computed(() => (status.total > 0 ? Math.min(100, Math.round((status.index * 100) / status.total)) : 0))

function humanBytes(n) {
  if (!n) return '0 B'
  const units = ['B', 'KB', 'MB', 'GB', 'TB']
  let value = n
  let i = 0
  while (value >= 1024 && i < units.length - 1) {
    value /= 1024
    i++
  }
  return (i === 0 ? value : value.toFixed(1)) + ' ' + units[i]
}

function applyStatus(data) {
  if (!data) return
  Object.assign(status, data)
  status.log = data.log || []
  status.files = data.files || []
}

async function loadStatus() {
  try {
    const res = await request({ url: 'api/sync/status' })
    if (res.code !== 200) return
    const wasRunning = status.running
    applyStatus(res.data)
    if (status.running && !timer) startWatch()
    if (!status.running && timer) stopWatch()
    if (wasRunning && !status.running) {
      if (status.state === 'done') ElMessage.success('同步完成')
      else if (status.state === 'canceled') ElMessage.info('已取消')
      else if (status.state === 'error') ElMessage.error(status.error || '同步失败')
    }
  } catch (e) {
    // 轮询失败不打扰，下一轮再试
  }
}

function startWatch() {
  if (timer) return
  timer = setInterval(loadStatus, 800)
}

function stopWatch() {
  if (!timer) return
  clearInterval(timer)
  timer = null
}

async function startSync() {
  if (!run.host) {
    ElMessage.warning('先新增一台远端主机')
    return
  }
  if (!run.localDir.trim() || !run.remoteDir.trim()) {
    ElMessage.warning('本地目录和远端目录都要填')
    return
  }
  if (run.delete && !run.dryRun && run.direction !== 'both') {
    try {
      await ElMessageBox.confirm('勾了「删除目标端多出来的文件」，会真的删远端/本地文件，确定？', '小心', { type: 'warning' })
    } catch (e) {
      return
    }
  }
  starting.value = true
  try {
    const ignore = run.ignore.split(/[\n,]/).map(s => s.trim()).filter(Boolean)
    const res = await request({
      url: 'api/sync/run',
      method: 'post',
      data: {
        host: run.host, direction: run.direction,
        localDir: run.localDir.trim(), remoteDir: run.remoteDir.trim(),
        ignore, delete: run.delete, force: run.force, dryRun: run.dryRun,
        concurrency: Number(run.concurrency) || 4,
      },
    })
    if (res.code !== 200) {
      ElMessage.error(res.msg || '启动同步失败')
      return
    }
    applyStatus(res.data)
    startWatch()
  } catch (e) {
    ElMessage.error('启动同步失败：' + (e.message || e))
  } finally {
    starting.value = false
  }
}

async function stopSync() {
  stopping.value = true
  try {
    const res = await request({ url: 'api/sync/stop', method: 'post' })
    if (res.code !== 200) {
      ElMessage.error(res.msg || '取消失败')
      return
    }
    applyStatus(res.data)
  } catch (e) {
    ElMessage.error('取消失败：' + (e.message || e))
  } finally {
    stopping.value = false
  }
}

onMounted(async () => {
  await loadHosts()
  await loadStatus()
})

onUnmounted(stopWatch)
</script>

<template>
  <div class="devenv-page">
    <el-card shadow="never" style="margin-bottom: 14px">
      <template #header>
        <div class="head">
          <span>远端主机</span>
          <span class="actions">
            <el-button size="small" type="primary" @click="openDialog()">新增主机</el-button>
            <el-button size="small" :loading="hostsLoading" @click="loadHosts">刷新</el-button>
          </span>
        </div>
      </template>

      <el-alert type="info" :closable="false" show-icon style="margin-bottom: 12px">
        走 SSH / SFTP，不要求远端装 rsync。密码和私钥二选一；只填私钥路径时，口令留空表示私钥没加密。
        主机指纹默认不校验（内网工具），要严格就填 knownHosts（公钥文件或 known_hosts 里那一行）。
      </el-alert>

      <el-table :data="hosts" v-loading="hostsLoading" style="width: 100%"
                empty-text="还没有远端主机，点右上角「新增主机」">
        <el-table-column prop="name" label="名称" width="150"></el-table-column>
        <el-table-column prop="host" label="地址" min-width="180">
          <template #default="{ row }">{{ row.host }}:{{ row.port || 22 }}</template>
        </el-table-column>
        <el-table-column prop="user" label="用户" width="130"></el-table-column>
        <el-table-column label="认证" width="150">
          <template #default="{ row }">
            <el-tag v-if="row.hasKey" size="small" type="success" style="margin-right: 6px">私钥</el-tag>
            <el-tag v-if="row.hasPassword" size="small" type="warning">密码</el-tag>
            <span v-if="!row.hasKey && !row.hasPassword" style="color: #f56c6c">未配置</span>
          </template>
        </el-table-column>
        <el-table-column prop="remark" label="备注" min-width="160" show-overflow-tooltip></el-table-column>
        <el-table-column label="操作" width="140" fixed="right">
          <template #default="{ row }">
            <el-button link type="primary" @click="openDialog(row)">编辑</el-button>
            <el-button link type="danger" @click="removeHost(row)">删除</el-button>
          </template>
        </el-table-column>
      </el-table>
    </el-card>

    <el-card shadow="never" style="margin-bottom: 14px">
      <template #header>
        <div class="head">
          <span>同步目录</span>
          <span class="actions">
            <el-button size="small" type="primary" :loading="starting" :disabled="status.running" @click="startSync">
              开始同步
            </el-button>
            <el-button size="small" type="danger" plain :loading="stopping" :disabled="!status.running" @click="stopSync">
              取消
            </el-button>
          </span>
        </div>
      </template>

      <el-form label-width="96px">
        <el-form-item label="远端主机">
          <el-select v-model="run.host" placeholder="选一台远端主机" style="width: 320px">
            <el-option v-for="h in hosts" :key="h.name" :label="`${h.name}（${h.host}）`" :value="h.name"></el-option>
          </el-select>
          <span class="tip" style="margin-left: 10px">没配主机就点上面「新增主机」</span>
        </el-form-item>
        <el-form-item label="方向">
          <el-radio-group v-model="run.direction">
            <el-radio-button label="push">本地 → 远端</el-radio-button>
            <el-radio-button label="pull">远端 → 本地</el-radio-button>
            <el-radio-button label="both">双向（新的赢）</el-radio-button>
          </el-radio-group>
        </el-form-item>
        <el-form-item :label="run.direction === 'push' ? '本地目录' : '拉到目录'">
          <el-input v-model="run.localDir" placeholder="例如 D:\\build\\app 或 H:\\cache\\dist"></el-input>
        </el-form-item>
        <el-form-item label="远端目录">
          <el-input v-model="run.remoteDir" placeholder="例如 /root/app（相对路径按登录用户家目录算）"></el-input>
        </el-form-item>
        <el-form-item label="忽略规则">
          <el-input v-model="run.ignore" type="textarea" :rows="3"
                    placeholder="一行一个：*.log（按文件名）、tmp/**（按相对路径）、build/（只匹配目录），# 开头是注释"></el-input>
        </el-form-item>
        <el-form-item label="选项">
          <el-checkbox v-model="run.dryRun">DryRun（只统计，不动文件）</el-checkbox>
          <el-checkbox v-model="run.force" :disabled="run.direction === 'both'">强制重传（不比大小 / 时间）</el-checkbox>
          <el-checkbox v-model="run.delete" :disabled="run.direction === 'both'">删除目标端多出来的文件</el-checkbox>
          <span style="margin-left: 16px">并发</span>
          <el-input-number v-model="run.concurrency" :min="1" :max="16" size="small" style="margin-left: 8px"></el-input-number>
        </el-form-item>
        <el-form-item v-if="run.direction === 'both'">
          <span class="tip">
            双向同步：两边各自缺的文件补到对面，同名文件比修改时间、新的覆盖旧的（时间一样但大小不同时以本地为准）。
            不做删除——「一边删了」不会传到另一边；「强制重传 / 删除多余」在双向里不生效。
          </span>
        </el-form-item>
        <el-form-item>
          <span class="tip">
            增量判断用「大小 + 修改时间（容差 1 秒）」；上传先写 .part 再改名，传一半断掉不会留坏文件。
            DryRun 先跑一遍看清楚要动哪些，再关掉真传。
          </span>
        </el-form-item>
      </el-form>
    </el-card>

    <el-card shadow="never">
      <template #header>
        <div class="head">
          <span>进度</span>
          <span class="actions">
            <el-tag size="small" :type="stateTag">{{ stateText }}</el-tag>
          </span>
        </div>
      </template>

      <div class="tip" v-if="status.startedAt">
        开始 {{ status.startedAt }}
        <span v-if="status.finishedAt">· 结束 {{ status.finishedAt }}</span>
        <span v-if="status.host"> · {{ status.host }}（{{ directionText }}）</span>
        <span v-if="status.dryRun" style="color: #e6a23c"> · DryRun</span>
      </div>
      <div class="tip" v-if="status.localDir">{{ status.localDir }} → {{ status.remoteDir }}</div>

      <el-progress v-if="status.running || status.state === 'done'" :percentage="percent" :stroke-width="14"
                   style="margin-top: 12px"></el-progress>

      <div class="tip" v-if="status.total > 0" style="margin-top: 6px">
        {{ status.index }} / {{ status.total }} 个文件 · {{ humanBytes(status.bytes) }}
        <span v-if="status.totalBytes"> / {{ humanBytes(status.totalBytes) }}</span>
        <span v-if="status.path" class="mono" style="margin-left: 10px">{{ status.path }}</span>
      </div>

      <div class="tip" v-if="status.state === 'done' || status.uploaded || status.downloaded || status.skipped || status.deleted">
        上传 <b>{{ status.uploaded }}</b> 个 · 下载 <b>{{ status.downloaded }}</b> 个
        · 跳过 <b>{{ status.skipped }}</b> 个 · 删除 <b>{{ status.deleted }}</b> 个
      </div>

      <div class="tip error" v-if="status.error">{{ status.error }}</div>

      <pre class="log" v-if="status.log.length">{{ status.log.join('\n') }}</pre>
    </el-card>

    <el-dialog v-model="dialog" :title="editing ? '编辑远端主机' : '新增远端主机'" width="600px">
      <el-form label-width="104px">
        <el-form-item label="名称">
          <el-input v-model="form.name" :disabled="!!editing" placeholder="页面里按名称选，例如 vbox"></el-input>
        </el-form-item>
        <el-form-item label="地址">
          <el-input v-model="form.host" placeholder="192.168.188.225"></el-input>
        </el-form-item>
        <el-form-item label="端口">
          <el-input-number v-model="form.port" :min="1" :max="65535"></el-input-number>
          <span class="tip" style="margin-left: 10px">默认 22</span>
        </el-form-item>
        <el-form-item label="用户">
          <el-input v-model="form.user" placeholder="root"></el-input>
        </el-form-item>
        <el-form-item label="密码">
          <el-input v-model="form.password" type="password" show-password
                    :placeholder="editing ? '留空 = 不修改' : '密码登录（和私钥二选一）'"></el-input>
        </el-form-item>
        <el-form-item label="私钥路径">
          <el-input v-model="form.privateKey" placeholder="D:\\keys\\id_rsa（私钥优先于密码）"></el-input>
        </el-form-item>
        <el-form-item label="私钥口令">
          <el-input v-model="form.passphrase" type="password" show-password
                    :placeholder="editing ? '留空 = 不修改' : '私钥有加密才填'"></el-input>
        </el-form-item>
        <el-form-item label="主机公钥">
          <el-input v-model="form.knownHosts" placeholder="公钥文件或 known_hosts 一行；留空 = 不校验"></el-input>
        </el-form-item>
        <el-form-item label="超时（秒）">
          <el-input-number v-model="form.timeoutSec" :min="1" :max="300"></el-input-number>
        </el-form-item>
        <el-form-item label="备注">
          <el-input v-model="form.remark" placeholder="随便写点什么"></el-input>
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="dialog = false">取消</el-button>
        <el-button type="primary" :loading="saving" @click="saveHost">保存</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<style scoped>
.devenv-page .head { display: flex; align-items: center; justify-content: space-between; }
.devenv-page .actions { display: flex; gap: 8px; }
.devenv-page .tip { color: #909399; font-size: 12px; margin-top: 8px; }
.devenv-page .tip.error { color: #f56c6c; }
.devenv-page .mono { font-family: ui-monospace, Consolas, monospace; }
.devenv-page .log {
  margin-top: 10px;
  max-height: 240px;
  overflow: auto;
  padding: 8px 10px;
  border-radius: 6px;
  background: #f7f8fa;
  color: #606266;
  font-size: 12px;
  line-height: 1.6;
  white-space: pre-wrap;
}
</style>
