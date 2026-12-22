<script setup>
// 远程同步：远端主机管理 + 把本地目录推到远端（或拉回来），
// 增量逻辑和接口都在 csy 的 csy_remote_sync_util / toolbox 里。
import { computed, nextTick, onMounted, onUnmounted, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import request from '../../request'
import EditableTable from '../../components/EditableTable.vue'

let uidSeed = 0
function uid() {
  uidSeed += 1
  return `r${Date.now().toString(36)}${uidSeed}`
}

// ---------------- 远端主机 ----------------
const hosts = ref([])
const hostsLoading = ref(false)
const probing = ref('')

const hostColumns = [
  { key: 'name', label: '名称', width: 140 },
  { key: 'host', label: '地址', minWidth: 180 },
  { key: 'port', label: '端口', width: 100 },
  { key: 'user', label: '用户', width: 110 },
  { key: 'auth', label: '认证', width: 130 },
]

const HOST_SNAP_FIELDS = [
  'name', 'host', 'port', 'user', 'password', 'privateKey', 'passphrase', 'knownHosts', 'timeoutSec', 'remark',
]

function hostSnap(row) {
  return JSON.stringify(HOST_SNAP_FIELDS.map(k => row?.[k] ?? ''))
}

function makeHostRow(h = {}, isNew = false, uidValue = '') {
  const row = {
    name: h.name || '',
    host: h.host || '',
    port: h.port || 22,
    user: h.user || 'root',
    password: '',
    privateKey: h.privateKey || '',
    passphrase: '',
    knownHosts: h.knownHosts || '',
    timeoutSec: h.timeoutSec || 15,
    remark: h.remark || '',
    hasPassword: !!h.hasPassword,
    hasKey: !!h.hasKey,
    _uid: uidValue || uid(),
    _new: isNew,
    _saving: false,
    _savePromise: null,
  }
  row._snap = hostSnap(row)
  return row
}

function newHostRow() {
  return makeHostRow({}, true)
}

async function loadHosts() {
  hostsLoading.value = true
  try {
    const res = await request({ url: 'api/sync/hosts' })
    if (res.code !== 200) {
      ElMessage.error(res.msg || '读取远端主机失败')
      return
    }
    const prev = new Map(hosts.value.map(h => [h.name, h]))
    hosts.value = (res.data?.list || []).map(h => makeHostRow(h, false, prev.get(h.name)?._uid))
  } catch (e) {
    ElMessage.error('读取远端主机失败：' + (e.message || e))
  } finally {
    hostsLoading.value = false
  }
}

function hostValid(row, warn) {
  if (!String(row.name || '').trim()) {
    if (warn) ElMessage.warning('名称必填')
    return false
  }
  if (!String(row.host || '').trim()) {
    if (warn) ElMessage.warning('远端地址必填')
    return false
  }
  return true
}

async function doSaveHostRow(row, opts = {}) {
  if (hostSnap(row) === row._snap) return hostValid(row, opts.warn)
  if (!hostValid(row, opts.warn)) return false
  row.name = String(row.name || '').trim()
  row.host = String(row.host || '').trim()
  row.user = String(row.user || '').trim() || 'root'
  row.port = Number(row.port) || 22
  row.timeoutSec = Number(row.timeoutSec) || 15
  row.privateKey = String(row.privateKey || '').trim()
  row.knownHosts = String(row.knownHosts || '').trim()
  row.remark = String(row.remark || '').trim()
  const payload = {
    name: row.name, host: row.host, port: row.port, user: row.user,
    password: row.password || '', privateKey: row.privateKey, passphrase: row.passphrase || '',
    knownHosts: row.knownHosts, timeoutSec: row.timeoutSec, remark: row.remark,
  }
  const savedSnap = hostSnap({ ...row, password: '', passphrase: '' })
  row._saving = true
  try {
    const res = await request({ url: 'api/sync/hosts/save', method: 'post', data: payload })
    if (res.code !== 200) {
      ElMessage.error(res.msg || '保存失败')
      return false
    }
    const saved = (res.data?.hosts || []).find(h => h.name === payload.name)
    if (saved) {
      row.hasPassword = !!saved.hasPassword
      row.hasKey = !!saved.hasKey
    }
    // 请求期间用户又改了密码就留着，等下一次失焦再存；没改就清空（后端留空 = 不修改）
    if (row.password === payload.password) row.password = ''
    if (row.passphrase === payload.passphrase) row.passphrase = ''
    if (row.name === payload.name) row._new = false
    row._snap = savedSnap
    return true
  } catch (e) {
    ElMessage.error('保存失败：' + (e.message || e))
    return false
  } finally {
    row._saving = false
  }
}

// 同一行的保存串行化：失焦保存还没回来时点「检测」/再次失焦，会等上一次完事再决定是否再存
async function saveHostRow(row, opts = {}) {
  while (row._savePromise) await row._savePromise
  const p = doSaveHostRow(row, opts)
  row._savePromise = p
  try {
    return await p
  } finally {
    if (row._savePromise === p) row._savePromise = null
  }
}

const probeVisible = ref(false)
const probe = reactive({
  ssh: false, sftp: false, fallback: false, transport: '', restricted: false, system: '', scp: false,
  servers: [], sshdSubsystem: '', error: '', hint: '',
})

async function probeHost(row) {
  if (!(await saveHostRow(row, { warn: true }))) return
  probing.value = row.name
  try {
    const res = await request({ url: 'api/sync/probe', method: 'post', data: { host: row.name } })
    if (res.code !== 200) {
      ElMessage.error(res.msg || '检测失败')
      return
    }
    Object.assign(probe, res.data)
    probe.servers = res.data?.servers || []
    probeVisible.value = true
  } catch (e) {
    ElMessage.error('检测失败：' + (e.message || e))
  } finally {
    probing.value = ''
  }
}

async function removeHost(row) {
  if (row._new) {
    hosts.value = hosts.value.filter(h => h._uid !== row._uid)
    return
  }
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
    hosts.value = hosts.value.filter(h => h._uid !== row._uid)
    ElMessage.success('已删除')
  } catch (e) {
    ElMessage.error('删除失败：' + (e.message || e))
  }
}

