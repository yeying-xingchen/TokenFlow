<template>
  <div class="relative isolate flex min-h-screen flex-col overflow-hidden bg-paper dark:bg-dark-950">
    <header class="mx-auto flex h-[72px] w-full max-w-7xl shrink-0 items-center justify-between gap-4 px-5 sm:px-10">
      <SiteBrand :name="appStore.siteName" :logo="siteLogo" />
      <div class="flex items-center gap-2">
        <LocaleSwitcher />
        <ThemeToggle />
      </div>
    </header>
    <main class="mx-auto grid w-full max-w-7xl flex-1 items-center px-4 py-8 sm:px-10 lg:grid-cols-2">
      <div class="hidden lg:block">
        <img class="landscape pointer-events-none fixed right-0 top-1/2 -z-10 w-[86vw] max-w-none -translate-y-1/2" src="@/assets/river.webp" alt="" />
        <h1 v-if="appStore.siteName === DEFAULT_SITE_NAME">
          <img src="@/assets/wordmark.svg" :alt="appStore.siteName" class="-ml-2 w-52 dark:invert" />
        </h1>
        <h1 v-else class="max-w-md break-words font-display text-5xl font-bold">{{ appStore.siteName }}</h1>
        <p class="mt-5 max-w-md text-balance break-words font-display text-2xl font-semibold">{{ subtitle }}</p>
      </div>
      <div class="mx-auto w-full max-w-md rounded-2xl border bg-white/95 p-6 shadow-glass-sm sm:p-9 dark:bg-dark-900/95">
        <slot />
        <div v-if="$slots.footer" class="mt-6 text-center text-sm"><slot name="footer" /></div>
      </div>
    </main>
    <footer class="py-6 text-center text-xs text-gray-500 dark:text-dark-400">
      © {{ new Date().getFullYear() }} {{ appStore.siteName }} · {{ t('home.footer.allRightsReserved') }}
    </footer>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted } from 'vue'
import { useI18n } from 'vue-i18n'
import { useAppStore } from '@/stores'
import { DEFAULT_SITE_NAME, displaySubtitle } from '@/utils/branding'
import { sanitizeUrl } from '@/utils/url'
import LocaleSwitcher from '@/components/common/LocaleSwitcher.vue'
import SiteBrand from './SiteBrand.vue'
import ThemeToggle from './ThemeToggle.vue'

const { t } = useI18n()
const appStore = useAppStore()
const siteLogo = computed(() => sanitizeUrl(appStore.siteLogo || '', { allowRelative: true, allowDataUrl: true }))
const subtitle = computed(() => displaySubtitle(appStore.cachedPublicSettings?.site_subtitle) || t('home.heroSubtitle'))
onMounted(() => appStore.fetchPublicSettings())
</script>

<style scoped>
.landscape {
  opacity: .46;
  mask-image: linear-gradient(90deg, transparent 12%, black 68%);
}
</style>
