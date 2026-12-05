<script setup>
import { computed, onBeforeUnmount, onMounted, reactive, ref } from 'vue'
import { ElMessage } from 'element-plus'
import request from '../../request'
import DirSettings from '../DirSettings.vue'

const loading = ref(false)
const installing = ref(false)
const root = ref('')
const current = ref('')
const list = ref([])
const url = ref('')
const catalog = ref([])
const brand = ref('temurin')
const version = ref('21')
const useCustom = ref(false)

const brands = computed(() => {
  const seen = []
  for (const item of catalog.value) {
    if (!seen.find(b => b.value === item.brand)) {
      seen.push({ value: item.brand, label: item.brand === 'microsoft' ? 'Microsoft OpenJDK' : 'Temurin（Adoptium）' })
    }
  }
  return seen.length ? seen : [{ value: 'temurin', label: 'Temurin（Adoptium）' }]
})
const versions = computed(() =>
  catalog.value.filter(item => item.brand === brand.value).map(item => item.version),
)
const selectedURL = computed(() => {
  const hit = catalog.value.find(item => item.brand === brand.value && item.version === version.value)
  return hit ? hit.url : ''
})
const installURL = computed(() => (useCustom.value ? url.value.trim() : selectedURL.value))

function onBrandChange() {
  if (!versions.value.includes(version.value)) {
    version.value = versions.value[0] || '21'
  }
}

async function loadCatalog() {
  try {
    const res = await request({ url: '/api/toolbox/java/catalog' })
    if (res.code !== 200) return
    catalog.value = res.data?.list || []
    if (!versions.value.includes(version.value)) {
      version.value = versions.value[0] || '21'
    }
  } catch (e) {
    // 读不到就只留自定义地址
  }
}
const dirItems = ref([])
// 下载 JDK 用哪个代理（不选 = 直连）
const proxies = ref([])
const javaProxyId = ref('')
const proxySaving = ref(false)
const install = reactive({ running: false, done: false, error: '', doneBytes: 0, totalBytes: 0, jdk: {} })
let timer = null

const percent = computed(() => {
  if (install.error || install.done) return 100
  if (!install.totalBytes) return install.running ? 10 : 0
  return Math.min(99, Math.round((install.doneBytes / install.totalBytes) * 100))
})
const progressStatus = computed(() => (install.error ? 'exception' : (install.done ? 'success' : '')))

function sourceLabel(source) {
  return { managed: '托管目录', JAVA_HOME: 'JAVA_HOME', PATH: 'PATH' }[source] || source || '—'
}

async function load() {
  loading.value = true
  try {
    const res = await request({ url: '/api/toolbox/java/list' })
    if (res.code !== 200) {
      ElMessage.error(res.msg || '读取 Java 环境失败')
      return
    }
    root.value = res.data?.root || ''
    current.value = res.data?.current || ''
    list.value = res.data?.list || []
    Object.assign(install, res.data?.install || {})
    installing.value = !!install.running
    syncTimer()

    const dirs = await request({ url: '/api/toolbox/dirs' })
    if (dirs.code === 200) {
      const item = dirs.data?.java?.root || {}
      dirItems.value = [{
        key: 'JAVA_INSTALL_ROOT',
        label: 'JDK 托管目录',
        value: item.value || '',
        effective: item.effective || '',
        default: item.default || '',
        placeholder: '留空 = 程序目录下的 data\\jdk',
      }]
    }
  } catch (e) {
    ElMessage.error('读取 Java 环境失败：' + (e.message || e))
  } finally {
    loading.value = false
  }
}

function syncTimer() {
  if (install.running && !timer) {
    timer = setInterval(poll, 1500)
  }
  if (!install.running && timer) {
    clearInterval(timer)
    timer = null
  }
}

async function poll() {
  try {
    const res = await request({ url: '/api/toolbox/java/install/status' })
    if (res.code !== 200) return
    Object.assign(install, res.data || {})
    if (!install.running) {
      installing.value = false
      syncTimer()
      if (install.error) {
        ElMessage.error('安装失败：' + install.error)
      } else {
        ElMessage.success('JDK 安装完成')
      }
      await load()
    }
  } catch (e) {
    // 下一轮再试
  }
}

async function installJDK() {
  installing.value = true
  try {
    const res = await request({ url: '/api/toolbox/java/install', method: 'post', data: { url: installURL.value } })
    if (res.code !== 200) {
      ElMessage.error(res.msg || '启动安装失败')
      installing.value = false
      return
    }
    install.running = true
    install.done = false
    install.error = ''
    install.doneBytes = 0
    install.totalBytes = 0
    syncTimer()
    ElMessage.info('已开始下载，进度会实时刷新')
  } catch (e) {
    installing.value = false
    ElMessage.error('启动安装失败：' + (e.message || e))
  }
}

async function use(row) {
  try {
    const res = await request({ url: '/api/toolbox/java/use', method: 'post', data: { home: row.home } })
    if (res.code !== 200) {
      ElMessage.error(res.msg || '切换失败')
      return
    }
    ElMessage.success(res.data?.message || '已切换')
    await load()
  } catch (e) {
    ElMessage.error('切换失败：' + (e.message || e))
  }
}

function fillDefault() {
  url.value = 'https://api.adoptium.net/v3/binary/latest/21/ga/windows/x64/jdk/hotspot/normal/eclipse'
}

