<template>
  <AppLayout>
    <section class="card overflow-hidden" :aria-label="t('admin.groups.codexTicket.title')">
      <div class="space-y-4 p-4 sm:p-6">
        <div class="flex items-start justify-between gap-3">
          <div>
            <h2 class="font-semibold text-gray-900 dark:text-white">
              {{ t('admin.groups.codexTicket.description') }}
            </h2>
            <p class="mt-1 text-sm text-gray-500 dark:text-gray-400">
              {{ t('admin.groups.codexTicket.hint') }}
            </p>
          </div>
          <button
            class="btn btn-secondary shrink-0"
            :disabled="loading || saving.size > 0"
            :aria-label="t('common.refresh')"
            @click="load"
          >
            <Icon name="refresh" size="md" :class="{ 'animate-spin': loading }" />
          </button>
        </div>
        <div v-if="!error && groups.length" class="flex flex-wrap items-center justify-between gap-3">
          <div class="inline-flex rounded-lg bg-gray-100 p-1 dark:bg-dark-700" role="group" :aria-label="t('common.filter')">
            <button
              v-for="option in filters"
              :key="option.key"
              :aria-pressed="filter === option.key"
              class="rounded-md px-3 py-1.5 text-sm font-medium"
              :class="filter === option.key
                ? 'bg-white text-primary-700 shadow-sm dark:bg-dark-800 dark:text-primary-300'
                : 'text-gray-500 hover:text-gray-900 dark:text-gray-400 dark:hover:text-white'"
              @click="filter = option.key"
            >
              {{ option.label }} <span class="ml-1 tabular-nums">{{ option.count }}</span>
            </button>
          </div>
          <input
            v-model.trim="search"
            type="search"
            class="input w-full sm:w-64"
            :aria-label="t('admin.groups.searchGroups')"
            :placeholder="t('admin.groups.searchGroups')"
          />
        </div>
      </div>
      <p v-if="error" class="px-6 pb-6 text-sm text-red-600 dark:text-red-400" role="alert">{{ t(error) }}</p>
      <p v-else-if="loading" class="p-6 text-center text-gray-500" role="status">{{ t('common.loading') }}</p>
      <div v-else-if="!visibleGroups.length" class="border-t border-gray-100 p-10 text-center dark:border-dark-700">
        <p class="text-sm text-gray-500 dark:text-gray-400">
          {{ groups.length ? t('admin.groups.codexTicket.noMatches') : t('admin.groups.codexTicket.empty') }}
        </p>
        <RouterLink v-if="!groups.length" to="/admin/groups" class="btn btn-secondary mt-4">
          {{ t('admin.groups.title') }}
        </RouterLink>
        <button v-else class="btn btn-secondary mt-4" @click="resetFilters">{{ t('common.reset') }}</button>
      </div>
      <ul v-else class="divide-y divide-gray-100 border-t border-gray-100 dark:divide-dark-700 dark:border-dark-700">
        <li v-for="group in pageGroups" :key="group.id" class="flex items-center justify-between gap-3 px-4 py-4 sm:px-6">
          <div class="min-w-0">
            <div class="flex flex-wrap items-center gap-2">
              <span class="break-all font-medium text-gray-900 dark:text-white">{{ group.name }}</span>
              <span class="font-mono text-xs text-gray-400">#{{ group.id }}</span>
              <span v-if="group.status === 'inactive'" class="rounded bg-gray-100 px-2 py-0.5 text-xs text-gray-600 dark:bg-dark-700 dark:text-gray-300">
                {{ t('admin.groups.codexTicket.inactive') }}
              </span>
            </div>
            <p v-if="group.description" class="mt-1 truncate text-sm text-gray-500 dark:text-gray-400" :title="group.description">
              {{ group.description }}
            </p>
          </div>
          <div class="flex shrink-0 items-center gap-3">
            <span class="text-sm" :class="group.codex_ticket_enabled ? 'text-primary-600 dark:text-primary-400' : 'text-gray-500 dark:text-gray-400'">
              {{ saving.has(group.id) ? t('common.saving') : group.codex_ticket_enabled ? t('admin.groups.codexTicket.enabled') : t('admin.groups.codexTicket.disabled') }}
            </span>
            <Toggle
              :model-value="group.codex_ticket_enabled === true"
              :aria-label="t('admin.groups.codexTicket.toggleFor', { name: group.name })"
              :disabled="saving.has(group.id)"
              class="disabled:cursor-wait disabled:opacity-60"
              @update:model-value="save(group, $event)"
            />
          </div>
        </li>
      </ul>
      <Pagination
        v-if="!loading && !error && visibleGroups.length > pageSize"
        v-model:page="page"
        :total="visibleGroups.length"
        :page-size="pageSize"
        :show-page-size-selector="false"
      />
    </section>
  </AppLayout>
