<template>
  <section class="card" data-testid="bps-system-settings">
    <header class="flex flex-wrap items-center justify-between gap-3 border-b border-gray-100 px-6 py-4 dark:border-dark-700">
      <div><h2 class="text-lg font-semibold">Excel / BPS</h2><p class="mt-1 text-sm text-gray-500">{{ text('全局协议开关与图片中继、容量和历史图片策略。', 'Global protocol switch, image relay, capacity, and history-image policy.') }}</p></div>
      <button type="button" class="btn btn-primary" :disabled="loading || saving" data-testid="save-bps-system-settings" @click="save">{{ saving ? t('common.saving') : t('common.save') }}</button>
    </header>
    <div class="space-y-5 p-6">
      <p v-if="error" role="alert" class="rounded-lg bg-red-50 p-3 text-sm text-red-700 dark:bg-red-900/20">{{ error }}</p>
      <p v-if="notice" role="status" class="text-sm text-emerald-700 dark:text-emerald-300">{{ notice }}</p>
      <label class="flex items-center justify-between gap-4"><span><span class="block text-sm font-medium">{{ text('启用 Excel / BPS', 'Enable Excel / BPS') }}</span><span class="mt-1 block text-xs text-gray-500">{{ text('关闭后所有账号回退到原有 Codex 路径。', 'When disabled, every account uses its original Codex path.') }}</span></span><Toggle v-model="form.excel_bps_enabled" /></label>
      <div class="grid gap-4 sm:grid-cols-2">
        <label class="space-y-1 text-sm"><span>{{ text('图片模式', 'Image mode') }}</span><select v-model="form.excel_bps_image_mode" class="input"><option value="native">native</option><option value="relay">relay</option></select></label>
        <label class="flex items-end gap-2 pb-2 text-sm"><input v-model="form.excel_bps_image_relay_enabled" type="checkbox" class="h-4 w-4" />{{ text('启用本地图片中继', 'Enable local image relay') }}</label>
        <label class="space-y-1 text-sm sm:col-span-2"><span>{{ text('图片中继公开地址', 'Public image relay origin') }}</span><input v-model.trim="form.excel_bps_image_base_url" class="input font-mono" placeholder="https://api.example.com" /></label>
        <label class="space-y-1 text-sm"><span>{{ text('历史图片限制策略', 'History image limit policy') }}</span><select v-model="form.excel_bps_image_limit_policy" class="input"><option value="off">off</option><option value="auto_compact">auto_compact</option><option value="warn">warn</option></select></label>
      </div>
      <div class="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
        <label v-for="field in numericFields" :key="field.key" class="space-y-1 text-sm"><span>{{ field.label }}</span><input v-model.number="form[field.key]" type="number" class="input" :min="field.min" :max="field.max" step="1" :data-testid="field.key" /></label>
      </div>
    </div>
  </section>
</template>

<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import Toggle from '@/components/common/Toggle.vue'
import { getSettings, updateSettings, type UpdateSettingsRequest } from '@/api/admin/settings'
import { extractApiErrorMessage } from '@/utils/apiError'
import { excelBPSImageLimits } from '@/utils/excelBPSImageLimits'

const { t, locale } = useI18n()
const text = (zh: string, en: string) => locale.value === 'zh' ? zh : en
const loading = ref(false)
const saving = ref(false)
const error = ref('')
const notice = ref('')
const form = reactive({
  excel_bps_enabled: true,
  excel_bps_image_mode: 'native',
  excel_bps_image_relay_enabled: true,
  excel_bps_image_base_url: '',
  excel_bps_image_body_limit_mib: 64,
  excel_bps_image_budget_mib: 1024,
  excel_bps_image_max_requests: 128,
  excel_bps_image_max_image_mib: 20,
  excel_bps_image_max_images: 40,
  excel_bps_image_limit_policy: 'off',
  excel_bps_image_warning_remaining: 8,
  excel_bps_image_compact_reserve: 3,
  excel_bps_image_max_total_mib: 200,
  excel_bps_image_storage_mib: 1024,
  excel_bps_image_storage_entries: 1000,
  excel_bps_image_ttl_minutes: 60
})
const numericFields = [
  { key: 'excel_bps_image_body_limit_mib', label: 'Body MiB', min: 1, max: excelBPSImageLimits.bodyMiB },
  { key: 'excel_bps_image_budget_mib', label: 'Budget MiB', min: excelBPSImageLimits.minBudgetMiB, max: excelBPSImageLimits.budgetMiB },
  { key: 'excel_bps_image_max_requests', label: 'Max requests', min: 1, max: excelBPSImageLimits.requests },
  { key: 'excel_bps_image_max_image_mib', label: 'Max image MiB', min: 1, max: excelBPSImageLimits.imageMiB },
  { key: 'excel_bps_image_max_images', label: 'Max images', min: 1, max: excelBPSImageLimits.images },
  { key: 'excel_bps_image_max_total_mib', label: 'Max total MiB', min: 1, max: excelBPSImageLimits.totalMiB },
  { key: 'excel_bps_image_storage_mib', label: 'Storage MiB', min: 1, max: excelBPSImageLimits.storageMiB },
  { key: 'excel_bps_image_storage_entries', label: 'Storage entries', min: 1, max: excelBPSImageLimits.storageEntries },
  { key: 'excel_bps_image_ttl_minutes', label: 'TTL minutes', min: 1, max: excelBPSImageLimits.ttlMinutes },
  { key: 'excel_bps_image_warning_remaining', label: 'Warning remaining', min: 1, max: excelBPSImageLimits.images },
  { key: 'excel_bps_image_compact_reserve', label: 'Compact reserve', min: 1, max: excelBPSImageLimits.images }
] as const

function assign(settings: Awaited<ReturnType<typeof getSettings>>) {
  for (const key of Object.keys(form) as (keyof typeof form)[]) {
    const value = settings[key]
    if (value !== undefined) (form as Record<string, unknown>)[key] = value
  }
}

async function load() {
  loading.value = true
  error.value = ''
  try { assign(await getSettings()) }
  catch (err) { error.value = extractApiErrorMessage(err, t('common.loadFailed')) }
  finally { loading.value = false }
}

async function save() {
  if (form.excel_bps_image_budget_mib < form.excel_bps_image_body_limit_mib * 8) {
    error.value = text('图片预算必须至少为请求体上限的 8 倍。', 'Image budget must be at least eight times the body limit.')
    return
  }
  if (form.excel_bps_image_limit_policy === 'warn' && !(form.excel_bps_image_compact_reserve < form.excel_bps_image_warning_remaining && form.excel_bps_image_warning_remaining < form.excel_bps_image_max_images)) {
    error.value = text('warn 策略要求预留量 < 警告剩余量 < 图片上限。', 'The warn policy requires reserve < warning remaining < image limit.')
    return
  }
  if (form.excel_bps_image_mode === 'relay' && form.excel_bps_image_relay_enabled && !/^https?:\/\//i.test(form.excel_bps_image_base_url)) {
    error.value = text('请输入有效的 HTTP(S) 图片中继公开地址。', 'Enter a valid HTTP(S) public image relay origin.')
    return
  }
  saving.value = true
  error.value = ''
  notice.value = ''
  try {
    const saved = await updateSettings({ ...form } as UpdateSettingsRequest)
    assign(saved)
    notice.value = t('common.saved')
  } catch (err) { error.value = extractApiErrorMessage(err, t('qualityOps.saveFailed')) }
  finally { saving.value = false }
}

onMounted(() => { void load() })
</script>
