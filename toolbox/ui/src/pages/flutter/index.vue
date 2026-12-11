<script setup>
import { onMounted, ref } from 'vue'
import { ElMessage } from 'element-plus'
import request from '../../request'
import DirSettings from '../DirSettings.vue'

const loading = ref(false)
const bin = ref('')
const version = ref('')
const emulators = ref([])
const raw = ref('')
const error = ref('')
const dirItems = ref([])

async function load() {
  loading.value = true
  error.value = ''
  try {
    const res = await request({ url: '/api/toolbox/flutter/status' })
    if (res.code !== 200) {
      error.value = res.msg || '读取 Flutter 环境失败'
      return
    }
    bin.value = res.data?.bin || ''
    version.value = res.data?.version || ''
    emulators.value = res.data?.emulators || []
    raw.value = res.data?.raw || ''
    error.value = res.data?.error || ''

    const dirs = await request({ url: '/api/toolbox/dirs' })
    if (dirs.code === 200) {
      const item = dirs.data?.flutter?.bin || {}
      dirItems.value = [{
        key: 'FLUTTER_PATH',
        label: 'flutter 路径',
        value: item.value || '',
        effective: item.effective || '',
        default: item.default || '',
        placeholder: '例如 D:\\dev_soft\\flutter（SDK 目录，自动找里面的 bin\\flutter.bat）；留空 = PATH 上的 flutter',
      }]
    }
  } catch (e) {
    error.value = e.message || String(e)
  } finally {
    loading.value = false
  }
}

onMounted(load)
</script>

<template>
  <div class="devenv-page">
    <el-card shadow="never">
      <template #header>
        <div class="head">
          <span>Flutter 环境</span>
          <el-button size="small" :loading="loading" @click="load">刷新</el-button>
        </div>
      </template>

      <DirSettings v-if="dirItems.length" :items="dirItems" style="margin-bottom: 14px" @saved="load" />

      <el-descriptions :column="2" border size="small" style="margin-bottom: 14px">
        <el-descriptions-item label="flutter 路径">{{ bin || '—' }}</el-descriptions-item>
        <el-descriptions-item label="版本">{{ version || '—' }}</el-descriptions-item>
      </el-descriptions>

      <div class="tip">
        定位顺序：项目变量里的 <code>FLUTTER_PATH</code> → PATH 上的 <code>flutter</code>。
        启动 / 创建模拟器在「开发环境 → 安卓模拟器」里。
      </div>

      <div v-if="error" class="tip error">{{ error }}</div>

      <el-table :data="emulators" v-loading="loading" style="width: 100%; margin-top: 12px"
                empty-text="flutter 没列出模拟器">
        <el-table-column prop="id" label="ID" min-width="200"></el-table-column>
        <el-table-column prop="name" label="名称" min-width="180"></el-table-column>
        <el-table-column prop="manufacturer" label="厂商" width="150"></el-table-column>
        <el-table-column prop="platform" label="平台" width="120"></el-table-column>
      </el-table>

      <details v-if="raw" class="raw">
        <summary>查看 flutter emulators 原始输出</summary>
        <pre>{{ raw }}</pre>
      </details>
    </el-card>
  </div>
</template>

<style scoped>
.devenv-page .head { display: flex; align-items: center; justify-content: space-between; }
.devenv-page .tip { color: #909399; font-size: 12px; margin-top: 6px; }
.devenv-page .tip.error { color: #f56c6c; }
.devenv-page .raw { margin-top: 14px; }
.devenv-page .raw pre { background: #f7f8fa; padding: 10px; border-radius: 8px; font-size: 12px; white-space: pre-wrap; }
</style>