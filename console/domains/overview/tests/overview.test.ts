import { describe, expect, it } from 'vitest'
import manifest from '../extension.manifest.ts'

describe('@dokidoki/domain-overview manifest', () => {
  it('declares console host, nav items, commands, and 4 KPI widgets', async () => {
    expect(manifest.id).toBe('domain.overview')
    expect(manifest.hosts).toContain('console')
    const navs = (await manifest.contributions?.nav?.()) ?? []
    const cmds = (await manifest.contributions?.commands?.()) ?? []
    const widgets = (await manifest.contributions?.widgets?.()) ?? []
    expect(navs.map(n => n.to)).toEqual(['/', '/overview/analytics'])
    expect(cmds).toHaveLength(2)
    expect(widgets).toHaveLength(4)
  })
})
