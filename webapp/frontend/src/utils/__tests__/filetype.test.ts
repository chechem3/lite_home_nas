import { describe, expect, it } from 'vitest'
import { classify, extOf, kindLabel } from '../filetype'

describe('extOf', () => {
  it('取小写扩展名', () => {
    expect(extOf('a.JPG')).toBe('jpg')
    expect(extOf('备份.tar.gz')).toBe('gz')
    expect(extOf('noext')).toBe('')
    expect(extOf('.gitignore')).toBe('')
    expect(extOf('a.')).toBe('')
  })
})

describe('classify', () => {
  it('图片', () => {
    expect(classify('a.jpg')).toBe('image')
    expect(classify('b.PNG')).toBe('image')
    expect(classify('IMG_0001.HEIC')).toBe('image')
    expect(classify('logo.svg')).toBe('image')
  })

  it('视频与音频', () => {
    expect(classify('movie.mp4')).toBe('video')
    expect(classify('clip.mov')).toBe('video')
    expect(classify('song.flac')).toBe('audio')
    expect(classify('voice.m4a')).toBe('audio')
  })

  it('PDF / 文本 / 文档', () => {
    expect(classify('doc.pdf')).toBe('pdf')
    expect(classify('README.md')).toBe('text')
    expect(classify('app.tsx')).toBe('text')
    expect(classify('main.go')).toBe('text')
    expect(classify('config.json')).toBe('text')
    expect(classify('报告.docx')).toBe('doc')
    expect(classify('表格.xlsx')).toBe('doc')
  })

  it('压缩包与安装包', () => {
    expect(classify('backup.zip')).toBe('archive')
    expect(classify('release.tar.gz')).toBe('archive')
    expect(classify('app.apk')).toBe('installer')
    expect(classify('setup.exe')).toBe('installer')
  })

  it('未知类型', () => {
    expect(classify('noext')).toBe('other')
    expect(classify('x.unknownext')).toBe('other')
  })
})

describe('kindLabel', () => {
  it('中文标签', () => {
    expect(kindLabel('image')).toBe('图片')
    expect(kindLabel('video')).toBe('视频')
    expect(kindLabel('audio')).toBe('音频')
    expect(kindLabel('pdf')).toBe('PDF')
    expect(kindLabel('text')).toBe('文本')
    expect(kindLabel('doc')).toBe('文档')
    expect(kindLabel('archive')).toBe('压缩包')
    expect(kindLabel('installer')).toBe('安装包')
    expect(kindLabel('other')).toBe('文件')
  })
})
