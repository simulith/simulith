import react from '@vitejs/plugin-react';
import path from 'node:path';
import { defineConfig } from 'vite';

const runtimeTarget = process.env.VITE_RUNTIME_PROXY ?? 'http://127.0.0.1:4566';
const serverPort = Number(process.env.PORT) || Number(process.env.VITE_PORT) || 9080;

export default defineConfig({
  plugins: [react()],
  resolve: {
    alias: {
      '@': path.resolve(__dirname, './src'),
    },
  },
  server: {
    port: serverPort,
    proxy: {
      '/runtime': {
        target: runtimeTarget,
        changeOrigin: true,
        rewrite: (p) => p.replace(/^\/runtime/, ''),
      },
      '/_simulith': {
        target: runtimeTarget,
        changeOrigin: true,
      },
    },
  },
});
