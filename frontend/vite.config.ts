import {resolve} from 'node:path'
import {defineConfig} from 'vite'
import {svelte} from '@sveltejs/vite-plugin-svelte'

export default defineConfig({
  plugins: [svelte(), {
    name: 'drop-redundant-tabler-font-formats',
    generateBundle(_options, bundle) {
      const dropped: string[] = []
      for (const name of Object.keys(bundle)) {
        if (/tabler-icons[^/\\]*\.(ttf|woff)$/i.test(name)) {
          delete bundle[name]
          dropped.push(name.split(/[/\\]/).pop()!)
        }
      }
      if (dropped.length === 0) return
      const esc = (s: string) => s.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')
      const refRe = new RegExp(`,?\\s*url\\([^)]*(?:${dropped.map(esc).join('|')})[^)]*\\)\\s*format\\([^)]*\\)`, 'gi')
      for (const output of Object.values(bundle)) {
        if (output.type !== 'asset' || !output.fileName.endsWith('.css')) continue
        const css = typeof output.source === 'string' ? output.source : Buffer.from(output.source).toString('utf8')
        output.source = css.replace(refRe, '')
      }
    }
  }, {
    name: 'bundled-license-inventory',
    generateBundle(_options, bundle) {
      const packages = new Set<string>()
      for (const output of Object.values(bundle)) {
        if (output.type !== 'chunk') continue
        for (const id of Object.keys(output.modules)) {
          const normalized = id.replace(/\\/g, '/')
          if (!normalized.includes('/node_modules/')) continue
          const relative = normalized.split('/node_modules/').pop()!
          const segments = relative.split('/')
          packages.add(segments.slice(0, relative.startsWith('@') ? 2 : 1).join('/'))
        }
      }
      this.emitFile({type: 'asset', fileName: 'licenses/bundled-packages.json', source: JSON.stringify([...packages].sort(), null, 2)})
    }
  }],
  assetsInclude: ['**/*.glb'],
  build: {
    rollupOptions: {
      input: {
        main: resolve(__dirname, 'index.html'),
        console: resolve(__dirname, 'console.html'),
        notify: resolve(__dirname, 'notify.html'),
        shortcut: resolve(__dirname, 'shortcut.html')
      },
      external: ['/wails/runtime.js'],
      output: {
        manualChunks(id) {
          if (/\.png\?inline$/.test(id)) return 'inline-images'
          if (id.includes('node_modules')) {
            if (id.includes('three')) return 'vendor-three'
            return 'vendor'
          }
        }
      }
    },
    chunkSizeWarningLimit: 1000
  }
})
