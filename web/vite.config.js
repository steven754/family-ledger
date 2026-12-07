import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'
export default defineConfig({ plugins: [vue()], test: { include: ['src/**/*.test.js'] }, server: { proxy: { '/api': { target: process.env.DEV_API_TARGET || 'http://127.0.0.1:18080', changeOrigin: false } } } })
