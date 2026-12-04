<script setup>
import { useRoute } from 'vue-router'

const route = useRoute()
const tabs = [
  { path: '/env', label: '环境变量' },
  { path: '/java', label: 'Java 环境' },
  { path: '/flutter', label: 'Flutter 环境' },
  { path: '/android', label: '安卓模拟器' },
  { path: '/proxy', label: '代理管理' },
]
</script>

<template>
  <div class="csy-devenv">
    <header class="head">
      <span class="brand">开发环境</span>
      <nav class="tabs">
        <router-link v-for="tab in tabs" :key="tab.path" :to="tab.path" class="tab"
                     active-class="on">{{ tab.label }}</router-link>
      </nav>
      <span class="hint">由 csy 统一维护</span>
    </header>
    <main class="body">
      <router-view />
    </main>
  </div>
</template>

<style scoped>
.csy-devenv { min-height: 100vh; background: #f5f7fa; }
.head {
  display: flex; align-items: center; gap: 18px;
  padding: 10px 16px; background: #fff; border-bottom: 1px solid #ebeef5;
  position: sticky; top: 0; z-index: 10;
}
.brand { font-weight: 700; color: #303133; }
.tabs { display: flex; gap: 4px; flex-wrap: wrap; }
.tab {
  padding: 6px 12px; border-radius: 6px; color: #606266;
  text-decoration: none; font-size: 13px;
}
.tab:hover { background: #f2f6ff; color: #409eff; }
.tab.on { background: #ecf5ff; color: #409eff; font-weight: 600; }
.hint { margin-left: auto; color: #c0c4cc; font-size: 12px; }
.body { padding: 14px; }
</style>