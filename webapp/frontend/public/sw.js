/* 家庭网盘 Service Worker（手写，不依赖 workbox） */
/* eslint-disable no-restricted-globals */
// 缓存名带着构建版本：构建的最后一步（scripts/version-sw.mjs）把下面缓存名里的占位符换成产物哈希，
// 前端一更新版本就变，新的 Service Worker 激活时会删掉旧版本的缓存
const CACHE = 'nasweb-__NASWEB_BUILD__'

// 安装时预缓存的资源
const PRECACHE = [
  '/',
  '/manifest.webmanifest',
  '/icons/icon-192.png',
  '/icons/icon-512.png',
  '/icons/icon-maskable-512.png',
  '/icons/apple-touch-icon.png',
]

self.addEventListener('install', (event) => {
  event.waitUntil(
    (async () => {
      const cache = await caches.open(CACHE)
      // 逐个预缓存，单个失败不影响整体安装
      await Promise.allSettled(PRECACHE.map((url) => cache.add(new Request(url, { cache: 'reload' }))))
      await self.skipWaiting()
    })()
  )
})

self.addEventListener('activate', (event) => {
  event.waitUntil(
    (async () => {
      const keys = await caches.keys()
      await Promise.all(keys.filter((k) => k !== CACHE).map((k) => caches.delete(k)))
      await self.clients.claim()
    })()
  )
})

/** 导航请求：先网络，失败回退到缓存里的 '/' */
async function networkFirst(event) {
  const cache = await caches.open(CACHE)
  try {
    const res = await fetch(event.request)
    if (res && res.ok) cache.put('/', res.clone())
    return res
  } catch (err) {
    const cached = (await cache.match('/')) || (await cache.match(event.request))
    if (cached) return cached
    return new Response('离线状态，无法访问', {
      status: 503,
      headers: { 'Content-Type': 'text/plain; charset=utf-8' },
    })
  }
}

/** 带哈希的静态资源：缓存优先，后台更新 */
async function cacheFirst(event) {
  const req = event.request
  const cache = await caches.open(CACHE)
  const cached = await cache.match(req)
  const update = fetch(req)
    .then((res) => {
      if (res && res.ok) cache.put(req, res.clone())
      return res
    })
    .catch(() => undefined)
  if (cached) {
    event.waitUntil(update.then(() => undefined))
    return cached
  }
  const res = await update
  return res || Response.error()
}

/** 其余同源静态资源：stale-while-revalidate */
async function staleWhileRevalidate(event) {
  const req = event.request
  const cache = await caches.open(CACHE)
  const cached = await cache.match(req)
  const network = fetch(req)
    .then((res) => {
      if (res && res.ok) cache.put(req, res.clone())
      return res
    })
    .catch(() => undefined)
  if (cached) {
    event.waitUntil(network.then(() => undefined))
    return cached
  }
  const res = await network
  return res || Response.error()
}

self.addEventListener('fetch', (event) => {
  const req = event.request
  if (req.method !== 'GET') return
  const url = new URL(req.url)
  if (url.origin !== location.origin) return
  // 接口请求永远不拦截，直接放行
  if (url.pathname.startsWith('/api/')) return

  if (req.mode === 'navigate') {
    event.respondWith(networkFirst(event))
    return
  }
  if (url.pathname.startsWith('/assets/')) {
    event.respondWith(cacheFirst(event))
    return
  }
  event.respondWith(staleWhileRevalidate(event))
})
