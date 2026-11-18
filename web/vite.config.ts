import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'

export default defineConfig({
  // 相对资源路径：Go exe 内嵌后从任意路径加载都能找到 JS/CSS
  base: './',
  plugins: [vue()],
  build: {
    // Win7 上可用的最后一代浏览器为 Chrome/Edge 109，es2020 在其上完整可用
    target: 'es2020',
  },
  server: {
    port: 5174,
    // 开发态：API 代理到本地 Go 服务（go run . -port 8765 -no-browser）
    proxy: {
      '/api': {
        target: 'http://127.0.0.1:8765',
        changeOrigin: false,
      },
    },
  },
})
