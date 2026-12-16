<script setup>
import { computed, onMounted, onUnmounted, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import request from '../../request'
import DirSettings from '../DirSettings.vue'

const loading = ref(false)
const list = ref([])
const engine = ref('')
const toolPath = ref('')
const launching = ref('')
const dirItems = ref([])

// 已连接设备 / 无线调试
const devices = ref([])
const adbPath = ref('')
const devicesLoading = ref(false)
const services = ref([])
const servicesLoading = ref(false)
const pairForm = reactive({ addr: '', code: '' })
const pairLoading = ref(false)
const connectAddr = ref('')
const connectLoading = ref(false)
const unplugging = ref('')
const stopping = ref('')

// 二维码配对：面板出码，手机/模拟器扫码后这边自动配对 + 连接
const qr = reactive({
  running: false,
  state: 'idle',
  dataUri: '',
  serviceName: '',
  password: '',
  addr: '',
  output: '',
  error: '',
})
const qrStarting = ref(false)
const qrStopping = ref(false)
let qrTimer = null

const qrStateText = computed(() => ({
  idle: '未开始',
  waiting: '等扫码',
  pairing: '配对中',
  paired: '已配对（未连接）',
  connected: '已连接',
  error: '失败',
}[qr.state] || '未开始'))

const qrTagType = computed(() => {
  if (qr.state === 'connected') return 'success'
  if (qr.state === 'error') return 'danger'
  if (qr.running) return 'warning'
  return 'info'
})
const versions = ref([])
const verAPI = ref(34)
const verTag = ref('google_apis')
const verABI = ref('x86_64')
const imageJob = reactive({ running: false, done: false, error: '', image: '', api: 0 })
const proxies = ref([])
const androidProxyId = ref('')
const proxySaving = ref(false)

const createVisible = ref(false)
const creating = ref(false)
const options = reactive({ devices: [], images: [], presets: [], avdmanagerPath: '', sdkRoot: '', error: '' })
const form = reactive({ name: '', device: '', image: '', force: false })

async function load() {
  loading.value = true
  try {
    const res = await request({ url: '/api/toolbox/android/list' })
    if (res.code !== 200) {
      ElMessage.error(res.msg || '读取模拟器失败')
      return
    }
    list.value = res.data?.list || []
    engine.value = res.data?.engine || ''
    toolPath.value = res.data?.toolPath || ''

    const dirs = await request({ url: '/api/toolbox/dirs' })
    if (dirs.code === 200) {
      const d = dirs.data?.android || {}
      const make = (key, label, placeholder) => ({
        key,
        label,
        value: d[key]?.value || '',
        effective: d[key]?.effective || '',
        default: d[key]?.default || '',
        placeholder,
      })
      dirItems.value = [
        make('sdkRoot', 'Android SDK 根目录', '例如 H:\\android\\sdk'),
        make('emulator', 'emulator 路径', '留空 = emulator 命令 / SDK 推断'),
        make('avdmanager', 'avdmanager 路径', '留空 = SDK 的 cmdline-tools'),
        make('avdHome', 'AVD 存放目录（ANDROID_AVD_HOME）', '留空 = 系统默认'),
      ]
    }
  } catch (e) {
    ElMessage.error('读取模拟器失败：' + (e.message || e))
  } finally {
    loading.value = false
  }
}

async function loadDevices() {
  devicesLoading.value = true
  try {
    const res = await request({ url: '/api/toolbox/android/devices' })
    if (res.code !== 200) {
      ElMessage.error(res.msg || '读取已连接设备失败')
      return
    }
    devices.value = res.data?.list || []
    adbPath.value = res.data?.adb || ''
  } catch (e) {
    ElMessage.error('读取已连接设备失败：' + (e.message || e))
  } finally {
    devicesLoading.value = false
  }
}

async function loadServices() {
  servicesLoading.value = true
  try {
    const res = await request({ url: '/api/toolbox/android/wireless/services' })
    if (res.code !== 200) {
      ElMessage.error(res.msg || '读取无线调试服务失败')
      return
    }
    services.value = res.data?.list || []
  } catch (e) {
    ElMessage.error('读取无线调试服务失败：' + (e.message || e))
  } finally {
    servicesLoading.value = false
  }
}

async function pair() {
  if (!pairForm.addr.trim() || !pairForm.code.trim()) {
    ElMessage.warning('配对地址和配对码都要填')
    return
  }
  pairLoading.value = true
  try {
    const res = await request({
      url: '/api/toolbox/android/wireless/pair',
      method: 'post',
      data: { addr: pairForm.addr.trim(), code: pairForm.code.trim() },
    })
    if (res.code !== 200) {
      ElMessage.error(res.msg || '配对失败')
      return
    }
    ElMessage.success(res.data?.output || '配对成功')
    pairForm.code = ''
    await loadDevices()
  } catch (e) {
    ElMessage.error('配对失败：' + (e.message || e))
  } finally {
    pairLoading.value = false
  }
}

async function connect() {
  const addr = connectAddr.value.trim()
  if (!addr) {
    ElMessage.warning('先填地址，例如 192.168.1.7:5555')
    return
  }
  connectLoading.value = true
  try {
    const res = await request({ url: '/api/toolbox/android/wireless/connect', method: 'post', data: { addr } })
    if (res.code !== 200) {
      ElMessage.error(res.msg || '连接失败')
      return
    }
    ElMessage.success(res.data?.output || '已连接')
    await loadDevices()
  } catch (e) {
    ElMessage.error('连接失败：' + (e.message || e))
  } finally {
    connectLoading.value = false
  }
}

async function disconnect(row) {
  unplugging.value = row.serial
  try {
    const res = await request({
      url: '/api/toolbox/android/wireless/disconnect',
      method: 'post',
      data: { addr: row.wireless ? row.serial : '' },
    })
    if (res.code !== 200) {
      ElMessage.error(res.msg || '断开失败')
      return
    }
    ElMessage.success(res.data?.output || '已断开')
    await loadDevices()
  } catch (e) {
    ElMessage.error('断开失败：' + (e.message || e))
  } finally {
    unplugging.value = ''
  }
}

function applyQRStatus(data) {
  if (!data) return
  Object.assign(qr, data)
  qr.running = !!data.running
}

function stopQRPolling() {
  if (qrTimer) {
    clearInterval(qrTimer)
    qrTimer = null
  }
}

function watchQR() {
  stopQRPolling()
  qrTimer = setInterval(pollQR, 2000)
}

async function pollQR() {
  try {
    const res = await request({ url: '/api/toolbox/android/wireless/qr/status' })
    if (res.code !== 200) return
    applyQRStatus(res.data)
    if (qr.running) return
    stopQRPolling()
    if (qr.state === 'connected') {
      ElMessage.success('已配对并连接：' + (qr.addr || ''))
      if (qr.addr) connectAddr.value = qr.addr
      await loadDevices()
    } else if (qr.state === 'paired') {
      ElMessage.warning('配对成功，但没自动连上；用下面的「连接」再连一次')
      await loadDevices()
    } else if (qr.state === 'error') {
      if (qr.error && !qr.error.includes('取消')) ElMessage.error(qr.error)
    }
  } catch (e) {
    // 轮询失败不打断，下一轮再来
  }
}

async function syncQR() {
  try {
    const res = await request({ url: '/api/toolbox/android/wireless/qr/status' })
    if (res.code !== 200 || !res.data) return
    applyQRStatus(res.data)
    if (qr.running) watchQR()
  } catch (e) {
    // 读不到就当没在配对
  }
}

async function startQR() {
  qrStarting.value = true
  try {
    const res = await request({ url: '/api/toolbox/android/wireless/qr/start', method: 'post' })
    if (res.code !== 200) {
      ElMessage.error(res.msg || '生成二维码失败')
      return
    }
    applyQRStatus(res.data)
    watchQR()
  } catch (e) {
    ElMessage.error('生成二维码失败：' + (e.message || e))
  } finally {
    qrStarting.value = false
  }
}

async function stopQR() {
  qrStopping.value = true
  try {
    const res = await request({ url: '/api/toolbox/android/wireless/qr/stop', method: 'post' })
    if (res.code !== 200) {
      ElMessage.error(res.msg || '取消配对失败')
      return
    }
    applyQRStatus(res.data)
  } catch (e) {
    ElMessage.error('取消配对失败：' + (e.message || e))
  } finally {
    qrStopping.value = false
  }
}

function useService(svc) {
  if ((svc.service || '').includes('pairing')) {
    pairForm.addr = svc.address
    return
  }
  connectAddr.value = svc.address
}

async function loadProxy() {
  try {
    const res = await request({ url: '/api/toolbox/proxy/list' })
    if (res.code !== 200) return
    proxies.value = res.data?.proxies || []
    const hit = (res.data?.modules || []).find(m => m.key === 'android')
    androidProxyId.value = hit?.proxyId || ''
  } catch (e) {
    // 读不到不影响创建
  }
}

async function saveProxy(value) {
  androidProxyId.value = value || ''
  proxySaving.value = true
  try {
    const res = await request({
      url: '/api/toolbox/proxy/module',
      method: 'post',
      data: { module: 'android', proxyId: androidProxyId.value },
    })
    if (res.code !== 200) {
      ElMessage.error(res.msg || '保存代理选择失败')
      return
    }
    ElMessage.success(androidProxyId.value ? '镜像下载将走代理' : '镜像下载直连')
  } catch (e) {
    ElMessage.error('保存代理选择失败：' + (e.message || e))
  } finally {
    proxySaving.value = false
  }
}

async function loadVersions() {
  try {
    const res = await request({ url: '/api/toolbox/android/versions' })
    if (res.code !== 200) return
    versions.value = res.data?.list || []
    verABI.value = res.data?.abi || 'x86_64'
    Object.assign(imageJob, res.data?.job || {})
    if (!versions.value.find(v => v.api === verAPI.value)) {
      verAPI.value = versions.value[0]?.api || 34
    }
  } catch (e) {
    // 读不到版本列表时仍可用已安装镜像创建
  }
}

function imageFor(api) {
  return `system-images;android-${api};${verTag.value};${verABI.value}`
}

function sanitizeNamePart(s) {
  return String(s || '').replace(/[^A-Za-z0-9._-]+/g, '_').replace(/^_+|_+$/g, '')
}

// 名称结尾带上当前安卓版本；切换版本时替换旧后缀，不重复叠加。
function syncNameVersion() {
  const version = versions.value.find(v => v.api === verAPI.value)
  const suffix = sanitizeNamePart(version?.name)
  if (!suffix) return
  let name = (form.name || '').trim()
  if (!name) return
  for (const item of versions.value) {
    const old = sanitizeNamePart(item.name)
    if (old && name.endsWith('_' + old)) {
      name = name.slice(0, -(old.length + 1))
      break
    }
  }
  form.name = `${name}_${suffix}`
}

// 选中预设时把版本 / 设备 / 镜像类型一起同步过去；名称结尾补上安卓版本。
function applyPreset(p) {
  if (!p) return
  if (p.device) form.device = p.device
  if (p.name) form.name = p.name
  const parts = (p.image || '').split(';')
  if (parts.length >= 4) {
    const api = Number(String(parts[1] || '').replace('android-', ''))
    if (api) verAPI.value = api
    if (parts[2]) verTag.value = parts[2]
    if (parts[3]) verABI.value = parts[3]
  }
  syncNameVersion()
}

function versionInstalled(api) {
  return (options.images || []).includes(imageFor(api))
}

function sleep(ms) {
  return new Promise(resolve => setTimeout(resolve, ms))
}

async function ensureImage(api) {
  if (versionInstalled(api)) return
  const res = await request({
    url: '/api/toolbox/android/install-image',
    method: 'post',
    data: { api, tag: verTag.value, abi: verABI.value },
  })
  if (res.code !== 200) {
    throw new Error(res.msg || '启动镜像下载失败')
  }
  ElMessage.info('开始下载系统镜像，装完会自动创建…')
  const deadline = Date.now() + 20 * 60 * 1000
  while (Date.now() < deadline) {
    await sleep(2000)
    const st = await request({ url: '/api/toolbox/android/install-status' })
    if (st.code === 200 && st.data) {
      Object.assign(imageJob, st.data)
      if (!imageJob.running) {
        if (imageJob.error) throw new Error(imageJob.error)
        return
      }
    }
  }
  throw new Error('镜像下载超时（20 分钟），看 sdkmanager 日志')
}

async function stopDevice(row) {
  stopping.value = row.serial
  try {
    const res = await request({ url: '/api/toolbox/android/stop', method: 'post', data: { serial: row.serial } })
    if (res.code !== 200) {
      ElMessage.error(res.msg || '停止失败')
      return
    }
    ElMessage.success('已停止 ' + row.serial)
    await loadDevices()
  } catch (e) {
    ElMessage.error('停止失败：' + (e.message || e))
  } finally {
    stopping.value = ''
  }
}

async function launch(row) {
  launching.value = row.id
  try {
    const res = await request({ url: '/api/toolbox/android/launch', method: 'post', data: { id: row.id } })
    if (res.code !== 200) {
      ElMessage.error(res.msg || '启动失败')
      return
    }
    ElMessage.success('已发起启动（' + (res.data?.engine || '') + '）')
  } catch (e) {
    ElMessage.error('启动失败：' + (e.message || e))
  } finally {
    launching.value = ''
  }
}

async function openCreate() {
  createVisible.value = true
  options.error = ''
  try {
    await loadVersions()
    const res = await request({ url: '/api/toolbox/android/options' })
    if (res.code !== 200) {
      options.error = res.msg || '读取创建选项失败'
      return
    }
    Object.assign(options, res.data || {})
    if (options.presets?.length) {
      applyPreset(options.presets[0])
    } else {
      if (options.devices?.length) {
        form.device = options.devices[0]
      }
      form.name = ''
    }
  } catch (e) {
    options.error = e.message || String(e)
  }
}

async function create() {
  if (!form.name.trim()) {
    ElMessage.warning('先填 AVD 名称')
    return
  }
  if (!form.device) {
    ElMessage.warning('先选设备')
    return
  }
  creating.value = true
  try {
    const image = imageFor(verAPI.value)
    await ensureImage(verAPI.value)
    const res = await request({
      url: '/api/toolbox/android/create',
      method: 'post',
      data: { name: form.name.trim(), device: form.device, image, force: form.force },
    })
    if (res.code !== 200) {
      ElMessage.error(res.msg || '创建失败')
      return
    }
    ElMessage.success('已创建 ' + form.name)
    createVisible.value = false
    await load()
  } catch (e) {
    ElMessage.error('创建失败：' + (e.message || e))
  } finally {
    creating.value = false
  }
}

async function remove(row) {
  try {
    await ElMessageBox.confirm(`删除模拟器 ${row.id}？`, '删除', { type: 'warning' })
  } catch (e) {
    return
  }
  try {
    const res = await request({ url: '/api/toolbox/android/delete', method: 'post', data: { name: row.id } })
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

onMounted(() => {
  load()
  loadDevices()
  loadServices()
  loadVersions()
  loadProxy()
  syncQR()
})

onUnmounted(() => {
  stopQRPolling()
})
</script>

<template>
  <div class="devenv-page">
    <el-card shadow="never">
      <template #header>
        <div class="head">
          <span>安卓模拟器</span>
          <span class="actions">
            <el-button size="small" @click="openCreate">创建模拟器</el-button>
            <el-button size="small" :loading="loading" @click="load">刷新</el-button>
          </span>
        </div>
      </template>

      <DirSettings v-if="dirItems.length" :items="dirItems" style="margin-bottom: 14px" @saved="load" />

      <div class="tip">
        引擎：{{ engine || '—' }} · 工具：{{ toolPath || '—' }}
        <span v-if="engine === 'flutter'">（没有 Android SDK 的 emulator，退回 flutter emulators）</span>
      </div>

      <el-table :data="list" v-loading="loading" style="width: 100%; margin-top: 10px"
                empty-text="没有找到模拟器">
        <el-table-column prop="id" label="ID" min-width="200"></el-table-column>
        <el-table-column prop="name" label="名称" min-width="180"></el-table-column>
        <el-table-column prop="manufacturer" label="厂商" width="150"></el-table-column>
        <el-table-column label="操作" width="180" fixed="right">
          <template #default="{ row }">
            <el-button link type="primary" :loading="launching === row.id" @click="launch(row)">启动</el-button>
            <el-button link type="danger" @click="remove(row)">删除</el-button>
          </template>
        </el-table-column>
      </el-table>
    </el-card>

    <el-card shadow="never" style="margin-top: 14px">
      <template #header>
        <div class="head">
          <span>已连接设备</span>
          <el-button size="small" :loading="devicesLoading" @click="loadDevices">刷新</el-button>
        </div>
      </template>
      <div class="tip">adb：{{ adbPath || '没找到（配置 ADB_PATH 或 SDK platform-tools）' }}</div>
      <el-table :data="devices" v-loading="devicesLoading" style="width: 100%; margin-top: 10px"
                empty-text="没有已连接设备（先用上面的「启动」开一台，或下面无线连接一台）">
        <el-table-column prop="serial" label="设备" min-width="200"></el-table-column>
        <el-table-column prop="state" label="状态" width="110">
          <template #default="{ row }">
            <el-tag size="small" :type="row.state === 'device' ? 'success' : 'warning'">{{ row.state }}</el-tag>
          </template>
        </el-table-column>
        <el-table-column prop="model" label="型号" min-width="180"></el-table-column>
        <el-table-column label="连接方式" width="110">
          <template #default="{ row }">
            <el-tag size="small" :type="row.wireless ? 'primary' : 'info'">{{ row.wireless ? '无线' : '本地' }}</el-tag>
          </template>
        </el-table-column>
        <el-table-column label="操作" width="100" fixed="right">
          <template #default="{ row }">
            <el-button link type="danger" :loading="unplugging === row.serial" @click="disconnect(row)">断开</el-button>
            <el-button v-if="row.serial.startsWith('emulator-')" link type="warning"
                       :loading="stopping === row.serial" @click="stopDevice(row)">停止</el-button>
          </template>
        </el-table-column>
      </el-table>
    </el-card>

    <el-card shadow="never" style="margin-top: 14px">
      <template #header>
        <div class="head">
          <span>无线调试</span>
          <el-button size="small" :loading="servicesLoading" @click="loadServices">发现设备</el-button>
        </div>
      </template>
      <div class="tip">两种配对方式任选一种；配对成功后设备会出现在上面的「已连接设备」里。</div>

      <div class="qr-block">
        <div class="qr-head">
          <span>二维码配对</span>
          <el-button size="small" type="primary" :loading="qrStarting" :disabled="qr.running" @click="startQR">
            生成二维码
          </el-button>
          <el-button v-if="qr.running" size="small" :loading="qrStopping" @click="stopQR">取消</el-button>
          <el-tag size="small" :type="qrTagType">{{ qrStateText }}</el-tag>
        </div>
        <div class="tip">
          手机 / 模拟器打开「开发者选项 → 无线调试 → 使用二维码配对设备」，扫下面这张码；
          扫完这边会自动配对并连接（最多等 3 分钟）。
        </div>
        <div v-if="qr.dataUri" class="qr-img">
          <img :src="qr.dataUri" alt="无线调试配对二维码" />
        </div>
        <div v-if="qr.addr" class="tip">设备地址：{{ qr.addr }}</div>
        <div v-if="qr.output" class="tip mono">{{ qr.output }}</div>
        <div v-if="qr.error" class="tip error">{{ qr.error }}</div>
      </div>

      <div class="qr-head" style="margin-top: 16px">配对码配对</div>
      <div class="tip">
        手机打开「开发者选项 → 无线调试 → 使用配对码配对设备」，把手机显示的
        <b>IP:配对端口</b> 和 <b>6 位配对码</b> 填到下面；配对成功后再用「连接地址」连（一般是 IP:5555，以手机显示为准）。
      </div>
      <el-form label-width="96px" style="max-width: 760px; margin-top: 10px">
        <el-form-item label="配对地址">
          <el-input v-model="pairForm.addr" placeholder="例如 192.168.1.7:37051"></el-input>
        </el-form-item>
        <el-form-item label="配对码">
          <el-input v-model="pairForm.code" maxlength="6" placeholder="手机上的 6 位数字"></el-input>
        </el-form-item>
        <el-form-item>
          <el-button type="primary" :loading="pairLoading" @click="pair">配对</el-button>
        </el-form-item>
        <el-form-item label="连接地址">
          <el-input v-model="connectAddr" placeholder="例如 192.168.1.7:5555"></el-input>
        </el-form-item>
        <el-form-item>
          <el-button type="success" :loading="connectLoading" @click="connect">连接</el-button>
        </el-form-item>
      </el-form>

      <div class="tip" style="margin-top: 8px">局域网里发现的服务（adb mdns services）：</div>
      <el-table :data="services" v-loading="servicesLoading" style="width: 100%; margin-top: 8px"
                empty-text="没发现（手机需 Android 11+ 并打开无线调试）">
        <el-table-column prop="name" label="名称" min-width="180"></el-table-column>
        <el-table-column prop="service" label="服务类型" min-width="200"></el-table-column>
        <el-table-column prop="address" label="地址" min-width="180"></el-table-column>
        <el-table-column label="操作" width="110" fixed="right">
          <template #default="{ row }">
            <el-button link type="primary" @click="useService(row)">
              {{ (row.service || '').includes('pairing') ? '填入配对' : '填入连接' }}
            </el-button>
          </template>
        </el-table-column>
      </el-table>
    </el-card>

    <el-dialog v-model="createVisible" title="创建模拟器" width="640px">
      <el-form label-width="90px">
        <el-form-item label="预设">
          <el-select v-model="form.name" placeholder="选一个预设" filterable allow-create style="width: 100%"
                     @change="(name) => { const p = options.presets.find(x => x.name === name); if (p) applyPreset(p) }">
            <el-option v-for="p in options.presets" :key="p.id" :label="p.label" :value="p.name"></el-option>
          </el-select>
          <div class="tip">也可以直接输入自定义名称，再在下面选设备 / 镜像。</div>
        </el-form-item>
        <el-form-item label="名称">
          <el-input v-model="form.name" placeholder="AVD 名称（字母数字._-）"></el-input>
        </el-form-item>
        <el-form-item label="设备">
          <el-select v-model="form.device" filterable style="width: 100%">
            <el-option v-for="d in options.devices" :key="d" :label="d" :value="d"></el-option>
          </el-select>
        </el-form-item>
        <el-form-item label="Android 版本">
          <el-select v-model="verAPI" filterable style="width: 320px" @change="syncNameVersion">
            <el-option v-for="v in versions" :key="v.api"
                       :label="`${v.name}（API ${v.api}）${v.installed ? ' · 已安装' : ' · 需下载'}`"
                       :value="v.api"></el-option>
          </el-select>
          <span class="tip" style="margin-left: 10px">找不到对应镜像会自动下载（sdkmanager）</span>
        </el-form-item>
        <el-form-item label="镜像类型">
          <el-select v-model="verTag" style="width: 240px">
            <el-option label="Google APIs" value="google_apis"></el-option>
            <el-option label="Google Play" value="google_apis_playstore"></el-option>
            <el-option label="默认（AOSP）" value="default"></el-option>
          </el-select>
          <span class="tip" style="margin-left: 10px">架构：{{ verABI }}</span>
        </el-form-item>
        <el-form-item label="下载代理">
          <el-select :model-value="androidProxyId" :loading="proxySaving" placeholder="直连" clearable style="width: 320px"
                     @update:model-value="saveProxy">
            <el-option label="直连（不使用代理）" value=""></el-option>
            <el-option v-for="p in proxies" :key="p.id" :label="p.name" :value="p.id"></el-option>
          </el-select>
          <span class="tip" style="margin-left: 10px">下载系统镜像时用；代理在「代理管理」页维护</span>
        </el-form-item>
        <el-form-item v-if="imageJob.running" label="下载镜像">
          <el-progress :percentage="100" :indeterminate="true" style="width: 320px"></el-progress>
          <span class="tip" style="margin-left: 10px">{{ imageJob.image }} 下载中…（sdkmanager，可能要几分钟）</span>
        </el-form-item>
        <el-form-item v-else-if="imageJob.error" label="镜像错误">
          <span class="tip error">{{ imageJob.error }}</span>
        </el-form-item>
        <el-form-item label="同名覆盖">
          <el-switch v-model="form.force"></el-switch>
        </el-form-item>
        <el-form-item label="路径">
          <span class="tip">SDK：{{ options.sdkRoot || '—' }}<br />avdmanager：{{ options.avdmanagerPath || '—' }}</span>
        </el-form-item>
      </el-form>
      <div v-if="options.error" class="tip error">{{ options.error }}</div>
      <template #footer>
        <el-button @click="createVisible = false">取消</el-button>
        <el-button type="primary" :loading="creating" @click="create">创建</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<style scoped>
.devenv-page .head { display: flex; align-items: center; justify-content: space-between; }
.devenv-page .actions { display: flex; gap: 8px; }
.devenv-page .tip { color: #909399; font-size: 12px; margin-top: 6px; }
.devenv-page .tip.error { color: #f56c6c; }
.devenv-page .tip.mono { white-space: pre-wrap; font-family: Consolas, Menlo, monospace; }
.devenv-page .qr-block { margin-top: 12px; padding: 10px 12px; border: 1px solid #ebeef5; border-radius: 6px; }
.devenv-page .qr-head { display: flex; align-items: center; gap: 8px; font-weight: 600; }
.devenv-page .qr-img { margin-top: 10px; }
.devenv-page .qr-img img { width: 220px; height: 220px; image-rendering: pixelated; border: 1px solid #f0f0f0; }
</style>