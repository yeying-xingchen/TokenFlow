<template>
  <AppLayout>
    <div class="mx-auto max-w-7xl space-y-5 pb-12">
      <header class="flex flex-wrap items-start justify-between gap-3">
        <div>
          <h1 class="text-2xl font-bold text-gray-900 dark:text-white">{{ t('tasks.title') }}</h1>
          <p class="mt-1 text-sm text-gray-500 dark:text-gray-400">{{ t('tasks.description') }}</p>
        </div>
        <button type="button" class="btn btn-secondary" :disabled="loading" @click="load">
          {{ t('tasks.actions.refresh') }}
        </button>
      </header>

      <form class="card grid gap-3 p-4 sm:grid-cols-2 xl:grid-cols-4" @submit.prevent="search">
        <label class="space-y-1 text-sm">
          <span>{{ t('tasks.filters.type') }}</span>
          <select v-model="filters.type" class="input w-full">
            <option value="">{{ t('tasks.filters.all') }}</option>
            <option v-for="type in taskTypes" :key="type" :value="type">{{ typeLabel(type) }}</option>
          </select>
        </label>
        <label class="space-y-1 text-sm">
          <span>{{ t('tasks.filters.status') }}</span>
          <select v-model="filters.status" class="input w-full">
            <option value="">{{ t('tasks.filters.all') }}</option>
            <option v-for="status in statuses" :key="status" :value="status">{{ statusLabel(status) }}</option>
          </select>
        </label>
        <label class="space-y-1 text-sm">
          <span>{{ t('tasks.filters.search') }}</span>
          <input
            v-model.trim="filters.q"
            class="input w-full"
            :placeholder="t('tasks.filters.searchPlaceholder')"
          />
        </label>
        <div class="flex items-end gap-2">
          <button type="submit" class="btn btn-primary">{{ t('tasks.filters.apply') }}</button>
          <button type="button" class="btn btn-secondary" @click="reset">{{ t('tasks.filters.reset') }}</button>
        </div>
      </form>

      <p v-if="error" role="alert" class="card p-4 text-sm text-red-600 dark:text-red-400">{{ error }}</p>

      <div class="card overflow-hidden">
        <DataTable
          :columns="columns"
          :data="items"
          :loading="loading"
          row-key="id"
          :clickable-rows="true"
          @row-click="open"
        >
          <template #cell-type="{ row }">
            <span class="rounded-md bg-gray-100 px-2 py-1 text-xs font-medium text-gray-700 dark:bg-dark-700 dark:text-gray-200">
              {{ typeLabel(row.type) }}
            </span>
          </template>
          <template #cell-title="{ row }">
            <button type="button" class="break-all text-left font-medium text-primary-600 hover:underline dark:text-primary-400" @click.stop="open(row)">
              {{ row.title }}
            </button>
            <p v-if="row.summary" class="mt-1 max-w-md break-words text-xs text-gray-500 dark:text-gray-400">{{ row.summary }}</p>
          </template>
          <template #cell-status="{ row }">
            <span class="rounded-md px-2 py-1 text-xs font-medium" :class="statusBadge(row.status)">{{ statusLabel(row.status) }}</span>
          </template>
          <template #cell-stage="{ row }">
            <span class="text-xs text-gray-600 dark:text-gray-300">{{ row.stage || '—' }}</span>
          </template>
          <template #cell-created_at="{ row }">{{ formatDate(row.created_at) }}</template>
          <template #cell-finished_at="{ row }">{{ row.finished_at ? formatDate(row.finished_at) : '—' }}</template>
          <template #cell-actions="{ row }">
            <button type="button" class="btn btn-secondary btn-sm" @click.stop="open(row)">
              {{ t('tasks.actions.viewLogs') }}
            </button>
          </template>
          <template #empty>
            <p class="p-6 text-center text-sm text-gray-500 dark:text-gray-400">{{ t('tasks.empty') }}</p>
          </template>
        </DataTable>
        <Pagination
          v-if="total > 0"
          :page="page"
          :page-size="pageSize"
          :total="total"
          :page-size-options="[10, 20, 50, 100]"
          @update:page="changePage"
          @update:page-size="changePageSize"
        />
      </div>
    </div>

    <BaseDialog :show="dialogOpen" :title="t('tasks.detail.title')" width="wide" @close="close">
      <div v-if="detail" class="space-y-4" data-testid="task-detail">
        <dl class="grid gap-3 text-sm sm:grid-cols-2">
          <div v-for="field in detailFields" :key="field.label" class="min-w-0">
            <dt class="text-gray-500 dark:text-gray-400">{{ field.label }}</dt>
            <dd class="mt-1 break-words text-gray-900 dark:text-white">{{ field.value }}</dd>
          </div>
        </dl>

        <div class="border-t border-gray-100 pt-4 dark:border-dark-700">
          <h3 class="mb-2 text-sm font-semibold text-gray-900 dark:text-white">{{ t('tasks.detail.logs') }}</h3>
          <p v-if="detailLoading" class="text-sm text-gray-500 dark:text-gray-400">{{ t('tasks.detail.loading') }}</p>
          <ol v-else-if="detail.logs.length" class="space-y-2">
            <li
              v-for="(log, index) in detail.logs"
              :key="index"
              class="rounded-lg border border-gray-100 p-3 dark:border-dark-700"
            >
              <div class="flex flex-wrap items-center gap-2">
                <span class="rounded px-1.5 py-0.5 text-xs font-medium" :class="logLevelBadge(log.level)">
                  {{ logLevelLabel(log.level) }}
                </span>
                <span class="text-xs text-gray-500 dark:text-gray-400">{{ log.time ? formatDate(log.time) : '—' }}</span>
              </div>
              <p class="mt-2 whitespace-pre-wrap break-words text-sm text-gray-700 dark:text-gray-300">{{ log.message }}</p>
            </li>
          </ol>
          <p v-else class="text-sm text-gray-500 dark:text-gray-400">{{ t('tasks.detail.empty') }}</p>
        </div>

        <p v-if="detailError" role="alert" class="text-sm text-red-600 dark:text-red-400">{{ detailError }}</p>
      </div>
      <p v-else-if="detailError" role="alert" class="text-sm text-red-600 dark:text-red-400">{{ detailError }}</p>
      <p v-else class="text-sm text-gray-500 dark:text-gray-400">{{ t('tasks.detail.loading') }}</p>
    </BaseDialog>
  </AppLayout>
