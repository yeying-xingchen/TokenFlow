import { describe, expect, it } from 'vitest'
import { CONCRETE_PLATFORM_OPTIONS } from '@/constants/platforms'

describe('GroupsView Composite route options', () => {
  it('offers active route targets and excludes retired providers', () => {
    const ids = CONCRETE_PLATFORM_OPTIONS.map(option => option.value)
    expect(ids).toContain('opencode_go')
    for (const platform of ['kimi', 'zhipu', 'deepseek', 'minimax']) expect(ids).not.toContain(platform)
  })
})