async function loadProxy() {
  try {
    const res = await request({ url: '/api/toolbox/proxy/list' })
    if (res.code !== 200) return
    proxies.value = res.data?.proxies || []
    const hit = (res.data?.modules || []).find(m => m.key === 'java')
    javaProxyId.value = hit?.proxyId || ''
  } catch (e) {
    // 代理列表读不到不影响安装，忽略
  }
}

async function saveProxy(value) {
  javaProxyId.value = value || ''
  proxySaving.value = true
  try {
    const res = await request({
      url: '/api/toolbox/proxy/module',
      method: 'post',
      data: { module: 'java', proxyId: javaProxyId.value },
    })
    if (res.code !== 200) {
      ElMessage.error(res.msg || '保存代理选择失败')
      return
    }
    ElMessage.success(javaProxyId.value ? '下载将走代理' : '下载直连')
  } catch (e) {
    ElMessage.error('保存代理选择失败：' + (e.message || e))
  } finally {
    proxySaving.value = false
  }
}

onMounted(async () => {
  await Promise.all([load(), loadProxy(), loadCatalog()])
})
onBeforeUnmount(() => {
  if (timer) clearInterval(timer)
  timer = null
})
</script>

<template>
  <div class="devenv-page">
    <el-card shadow="never">
      <template #header>
        <div class="head">
          <span>Java 环境</span>
          <el-button size="small" :loading="loading" @click="load">刷新</el-button>
        </div>
      </template>

      <DirSettings v-if="dirItems.length" :items="dirItems" style="margin-bottom: 14px" @saved="load" />

      <el-alert type="info" :closable="false" show-icon style="margin-bottom: 14px">
        当前 JAVA_HOME：<b>{{ current || '未设置' }}</b>
        <span style="margin-left: 14px; color: #909399">托管目录：{{ root || '—' }}</span>
      </el-alert>

      <el-form label-width="96px" style="max-width: 900px">
        <el-form-item label="品牌">
          <el-select v-model="brand" style="width: 320px" @change="onBrandChange">
            <el-option v-for="b in brands" :key="b.value" :label="b.label" :value="b.value"></el-option>
          </el-select>
        </el-form-item>
        <el-form-item label="版本">
          <el-select v-model="version" style="width: 320px">
            <el-option v-for="v in versions" :key="v" :label="v + '（LTS）'" :value="v"></el-option>
          </el-select>
        </el-form-item>
        <el-form-item label="下载地址">
          <el-input v-model="selectedURL" readonly></el-input>
          <div class="tip">按品牌 + 版本自动拼地址；装到上面的托管目录，装完在列表里点「使用」。</div>
        </el-form-item>
        <el-form-item label="自定义">
          <el-switch v-model="useCustom"></el-switch>
          <el-input v-if="useCustom" v-model="url" placeholder="zip / tar.gz 直链" style="margin-left: 12px"></el-input>
        </el-form-item>
        <el-form-item label="下载代理">
          <el-select :model-value="javaProxyId" :loading="proxySaving" placeholder="直连" clearable style="width: 320px"
                     @update:model-value="saveProxy">
            <el-option label="直连（不使用代理）" value=""></el-option>
            <el-option v-for="p in proxies" :key="p.id" :label="p.name" :value="p.id"></el-option>
          </el-select>
          <span class="tip" style="margin-left: 10px">
            代理在「代理管理」页维护；这里选的是「安装 JDK 时下载走哪个代理」
          </span>
        </el-form-item>
        <el-form-item>
          <el-button type="primary" :loading="installing" :disabled="installing || !installURL.trim()" @click="installJDK">
            安装 JDK
          </el-button>
        </el-form-item>
      </el-form>

      <el-progress v-if="install.running || install.done" :percentage="percent" :status="progressStatus"
                   style="max-width: 900px; margin-bottom: 12px"></el-progress>
      <div v-if="install.error" class="tip error">{{ install.error }}</div>
      <div v-else-if="install.done && install.jdk && install.jdk.home" class="tip">
        安装完成：{{ install.jdk.name }}（{{ install.jdk.version }}）→ {{ install.jdk.home }}
      </div>

      <el-table :data="list" v-loading="loading" style="width: 100%" empty-text="还没找到 JDK">
        <el-table-column prop="name" label="目录" min-width="220" show-overflow-tooltip></el-table-column>
        <el-table-column prop="version" label="版本" width="150"></el-table-column>
        <el-table-column prop="source" label="来源" width="130">
          <template #default="{ row }">
            <el-tag size="small" :type="row.source === 'managed' ? 'success' : 'info'">{{ sourceLabel(row.source) }}</el-tag>
          </template>
        </el-table-column>
        <el-table-column prop="home" label="路径" min-width="300" show-overflow-tooltip></el-table-column>
        <el-table-column label="操作" width="110" fixed="right">
          <template #default="{ row }">
            <el-button v-if="row.home !== current" link type="primary" @click="use(row)">使用</el-button>
            <el-tag v-else size="small" type="success">当前</el-tag>
          </template>
        </el-table-column>
      </el-table>
    </el-card>
  </div>
</template>

<style scoped>
.devenv-page .head { display: flex; align-items: center; justify-content: space-between; }
.devenv-page .tip { color: #909399; font-size: 12px; margin-top: 4px; }
.devenv-page .tip.error { color: #f56c6c; }
</style>