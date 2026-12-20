import { describe, expect, it } from 'vitest'
import { CA_CERT_URL, rawUrl, thumbUrl, zipUrl } from '../urls'

describe('rawUrl / thumbUrl', () => {
  it('raw 地址逐段编码，download=1 可选', () => {
    expect(rawUrl('照片/a.jpg')).toBe('/api/raw?path=' + encodeURIComponent('照片') + '/a.jpg')
    expect(rawUrl('照片/a.jpg', true)).toBe(
      '/api/raw?path=' + encodeURIComponent('照片') + '/a.jpg&download=1'
    )
  })

  it('thumb 地址带 size 参数，默认 256', () => {
    expect(thumbUrl('a.png')).toBe('/api/thumb?path=a.png&size=256')
    expect(thumbUrl('照片/a.png', 1024)).toBe(
      '/api/thumb?path=' + encodeURIComponent('照片') + '/a.png&size=1024'
    )
  })
})

describe('zipUrl', () => {
  it('参数名为 paths[] 且方括号不被编码', () => {
    const url = zipUrl(['a.jpg', 'b.png'])
    expect(url).toBe('/api/zip?paths[]=a.jpg&paths[]=b.png')
    expect(url).not.toContain('%5B%5D')
    expect(url.startsWith('/api/zip?')).toBe(true)
  })

  it('每项整体 encodeURIComponent，中文/空格/特殊字符安全', () => {
    const url = zipUrl(['照片/我的 文件.png', 'a&b=c.jpg'])
    expect(url).toBe(
      '/api/zip?paths[]=' + encodeURIComponent('照片/我的 文件.png') +
        '&paths[]=' + encodeURIComponent('a&b=c.jpg')
    )
    expect(url).toContain(encodeURIComponent('照片/我的 文件.png'))
  })

  it('单路径也走 paths[] 形式', () => {
    expect(zipUrl(['备份'])).toBe('/api/zip?paths[]=%E5%A4%87%E4%BB%BD')
  })
})

describe('CA_CERT_URL', () => {
  it('指向 /ca.crt', () => {
    expect(CA_CERT_URL).toBe('/ca.crt')
  })
})
