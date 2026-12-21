import type { Page } from '@playwright/test'
import type { NasApi } from './helpers'
import { expect, loginViaUi, makeBinary, makeClip, openFolder, test } from './helpers'

// 视频播放器。测试用的视频是浏览器现场录的 12 秒小视频（见 helpers 里的 makeClip）。
// 双击用真的触摸（手机视口）或真的鼠标双击；滑动、长按、拖进度条用合成的指针事件，和真事件走同一段代码。

interface VideoState {
  paused: boolean
  t: number
  dur: number
  rate: number
  nativeControls: boolean
  trackMode: string
  cueText: string
}

async function state(page: Page): Promise<VideoState> {
  return page.evaluate(() => {
    const v = document.querySelector('[data-testid="vp-video"]') as HTMLVideoElement
    const track = v.textTracks[0]
    return {
      paused: v.paused,
      t: v.currentTime,
      dur: v.duration,
      rate: v.playbackRate,
      nativeControls: v.hasAttribute('controls'),
      trackMode: track ? track.mode : '',
      cueText: track?.cues?.[0]?.text ?? '',
    }
  })
}

const isMobile = (): boolean => test.info().project.name === 'mobile'

/** 上传几个测试视频（同一段录像，不同的名字），登录，进入文件夹，点开第一个。等它开始播。 */
async function openVideos(page: Page, api: NasApi, workFolder: string, names: string[]): Promise<void> {
  await loginViaUi(page)
  const clip = await makeClip(page)
  for (const n of names) await api.upload(workFolder, n, clip)
  await openFolder(page, workFolder)
  await page.getByTestId('entry-item').filter({ hasText: names[0] }).click()
  await expect(page.getByTestId('video-player')).toBeVisible()
  await expect.poll(async () => (await state(page)).dur, { timeout: 15_000 }).toBeGreaterThan(10)
}

async function box(page: Page, testId: string): Promise<{ x: number; y: number; w: number; h: number }> {
  const b = (await page.getByTestId(testId).boundingBox())!
  return { x: b.x, y: b.y, w: b.width, h: b.height }
}

/** 在画面上合成一个指针事件（手指） */
async function pointer(page: Page, type: 'pointerdown' | 'pointermove' | 'pointerup', x: number, y: number): Promise<void> {
  await page.evaluate(
    ([t, px, py]) => {
      document.querySelector('[data-testid="vp-stage"]')!.dispatchEvent(
        new PointerEvent(t, {
          pointerId: 1,
          pointerType: 'touch',
          isPrimary: true,
          clientX: px,
          clientY: py,
          bubbles: true,
          cancelable: true,
          button: 0,
          buttons: t === 'pointerup' ? 0 : 1,
        })
      )
    },
    [type, x, y] as const
  )
}

/** 双击画面上的某一点（手机：真的触摸两下；桌面：真的鼠标双击） */
async function doubleTap(page: Page, x: number, y: number): Promise<void> {
  if (isMobile()) {
    await page.touchscreen.tap(x, y)
    await page.waitForTimeout(80)
    await page.touchscreen.tap(x, y)
  } else {
    await page.mouse.dblclick(x, y)
  }
}

/** 画面上的三个点：左边三分之一、中间、右边三分之一的中间高度 */
async function zones(page: Page): Promise<{ left: number; center: number; right: number; y: number }> {
  const s = await box(page, 'vp-stage')
  return { left: s.x + s.w * 0.15, center: s.x + s.w * 0.5, right: s.x + s.w * 0.85, y: s.y + s.h * 0.4 }
}

