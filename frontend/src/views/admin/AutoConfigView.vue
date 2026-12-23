<template>
  <AppLayout>
    <div class="mx-auto max-w-6xl space-y-6 pb-12">
      <header class="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 class="text-2xl font-bold text-gray-900 dark:text-white">{{ t('autoConfig.bps.title') }}</h1>
          <p class="mt-1 text-sm text-gray-500 dark:text-gray-400">{{ t('autoConfig.bps.subtitle') }}</p>
        </div>
        <div class="flex gap-2">
          <button type="button" class="btn btn-secondary" :disabled="loading || saving" @click="load">{{ t('common.refresh') }}</button>
          <button type="button" class="btn btn-primary" :disabled="loading || saving || !draft" data-testid="save-bps-defaults" @click="save">
            {{ saving ? t('common.saving') : t('common.save') }}
          </button>
        </div>
      </header>
      <p v-if="error" role="alert" class="rounded-lg bg-red-50 p-3 text-sm text-red-700 dark:bg-red-900/20 dark:text-red-300">{{ error }}</p>
      <p v-if="notice" role="status" class="rounded-lg bg-emerald-50 p-3 text-sm text-emerald-700 dark:bg-emerald-900/20 dark:text-emerald-300">{{ notice }}</p>
      <div v-if="loading && !draft" class="flex justify-center py-16"><div class="h-8 w-8 animate-spin rounded-full border-b-2 border-primary-600" /></div>
      <BPSDefaultsCard v-else-if="draft" v-model="bpsDefaults" :groups="groups" />
    </div>
  </AppLayout>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import AppLayout from '@/components/layout/AppLayout.vue'
import BPSDefaultsCard from '@/components/admin/operations/BPSDefaultsCard.vue'
import { getAutoConfig, saveAutoConfig, type AutoConfig } from '@/api/admin/autoConfig'
import { getAll } from '@/api/admin/groups'
import type { AdminGroup } from '@/types'
import { defaultExcelBPSDefaults, excelBPSDefaultsError, excelBPSDefaultsPayload } from '@/utils/excelBPSDefaults'
import { extractApiErrorMessage } from '@/utils/apiError'

const { t } = useI18n()
const draft = ref<AutoConfig | null>(null)
const groups = ref<AdminGroup[]>([])
const loading = ref(false)
const saving = ref(false)
const error = ref('')
const notice = ref('')
let generation = 0
const bpsDefaults = computed({
  get: () => draft.value?.excel_bps ?? defaultExcelBPSDefaults(),
  set: value => { if (draft.value) draft.value.excel_bps = value }
})

async function load() {
  const current = ++generation
  loading.value = true
  error.value = ''
  notice.value = ''
  try {
    const [config, availableGroups] = await Promise.all([getAutoConfig(), getAll()])
    if (current !== generation) return
    draft.value = { ...config, excel_bps: config.excel_bps ?? defaultExcelBPSDefaults() }
    groups.value = availableGroups
  } catch (err) {
    if (current === generation) error.value = extractApiErrorMessage(err, t('autoConfig.loadFailed'))
  } finally {
    if (current === generation) loading.value = false
  }
}

async function save() {
  if (!draft.value) return
  const config = draft.value.excel_bps ?? defaultExcelBPSDefaults()
  const validation = excelBPSDefaultsError(config)
  if (validation) {
    error.value = t(validation)
    return
  }
  const current = ++generation
  saving.value = true
  error.value = ''
  notice.value = ''
  try {
    const saved = await saveAutoConfig({ ...draft.value, excel_bps: excelBPSDefaultsPayload(config) })
    if (current !== generation) return
    draft.value = { ...saved, excel_bps: saved.excel_bps ?? defaultExcelBPSDefaults() }
    notice.value = t('autoConfig.saved')
  } catch (err) {
    if (current === generation) error.value = extractApiErrorMessage(err, t('autoConfig.saveFailed'))
  } finally {
    if (current === generation) saving.value = false
  }
}

onMounted(() => { void load() })
onBeforeUnmount(() => { generation++ })
</script>