</template>

<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import AppLayout from '@/components/layout/AppLayout.vue'
import BaseDialog from '@/components/common/BaseDialog.vue'
import DataTable from '@/components/common/DataTable.vue'
import Pagination from '@/components/common/Pagination.vue'
import { adminTasksAPI, type AdminTask, type AdminTaskDetail, type AdminTaskType } from '@/api/admin/tasks'

const { t, locale } = useI18n()

const taskTypes: AdminTaskType[] = [
  'usage_cleanup',
  'openai_reauth',
  'session_export',
  'batch_image',
  'scheduled_test',
  'prompt_audit'
]

const statuses = [
  'pending',
  'created',
  'queued',
  'running',
  'processing',
  'processing_results',
  'settling',
  'callback_processing',
  'succeeded',
  'completed',
  'done',
  'failed',
  'cancelled',
  'expired',
  'partial_success',
  'staging',
  'retry'
]

const filters = reactive({ type: '', status: '', q: '' })
const items = ref<AdminTask[]>([])
const total = ref(0)
const page = ref(1)
const pageSize = ref(20)
const loading = ref(false)
const error = ref('')

const columns = computed(() => [
  { key: 'type', label: t('tasks.columns.type') },
  { key: 'title', label: t('tasks.columns.title') },
  { key: 'status', label: t('tasks.columns.status') },
  { key: 'stage', label: t('tasks.columns.stage') },
  { key: 'created_at', label: t('tasks.columns.createdAt') },
  { key: 'finished_at', label: t('tasks.columns.finishedAt') },
  { key: 'actions', label: t('tasks.columns.actions') }
])

const dialogOpen = ref(false)
const detail = ref<AdminTaskDetail | null>(null)
const detailLoading = ref(false)
const detailError = ref('')

