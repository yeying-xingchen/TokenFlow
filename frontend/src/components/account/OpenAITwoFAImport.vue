<template>
  <form class="space-y-4" @submit.prevent="run">
    <details class="rounded-lg border border-gray-200 p-3 dark:border-dark-600">
      <summary class="cursor-pointer text-sm font-medium text-gray-700 dark:text-gray-300">{{ t('openaiRelogin.twoFA.settings') }}</summary>
      <div class="mt-3 space-y-2">
        <label for="two-fa-relogin-endpoint" class="input-label">{{ t('openaiRelogin.twoFA.endpoint') }}</label>
        <input id="two-fa-relogin-endpoint" v-model.trim="reloginEndpoint" type="url" name="relogin_endpoint" class="input font-mono text-xs"
          autocomplete="off" spellcheck="false" :disabled="configLoading || configSaving || busy"
          :placeholder="t('openaiRelogin.twoFA.endpointPlaceholder')" />
        <p class="input-hint">{{ t('openaiRelogin.twoFA.endpointHint') }}</p>
        <button type="button" class="btn btn-secondary btn-sm" :disabled="configLoading || configSaving || busy || !reloginEndpoint" @click="saveSettings">
          {{ t(configSaving ? 'openaiRelogin.twoFA.saving' : 'openaiRelogin.twoFA.saveSettings') }}
        </button>
      </div>
    </details>
    <p id="two-fa-credentials-hint" class="input-hint">{{ t('openaiRelogin.twoFA.hint') }}</p>
    <label class="flex items-start gap-2 text-sm" for="two-fa-enable-siwc">
      <input id="two-fa-enable-siwc" v-model="enableSiwc" type="checkbox" class="mt-1 rounded border-gray-300 text-primary-600" :disabled="busy" />
      <span>
        <span class="font-medium text-gray-700 dark:text-gray-300">{{ t('openaiRelogin.twoFA.enableSiwc') }}</span>
        <span class="block text-xs text-gray-500 dark:text-gray-400">{{ t('openaiRelogin.twoFA.enableSiwcHint') }}</span>
      </span>
    </label>
    <template v-if="!rows.length">
      <label for="two-fa-credentials" class="input-label">{{ t('openaiRelogin.twoFA.credentials') }}</label>
      <textarea id="two-fa-credentials" v-model="raw" class="input font-mono" rows="6" name="credentials"
        autocomplete="current-password" autocapitalize="off" :spellcheck="false" :disabled="busy"
        aria-describedby="two-fa-credentials-hint"
        :placeholder="t('openaiRelogin.twoFA.placeholder')" />
    </template>
    <p v-if="error" role="alert" class="text-sm text-red-600">{{ error }}</p>
    <p v-if="!busy && hasOwnedJobs" role="status" class="input-hint" data-testid="two-fa-owned-jobs">
      {{ t('openaiRelogin.twoFA.ownedJobs') }}
    </p>
    <ul v-if="rows.length" class="space-y-2" aria-live="polite">
      <li v-for="(row, index) in rows" :key="row.entry.email" class="flex justify-between gap-4 text-sm">
        <span>{{ index + 1 }}. {{ row.entry.email }}</span>
        <span>{{ t(`openaiRelogin.twoFA.states.${row.status}`) }}</span>
      </li>
    </ul>
    <div class="flex gap-3">
      <button v-if="!busy && (!rows.length || hasPending)" type="submit" class="btn btn-primary" :disabled="!encryptionReady || !reloginEndpoint || configLoading || configDirty" data-testid="two-fa-start" @click="run">
        {{ t(rows.length ? 'openaiRelogin.twoFA.retry' : 'openaiRelogin.twoFA.start') }}
      </button>
      <button v-if="busy || hasOwnedJobs" type="button" class="btn btn-secondary" :disabled="busy && stopRequested" data-testid="two-fa-stop" @click="stop">
        {{ t('openaiRelogin.twoFA.stop') }}
      </button>
      <button v-if="!busy && rows.length" type="button" class="btn btn-secondary" :disabled="hasOwnedJobs" @click="reset">
        {{ t('openaiRelogin.twoFA.reset') }}
      </button>
    </div>
  </form>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { deleteTwoFALogin, getCredentialEncryption, getReloginConfig, getTwoFALogin, parseTwoFALoginText, saveReloginConfig, startTwoFALogin } from '@/api/admin/openaiRelogin'
import type { OpenAIReloginCredentials } from '@/api/admin/openaiRelogin'

const props = defineProps<{
  importCredential: (credential: Record<string, unknown>, email: string, login: OpenAIReloginCredentials, signal?: AbortSignal) => Promise<'created' | 'skipped'>
}>()
const emit = defineEmits<{ busy: [value: boolean] }>()
const enableSiwc = defineModel<boolean>('enableSiwc', { default: false })
const { t } = useI18n()
type Row = {
  entry: OpenAIReloginCredentials
  status: 'pending' | 'login' | 'importing' | 'created' | 'skipped' | 'failed' | 'importFailed'
  credential?: Record<string, unknown>
  jobId?: string
  cleanup?: Promise<void>
  retiring?: boolean
}
const raw = ref('')
const encryptionReady = ref(false)
const reloginEndpoint = ref('')
const reloginHeaders = ref<Record<string, string>>({})
const configLoading = ref(true)
const configSaving = ref(false)
const configDirty = ref(false)
const error = ref('')
const rows = ref<Row[]>([])
const busy = ref(false)
const stopRequested = ref(false)
const hasPending = computed(() => rows.value.some(row => row.status !== 'created' && row.status !== 'skipped'))
const hasOwnedJobs = computed(() => rows.value.some(row => row.jobId || row.cleanup))
let disposed = false
let restoringConfig = false
let controller: AbortController | undefined
const pipelineLimit = 3