test.describe('视频播放器', () => {
  test('V1 自己的控制条：视频上没有浏览器原生的 controls，该有的按钮都在', async ({ page, api, workFolder }) => {
    await openVideos(page, api, workFolder, ['clip.webm'])
    expect((await state(page)).nativeControls).toBe(false)
    await expect(page.getByTestId('preview-title')).toHaveText('clip.webm')
    for (const id of ['vp-controls', 'vp-play', 'vp-back', 'vp-fwd', 'vp-seek', 'vp-speed', 'vp-fullscreen', 'preview-close', 'preview-download']) {
      await expect(page.getByTestId(id)).toBeVisible()
    }
  })

  test('V2 点开就自动播放，时间在往前走', async ({ page, api, workFolder }) => {
    await openVideos(page, api, workFolder, ['clip.webm'])
    await expect.poll(async () => (await state(page)).paused).toBe(false)
    const a = (await state(page)).t
    await page.waitForTimeout(1200)
    const b = (await state(page)).t
    expect(b - a).toBeGreaterThan(0.6)
  })

  test('V3 “前进 10 秒”“后退 10 秒”各跳 10 秒', async ({ page, api, workFolder }) => {
    await openVideos(page, api, workFolder, ['clip.webm'])
    await expect.poll(async () => (await state(page)).paused).toBe(false)
    const t0 = (await state(page)).t
    await page.getByTestId('vp-fwd').click()
    const t1 = (await state(page)).t
    expect(Math.abs(t1 - (t0 + 10))).toBeLessThan(1.5)
    await expect(page.getByTestId('vp-burst')).toContainText('前进 10 秒')
    await page.getByTestId('vp-back').click()
    const t2 = (await state(page)).t
    expect(Math.abs(t2 - (t1 - 10))).toBeLessThan(1.5)
    await expect(page.getByTestId('vp-burst')).toContainText('后退 10 秒')
  })

  test('V4 双击画面右边前进、左边后退、中间暂停和继续', async ({ page, api, workFolder }) => {
    await openVideos(page, api, workFolder, ['clip.webm'])
    await expect.poll(async () => (await state(page)).paused).toBe(false)
    const z = await zones(page)

    await doubleTap(page, z.right, z.y)
    await expect.poll(async () => (await state(page)).t).toBeGreaterThan(9)
    const t1 = (await state(page)).t
    await page.waitForTimeout(150)
    await doubleTap(page, z.left, z.y)
    await expect.poll(async () => (await state(page)).t).toBeLessThan(t1 - 8)

    await doubleTap(page, z.center, z.y)
    await expect.poll(async () => (await state(page)).paused).toBe(true)
    await doubleTap(page, z.center, z.y)
    await expect.poll(async () => (await state(page)).paused).toBe(false)
  })

  test('V5 在画面上左右滑动调进度：滑动中有提示，松手才跳', async ({ page, api, workFolder }) => {
    await openVideos(page, api, workFolder, ['clip.webm'])
    await expect.poll(async () => (await state(page)).paused).toBe(false)
    const s = await box(page, 'vp-stage')
    const y = s.y + s.h * 0.4
    const x0 = s.x + s.w * 0.1
    // 滑过画面宽度的 10%：一屏宽算 90 秒，也就是 9 秒（视频只有 12 秒，滑多了会停在结尾）
    const x1 = x0 + s.w * 0.1
    const before = (await state(page)).t

    await pointer(page, 'pointerdown', x0, y)
    for (let i = 1; i <= 5; i++) await pointer(page, 'pointermove', x0 + ((x1 - x0) * i) / 5, y)
    await expect(page.getByTestId('vp-hud')).toContainText('前进')
    await expect(page.getByTestId('vp-hud')).toContainText('9 秒')
    // 还没松手：没有跳
    expect((await state(page)).t - before).toBeLessThan(1.5)
    await pointer(page, 'pointerup', x1, y)
    await expect(page.getByTestId('vp-hud')).toHaveCount(0)
    const after = (await state(page)).t
    expect(after - before).toBeGreaterThan(6)
    expect(after - before).toBeLessThan(11)
  })

  test('V6（预期 FAIL）倍速菜单选 1.5，换一个视频还是 1.5', async ({ page, api, workFolder }) => {
    await openVideos(page, api, workFolder, ['a.webm', 'b.webm'])
    await expect(page.getByTestId('vp-speed')).toHaveText('倍速')
    await page.getByTestId('vp-speed').click()
    await expect(page.getByTestId('vp-speed-menu')).toBeVisible()
    await page.getByTestId('vp-speed-1.5').click()
    await expect(page.getByTestId('vp-speed-menu')).toHaveCount(0)
    expect((await state(page)).rate).toBe(1.5)
    await expect(page.getByTestId('vp-speed')).toHaveText('1.5×')

    await page.getByTestId('vp-next').click()
    await expect(page.getByTestId('preview-title')).toHaveText('b.webm')
    await expect.poll(async () => (await state(page)).rate).toBe(1.5)
    await expect(page.getByTestId('vp-speed')).toHaveText('1.5×')
  })

  test('V7 播放中按住画面：临时加倍，松手恢复', async ({ page, api, workFolder }) => {
    await openVideos(page, api, workFolder, ['clip.webm'])
    await expect.poll(async () => (await state(page)).paused).toBe(false)
    const s = await box(page, 'vp-stage')
    const x = s.x + s.w * 0.5
    const y = s.y + s.h * 0.4

    await pointer(page, 'pointerdown', x, y)
    await expect.poll(async () => (await state(page)).rate, { timeout: 3000 }).toBe(2)
    await expect(page.getByTestId('vp-hud')).toContainText('倍速播放中')
    await expect(page.getByTestId('vp-hud')).toContainText('2.0×')
    await pointer(page, 'pointerup', x, y)
    await expect.poll(async () => (await state(page)).rate).toBe(1)
    await expect(page.getByTestId('vp-hud')).toHaveCount(0)
    // 按住时不算单击：控制条不会因此被切换
    expect((await state(page)).paused).toBe(false)
  })

  test('V8 把进度条拖到中间：跳到时长的一半', async ({ page, api, workFolder }) => {
    await openVideos(page, api, workFolder, ['clip.webm'])
    await page.getByTestId('vp-play').click() // 先暂停，时间不会自己走
    await expect.poll(async () => (await state(page)).paused).toBe(true)
    const seek = await box(page, 'vp-seek')
    await page.mouse.move(seek.x + 2, seek.y + seek.h / 2)
    await page.mouse.down()
    await page.mouse.move(seek.x + seek.w / 2, seek.y + seek.h / 2, { steps: 6 })
    await expect(page.getByTestId('vp-time')).toContainText('0:0') // 拖着的时候显示目标时间
    await page.mouse.up()
    const st = await state(page)
    expect(Math.abs(st.t - st.dur / 2)).toBeLessThan(0.6)
  })

  test('V9 记住看到哪里：关掉再打开，从上次的位置继续；能从头开始', async ({ page, api, workFolder }) => {
    await openVideos(page, api, workFolder, ['clip.webm'])
    await expect.poll(async () => (await state(page)).paused).toBe(false)
    // 先暂停，把进度条点到一半多一点。只有“开头超过 5 秒、离结尾超过 5 秒”的位置才会被记住，
    // 测试视频只有 12 秒，所以要落在 5–7 秒之间；用点进度条而不是等它播过去，结果才是确定的
    await page.getByTestId('vp-play').click()
    await expect.poll(async () => (await state(page)).paused).toBe(true)
    const seek = await box(page, 'vp-seek')
    await page.mouse.click(seek.x + seek.w * 0.55, seek.y + seek.h / 2)
    const st = await state(page)
    expect(st.t).toBeGreaterThan(5)
    expect(st.t).toBeLessThan(st.dur - 5)
    const left = st.t
    await page.getByTestId('preview-close').click()
    await expect(page.getByTestId('video-player')).toHaveCount(0)

    await page.getByTestId('entry-item').filter({ hasText: 'clip.webm' }).click()
    await expect(page.getByTestId('vp-resume')).toBeVisible()
    await expect(page.getByTestId('vp-resume')).toContainText('已从')
    await expect.poll(async () => Math.abs((await state(page)).t - left), { timeout: 10_000 }).toBeLessThan(2)

    await page.getByTestId('vp-restart').click()
    await expect.poll(async () => (await state(page)).t).toBeLessThan(1.5)
    await expect(page.getByTestId('vp-resume')).toHaveCount(0)
  })

  test('V10 “下一个”：换到同文件夹的下一个视频，从头开始放', async ({ page, api, workFolder }) => {
    await openVideos(page, api, workFolder, ['a.webm', 'b.webm'])
    await page.getByTestId('vp-fwd').click()
    await expect(page.getByTestId('vp-prev')).toBeDisabled()
    await expect(page.getByTestId('vp-next')).toBeEnabled()

    await page.getByTestId('vp-next').click()
    await expect(page.getByTestId('preview-title')).toHaveText('b.webm')
    await expect.poll(async () => (await state(page)).paused).toBe(false)
    expect((await state(page)).t).toBeLessThan(2)
    await expect(page.getByTestId('vp-next')).toBeDisabled()
    await expect(page.getByTestId('vp-prev')).toBeEnabled()

    // 选集：列出同文件夹的视频，当前的高亮
    await page.getByTestId('vp-episodes').click()
    await expect(page.getByTestId('vp-episode')).toHaveCount(1)
    await expect(page.getByTestId('vp-episode-current')).toContainText('b.webm')
    await page.getByTestId('vp-episode').click()
    await expect(page.getByTestId('preview-title')).toHaveText('a.webm')
    await expect(page.getByTestId('vp-episode-list')).toHaveCount(0)
  })

  test('V11 全屏：进了再退', async ({ page, api, workFolder }) => {
    await openVideos(page, api, workFolder, ['clip.webm'])
    await page.getByTestId('vp-fullscreen').click()
    await expect.poll(() => page.evaluate(() => document.fullscreenElement?.getAttribute('data-testid'))).toBe('video-player')
    await page.getByTestId('vp-fullscreen').click()
    await expect.poll(() => page.evaluate(() => document.fullscreenElement)).toBeNull()
    await expect(page.getByTestId('video-player')).toBeVisible()
  })

  test('V12 同名字幕：自动带上，能关掉', async ({ page, api, workFolder }) => {
    await loginViaUi(page)
    await api.upload(workFolder, 'clip.webm', await makeClip(page))
    await api.upload(
      workFolder,
      'clip.srt',
      Buffer.from('1\n00:00:00,000 --> 00:00:11,000\n字幕内容 subtitle-e2e-7788\n', 'utf8')
    )
    await openFolder(page, workFolder)
    await page.getByTestId('entry-item').filter({ hasText: 'clip.webm' }).click()
    await expect(page.getByTestId('video-player')).toBeVisible()
    await expect(page.getByTestId('vp-subtitles')).toBeVisible()
    await expect.poll(async () => (await state(page)).cueText).toContain('subtitle-e2e-7788')
    expect((await state(page)).trackMode).toBe('showing')

    await page.getByTestId('vp-subtitles').click()
    expect((await state(page)).trackMode).toBe('hidden')
    await page.getByTestId('vp-subtitles').click()
    expect((await state(page)).trackMode).toBe('showing')
  })

  test('V13 放不了的视频：说清楚原因，给“下载”，不留黑屏', async ({ page, api, workFolder }) => {
    await loginViaUi(page)
    await api.upload(workFolder, 'broken.mp4', makeBinary(256 * 1024, 7))
    await openFolder(page, workFolder)
    await page.getByTestId('entry-item').filter({ hasText: 'broken.mp4' }).click()
    await expect(page.getByTestId('vp-failed')).toBeVisible()
    await expect(page.getByTestId('vp-failed')).toContainText('放不了')
    await expect(page.getByTestId('vp-failed-download')).toBeVisible()
    await expect(page.getByTestId('preview-title')).toHaveText('broken.mp4')
    expect((await state(page)).nativeControls).toBe(false)
    await page.getByTestId('preview-close').click()
    await expect(page.getByTestId('video-player')).toHaveCount(0)
  })

  test('V14 播到结尾：停在结束画面，有“重播”和“下一个”', async ({ page, api, workFolder }) => {
    await openVideos(page, api, workFolder, ['a.webm', 'b.webm'])
    await page.getByTestId('vp-play').click() // 先暂停
    await expect.poll(async () => (await state(page)).paused).toBe(true)
    // 拖到最右边，再按播放：两秒内播完
    const seek = await box(page, 'vp-seek')
    await page.mouse.click(seek.x + seek.w - 3, seek.y + seek.h / 2)
    await page.getByTestId('vp-play').click()
    await expect(page.getByTestId('vp-ended')).toBeVisible({ timeout: 10_000 })
    await expect(page.getByTestId('vp-replay')).toBeVisible()
    await expect(page.getByTestId('vp-ended-next')).toBeVisible()

    await page.getByTestId('vp-replay').click()
    await expect(page.getByTestId('vp-ended')).toHaveCount(0)
    await expect.poll(async () => (await state(page)).paused).toBe(false)
    expect((await state(page)).t).toBeLessThan(3)
  })

  test('V15 倍速菜单开着时按系统返回：只关菜单；再按才退出预览', async ({ page, api, workFolder }) => {
    await openVideos(page, api, workFolder, ['clip.webm'])
    await page.getByTestId('vp-speed').click()
    await expect(page.getByTestId('vp-speed-menu')).toBeVisible()
    await page.goBack()
    await expect(page.getByTestId('vp-speed-menu')).toHaveCount(0)
    await expect(page.getByTestId('video-player')).toBeVisible()
    await page.goBack()
    await expect(page.getByTestId('video-player')).toHaveCount(0)
    await expect(page.getByTestId('breadcrumb')).toContainText(workFolder)
  })

  test('V16 电脑键盘：空格暂停和继续、右方向键前进 5 秒、F 全屏', async ({ page, api, workFolder }) => {
    test.skip(isMobile(), '只在电脑上有键盘')
    await openVideos(page, api, workFolder, ['clip.webm'])
    await expect.poll(async () => (await state(page)).paused).toBe(false)
    await page.keyboard.press('Space')
    await expect.poll(async () => (await state(page)).paused).toBe(true)
    const t0 = (await state(page)).t
    await page.keyboard.press('ArrowRight')
    await expect.poll(async () => (await state(page)).t).toBeGreaterThan(t0 + 4)
    await page.keyboard.press('Space')
    await expect.poll(async () => (await state(page)).paused).toBe(false)
    await page.keyboard.press('f')
    await expect.poll(() => page.evaluate(() => document.fullscreenElement)).not.toBeNull()
    // 全屏时按 Esc：浏览器自己退出全屏，预览还开着
    await page.keyboard.press('Escape')
    await expect.poll(() => page.evaluate(() => document.fullscreenElement)).toBeNull()
    await expect(page.getByTestId('video-player')).toBeVisible()
  })

  test('V17 浏览器支持画中画时：有按钮，点了会调用画中画的接口', async ({ page, api, workFolder }) => {
    await openVideos(page, api, workFolder, ['clip.webm'])
    const supported = await page.evaluate(() => document.pictureInPictureEnabled === true)
    test.skip(!supported, '这个浏览器不支持画中画')
    // 真开一个画中画小窗会把焦点抢走：换成只记录“调用过”
    await page.evaluate(() => {
      HTMLVideoElement.prototype.requestPictureInPicture = function (this: HTMLVideoElement) {
        ;(window as unknown as { __pipCalled: boolean }).__pipCalled = true
        this.dispatchEvent(new Event('enterpictureinpicture'))
        return Promise.resolve(null as unknown as PictureInPictureWindow)
      }
    })
    await page.getByTestId('vp-pip').click()
    await expect.poll(() => page.evaluate(() => (window as unknown as { __pipCalled?: boolean }).__pipCalled)).toBe(true)
    await expect(page.getByTestId('vp-pip')).toHaveClass(/on/)
  })
})
