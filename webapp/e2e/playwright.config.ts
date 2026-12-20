import { execFileSync } from 'node:child_process'
import path from 'node:path'
import type { PlaywrightTestConfig } from '@playwright/test'

// 环境变量：
//   E2E_BASE_URL     指定后不在本机启动服务，直接测这个地址（例如 https://192.168.31.98，测板子上的部署）
//   E2E_PASSWORD     登录密码（本机默认 e2e-local-password；指定 E2E_BASE_URL 时必须给出，哪怕是空值：
//                    板子上的应用不设密码时写 E2E_PASSWORD=）
//   E2E_NO_PASSWORD  本机测试时设了它（任意非空值），启动的就是不设密码的后端
//   E2E_PORT         本机启动的后端端口（默认从 18080 起挑一个空闲的，一般不用管）
//
// 前端是编译时嵌进后端程序的，所以本机测试测的也是 webapp/dist/nasweb-local(.exe) 这一个程序，
// 和板子上跑的是同一套；前端改了要先运行 webapp/build.sh --go-only 重新编译。

const externalBase = process.env.E2E_BASE_URL
const password = process.env.E2E_PASSWORD ?? 'e2e-local-password'
if (externalBase && process.env.E2E_PASSWORD === undefined) {
  throw new Error('使用 E2E_BASE_URL 时必须同时提供 E2E_PASSWORD（应用不设密码时写 E2E_PASSWORD=）')
}
const noPassword = !externalBase && Boolean(process.env.E2E_NO_PASSWORD)

// 同步探测端口是否空闲（配置文件需要同步导出，不能用异步探测）
function isPortFreeSync(port: number): boolean {
  const probe =
    "const n=require('net').createServer();" +
    "n.once('error',()=>process.exit(1));" +
    "n.once('listening',()=>{n.close(()=>process.exit(0))});" +
    `n.listen(${port},'127.0.0.1');`
  try {
    execFileSync(process.execPath, ['-e', probe], { timeout: 8000, stdio: 'ignore' })
    return true
  } catch {
    return false
  }
}

function pickPort(start: number): number {
  for (let p = start; p < start + 20; p++) {
    if (isPortFreeSync(p)) return p
  }
  throw new Error(`在 ${start}~${start + 19} 范围内没有找到空闲端口`)
}

// 板子用的是自签证书。Playwright 的 ignoreHTTPSErrors 管不到 Service Worker 脚本的下载
// （Chromium 对这类请求照样报证书错误，注册会失败），所以再让浏览器按公钥信任板子：
// Chromium 的 --ignore-certificate-errors-spki-list 只对这一个公钥生效，相当于手机上装了 CA 证书。
// 同样要同步取得（配置文件是同步导出的）。
function serverSpkiHash(url: URL): string {
  // 不设 servername：Node 不接受用 IP 地址当 TLS 的服务器名（会挂在握手阶段）
  const script = `
    const tls = require('node:tls'), { X509Certificate, createHash } = require('node:crypto');
    const timer = setTimeout(() => { console.error('取板子证书超时'); process.exit(1); }, 15000);
    const s = tls.connect({ host: ${JSON.stringify(url.hostname)}, port: ${url.port || 443}, rejectUnauthorized: false }, () => {
      try {
        const der = s.getPeerCertificate(true).raw;
        const spki = new X509Certificate(der).publicKey.export({ type: 'spki', format: 'der' });
        process.stdout.write(createHash('sha256').update(spki).digest('base64'));
      } catch (e) {
        console.error('取板子证书失败：' + e.message);
        process.exitCode = 1;
      }
      s.destroy();
      clearTimeout(timer);
    });
    s.on('error', (e) => { console.error('取板子证书失败：' + e.message); process.exit(1); });
  `
  return execFileSync(process.execPath, ['-e', script], { encoding: 'utf8', timeout: 20000 }).trim()
}

const launchArgs: string[] = []
if (externalBase) {
  const url = new URL(externalBase)
  if (url.protocol === 'https:') launchArgs.push('--ignore-certificate-errors-spki-list=' + serverSpkiHash(url))
}

let baseURL: string
let webServer: PlaywrightTestConfig['webServer']
if (externalBase) {
  baseURL = externalBase
} else {
  // 端口挑好以后写回环境变量：worker 进程会重新加载这个配置文件，要从环境里拿到同一个端口
  let port: number
  if (process.env.E2E_PORT) {
    port = Number(process.env.E2E_PORT)
  } else {
    port = pickPort(18080)
    process.env.E2E_PORT = String(port)
  }
  baseURL = `http://127.0.0.1:${port}`
  webServer = {
    command: 'bash serve.sh',
    url: `http://127.0.0.1:${port}/api/health`,
    cwd: __dirname,
    env: { E2E_PORT: String(port), E2E_PASSWORD: password, E2E_NO_PASSWORD: noPassword ? '1' : '' },
    timeout: 120_000,
    reuseExistingServer: false,
  }
}

const config: PlaywrightTestConfig = {
  testDir: __dirname,
  timeout: 60_000,
  expect: { timeout: 10_000 },
  workers: 1,
  fullyParallel: false,
  forbidOnly: !!process.env.CI,
  outputDir: path.join(__dirname, 'test-results'),
  reporter: [['list']],
  use: {
    baseURL,
    channel: 'msedge',
    ignoreHTTPSErrors: true,
    trace: 'retain-on-failure',
    actionTimeout: 15_000,
    navigationTimeout: 30_000,
    launchOptions: { args: launchArgs },
  },
  webServer,
  projects: [
    {
      name: 'mobile',
      use: {
        viewport: { width: 390, height: 844 },
        isMobile: true,
        hasTouch: true,
        deviceScaleFactor: 2,
      },
    },
    {
      name: 'desktop',
      use: {
        viewport: { width: 1280, height: 800 },
      },
    },
  ],
}

export default config