// ---------------- 常用任务（存多条，随时再跑） ----------------
const jobs = ref([])
const jobsLoading = ref(false)

const jobColumns = [
  { key: 'name', label: '任务名', width: 150 },
  { key: 'host', label: '远端主机', width: 130 },
  { key: 'direction', label: '方向', width: 135 },
  { key: 'mode', label: '方式', width: 95 },
  { key: 'localDir', label: '本地目录', minWidth: 180 },
  { key: 'remoteDir', label: '远端目录', minWidth: 180 },
  { key: 'last', label: '上次', width: 130 },
]

function parseIgnore(text) {
  return String(text || '').split(/[\n,]/).map(s => s.trim()).filter(Boolean)
}

function jobSnap(row) {
  return JSON.stringify([
    String(row?.name || '').trim(),
    row?.host || '',
    row?.direction || 'push',
    row?.mode || 'once',
    String(row?.localDir || '').trim(),
    String(row?.remoteDir || '').trim(),
    row?.ignoreText ?? '',
    !!row?.delete,
    !!row?.force,
    !!row?.dryRun,
    Number(row?.concurrency) || 4,
    Number(row?.pollSec) || 10,
  ])
}

function makeJobRow(j = {}, isNew = false, uidValue = '') {
  // 兼容老配置：direction=watch 等价于「双向 + 实时」
  const legacyWatch = j.direction === 'watch'
  const direction = legacyWatch ? 'both' : (j.direction || 'push')
  const mode = legacyWatch || j.mode === 'realtime' ? 'realtime' : 'once'
  const row = {
    name: j.name || '',
    host: j.host || '',
    direction,
    mode,
    localDir: j.localDir || '',
    remoteDir: j.remoteDir || '',
    ignoreText: Array.isArray(j.ignore) ? j.ignore.join('\n') : String(j.ignoreText ?? j.ignore ?? ''),
    delete: !!j.delete,
    force: !!j.force,
    dryRun: mode === 'realtime' ? false : !!j.dryRun,
    concurrency: j.concurrency || 4,
    pollSec: j.pollSec || 10,
    lastRunAt: j.lastRunAt || '',
    lastState: j.lastState || '',
    lastError: j.lastError || '',
    _uid: uidValue || uid(),
    _new: isNew,
    _origName: j.name || '',
    _saving: false,
    _savePromise: null,
  }
  row._snap = jobSnap(row)
  return row
}

function newJobRow() {
  return makeJobRow({
    host: hosts.value[0]?.name || '',
    direction: 'push',
    mode: 'once',
    ignore: ['*.log', 'tmp/**', 'node_modules', '.git'],
    dryRun: true,
    concurrency: 4,
    pollSec: 10,
  }, true)
}

