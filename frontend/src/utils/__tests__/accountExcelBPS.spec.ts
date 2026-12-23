import { describe, expect, it } from 'vitest'
import type { Account } from '@/types'
import { applyBPSAccountExtra, bpsAccountConfigError, bpsAccountConfigFromAccount, newBPSAccountConfig } from '../accountExcelBPS'

describe('account Excel BPS extra mapping', () => {
  it('round-trips enabled account settings and clears automatic ownership', () => {
    const config = newBPSAccountConfig()
    Object.assign(config, {
      enabled: true,
      all_models: false,
      models: [' gpt-6-astra ', 'gpt-6-astra', 'gpt-5.6-sol'],
      omit_unsupported_tools: true,
      web_search: true,
      web_search_auto: true,
      auto_disable_on_403: true,
      auto_recover_on_403: true,
      recovery_interval_minutes: 30,
      auto_move_on_403: true,
      target_group_id: 9,
      session_proxy: true,
      proxy_source: 'ip_pool',
      proxy_mode: 'request',
      proxy_ids: [3, 3, 4]
    })
    const extra = applyBPSAccountExtra({ keep: true, openai_excel_bps_quality_restore: { rule_id: 1 } }, config, true)
    expect(extra).toMatchObject({
      keep: true,
      openai_excel_bps: true,
      openai_excel_bps_models: ['gpt-6-astra', 'gpt-5.6-sol'],
      openai_excel_bps_omit_unsupported_tools: true,
      openai_excel_bps_web_search: true,
      openai_excel_bps_web_search_auto: true,
      openai_excel_bps_auto_recover_on_403: true,
      openai_excel_bps_403_recovery_interval_minutes: 30,
      openai_excel_bps_403_target_group_id: 9,
      openai_excel_bps_mihomo: true,
      openai_excel_bps_proxy_source: 'ip_pool',
      openai_excel_bps_proxy_mode: 'request',
      openai_excel_bps_proxy_ids: [3, 4],
      openai_excel_bps_authorization_pending: true,
      openai_excel_bps_quality_restore: null
    })
    const account = { platform: 'openai', type: 'oauth', extra } as Account
    expect(bpsAccountConfigFromAccount(account)).toMatchObject({
      enabled: true,
      models: ['gpt-6-astra', 'gpt-5.6-sol'],
      recovery_interval_minutes: 30,
      target_group_id: 9,
      proxy_ids: [3, 4]
    })
  })

  it('uses null for all models and disables dependent options when BPS is off', () => {
    const config = { ...newBPSAccountConfig(), enabled: true, all_models: true }
    expect(applyBPSAccountExtra({}, config, false).openai_excel_bps_models).toBeNull()
    config.enabled = false
    config.auto_recover_on_403 = true
    config.web_search = true
    const extra = applyBPSAccountExtra({}, config)
    expect(extra.openai_excel_bps).toBe(false)
    expect(extra.openai_excel_bps_models).toBeNull()
    expect(extra.openai_excel_bps_auto_recover_on_403).toBe(false)
    expect(extra.openai_excel_bps_web_search).toBe(false)
    expect(extra.openai_excel_bps_proxy_mode).toBe('session')
    expect(extra).not.toHaveProperty('openai_excel_bps_authorization_pending')
  })

  it('validates model scope, recovery target, and request proxies', () => {
    const config = { ...newBPSAccountConfig(), enabled: true, models: [] }
    expect(bpsAccountConfigError(config)).toBe('autoConfig.bps.modelsRequired')
    config.all_models = true
    config.proxy_mode = 'request'
    expect(bpsAccountConfigError(config)).toBe('admin.accounts.openai.bpsProxyRequired')
    config.proxy_ids = [1]
    config.auto_move_on_403 = true
    expect(bpsAccountConfigError(config)).toBe('admin.accounts.openai.excelBPS403SelectTarget')
  })
})
