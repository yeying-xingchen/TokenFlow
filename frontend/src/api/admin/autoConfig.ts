import { apiClient } from '../client'
import { list as listGroups } from './groups'
import type { AdminGroup, ScheduledTestPlan } from '@/types'
import type { ExcelBPSDefaults } from '@/utils/excelBPSDefaults'

export type OAuthInitialQualityRule = Pick<ScheduledTestPlan, 'model_id' | 'cron_expression' | 'enabled' | 'max_results' | 'pelican_config'>

export interface AutoConfig {
  auto_proxy_enabled?: boolean
  static_proxy_ids?: number[]
  excel_bps?: ExcelBPSDefaults
  quality_rule?: OAuthInitialQualityRule | null
  enabled: boolean
  platform: string
  group_ids: number[]
  revision: string
  [key: string]: unknown
}

export async function getAutoConfig(): Promise<AutoConfig> {
  return (await apiClient.get('/admin/account-ops/auto-config')).data
}

export async function saveAutoConfig(config: AutoConfig): Promise<AutoConfig> {
  return (await apiClient.put('/admin/account-ops/auto-config', config)).data
}

export async function saveOAuthProxyPool(ids: number[], revision: string): Promise<AutoConfig> {
  return (await apiClient.put('/admin/account-ops/auto-config', { static_proxy_ids: ids, revision })).data
}

export async function getModelBillingGroups(): Promise<AdminGroup[]> {
  const groups = new Map<number, AdminGroup>()
  for (let page = 1; ; page++) {
    const batch = await listGroups(page, 100, { status: 'active', sort_by: 'id', sort_order: 'asc' })
    if (batch.page !== page || !Number.isSafeInteger(batch.pages) || batch.pages < 0 || !Number.isSafeInteger(batch.total) || batch.total < 0) throw new Error('Incomplete group list')
    for (const group of batch.items) groups.set(group.id, group)
    if (page >= batch.pages) {
      if (groups.size < batch.total) throw new Error('Incomplete group list')
      return [...groups.values()]
    }
    if (!batch.items.length) throw new Error('Incomplete group list')
  }
}