async function loadJobs() {
  jobsLoading.value = true
  try {
    const res = await request({ url: 'api/sync/jobs' })
    if (res.code !== 200) {
      ElMessage.error(res.msg || '读取常用任务失败')
      return
    }
    const prev = new Map(jobs.value.filter(j => j.name).map(j => [j.name, j]))
    jobs.value = (res.data?.list || []).map(j => makeJobRow(j, false, prev.get(j.name)?._uid))
  } catch (e) {
    ElMessage.error('读取常用任务失败：' + (e.message || e))
  } finally {
    jobsLoading.value = false
  }
}

// 只刷新运行状态字段，不覆盖正在编辑的其他行
async function refreshJobStatuses() {
  try {
    const res = await request({ url: 'api/sync/jobs' })
    if (res.code !== 200) return
    const byName = new Map((res.data?.list || []).map(j => [j.name, j]))
    for (const row of jobs.value) {
      const hit = byName.get(row.name) || byName.get(row._origName)
      if (!hit) continue
      row.lastRunAt = hit.lastRunAt || ''
      row.lastState = hit.lastState || ''
      row.lastError = hit.lastError || ''
    }
  } catch (e) {
    // 刷新状态失败不影响编辑
  }
}

function jobValid(row, warn) {
  if (!String(row.name || '').trim()) {
    if (warn) ElMessage.warning('先给这套配置起个任务名（例如 app-docs），以后就按名字再跑')
    return false
  }
  if (!row.host) {
    if (warn) ElMessage.warning('先选一台远端主机')
    return false
  }
  if (!String(row.localDir || '').trim() || !String(row.remoteDir || '').trim()) {
    if (warn) ElMessage.warning('本地目录和远端目录都要填')
    return false
  }
  return true
}

async function doSaveJobRow(row, opts = {}) {
  if (jobSnap(row) === row._snap) return jobValid(row, opts.warn)
  if (!jobValid(row, opts.warn)) return false
  row.name = String(row.name || '').trim()
  row.host = String(row.host || '').trim()
  row.direction = row.direction || 'push'
  row.mode = row.mode === 'realtime' ? 'realtime' : 'once'
  row.localDir = String(row.localDir || '').trim()
  row.remoteDir = String(row.remoteDir || '').trim()
  row.ignoreText = parseIgnore(row.ignoreText).join('\n')
  row.delete = !!row.delete
  row.force = !!row.force
  row.dryRun = !!row.dryRun
  row.concurrency = Number(row.concurrency) || 4
  row.pollSec = Number(row.pollSec) || 10
  if (row.mode === 'realtime') row.dryRun = false
  const payload = {
    name: row.name, host: row.host, direction: row.direction, mode: row.mode,
    localDir: row.localDir, remoteDir: row.remoteDir,
    ignore: parseIgnore(row.ignoreText),
    delete: row.delete, force: row.force, dryRun: row.dryRun,
    concurrency: row.concurrency, pollSec: row.pollSec,
  }
  const savedSnap = jobSnap(row)
  const oldName = row._origName || ''
  row._saving = true
  try {
    const res = await request({ url: 'api/sync/jobs/save', method: 'post', data: payload })
    if (res.code !== 200) {
      ElMessage.error(res.msg || '保存失败')
      return false
    }
    // 改了任务名：新名字存好后，把旧名字那条配置删掉
    if (oldName && oldName !== payload.name) {
      try {
        await request({ url: 'api/sync/jobs/delete', method: 'post', data: { name: oldName } })
      } catch (e) {
        // 旧配置删除失败不影响新配置
      }
    }
    const saved = (res.data?.list || []).find(j => j.name === payload.name)
    if (saved) {
      row.lastRunAt = saved.lastRunAt || row.lastRunAt
      row.lastState = saved.lastState || row.lastState
      row.lastError = saved.lastError || ''
    }
    if (row.name === payload.name) {
      row._origName = payload.name
      row._new = false
    }
    row._snap = savedSnap
    return true
  } catch (e) {
    ElMessage.error('保存失败：' + (e.message || e))
    return false
  } finally {
    row._saving = false
  }
}

async function saveJobRow(row, opts = {}) {
  while (row._savePromise) await row._savePromise
  const p = doSaveJobRow(row, opts)
  row._savePromise = p
  try {
    return await p
  } finally {
    if (row._savePromise === p) row._savePromise = null
  }
}

function onDirectionChange(row) {
  saveJobRow(row)
}

function onModeChange(row) {
  if (row.mode === 'realtime') row.dryRun = false
  saveJobRow(row)
}

