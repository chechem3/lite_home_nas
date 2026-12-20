import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import Breadcrumb from '../Breadcrumb.vue'

describe('Breadcrumb', () => {
  it('根目录只显示“家庭网盘”', () => {
    const w = mount(Breadcrumb, { props: { path: '' } })
    const btns = w.findAll('button')
    expect(btns.length).toBe(1)
    expect(btns[0]?.text()).toBe('家庭网盘')
  })

  it('多级路径渲染根 + 各级名称', () => {
    const w = mount(Breadcrumb, { props: { path: '照片/2026' } })
    const btns = w.findAll('button')
    expect(btns.length).toBe(3)
    expect(btns[0]?.text()).toBe('家庭网盘')
    expect(btns[1]?.text()).toBe('照片')
    expect(btns[2]?.text()).toBe('2026')
    // 最后一级高亮
    expect(btns[2]?.classes()).toContain('active')
    expect(btns[0]?.classes()).not.toContain('active')
  })

  it('点击某一级时以对应路径触发 navigate', async () => {
    const w = mount(Breadcrumb, { props: { path: '照片/2026/旅行' } })
    const btns = w.findAll('button')
    await btns[1]?.trigger('click')
    expect(w.emitted('navigate')?.[0]).toEqual(['照片'])
    await btns[2]?.trigger('click')
    expect(w.emitted('navigate')?.[1]).toEqual(['照片/2026'])
    await btns[0]?.trigger('click')
    expect(w.emitted('navigate')?.[2]).toEqual([''])
  })
})
