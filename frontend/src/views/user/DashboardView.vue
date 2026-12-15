<template>
  <AppLayout>
    <div class="space-y-6">
      <div v-if="loading && !stats" class="grid grid-cols-2 gap-4 xl:grid-cols-4" role="status">
        <span class="sr-only">{{ t('common.loading') }}</span>
        <Skeleton v-for="index in 8" :key="index" height="116px" />
      </div>
      <EmptyState
        v-else-if="!stats" class="card py-16" role="alert"
        :title="t('dashboard.loadError')" :action-text="t('common.tryAgain')"
        :action-icon="false" @action="refreshAll"
      />
      <template v-else>
        <UserDashboardStats
          :stats="stats" :balance="authStore.user?.balance || 0"
          :is-simple="authStore.isSimpleMode" :platform-quotas="platformQuotas"
        />
        <div v-if="hasError || chartError" class="flex items-center justify-between gap-4 rounded-lg bg-amber-50 p-4 text-sm text-amber-900 dark:bg-amber-900/25 dark:text-amber-200" role="alert">
          {{ t('dashboard.refreshError') }}
          <button class="btn btn-secondary shrink-0" :disabled="loading" @click="refreshAll">{{ t('common.tryAgain') }}</button>
        </div>
        <UserDashboardCharts
          v-model:startDate="startDate" v-model:endDate="endDate" v-model:granularity="granularity"
          :loading="loadingCharts || loading" :trend="trendData" :models="modelStats"
          @dateRangeChange="loadCharts" @granularityChange="loadCharts" @refresh="refreshAll"
        />
        <div class="grid grid-cols-1 gap-6 lg:grid-cols-3">
          <UserDashboardRecentUsage class="lg:col-span-2" :data="recentUsage" :loading="loading" />
          <UserDashboardQuickActions />
        </div>
      </template>
    </div>
  </AppLayout>
</template>

<script setup lang="ts">
import { ref, onMounted } from 'vue'
import { useI18n } from 'vue-i18n'
import { useAuthStore } from '@/stores/auth'
import { usageAPI, type UserDashboardStats as UserStatsType } from '@/api/usage'
import { getMyPlatformQuotas } from '@/api/user'
import { formatDateLocalInput } from '@/utils/format'
import type { UsageLog, TrendDataPoint, ModelStat, PlatformQuotaItem } from '@/types'
import AppLayout from '@/components/layout/AppLayout.vue'
import EmptyState from '@/components/common/EmptyState.vue'
import Skeleton from '@/components/common/Skeleton.vue'
import UserDashboardStats from '@/components/user/dashboard/UserDashboardStats.vue'
import UserDashboardCharts from '@/components/user/dashboard/UserDashboardCharts.vue'
import UserDashboardRecentUsage from '@/components/user/dashboard/UserDashboardRecentUsage.vue'
import UserDashboardQuickActions from '@/components/user/dashboard/UserDashboardQuickActions.vue'

const { t } = useI18n()
const authStore = useAuthStore()
const stats = ref<UserStatsType | null>(null)
const loading = ref(true)
const chartError = ref(false)
const loadingCharts = ref(false)
const hasError = ref(false)
const trendData = ref<TrendDataPoint[]>([])
const modelStats = ref<ModelStat[]>([])
const recentUsage = ref<UsageLog[]>([])
const platformQuotas = ref<PlatformQuotaItem[] | null>(null)
const lastWeek = () => formatDateLocalInput(new Date(Date.now() - 6 * 86400000))
const today = () => formatDateLocalInput(new Date())
const startDate = ref(lastWeek())
const endDate = ref(today())
const granularity = ref<'day' | 'hour'>('day')

let chartRequest = 0
async function loadCharts() {
  const request = ++chartRequest
  loadingCharts.value = true
  chartError.value = false
  const range = { start_date: startDate.value, end_date: endDate.value }
  try {
    const [trend, models] = await Promise.all([
      usageAPI.getDashboardTrend({ ...range, granularity: granularity.value }),
      usageAPI.getDashboardModels(range)
    ])
    if (request !== chartRequest) return
    trendData.value = trend.trend || []
    modelStats.value = models.models || []
  } catch {
    if (request !== chartRequest) return
    trendData.value = []
    modelStats.value = []
    chartError.value = true
  } finally {
    if (request === chartRequest) loadingCharts.value = false
  }
}

async function refreshAll() {
  loading.value = true
  hasError.value = false
  const overview = Promise.all([authStore.refreshUser(), usageAPI.getDashboardStats()])
    .then(([, data]) => { stats.value = data })

  const usage = usageAPI.getByDateRange(lastWeek(), today())
    .then(data => { recentUsage.value = data.items.slice(0, 5) })
  const quotas = getMyPlatformQuotas().then(data => { platformQuotas.value = data.platform_quotas ?? [] })
  const results = await Promise.allSettled([overview, usage, quotas, loadCharts()])
  if (results.some(result => result.status === 'rejected')) hasError.value = true
  loading.value = false
}

onMounted(refreshAll)
</script>