// 直接跑存好的任务（先把行内改动保存了再开始）
async function startJob(row) {
  if (status.running) {
    ElMessage.warning('已经有一个同步任务在跑，先停掉它')
    return
  }
  if (!(await saveJobRow(row, { warn: true }))) return
  if (row.delete && !row.dryRun && row.direction !== 'both' && row.mode !== 'realtime') {
    try {
      await ElMessageBox.confirm('勾了「删除目标端多出来的文件」，会真的删远端/本地文件，确定？', '小心', { type: 'warning' })
    } catch (e) {
      return
    }
  }
  try {
    const res = await request({ url: 'api/sync/run', method: 'post', data: { name: row.name } })
    if (res.code !== 200) {
      ElMessage.error(res.msg || '启动失败')
      return
    }
    applyStatus(res.data)
    startWatch()
    refreshJobStatuses()
  } catch (e) {
    ElMessage.error('启动失败：' + (e.message || e))
  }
}

async function removeJob(row) {
  if (row._new || !row._origName) {
    jobs.value = jobs.value.filter(j => j._uid !== row._uid)
    return
  }
  try {
    await ElMessageBox.confirm(`删除常用任务 ${row._origName}？只删配置，不动任何文件`, '删除', { type: 'warning' })
  } catch (e) {
    return
  }
  try {
    const res = await request({ url: 'api/sync/jobs/delete', method: 'post', data: { name: row._origName } })
    if (res.code !== 200) {
      ElMessage.error(res.msg || '删除失败')
      return
    }
    jobs.value = jobs.value.filter(j => j._uid !== row._uid)
    ElMessage.success('已删除')
  } catch (e) {
    ElMessage.error('删除失败：' + (e.message || e))
  }
}

function jobStateText(s) {
  return ({
    running: '运行中', done: '完成', stopped: '已停止', canceled: '已取消', error: '失败', watching: '实时中',
  }[s] || s || '—')
}

function jobStateTag(s) {
  if (s === 'done' || s === 'watching') return 'success'
  if (s === 'error') return 'danger'
  if (s === 'running') return 'warning'
  return 'info'
}

// ---------------- 同步任务 ----------------
const stopping = ref(false)

const status = reactive({
  name: '', running: false, state: 'idle', host: '', direction: 'push', mode: 'once',
  localDir: '', remoteDir: '', dryRun: false,
  phase: '', path: '', index: 0, total: 0, bytes: 0, totalBytes: 0,
  uploaded: 0, downloaded: 0, skipped: 0, deleted: 0, passes: 0, lastPass: '', transport: '',
  error: '', startedAt: '', finishedAt: '',
  log: [], files: [],
})
let timer = null

// 日志弹窗（全屏）
const logVisible = ref(false)
const logBox = ref(null)

function scrollLog() {
  const el = logBox.value
  if (el) el.scrollTop = el.scrollHeight
}

function openLog() {
  logVisible.value = true
  nextTick(scrollLog)
}

// 这条任务是不是正在跑的那条（同一条任务才能就地「停止」）
function isJobRunning(row) {
  return !!(status.running && status.name && status.name === row.name)
}

// 列表里直接看进度 / 日志：进度和日志都在这一个弹窗里
function openJobLog(row) {
  if (status.name && status.name !== row.name) {
    ElMessage.info(`当前显示的是「${status.name}」最近一跑的进度和日志`)
  }
  openLog()
}

async function copyLog() {
  try {
    await navigator.clipboard.writeText(status.log.join('\n'))
    ElMessage.success('日志已复制')
  } catch (e) {
    ElMessage.error('复制失败，手动选中复制吧')
  }
}

const stateText = computed(() => ({
  idle: '未开始', scanning: '扫描中', syncing: '同步中',
  deleting: '删除中', done: '完成', canceled: '已取消', stopped: '已停止',
  watching: '实时同步中', error: '失败',
}[status.state] || status.state))

const stateTag = computed(() => {
  if (status.state === 'done') return 'success'
  if (status.state === 'watching') return 'success'
  if (status.state === 'error') return 'danger'
  if (status.state === 'canceled' || status.state === 'stopped') return 'info'
  if (status.running) return 'warning'
  return 'info'
})

const directionText = computed(() => directionOf(status.direction, status.mode))

function directionOf(d, mode) {
  if (d === 'watch') return '实时双向'
  const base = ({
    push: '本地 → 远端', pull: '远端 → 本地', both: '双向',
  }[d] || d || '—')
  if (mode === 'realtime') {
    return d === 'both' ? '实时双向' : base + '（实时）'
  }
  return base
}

