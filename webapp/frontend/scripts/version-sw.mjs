// 构建后给 Service Worker（dist/sw.js）的缓存名写上版本（package.json 的 build 脚本最后调用）。
// 版本取自 dist/assets 里带内容哈希的文件名：前端内容一变版本就变，
// 新的 Service Worker 激活时会删掉旧版本的缓存。
import { createHash } from 'node:crypto'
import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'

const dist = fileURLToPath(new URL('../dist/', import.meta.url))
const sw = path.join(dist, 'sw.js')

const assets = fs
  .readdirSync(path.join(dist, 'assets'))
  .sort()
  .join('\n')
const version = createHash('sha1').update(assets).digest('hex').slice(0, 10)

const source = fs.readFileSync(sw, 'utf8')
if (!source.includes('__NASWEB_BUILD__')) {
  throw new Error(`${sw} 里找不到 __NASWEB_BUILD__（public/sw.js 被改动过？）`)
}
fs.writeFileSync(sw, source.replaceAll('__NASWEB_BUILD__', version))
console.log(`Service Worker 缓存版本：${version}`)
