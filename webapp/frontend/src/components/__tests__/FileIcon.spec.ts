import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import FileIcon from '../FileIcon.vue'

describe('FileIcon', () => {
  it('渲染 SVG 图标并带类型标记', () => {
    const w = mount(FileIcon, { props: { kind: 'image' } })
    expect(w.find('svg').exists()).toBe(true)
    expect(w.attributes('data-kind')).toBe('image')
  })

  it('根据文件名推断类型', () => {
    expect(mount(FileIcon, { props: { name: 'movie.mp4' } }).attributes('data-kind')).toBe('video')
    expect(mount(FileIcon, { props: { name: '报告.pdf' } }).attributes('data-kind')).toBe('pdf')
    expect(mount(FileIcon, { props: { name: '未知的东西.xyz' } }).attributes('data-kind')).toBe('other')
  })

  it('不同类型的图形不同', () => {
    const image = mount(FileIcon, { props: { kind: 'image' } }).find('svg').element.innerHTML
    const video = mount(FileIcon, { props: { kind: 'video' } }).find('svg').element.innerHTML
    const dir = mount(FileIcon, { props: { kind: 'dir' } }).find('svg').element.innerHTML
    expect(image).not.toBe(video)
    expect(video).not.toBe(dir)
  })

  it('dir 类型渲染文件夹图标', () => {
    const w = mount(FileIcon, { props: { kind: 'dir' } })
    expect(w.attributes('data-kind')).toBe('dir')
    expect(w.find('svg path').exists()).toBe(true)
  })
})
