import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'

// 产物由 Go 的 go:embed 打进 csy，路径都用相对路径，挂在哪个前缀下都能跑。
export default defineConfig({
  base: './',
  plugins: [vue()],
  build: {
    outDir: 'dist',
    emptyOutDir: true,
  },
})