function transportOf(kind) {
  return ({
    sftp: 'SFTP 子系统',
    'sftp-exec': '直接 exec sftp-server（sshd 的 sftp 子系统没开）',
    'ssh-exec': 'SSH 命令直连（远端没有 sftp 服务，和 Xftp 自动用 SCP 一个道理）',
  }[kind] || kind)
}

const isWatch = computed(() => status.mode === 'realtime' || status.direction === 'watch' ||
  status.state === 'watching' || (status.state === 'stopped' && status.passes > 0))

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
  if (logVisible.value) nextTick(scrollLog)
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
      else if (status.state === 'stopped') ElMessage.info('实时同步已停止')
      else if (status.state === 'error') ElMessage.error(status.error || '同步失败')
      refreshJobStatuses() // 列表里的「上次」状态跟着更新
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
  await loadJobs()
  await loadStatus()
})

onUnmounted(stopWatch)
</script>

<template>
  <div class="devenv-page">
    <el-card shadow="never" style="margin-bottom: 14px">
      <template #header>
        <div class="head">
          <span>远端主机（{{ hosts.length }}）</span>
          <span class="actions">
            <el-button size="small" :loading="hostsLoading" @click="loadHosts">刷新</el-button>
          </span>
        </div>
      </template>

      <el-alert type="info" :closable="false" show-icon style="margin-bottom: 12px">
        走 SSH / SFTP，不要求远端装 rsync。密码和私钥二选一；只填私钥路径时，口令留空表示私钥没加密。
        主机指纹默认不校验（内网工具），要严格就填 knownHosts（公钥文件或 known_hosts 里那一行）。
      </el-alert>
      <div class="tip" style="margin: 0 0 10px">
        直接改表格内容，离开输入框自动保存；点表头「操作」旁的 + 新增一台；点右侧箭头展开密码 / 私钥 / 备注等详细项。
      </div>

      <div v-loading="hostsLoading">
        <EditableTable
          v-model="hosts"
          :columns="hostColumns"
          row-key="_uid"
          :new-row="newHostRow"
          :actions-width="200"
          empty-text="还没有远端主机，点表头「操作」旁边的 + 新增一台"
          @remove="({ row }) => removeHost(row)"
        >
          <template #cell-name="{ row }">
            <el-input v-model="row.name" :disabled="!row._new" placeholder="例如 vbox"
                      @blur="saveHostRow(row)" />
          </template>
          <template #cell-host="{ row }">
            <el-input v-model="row.host" placeholder="192.168.188.225" @blur="saveHostRow(row)" />
          </template>
          <template #cell-port="{ row }">
            <el-input-number v-model="row.port" :min="1" :max="65535" controls-position="right"
                             style="width: 100%" @change="saveHostRow(row)" />
          </template>
          <template #cell-user="{ row }">
            <el-input v-model="row.user" placeholder="root" @blur="saveHostRow(row)" />
          </template>
          <template #cell-auth="{ row }">
            <el-tag v-if="row.hasKey" size="small" type="success" style="margin-right: 6px">私钥</el-tag>
            <el-tag v-if="row.hasPassword" size="small" type="warning">密码</el-tag>
            <span v-if="!row.hasKey && !row.hasPassword" style="color: #f56c6c">未配置</span>
          </template>
          <template #actions="{ row }">
            <el-button link type="success" :loading="!!row.name && probing === row.name" @click="probeHost(row)">检测</el-button>
            <span v-if="row._saving" class="tip" style="margin-top: 0">保存中…</span>
          </template>
          <template #expanded="{ row }">
            <div class="detail-grid">
              <label class="field">
                <span>密码</span>
                <el-input v-model="row.password" type="password" show-password
                          :placeholder="row._new ? '密码登录（和私钥二选一）' : '留空 = 不修改'"
                          @blur="saveHostRow(row)" />
              </label>
              <label class="field">
                <span>私钥路径</span>
                <el-input v-model="row.privateKey" placeholder="D:\keys\id_rsa（私钥优先于密码）"
                          @blur="saveHostRow(row)" />
              </label>
              <label class="field">
                <span>私钥口令</span>
                <el-input v-model="row.passphrase" type="password" show-password
                          :placeholder="row._new ? '私钥有加密才填' : '留空 = 不修改'"
                          @blur="saveHostRow(row)" />
              </label>
              <label class="field">
                <span>主机公钥</span>
                <el-input v-model="row.knownHosts" placeholder="公钥文件或 known_hosts 一行；留空 = 不校验"
                          @blur="saveHostRow(row)" />
              </label>
              <label class="field">
                <span>超时（秒）</span>
                <el-input-number v-model="row.timeoutSec" :min="1" :max="300" style="width: 100%"
                                 @change="saveHostRow(row)" />
              </label>
              <label class="field">
                <span>备注</span>
                <el-input v-model="row.remark" placeholder="随便写点什么" @blur="saveHostRow(row)" />
              </label>
            </div>
          </template>
        </EditableTable>
      </div>
    </el-card>

    <el-card shadow="never" style="margin-bottom: 14px">
      <template #header>
        <div class="head">
          <span>常用任务（{{ jobs.length }}）</span>
          <span class="actions">
            <el-button size="small" :loading="jobsLoading" @click="loadJobs">刷新</el-button>
          </span>
        </div>
      </template>
      <div class="tip" style="margin: 0 0 10px">
        直接改表格内容，离开输入框自动保存；点表头「操作」旁的 + 新增一条；点右侧箭头展开忽略规则、选项和说明。
      </div>

      <div v-loading="jobsLoading">
        <EditableTable
          v-model="jobs"
          :columns="jobColumns"
          row-key="_uid"
          :new-row="newJobRow"
          :actions-width="220"
          empty-text="还没有任务，点表头「操作」旁边的 + 新增一条"
          @remove="({ row }) => removeJob(row)"
        >
          <template #cell-name="{ row }">
            <el-input v-model="row.name" placeholder="例如 app-docs" @blur="saveJobRow(row)" />
          </template>
          <template #cell-host="{ row }">
            <el-select v-model="row.host" placeholder="选一台远端主机" style="width: 100%" @change="saveJobRow(row)">
              <el-option v-for="h in hosts" :key="h._uid" :label="h.name || '（未命名）'" :value="h.name"></el-option>
            </el-select>
          </template>
          <template #cell-direction="{ row }">
            <el-select v-model="row.direction" style="width: 100%" @change="onDirectionChange(row)">
              <el-option label="本地 → 远端" value="push"></el-option>
              <el-option label="远端 → 本地" value="pull"></el-option>
              <el-option label="双向" value="both"></el-option>
            </el-select>
          </template>
          <template #cell-mode="{ row }">
            <el-select v-model="row.mode" style="width: 100%" @change="onModeChange(row)">
              <el-option label="一次" value="once"></el-option>
              <el-option label="实时" value="realtime"></el-option>
            </el-select>
          </template>
          <template #cell-localDir="{ row }">
            <el-input v-model="row.localDir" placeholder="例如 D:\build\app"
                      :title="row.localDir" @blur="saveJobRow(row)" />
          </template>
          <template #cell-remoteDir="{ row }">
            <el-input v-model="row.remoteDir" placeholder="例如 /root/app"
                      :title="row.remoteDir" @blur="saveJobRow(row)" />
          </template>
          <template #cell-last="{ row }">
            <template v-if="row.lastState || isJobRunning(row)">
              <el-tag size="small" :type="jobStateTag(isJobRunning(row) ? 'running' : row.lastState)">
                {{ jobStateText(isJobRunning(row) ? 'running' : row.lastState) }}
              </el-tag>
              <div v-if="row.lastRunAt" class="tip" style="margin-top: 2px">{{ row.lastRunAt }}</div>
            </template>
            <span v-else class="tip" style="margin-top: 0">还没跑过</span>
          </template>
          <template #actions="{ row }">
            <el-button v-if="isJobRunning(row)" link type="danger" :loading="stopping" @click="stopSync">停止</el-button>
            <el-button v-else link type="success" :disabled="status.running" @click="startJob(row)">开始</el-button>
            <el-button link type="primary" @click="openJobLog(row)">日志</el-button>
            <span v-if="row._saving" class="tip" style="margin-top: 0">保存中…</span>
          </template>
          <template #expanded="{ row }">
            <div class="detail-grid">
              <label class="field span-2">
                <span>忽略规则</span>
                <el-input v-model="row.ignoreText" type="textarea" :rows="2"
                          placeholder="一行一个：*.log（按文件名）、tmp/**（按相对路径）、build/（只匹配目录），# 开头是注释"
                          @blur="saveJobRow(row)" />
              </label>
              <div class="field span-2">
                <span>选项</span>
                <div class="option-line">
                  <el-checkbox v-model="row.dryRun" :disabled="row.mode === 'realtime'"
                               @change="saveJobRow(row)">DryRun（只统计，不动文件）</el-checkbox>
                  <el-checkbox v-model="row.force" :disabled="row.mode === 'realtime' || row.direction === 'both'"
                               @change="saveJobRow(row)">强制重传（不比大小 / 时间）</el-checkbox>
                  <el-checkbox v-model="row.delete" :disabled="row.mode === 'realtime' || row.direction === 'both'"
                               @change="saveJobRow(row)">删除目标端多出来的文件</el-checkbox>
                  <span class="inline-label">并发</span>
                  <el-input-number v-model="row.concurrency" :min="1" :max="16" size="small"
                                   style="width: 100px" @change="saveJobRow(row)" />
                  <template v-if="row.mode === 'realtime'">
                    <span class="inline-label">轮询间隔（秒）</span>
                    <el-input-number v-model="row.pollSec" :min="2" :max="300" size="small"
                                     style="width: 100px" @change="saveJobRow(row)" />
                  </template>
                </div>
              </div>
              <template v-if="row.mode === 'realtime'">
                <div class="tip span-2" style="margin-top: 0">
                  <template v-if="row.direction === 'push'">
                    实时推送：本地文件一改就推（fsnotify 监听，改动合并 0.8 秒），并按轮询间隔做一次兜底检查。
                    会一直跑，直到点「停止」；断线自动重连。「DryRun / 强制重传 / 删除多余」在实时模式下不生效，
                    一边删了文件不会传到另一边。
                  </template>
                  <template v-else-if="row.direction === 'pull'">
                    实时拉取：远端没有 agent，按轮询间隔扫一遍把远端新文件和改动拉回本地。
                    会一直跑，直到点「停止」；断线自动重连。「DryRun / 强制重传 / 删除多余」在实时模式下不生效，
                    一边删了文件不会传到另一边。
                  </template>
                  <template v-else>
                    实时双向：本地文件一改就推（fsnotify 监听，改动合并 0.8 秒），远端按轮询间隔扫一遍把新文件拉回来。
                    会一直跑，直到点「停止」；断线自动重连。「DryRun / 强制重传 / 删除多余」在实时模式下不生效，
                    一边删了文件不会传到另一边。
                  </template>
                </div>
              </template>
              <template v-if="row.mode === 'once' && row.direction === 'both'">
                <div class="tip span-2" style="margin-top: 0">
                  双向同步：两边各自缺的文件补到对面，同名文件比修改时间、新的覆盖旧的（时间一样但大小不同时以本地为准）。
                  不做删除——「一边删了」不会传到另一边；「强制重传 / 删除多余」在双向里不生效。
                </div>
              </template>
              <div class="tip span-2" style="margin-top: 0">
                增量判断用「大小 + 修改时间（容差 1 秒）」；上传先写 .part 再改名，传一半断掉不会留坏文件。
                DryRun 先跑一遍看清楚要动哪些，再关掉真传。
              </div>
            </div>
          </template>
        </EditableTable>
      </div>
    </el-card>

    <el-dialog v-model="logVisible" :title="status.name ? `同步进度 / 日志 · ${status.name}` : '同步进度 / 日志'" fullscreen>
      <div class="run-head">
        <el-tag size="small" :type="stateTag">{{ stateText }}</el-tag>
        <span class="tip" v-if="status.startedAt">
          开始 {{ status.startedAt }}
          <span v-if="status.finishedAt">· 结束 {{ status.finishedAt }}</span>
          <span v-if="status.host"> · {{ status.host }}（{{ directionText }}）</span>
          <span v-if="status.dryRun" style="color: #e6a23c"> · DryRun</span>
        </span>
      </div>
      <div class="tip" v-if="status.localDir">{{ status.localDir }} → {{ status.remoteDir }}</div>

      <el-progress v-if="status.running && (!isWatch || status.phase === 'upload' || status.phase === 'download' || status.phase === 'scan')"
                   :percentage="percent" :stroke-width="14" style="margin-top: 10px"></el-progress>
      <el-progress v-if="!status.running && status.state === 'done'" :percentage="percent" :stroke-width="14"
                   style="margin-top: 10px"></el-progress>

      <div class="tip" v-if="status.total > 0" style="margin-top: 6px">
        {{ status.index }} / {{ status.total }} 个文件 · {{ humanBytes(status.bytes) }}
        <span v-if="status.totalBytes"> / {{ humanBytes(status.totalBytes) }}</span>
        <span v-if="status.path" class="mono" style="margin-left: 10px">{{ status.path }}</span>
      </div>

      <div class="tip" v-if="isWatch">
        已跑 <b>{{ status.passes }}</b> 轮
        <span v-if="status.lastPass"> · 最近一轮 {{ status.lastPass }}</span>
        <span> · 累计上传 <b>{{ status.uploaded }}</b> · 下载 <b>{{ status.downloaded }}</b> · 跳过 <b>{{ status.skipped }}</b></span>
        <span v-if="status.running" style="color: #67c23a"> · 正在盯着改动</span>
      </div>

      <div class="tip" v-else-if="status.state === 'done' || status.uploaded || status.downloaded || status.skipped || status.deleted">
        上传 <b>{{ status.uploaded }}</b> 个 · 下载 <b>{{ status.downloaded }}</b> 个
        · 跳过 <b>{{ status.skipped }}</b> 个 · 删除 <b>{{ status.deleted }}</b> 个
      </div>

      <div class="tip error" v-if="status.error">{{ status.error }}</div>

      <div class="tip" v-if="status.transport && status.transport !== 'sftp'">
        传输方式：{{ transportOf(status.transport) }}
      </div>

      <pre ref="logBox" class="log log-full">{{ status.log.length ? status.log.join('\n') : '还没有日志' }}</pre>
      <template #footer>
        <el-button type="danger" plain :loading="stopping" :disabled="!status.running" @click="stopSync">
          {{ isWatch ? '停止' : '取消' }}
        </el-button>
        <el-button @click="copyLog" :disabled="!status.log.length">复制全部</el-button>
        <el-button type="primary" @click="logVisible = false">关闭</el-button>
      </template>
    </el-dialog>

    <el-dialog v-model="probeVisible" title="远端体检" width="640px">
      <div class="tip">
        SSH：
        <el-tag size="small" :type="probe.ssh ? 'success' : 'danger'">{{ probe.ssh ? '通' : '不通' }}</el-tag>
        <span style="margin-left: 16px">SFTP：</span>
        <el-tag size="small" :type="probe.sftp ? 'success' : 'danger'">{{ probe.sftp ? '可用' : '不可用' }}</el-tag>
        <el-tag v-if="probe.fallback" size="small" type="warning" style="margin-left: 8px">
          子系统没开，走的是 exec sftp-server 兜底
        </el-tag>
        <el-tag v-if="probe.transport === 'ssh-exec'" size="small" type="warning" style="margin-left: 8px">
          没有 sftp 服务，同步会走 SSH 命令直连（不用改远端）
        </el-tag>
        <el-tag v-if="probe.restricted" size="small" type="danger" style="margin-left: 8px">
          远端是受限 shell（rbash），上传走 scp
        </el-tag>
      </div>
      <div class="tip" v-if="probe.transport">
        传输方式：{{ transportOf(probe.transport) }}
        <span v-if="probe.scp" style="margin-left: 12px">远端有 scp</span>
      </div>
      <div class="tip" v-if="probe.system">系统：{{ probe.system }}</div>
      <div class="tip" v-if="probe.servers.length">找到的 sftp-server：{{ probe.servers.join('，') }}</div>
      <div class="tip" v-if="probe.sshdSubsystem">sshd 配置：{{ probe.sshdSubsystem }}</div>
      <div class="tip error" v-if="probe.error">原始错误：{{ probe.error }}</div>
      <el-alert v-if="probe.hint" type="warning" :closable="false" show-icon :title="probe.hint"
                style="margin-top: 12px"></el-alert>
      <template #footer>
        <el-button @click="probeVisible = false">关闭</el-button>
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
.devenv-page .dir { white-space: nowrap; overflow: hidden; text-overflow: ellipsis; font-size: 12px; }
.devenv-page .detail-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(220px, 1fr));
  gap: 10px 16px;
}
.devenv-page .field { display: flex; flex-direction: column; gap: 4px; min-width: 0; }
.devenv-page .field > span { color: #606266; font-size: 12px; line-height: 1.4; }
.devenv-page .field.span-2,
.devenv-page .detail-grid > .span-2 { grid-column: 1 / -1; }
.devenv-page .option-line { display: flex; align-items: center; flex-wrap: wrap; gap: 6px 12px; }
.devenv-page .inline-label { color: #606266; font-size: 12px; margin-left: 4px; }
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
.devenv-page .log-full {
  margin: 10px 0 0;
  height: calc(100vh - 300px);
  max-height: none;
  font-size: 13px;
  white-space: pre-wrap;
  word-break: break-all;
}
.devenv-page .run-head { display: flex; align-items: center; gap: 10px; }
</style>
