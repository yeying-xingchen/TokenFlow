import { afterEach, describe, expect, it, vi } from 'vitest'
import { getAvailableModels, syncUpstreamModels, syncUpstreamModelsPreview } from '../admin/accounts'
import { syncPricingModels } from '../admin/channels'
import { getAll, getAllIncludingInactive } from '../admin/groups'
import { listBatchImageModels } from '../batchImage'
import { getAvailable } from '../channels'
import { getModelPlaza } from '../modelPlaza'

const { get, post } = vi.hoisted(() => ({ get: vi.fn(), post: vi.fn() }))
vi.mock('@/api/client', () => ({ apiClient: { get, post }, buildGatewayUrl: (path: string) => path }))

afterEach(() => {
  vi.unstubAllGlobals()
  vi.resetAllMocks()
})

describe('active model discovery', () => {
  const active = { name: 'gpt-oss:120b', platform: 'ollama_cloud' }
  const models = [active, { name: 'qwen3.5:397b', platform: 'ollama_cloud' }, { name: 'alias', platform: 'kimi' }]
  const groups = [{ platform: 'composite' }, { platform: 'minimax' }]

  it('excludes retired groups from binding options but keeps the historical group lookup complete', async () => {
    get.mockResolvedValue({ data: groups })
    expect(await getAll()).toEqual([groups[0]])
    expect(await getAllIncludingInactive()).toEqual(groups)
  })

  it('filters channel sections and model plaza entries including aggregate groups', async () => {
    get.mockResolvedValueOnce({ data: [{ platforms: [{ platform: 'composite', groups, supported_models: models }] },
      { platforms: [{ platform: 'deepseek', groups, supported_models: models }] }] })
     expect(await getAvailable()).toEqual([{ platforms: [{ platform: 'composite', groups: [groups[0]], supported_models: [active, models[1]] }] }])
    get.mockResolvedValueOnce({ data: { description: 'pricing', groups: groups.map(group => ({ ...group, models })) } })
     expect(await getModelPlaza()).toEqual({ description: 'pricing', groups: [{ platform: 'composite', models: [active, models[1]] }] })
  })

  it('keeps account tests, pricing sync and both upstream discovery paths in sync', async () => {
    const ids = ['provider/k3-256k', 'muse-spark-1.3-contributor', 'seed-1.6']
    const metadata = Object.fromEntries(ids.map(id => [id, { id }]))
    get.mockResolvedValueOnce({ data: ids.map(id => ({ id })) })
    expect(await getAvailableModels(1)).toEqual([{ id: ids[1] }])
    get.mockResolvedValueOnce({ data: { models: ids } })
    expect(await syncPricingModels('opencode_go')).toEqual({ models: [ids[1]] })
    post.mockResolvedValue({ data: { models: ids, metadata, warnings: [] } })
    const expected = { models: [ids[1]], metadata: { [ids[1]]: { id: ids[1] } }, warnings: [] }
    expect(await syncUpstreamModels(1)).toEqual(expected)
    expect(await syncUpstreamModelsPreview({ platform: 'opencode_go', type: 'apikey', api_key: 'test' })).toEqual(expected)
  })

  it('checks both the image model and its provider', async () => {
    const image = { id: 'gpt-image-2', provider: 'openai' }
    const data = [image, { id: 'cogview-3', provider: 'openai' }, { id: 'alias', provider: 'zhipu' }]
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue({ ok: true, json: async () => ({ data }) }))
    expect(await listBatchImageModels('test')).toEqual({ data: [image] })
  })
})
