import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'
import type { Plugin } from 'vite'

// The platform brand is fixed per build: a deployment supplies its own file through
// APP_BRAND_FILE, the same file the API reads, so no brand string lives in this app. A
// relative path means the same as for the API: relative to the repository root.
export function brand(): Plugin {
  const file = resolve(import.meta.dirname, '..', process.env.APP_BRAND_FILE ?? 'config/brand.json')
  const id = 'virtual:brand'
  return {
    name: 'brand',
    resolveId: (source) => (source === id ? '\0' + id : undefined),
    load(source) {
      if (source !== '\0' + id) return
      this.addWatchFile(file)
      return `export default ${readFileSync(file, 'utf8')}`
    },
  }
}
