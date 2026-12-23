<template>
  <AppLayout>
    <div class="mx-auto max-w-7xl space-y-6 pb-12">
      <header>
        <h1 class="text-2xl font-bold text-gray-900 dark:text-white">{{ t('qualityOps.title') }}</h1>
        <p class="mt-1 text-sm text-gray-500 dark:text-gray-400">{{ t('admin.accounts.openai.autoBPSDesc') }}</p>
      </header>
      <p v-if="error" role="alert" class="rounded-lg bg-red-50 p-3 text-sm text-red-700 dark:bg-red-900/20 dark:text-red-300">{{ error }}</p>
      <p v-if="notice" role="status" class="rounded-lg bg-emerald-50 p-3 text-sm text-emerald-700 dark:bg-emerald-900/20 dark:text-emerald-300">{{ notice }}</p>
      <div class="grid items-start gap-6 lg:grid-cols-[320px_minmax(0,1fr)]">
        <aside class="card space-y-4 p-4">
          <div class="flex items-center justify-between gap-2">
            <h2 class="font-semibold">{{ t('qualityOps.accounts') }}</h2>
            <button type="button" class="btn btn-secondary btn-sm" :disabled="accountsLoading" @click="loadAccounts">{{ t('common.refresh') }}</button>
          </div>
          <input v-model="search" type="search" class="input" :placeholder="t('admin.accounts.searchAccounts')" :aria-label="t('admin.accounts.searchAccounts')" />
          <p v-if="accountsLoading" class="text-sm text-gray-500">{{ t('common.loading') }}</p>
          <div v-else class="max-h-[65vh] space-y-1 overflow-y-auto">
            <button
              v-for="account in filteredAccounts"
              :key="account.id"
              type="button"
              class="w-full rounded-lg border px-3 py-2 text-left text-sm transition-colors"
              :class="selectedAccountId === account.id ? 'border-primary-500 bg-primary-50 dark:bg-primary-900/20' : 'border-transparent hover:bg-gray-50 dark:hover:bg-dark-700'"
              :data-testid="`quality-account-${account.id}`"
              @click="selectAccount(account.id)"
            >
              <span class="block truncate font-medium">{{ account.name }} <span class="text-gray-400">#{{ account.id }}</span></span>
              <span class="mt-1 block text-xs text-gray-500">{{ account.status }} · {{ account.schedulable ? t('common.enabled') : t('common.disabled') }}</span>
            </button>
            <p v-if="!filteredAccounts.length" class="py-8 text-center text-sm text-gray-500">{{ t('common.noData') }}</p>
          </div>
        </aside>
        <main v-if="selectedAccountId" class="space-y-6">
          <section class="card p-5">
            <div class="mb-4 flex flex-wrap items-center justify-between gap-3">
              <div>
                <h2 class="text-lg font-semibold">{{ selectedAccount?.name }} <span class="text-sm text-gray-400">#{{ selectedAccountId }}</span></h2>
                <p class="mt-1 text-xs text-gray-500">{{ t('qualityOps.probeIntervalHint') }}</p>
              </div>
              <button type="button" class="btn btn-primary" :disabled="saving || autoBPS.loading.value || !!autoBPS.loadError.value || autoBPS.conflictingRule.value != null" data-testid="save-quality-bps" @click="save">
                {{ saving ? t('common.saving') : t('qualityOps.save') }}
              </button>
            </div>
            <AccountAutoBPSSection
              v-model:draft="autoBPS.draft.value"
              :groups="groups"
              :loading="autoBPS.loading.value"
              :load-error="autoBPS.loadError.value"
              :has-rule="!!autoBPS.rule.value"
              :conflicting-rule-id="autoBPS.conflictingRule.value?.id ?? null"
            />
          </section>
          <section class="card overflow-hidden">
            <header class="flex items-center justify-between border-b border-gray-100 px-5 py-4 dark:border-dark-700">
              <h2 class="font-semibold">{{ t('qualityOps.history') }}</h2>
              <button type="button" class="btn btn-secondary btn-sm" :disabled="resultsLoading || !autoBPS.rule.value" @click="loadResults">{{ t('common.refresh') }}</button>
            </header>
            <div v-if="resultsLoading" class="p-6 text-sm text-gray-500">{{ t('common.loading') }}</div>
            <div v-else-if="results.length" class="overflow-x-auto">
              <table class="w-full text-left text-sm">
                <thead class="bg-gray-50 text-xs text-gray-500 dark:bg-dark-800"><tr><th class="px-4 py-3">{{ t('qualityOps.time') }}</th><th class="px-4 py-3">{{ t('common.status') }}</th><th class="px-4 py-3">{{ t('qualityOps.details') }}</th></tr></thead>
                <tbody class="divide-y divide-gray-100 dark:divide-dark-700">
                  <tr v-for="result in results" :key="result.id">
                    <td class="whitespace-nowrap px-4 py-3 text-xs">{{ formatDateTime(result.created_at) }}</td>
                    <td class="px-4 py-3"><span class="badge" :class="result.status === 'success' ? 'badge-success' : 'badge-danger'">{{ verdictLabel(result) }}</span></td>
                    <td class="max-w-xl px-4 py-3"><p class="whitespace-pre-wrap break-words text-xs text-gray-600 dark:text-gray-300">{{ result.error_message || result.response_text || '—' }}</p></td>
                  </tr>
                </tbody>
              </table>
            </div>
            <p v-else class="p-8 text-center text-sm text-gray-500">{{ t('common.noData') }}</p>
          </section>
        </main>
        <div v-else class="card flex min-h-72 items-center justify-center p-8 text-sm text-gray-500">{{ t('qualityOps.selectAccount') }}</div>
      </div>
    </div>
  </AppLayout>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import AppLayout from '@/components/layout/AppLayout.vue'