</template>

<script setup lang="ts">
import { computed, onMounted, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { getAllIncludingInactive, update } from '@/api/admin/groups'
import Pagination from '@/components/common/Pagination.vue'
import Toggle from '@/components/common/Toggle.vue'
import Icon from '@/components/icons/Icon.vue'
import AppLayout from '@/components/layout/AppLayout.vue'
import { useAppStore } from '@/stores/app'
import type { AdminGroup } from '@/types'

const { t } = useI18n()
const appStore = useAppStore()
const groups = ref<AdminGroup[]>([])
const loading = ref(false)
const error = ref('')
const saving = reactive(new Set<number>())
const search = ref('')
const filter = ref<'all' | 'enabled' | 'disabled'>('all')
const page = ref(1)
const pageSize = 20

const filters = computed(() => {
  const total = groups.value.length
  const enabled = groups.value.filter(group => group.codex_ticket_enabled).length
  return [
    { key: 'all', label: t('common.all'), count: total },
    { key: 'enabled', label: t('admin.groups.codexTicket.enabled'), count: enabled },
    { key: 'disabled', label: t('admin.groups.codexTicket.disabled'), count: total - enabled }
  ] as const
})
const visibleGroups = computed(() => {
  const query = search.value.toLowerCase()
  return groups.value.filter(group => {
    if (filter.value !== 'all' && group.codex_ticket_enabled !== (filter.value === 'enabled')) return false
    return !query || group.name.toLowerCase().includes(query) || `#${group.id}`.includes(query)
  })
})
const pageGroups = computed(() => visibleGroups.value.slice((page.value - 1) * pageSize, page.value * pageSize))
watch([filter, search], () => { page.value = 1 })
watch(() => visibleGroups.value.length, count => {
  page.value = Math.min(page.value, Math.max(1, Math.ceil(count / pageSize)))
})

function resetFilters() {
  filter.value = 'all'
  search.value = ''
}

async function load() {
  if (loading.value || saving.size) return
  loading.value = true
  error.value = ''
  try {
    const list = (await getAllIncludingInactive()).filter(group => group.platform === 'openai')
    if (list.some(group => typeof group.codex_ticket_enabled !== 'boolean')) {
      error.value = 'admin.groups.codexTicket.unsupported'
      return
    }
    groups.value = list
  } catch {
    error.value = 'admin.groups.failedToLoad'
  } finally {
    loading.value = false
  }
}

async function save(group: AdminGroup, enabled: boolean) {
  if (loading.value || saving.has(group.id)) return
  saving.add(group.id)
  try {
    const saved = await update(group.id, { codex_ticket_enabled: enabled })
    if (saved.id !== group.id || saved.platform !== 'openai' || saved.codex_ticket_enabled !== enabled) {
      appStore.showError(t('admin.groups.codexTicket.unsupported'))
      return
    }
    group.codex_ticket_enabled = saved.codex_ticket_enabled
    appStore.showSuccess(t('admin.groups.codexTicket.saved', { name: group.name }))
  } catch {
    appStore.showError(t('admin.groups.failedToUpdate'))
  } finally {
    saving.delete(group.id)
  }
}

onMounted(load)
</script>
