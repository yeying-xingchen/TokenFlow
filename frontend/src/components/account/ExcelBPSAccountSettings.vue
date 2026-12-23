<template>
  <section class="space-y-4 rounded-xl border border-gray-200 p-4 dark:border-dark-600" data-testid="excel-bps-account-settings">
    <div>
      <label class="input-label mb-0">{{ t('admin.accounts.openai.excelBPS') }}</label>
      <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">{{ t('admin.accounts.openai.excelBPSDesc') }}</p>
    </div>
    <ExcelBPSModeSwitches v-if="!protocolControlled" :enabled="config.enabled" :mode="mode" :loading="loading" :failed="failed" :applied="applied" @toggle="toggle" />
    <template v-if="config.enabled">
      <ExcelBPSCredentialStatus v-if="account?.excel_bps_credential_state" :state="account.excel_bps_credential_state" :account-id="account.id" />
      <label class="flex items-center gap-2 text-sm"><input v-model="config.all_models" type="checkbox" />{{ t('admin.accounts.openai.excelBPSAllModels') }}</label>
      <ModelWhitelistSelector v-if="!config.all_models" v-model="config.models" platform="openai" />
      <ExcelBPSSearchOptions v-model:enabled="config.web_search" v-model:automatic="config.web_search_auto" />
      <div class="grid gap-3 sm:grid-cols-2">
        <label v-for="option in optionKeys" :key="option.key" class="flex items-start gap-2 text-sm">
          <input v-model="config[option.key]" type="checkbox" class="mt-0.5" />
          <span>
            <span class="block">{{ t(`admin.accounts.openai.excelBPS${option.label}`) }}</span>
            <span class="mt-1 block text-xs leading-5 text-gray-500 dark:text-gray-400">{{ t(`admin.accounts.openai.excelBPS${option.label}Desc`) }}</span>
          </span>
        </label>
      </div>
      <label v-if="config.auto_recover_on_403" class="block text-sm">{{ t('admin.accounts.openai.excelBPS403RecoveryInterval') }}
        <input v-model.number="config.recovery_interval_minutes" type="number" min="1" max="10080" class="input mt-1" />
      </label>
      <label v-if="config.auto_move_on_403" class="block text-sm">{{ t('admin.accounts.openai.excelBPS403TargetGroup') }}
        <select v-model.number="config.target_group_id" class="input mt-1">
          <option :value="0">{{ t('admin.accounts.openai.excelBPS403LeaveAllGroups') }}</option>
          <option v-for="group in targetGroups" :key="group.id" :value="group.id">{{ group.name }} #{{ group.id }}</option>
        </select>
      </label>
      <div v-if="config.session_proxy" class="flex gap-4 text-sm">
        <label class="flex items-center gap-2"><input v-model="config.proxy_source" type="radio" value="mihomo" />{{ t('admin.accounts.openai.excelBPSProxySourceMihomo') }}</label>
        <label class="flex items-center gap-2"><input v-model="config.proxy_source" type="radio" value="ip_pool" />{{ t('admin.accounts.openai.excelBPSProxySourceIPPool') }}</label>
      </div>
      <BPSProxyRoutingSettings :mode="config.proxy_mode" :proxy-ids="config.proxy_ids" :proxies="proxies" @update:mode="config.proxy_mode = $event" @update:proxy-ids="config.proxy_ids = $event" />
    </template>
  </section>
</template>

<script setup lang="ts">
import { computed, ref, type WritableComputedRef } from 'vue'
import { useI18n } from 'vue-i18n'
import ModelWhitelistSelector from '@/components/account/ModelWhitelistSelector.vue'
import ExcelBPSModeSwitches from '@/components/account/ExcelBPSModeSwitches.vue'
import ExcelBPSSearchOptions from '@/components/account/ExcelBPSSearchOptions.vue'
import ExcelBPSCredentialStatus from '@/components/account/ExcelBPSCredentialStatus.vue'
import BPSProxyRoutingSettings from '@/components/account/BPSProxyRoutingSettings.vue'
import { useExcelBPSDefaults } from '@/composables/useExcelBPSDefaults'
import type { ExcelBPSMode } from '@/utils/excelBPSDefaults'
import type { BPSAccountConfig } from '@/utils/accountExcelBPS'
import type { Account, AdminGroup, Proxy } from '@/types'

const props = withDefaults(defineProps<{ modelValue: BPSAccountConfig; proxies: Proxy[]; groups: AdminGroup[]; account?: Account | null; protocolControlled?: boolean }>(), { protocolControlled: false })
const emit = defineEmits<{ 'update:modelValue': [value: BPSAccountConfig] }>()
const config = computed({ get: () => props.modelValue, set: value => emit('update:modelValue', value) })
const mode = ref<ExcelBPSMode>('initial')
const { t } = useI18n()
const targetGroups = computed(() => props.groups.filter(group => group.platform === 'openai' || group.platform === 'composite'))
const optionKeys = [
  { key: 'omit_unsupported_tools', label: 'OmitUnsupportedTools' },
  { key: 'ignore_encrypted_content', label: 'IgnoreEncryptedContent' },
  { key: 'cache_creation_as_input', label: 'CacheCreationAsInput' },
  { key: 'auto_disable_on_403', label: 'AutoDisableOn403' },
  { key: 'auto_recover_on_403', label: 'AutoRecoverOn403' },
  { key: 'auto_move_on_403', label: 'AutoMoveOn403' },
  { key: 'session_proxy', label: 'Mihomo' }
] as const
const fieldKeys = ['all_models', 'models', ...optionKeys.map(option => option.key), 'web_search', 'web_search_auto', 'recovery_interval_minutes', 'target_group_id', 'proxy_source'] as const
const fields = Object.fromEntries(fieldKeys.map(key => [key, computed({
  get: () => config.value[key],
  set: value => { (config.value as unknown as Record<string, unknown>)[key] = value }
})])) as { [K in typeof fieldKeys[number]]: WritableComputedRef<BPSAccountConfig[K]> }
const enabled = computed({ get: () => config.value.enabled, set: value => { config.value.enabled = value } })
const { loading, failed, applied, toggle } = useExcelBPSDefaults({ enabled, mode, fields, context: () => String(props.account?.id ?? 'new') })
</script>
