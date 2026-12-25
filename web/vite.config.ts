import path from 'node:path';
import tailwindcss from '@tailwindcss/vite';
import react from '@vitejs/plugin-react';
import { defineConfig } from 'vitest/config';

const apiTarget = process.env.LEARNINGWIKI_API_TARGET ?? 'http://127.0.0.1:8766';

export default defineConfig({
  plugins: [react(), tailwindcss()],
  resolve: {
    alias: {
      '@': path.resolve(import.meta.dirname, './src'),
    },
  },
  server: {
    host: '127.0.0.1',
    port: 5173,
    proxy: {
      // 同源代理至本地 learningwiki web，保持 HttpOnly Cookie 与 Origin 校验一致
      '/api': apiTarget,
      '/auth': apiTarget,
      '/docs': apiTarget,
      '/openapi.json': apiTarget,
      '/robots.txt': apiTarget,
    },
  },
  build: {
    target: 'es2026',
    outDir: 'dist',
    emptyOutDir: true,
    sourcemap: false,
    rolldownOptions: {
      output: {
        codeSplitting: {
          groups: [
            { name: 'vendor-react', test: /node_modules[\\/](react|react-dom|scheduler)[\\/]/ },
            { name: 'vendor-tanstack', test: /node_modules[\\/]@tanstack[\\/]/ },
            {
              name: 'vendor-markdown',
              test: /node_modules[\\/](react-markdown|remark-|rehype-|unified|mdast-|micromark|hast-)/,
            },
            {
              name: 'vendor-three',
              test: /node_modules[\\/](three|@react-three)[\\/]/,
            },
            { name: 'vendor-graph', test: /node_modules[\\/]d3-/ },
          ],
        },
      },
    },
  },
  test: {
    environment: 'node',
    include: ['src/**/*.test.{ts,tsx}'],
  },
});
