/**
 * @file precompress.mjs
 * @description Writes a gzip (.gz) and a brotli (.br) copy next to each compressible file of the frontend build, so the Go server sends the small file as it is and never compresses an asset at request time. Uses Node's own zlib: no dependency.
 * Used by: package.json (`npm run build`, after `vite build`, so the Dockerfile gets it too). backend/internal/server/static.go serves the copies.
 */
import { brotliCompressSync, constants, gzipSync } from 'node:zlib'
import { readdirSync, readFileSync, statSync, writeFileSync } from 'node:fs'
import { extname, join } from 'node:path'
import { pathToFileURL } from 'node:url'

const TYPES = new Set(['.js', '.css', '.html', '.svg', '.json', '.webmanifest', '.txt', '.xml', '.mjs'])
const MIN_BYTES = 1024

/** Every compressible file under dir. */
function compressible(dir) {
  const out = []
  for (const name of readdirSync(dir)) {
    const path = join(dir, name)
    if (statSync(path).isDirectory()) out.push(...compressible(path))
    else if (TYPES.has(extname(name)) && statSync(path).size >= MIN_BYTES) out.push(path)
  }
  return out
}

/** Writes the copies that are smaller than the original; returns how many files it wrote. */
function precompress(dir) {
  let written = 0
  for (const path of compressible(dir)) {
    const raw = readFileSync(path)
    const gz = gzipSync(raw, { level: 9 })
    if (gz.length < raw.length) {
      writeFileSync(`${path}.gz`, gz)
      written++
    }
    const br = brotliCompressSync(raw, { params: { [constants.BROTLI_PARAM_QUALITY]: 11, [constants.BROTLI_PARAM_SIZE_HINT]: raw.length } })
    if (br.length < raw.length) {
      writeFileSync(`${path}.br`, br)
      written++
    }
  }
  return written
}

if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) {
  const dir = process.argv[2] ?? 'dist'
  console.log(`precompress: ${precompress(dir)} files written in ${dir}`)
}
