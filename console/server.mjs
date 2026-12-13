// Production server: static files from the client build, everything else (the app shell
// and the BFF routes) through the Start fetch handler. A few lines instead of an extra
// server framework.
import { createReadStream } from 'node:fs'
import { stat } from 'node:fs/promises'
import { createServer } from 'node:http'
import { extname, join, normalize } from 'node:path'
import { Readable } from 'node:stream'
import app from './dist/server/server.js'

const root = join(import.meta.dirname, 'dist/client')
const types = {
  '.js': 'text/javascript', '.css': 'text/css', '.svg': 'image/svg+xml', '.png': 'image/png',
  '.ico': 'image/x-icon', '.json': 'application/json', '.webmanifest': 'application/manifest+json',
  '.woff2': 'font/woff2', '.txt': 'text/plain',
}

async function staticFile(pathname) {
  const file = normalize(join(root, decodeURIComponent(pathname)))
  if (!file.startsWith(root + '/')) return null
  const s = await stat(file).catch(() => null)
  return s?.isFile() ? { file, size: s.size } : null
}

const server = createServer(async (req, res) => {
  try {
    const url = new URL(req.url ?? '/', `http://${req.headers.host ?? 'localhost'}`)
    if (req.method === 'GET' || req.method === 'HEAD') {
      const f = await staticFile(url.pathname)
      if (f) {
        res.writeHead(200, {
          'content-type': types[extname(f.file)] ?? 'application/octet-stream',
          'content-length': f.size,
          // Hashed build assets never change; everything else may.
          'cache-control': url.pathname.startsWith('/assets/') ? 'public, max-age=31536000, immutable' : 'public, max-age=3600',
        })
        if (req.method === 'HEAD') return res.end()
        return createReadStream(f.file).pipe(res)
      }
    }
    const headers = new Headers()
    for (const [k, v] of Object.entries(req.headers)) {
      if (Array.isArray(v)) v.forEach((x) => headers.append(k, x))
      else if (v !== undefined) headers.set(k, v)
    }
    const hasBody = req.method !== 'GET' && req.method !== 'HEAD'
    const response = await app.fetch(
      new Request(url, { method: req.method, headers, body: hasBody ? Readable.toWeb(req) : undefined, duplex: 'half' }),
    )
    const out = {}
    response.headers.forEach((v, k) => {
      if (k !== 'set-cookie') out[k] = v
    })
    const cookies = response.headers.getSetCookie()
    if (cookies.length) out['set-cookie'] = cookies
    res.writeHead(response.status, out)
    if (response.body) Readable.fromWeb(response.body).pipe(res)
    else res.end()
  } catch (err) {
    console.error(err)
    if (!res.headersSent) res.writeHead(500)
    res.end()
  }
})

const port = Number(process.env.PORT ?? 3000)
server.listen(port, () => console.log(`console listening on :${port}`))
