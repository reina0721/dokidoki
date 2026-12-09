import path from 'node:path'
import { defineConfig } from 'vite'
import react from '@vitejs/plugin-react-swc'
import tailwindcss from '@tailwindcss/vite'
import { tanstackRouter } from '@tanstack/router-plugin/vite'

const root = import.meta.dirname
const shared = path.resolve(root, '../src/components')

export default defineConfig({
  root,
  base: '/examples/',
  cacheDir: '../node_modules/.vite/examples',
  plugins: [
    tanstackRouter({
      target: 'react',
      autoCodeSplitting: true,
      routesDirectory: path.join(root, 'src/routes'),
      generatedRouteTree: path.join(root, 'src/routeTree.gen.ts'),
    }),
    react(),
    tailwindcss(),
  ],
  resolve: {
    alias: {
      '@/components/ui': path.join(shared, 'ui'),
      '@/components/data-table': path.join(shared, 'data-table'),
      '@': path.join(root, 'src'),
    },
  },
  build: { outDir: '../public/examples', emptyOutDir: true },
})