watch(() => busy.value || hasOwnedJobs.value, value => {
  if (!disposed) emit('busy', value)
}, { flush: 'sync' })

onMounted(async () => {
  try {
    const [config, encryption] = await Promise.all([getReloginConfig(), getCredentialEncryption()])
    restoringConfig = true
    reloginEndpoint.value = config.relogin_endpoint
    reloginHeaders.value = config.relogin_headers ?? {}
    configDirty.value = false
    encryptionReady.value = encryption.configured
    if (!encryption.configured) error.value = t('openaiRelogin.twoFA.encryptionRequired')
  } catch {
    error.value = t('openaiRelogin.twoFA.configFailed')
  } finally {
    configLoading.value = false
  }
})

watch(reloginEndpoint, () => {
  if (restoringConfig) {
    restoringConfig = false
    return
  }
  configDirty.value = true
})

async function saveSettings() {
  if (configSaving.value || busy.value) return
  configSaving.value = true
  error.value = ''
  try {
    const saved = await saveReloginConfig({ relogin_endpoint: reloginEndpoint.value, relogin_headers: reloginHeaders.value })
    reloginEndpoint.value = saved.relogin_endpoint
    configDirty.value = false
  } catch {
    error.value = t('openaiRelogin.twoFA.configFailed')
  } finally {
    configSaving.value = false
  }
}

async function stop() {
  stopRequested.value = true
  controller?.abort()
  const ownsBusy = !busy.value
  if (ownsBusy) busy.value = true
  try {
    await Promise.all(rows.value.filter(row => row.jobId || row.cleanup)
      .map(row => discardJob(row).catch(() => {})))
  } finally {
    if (ownsBusy) busy.value = false
  }
}

function pollDelay(signal: AbortSignal) {
  return new Promise<void>(resolve => {
    const finish = () => {
      clearTimeout(timer)
      signal.removeEventListener('abort', finish)
      resolve()
    }
    const timer = setTimeout(finish, 1500)
    signal.addEventListener('abort', finish, { once: true })
    if (signal.aborted) finish()
  })
}

function discardJob(row: Row): Promise<void> {
  if (row.cleanup) return row.cleanup
  if (!row.jobId) return Promise.resolve()
  const id = row.jobId
  row.retiring = true
  row.cleanup = deleteTwoFALogin(id).then(() => {
    row.jobId = undefined
    row.retiring = false
  }).finally(() => { row.cleanup = undefined })
  return row.cleanup
}

async function run() {
  if (busy.value || disposed || !encryptionReady.value || !reloginEndpoint.value || configDirty.value) return
  error.value = ''
  if (!rows.value.length) {
    try {
      rows.value = parseTwoFALoginText(raw.value).map(entry => ({ entry, status: 'pending' }))
      raw.value = ''
    } catch {
      error.value = t('openaiRelogin.twoFA.invalid')
      return
    }
  }
  busy.value = true
  stopRequested.value = false
  controller = new AbortController()
  const { signal } = controller
  const batchRows = rows.value
  try {
    const pending = batchRows.filter(row => row.status !== 'created' && row.status !== 'skipped')
      .sort((a, b) => Number(Boolean(b.jobId)) - Number(Boolean(a.jobId)))
    let next = 0
    const worker = async () => {
      while (!signal.aborted && !disposed) {
        const row = pending[next++]
        if (!row) return
        if (!await runRow(row, signal)) return
      }
    }
    await Promise.all(Array.from({ length: Math.min(pipelineLimit, pending.length) }, worker))
  } finally {
    const cleanup = batchRows.flatMap(row => row.cleanup ? [row.cleanup.catch(() => {})] : [])
    await Promise.all(cleanup)
    controller = undefined
    busy.value = false
  }
}

async function runRow(row: Row, signal: AbortSignal) {
  try {
    if (row.retiring) await discardJob(row)
    signal.throwIfAborted()
    if (!row.credential) {
      row.status = 'login'
      if (!row.jobId) row.jobId = (await startTwoFALogin(row.entry)).id
      signal.throwIfAborted()
      let job = await getTwoFALogin(row.jobId, { signal })
      signal.throwIfAborted()
      while (job.status === 'running') {
        await pollDelay(signal)
        signal.throwIfAborted()
        job = await getTwoFALogin(row.jobId!, { signal })
        signal.throwIfAborted()
      }
      if (job.status !== 'succeeded' || !job.credential) {
        await discardJob(row)
        throw new Error('login_failed')
      }
      row.credential = job.credential
      await discardJob(row)
    }
    signal.throwIfAborted()
    row.status = 'importing'
    row.status = await props.importCredential(row.credential, row.entry.email, { ...row.entry }, signal)
    row.credential = undefined
    row.entry.password = ''
    row.entry.mfa_secret = ''
  } catch (cause: unknown) {
    if (signal.aborted) {
      try {
        if (!row.retiring || row.cleanup) await discardJob(row)
      } catch {
        // Keep the task ID and ownership fence when cleanup fails.
      }
      row.status = row.credential ? 'importFailed' : row.jobId ? 'failed' : 'pending'
      return false
    }
    const status = (cause as { status?: number; response?: { status?: number } })?.status ??
      (cause as { response?: { status?: number } })?.response?.status
    if (status === 404 && !row.retiring) row.jobId = undefined
    row.status = row.credential ? 'importFailed' : 'failed'
  }
  return !row.jobId
}

function reset() {
  if (!disposed && (busy.value || hasOwnedJobs.value)) return
  for (const row of rows.value) void discardJob(row).catch(() => {})
  rows.value = []
  raw.value = ''
  error.value = ''
}

onBeforeUnmount(() => {
  disposed = true
  stop()
  reset()
})
</script>
