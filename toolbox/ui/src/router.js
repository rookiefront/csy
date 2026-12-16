import { createRouter, createWebHashHistory } from 'vue-router'

const routes = [
  { path: '/', redirect: '/env' },
  { path: '/env', component: () => import('./pages/env/index.vue'), meta: { title: '环境变量' } },
  { path: '/java', component: () => import('./pages/java/index.vue'), meta: { title: 'Java 环境' } },
  { path: '/flutter', component: () => import('./pages/flutter/index.vue'), meta: { title: 'Flutter 环境' } },
  { path: '/android', component: () => import('./pages/android/index.vue'), meta: { title: '安卓模拟器' } },
  { path: '/proxy', component: () => import('./pages/proxy/index.vue'), meta: { title: '代理管理' } },
  { path: '/sync', component: () => import('./pages/sync/index.vue'), meta: { title: '远程同步' } },
  { path: '/:pathMatch(.*)*', redirect: '/env' },
]

export default createRouter({
  history: createWebHashHistory(),
  routes,
})