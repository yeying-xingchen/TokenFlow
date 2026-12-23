export interface ExcelBPSCredentialState {
  status: string
  expires_at?: string
  observed_at?: string
  error_code?: string
  requires_manual_resume?: boolean
}

export interface QualityBPSPolicy {
  failure_threshold: number
  usage_percent: number
  require_all: boolean
  all_models: boolean
  models: string[]
  omit_unsupported_tools: boolean
  ignore_encrypted_content: boolean
  web_search?: boolean
  web_search_auto?: boolean
  auto_disable_on_403: boolean
  auto_recover_on_403?: boolean
  recovery_interval_minutes?: number
  auto_move_on_403: boolean
  target_group_id: number
  session_proxy: boolean
  proxy_source: 'mihomo' | 'ip_pool' | ''
  cache_creation_as_input: boolean
  pass_threshold: number
  hold_on_usage: boolean
}

export interface QualityJudgeConfig {
  kind?: 'llm' | 'jev'
  group_id: number
  model_id: string
  prompt: string
}

export interface QualityPolicy {
  trigger_on_upstream_5xx?: boolean
  oauth_401_max_rounds?: number
  admission?: unknown
  judge?: QualityJudgeConfig
  expected_answer: string
  action: 'openai_two_fa_admission' | 'isolate_models' | 'remove_groups' | 'remove_models' | 'disable_scheduling' | 'enable_bps' | 'observe_only'
  remove_group_ids: number[]
  remove_models?: string[]
  recovery_concurrency?: number
  retest_rest_minutes?: number
  auto_restore: boolean
  bps?: QualityBPSPolicy
}

export interface QualityRestoreDiagnostic {
  reason: string
  disposition: 'manual_required' | 'external_membership_present'
  scope: string
  ownership_retained: boolean
  changed_fields?: string[]
  account_status?: string
  schedulable?: boolean
  account_version?: string
  owned_account_version?: string
}

export interface PelicanQuestion {
  id: string
  version: string
  round_id: string
  source: string
  prompt: string
  criteria: string[]
}

export interface PelicanTestConfig {
  pelican_question?: PelicanQuestion
  quality_http_status?: number
  quality_429_streak?: number
  prompt_mode?: 'custom' | 'random'
  actual_prompt?: string
  rule_name?: string
  quality_restore_diagnostic?: QualityRestoreDiagnostic
  quality_model_outcomes?: Record<string, 'passed' | 'failed' | 'inconclusive' | 'skipped'>
  quality_model_actions?: Record<string, string>
  trigger_source?: string
  quality?: QualityPolicy
  question_kind?: 'candy' | 'pelican' | 'state_probe' | 'random_reasoning' | 'ciallo'
  test_channel?: 'account' | 'bps'
  prompt: string
  reasoning_effort: string
  parallel_count: number
  model_id?: string
  model_ids?: string[]
  [key: string]: unknown
}