const detailFields = computed(() => {
  const task = detail.value?.task
  if (!task) return []
  return [
    { label: t('tasks.detail.type'), value: typeLabel(task.type) },
    { label: t('tasks.detail.id'), value: task.id },
    { label: t('tasks.detail.status'), value: statusLabel(task.status) },
    { label: t('tasks.detail.stage'), value: task.stage || '—' },
    { label: t('tasks.detail.createdAt'), value: formatDate(task.created_at) },
    { label: t('tasks.detail.finishedAt'), value: task.finished_at ? formatDate(task.finished_at) : '—' },
    { label: t('tasks.detail.summary'), value: task.summary || '—' },
    { label: t('tasks.detail.errorLabel'), value: task.error || '—' }
  ]
})

function typeLabel(value: string): string {
  const key = `tasks.types.${value}`
  const translated = t(key)
  return translated === key ? value : translated
}

function statusLabel(value: string): string {
  if (!value) return '—'
  const key = `tasks.statuses.${value}`
  const translated = t(key)
  return translated === key ? value : translated
}

function logLevelLabel(value: string): string {
  const key = `tasks.levels.${value}`
  const translated = t(key)
  return translated === key ? value : translated
}

function statusBadge(value: string): string {
  switch (value) {
    case 'succeeded':
    case 'completed':
    case 'done':
      return 'bg-emerald-50 text-emerald-700 dark:bg-emerald-900/20 dark:text-emerald-300'
    case 'failed':
    case 'partial_success':
      return 'bg-red-50 text-red-700 dark:bg-red-900/20 dark:text-red-300'
    case 'cancelled':
    case 'expired':
      return 'bg-amber-50 text-amber-700 dark:bg-amber-900/20 dark:text-amber-300'
    case 'queued':
    case 'running':
    case 'processing':
    case 'callback_processing':
    case 'retry':
      return 'bg-sky-50 text-sky-700 dark:bg-sky-900/20 dark:text-sky-300'
    default:
      return 'bg-gray-100 text-gray-700 dark:bg-dark-700 dark:text-gray-200'
  }
}

function logLevelBadge(level: string): string {
  switch (level) {
    case 'error':
      return 'bg-red-50 text-red-700 dark:bg-red-900/20 dark:text-red-300'
    case 'warn':
      return 'bg-amber-50 text-amber-700 dark:bg-amber-900/20 dark:text-amber-300'
    default:
      return 'bg-gray-100 text-gray-700 dark:bg-dark-700 dark:text-gray-200'
  }
}

function formatDate(value: string): string {
  const time = new Date(value)
  if (Number.isNaN(time.getTime())) return value
  return new Intl.DateTimeFormat(locale.value, { dateStyle: 'short', timeStyle: 'medium' }).format(time)
}

async function load() {
  loading.value = true
  error.value = ''
  try {
    const response = await adminTasksAPI.list({
      type: filters.type || undefined,
      status: filters.status || undefined,
      q: filters.q || undefined,
      page: page.value,
      page_size: pageSize.value
    })
    items.value = response.items ?? []
    total.value = response.total ?? 0
  } catch (err: any) {
    error.value = err?.message || t('tasks.loadFailed')
  } finally {
    loading.value = false
  }
}

function search() {
  page.value = 1
  void load()
}

function reset() {
  filters.type = ''
  filters.status = ''
  filters.q = ''
  page.value = 1
  void load()
}

function changePage(nextPage: number) {
  page.value = nextPage
  void load()
}

function changePageSize(nextPageSize: number) {
  pageSize.value = nextPageSize
  page.value = 1
  void load()
}

async function open(task: AdminTask) {
  dialogOpen.value = true
  detail.value = null
  detailLoading.value = true
  detailError.value = ''
  try {
    detail.value = await adminTasksAPI.detail(task.type, task.id)
  } catch (err: any) {
    detailError.value = err?.message || t('tasks.detail.loadFailed')
  } finally {
    detailLoading.value = false
  }
}

function close() {
  dialogOpen.value = false
  detail.value = null
  detailError.value = ''
}

onMounted(() => {
  void load()
})
</script>
