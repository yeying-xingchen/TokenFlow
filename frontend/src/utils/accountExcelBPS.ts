import type { Account } from '@/types'
import { defaultExcelBPSDefaults, excelBPSDefaultsError, excelBPSDefaultsPayload, type ExcelBPSDefaults } from './excelBPSDefaults'

export interface BPSAccountConfig extends ExcelBPSDefaults {
  enabled: boolean
  proxy_mode: 'session' | 'request'
  proxy_ids: number[]
}

const bool = (value: unknown, fallback = false) => typeof value === 'boolean' ? value : fallback
const integer = (value: unknown, fallback: number) => typeof value === 'number' && Number.isSafeInteger(value) ? value : fallback

export function newBPSAccountConfig(): BPSAccountConfig {
  return { ...defaultExcelBPSDefaults(), enabled: false, proxy_mode: 'session', proxy_ids: [] }
}

export function bpsAccountConfigFromAccount(account?: Account | null): BPSAccountConfig {
  const extra = account?.extra ?? {}
  const defaults = defaultExcelBPSDefaults()
  const models = Array.isArray(extra.openai_excel_bps_models)
    ? extra.openai_excel_bps_models.filter((model): model is string => typeof model === 'string')
    : []
  const allModels = extra.openai_excel_bps_models == null
  const mode = extra.openai_excel_bps_proxy_mode
  return {
    enabled: extra.openai_excel_bps === true,
    ws_sse_acceleration: false,
    auto_enable_on_degradation: false,
    all_models: allModels,
    models: allModels ? [...defaults.models] : models,
    omit_unsupported_tools: bool(extra.openai_excel_bps_omit_unsupported_tools),
    ignore_encrypted_content: bool(extra.openai_excel_bps_ignore_encrypted_content),
    web_search: bool(extra.openai_excel_bps_web_search),
    web_search_auto: bool(extra.openai_excel_bps_web_search_auto),
    auto_disable_on_403: bool(extra.openai_excel_bps_auto_disable_on_403),
    auto_recover_on_403: bool(extra.openai_excel_bps_auto_recover_on_403),
    recovery_interval_minutes: integer(extra.openai_excel_bps_403_recovery_interval_minutes, defaults.recovery_interval_minutes),
    auto_move_on_403: bool(extra.openai_excel_bps_auto_move_on_403),
    target_group_id: integer(extra.openai_excel_bps_403_target_group_id, -1),
    session_proxy: bool(extra.openai_excel_bps_mihomo),
    proxy_source: extra.openai_excel_bps_proxy_source === 'ip_pool' ? 'ip_pool' : 'mihomo',
    cache_creation_as_input: bool(extra.openai_excel_bps_cache_creation_as_input),
    proxy_mode: mode === 'request' ? 'request' : 'session',
    proxy_ids: Array.isArray(extra.openai_excel_bps_proxy_ids)
      ? extra.openai_excel_bps_proxy_ids.filter((id): id is number => typeof id === 'number' && Number.isSafeInteger(id) && id > 0)
      : []
  }
}

export function bpsAccountConfigError(config: BPSAccountConfig): string {
  if (!config.enabled) return ''
  if (config.proxy_mode === 'request' && config.proxy_ids.length === 0) return 'admin.accounts.openai.bpsProxyRequired'
  return excelBPSDefaultsError(config)
}

export function applyBPSAccountExtra(
  base: Record<string, unknown> | undefined,
  config: BPSAccountConfig,
  authorizationPending?: boolean
): Record<string, unknown> {
  const extra: Record<string, unknown> = { ...(base ?? {}) }
  extra.openai_excel_bps_quality_restore = null
  const defaults = excelBPSDefaultsPayload({
    ...config,
    auto_recover_on_403: config.auto_disable_on_403 && config.auto_recover_on_403
  })
  extra.openai_excel_bps = config.enabled
  extra.openai_excel_bps_models = config.enabled && !defaults.all_models ? defaults.models : null
  extra.openai_excel_bps_omit_unsupported_tools = config.enabled && defaults.omit_unsupported_tools
  extra.openai_excel_bps_ignore_encrypted_content = config.enabled && defaults.ignore_encrypted_content
  extra.openai_excel_bps_web_search = config.enabled && defaults.web_search
  extra.openai_excel_bps_web_search_auto = config.enabled && defaults.web_search_auto
  extra.openai_excel_bps_auto_disable_on_403 = config.enabled && defaults.auto_disable_on_403
  extra.openai_excel_bps_auto_recover_on_403 = config.enabled && defaults.auto_recover_on_403
  extra.openai_excel_bps_403_recovery_interval_minutes = defaults.recovery_interval_minutes
  extra.openai_excel_bps_auto_move_on_403 = config.enabled && defaults.auto_move_on_403
  extra.openai_excel_bps_403_target_group_id = config.enabled && defaults.auto_move_on_403 ? defaults.target_group_id : null
  extra.openai_excel_bps_mihomo = config.enabled && defaults.session_proxy
  extra.openai_excel_bps_proxy_source = defaults.proxy_source
  extra.openai_excel_bps_cache_creation_as_input = config.enabled && defaults.cache_creation_as_input
  extra.openai_excel_bps_proxy_mode = config.enabled ? config.proxy_mode : 'session'
  extra.openai_excel_bps_proxy_ids = config.enabled && config.proxy_mode === 'request'
    ? [...new Set(config.proxy_ids.filter(id => Number.isSafeInteger(id) && id > 0))]
    : []
  if (config.enabled) {
    extra.openai_excel_bps_403_disabled_at = null
    if (authorizationPending !== undefined) extra.openai_excel_bps_authorization_pending = authorizationPending
  } else {
    delete extra.openai_excel_bps_authorization_pending
  }
  return extra
}