import AccountAutoBPSSection from '@/components/account/AccountAutoBPSSection.vue'
import { list as listAccounts } from '@/api/admin/accounts'
import { getAllIncludingInactive } from '@/api/admin/groups'
import { adminAPI } from '@/api/admin'
import { useAccountAutoBPS } from '@/composables/useAccountAutoBPS'
import type { AccountListItem, AdminGroup, ScheduledTestResult } from '@/types'
import { extractApiErrorMessage } from '@/utils/apiError'
import { formatDateTime } from '@/utils/format'
import { stateProbeVerdict } from '@/utils/intelligenceTest'

const { t } = useI18n()
const autoBPS = useAccountAutoBPS()
const accounts = ref<AccountListItem[]>([])
const groups = ref<AdminGroup[]>([])
const selectedAccountId = ref(0)
const search = ref('')
const accountsLoading = ref(false)
const saving = ref(false)
const resultsLoading = ref(false)
const results = ref<ScheduledTestResult[]>([])
const error = ref('')
const notice = ref('')
let generation = 0

const filteredAccounts = computed(() => {
  const query = search.value.trim().toLowerCase()
  if (!query) return accounts.value
  return accounts.value.filter(account => `${account.name} #${account.id}`.toLowerCase().includes(query))
})
const selectedAccount = computed(() => accounts.value.find(account => account.id === selectedAccountId.value))

async function loadAccounts() {
  const current = ++generation
  accountsLoading.value = true
  error.value = ''
  try {
    const all: AccountListItem[] = []
    let page = 1
    let pages = 1
    do {
      const response = await listAccounts(page, 100, { platform: 'openai', type: 'oauth', sort_by: 'id', sort_order: 'asc' })
      all.push(...response.items)
      pages = response.pages
      page++
    } while (page <= pages)
    if (current !== generation) return
    accounts.value = all.filter(account => account.parent_account_id == null)
  } catch (err) {
    if (current === generation) error.value = extractApiErrorMessage(err, t('qualityOps.loadFailed'))
  } finally {
    if (current === generation) accountsLoading.value = false
  }
}

async function selectAccount(id: number) {
  selectedAccountId.value = id
  results.value = []
  notice.value = ''
  error.value = ''
  await autoBPS.load(id)
  await loadResults()
}

async function loadResults() {
  const rule = autoBPS.rule.value
  if (!rule) {
    results.value = []
    return
  }
  resultsLoading.value = true
  try {
    results.value = await adminAPI.scheduledTests.listResults(rule.id, 30)
  } catch (err) {
    error.value = extractApiErrorMessage(err, t('qualityOps.loadFailed'))
  } finally {
    resultsLoading.value = false
  }
}

async function save() {
  if (!selectedAccountId.value) return
  const validation = autoBPS.validate()
  if (validation) {
    error.value = t(validation)
    return
  }
  saving.value = true
  error.value = ''
  notice.value = ''
  try {
    await autoBPS.saveFor(selectedAccountId.value)
    notice.value = t('qualityOps.saved')
    await loadResults()
  } catch (err) {
    error.value = extractApiErrorMessage(err, t('qualityOps.saveFailed'))
  } finally {
    saving.value = false
  }
}

function verdictLabel(result: ScheduledTestResult): string {
  const verdict = stateProbeVerdict(result)
  return verdict ? t(`qualityOps.verdict.${verdict}`) : result.status
}

watch(() => autoBPS.rule.value?.id, () => { void loadResults() })
onMounted(() => {
  void loadAccounts()
  void getAllIncludingInactive().then(value => { groups.value = value }).catch(err => { error.value = extractApiErrorMessage(err, t('qualityOps.loadFailed')) })
})
onBeforeUnmount(() => { generation++; autoBPS.reset() })
</script>
