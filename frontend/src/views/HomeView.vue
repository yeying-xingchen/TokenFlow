<template>
  <div v-if="homeContent" class="min-h-screen">
    <iframe v-if="isHomeContentUrl" :src="homeContent" :title="siteName" class="h-screen w-full border-0" allowfullscreen />
    <!-- The full-page HTML override is managed by the site administrator. -->
    <div v-else v-html="homeContent"></div>
  </div>

  <div
    v-else
    id="overview"
    :data-testid="compact ? 'compact-home' : 'default-home'"
    class="flex min-h-screen flex-col bg-paper text-gray-900 dark:bg-dark-950 dark:text-dark-50"
  >
    <header class="relative z-20 border-b border-gray-200 dark:border-dark-800" @keydown.esc="closeMenu">
      <div class="flow-width flex h-[72px] items-center justify-between gap-2 lg:h-20">
        <SiteBrand :name="siteName" :logo="siteLogo" />
        <nav
          id="site-nav"
          ref="navigation"
          :class="menuOpen ? 'flex' : 'hidden'"
          class="absolute inset-x-0 top-full flex-col gap-1 border-b bg-paper px-5 py-3 text-sm font-medium text-gray-700 shadow-md lg:static lg:flex lg:flex-row lg:items-center lg:gap-7 lg:border-none lg:bg-transparent lg:p-0 lg:shadow-none xl:gap-10 dark:bg-dark-950 dark:text-dark-200"
          @click="menuOpen = false"
        >
          <a href="#overview" class="nav-item" aria-current="page">{{ t('home.overview') }}</a>
          <a v-if="!compact" href="#features" class="nav-item">{{ t('home.capabilities') }}</a>
          <router-link v-if="showModelPlaza" to="/model-plaza" class="nav-item">{{ t('nav.modelPlaza') }}</router-link>
          <router-link to="/key-usage" class="nav-item">{{ t('home.usage') }}</router-link>
          <a v-if="docUrl" :href="docUrl" target="_blank" rel="noopener noreferrer" class="nav-item">
            {{ t('home.guide') }} <Icon name="externalLink" size="sm" />
          </a>
          <a v-else-if="!compact" href="#quickstart" class="nav-item">{{ t('home.quickstart') }}</a>
        </nav>
        <div class="flex shrink-0 items-center sm:gap-2">
          <LocaleSwitcher />
          <ThemeToggle />
          <span class="mx-2 hidden h-5 w-px bg-gray-300 sm:block dark:bg-dark-700"></span>
          <router-link
            :to="destination"
            class="inline-flex min-h-10 items-center gap-2 rounded-lg bg-gray-900 px-3 sm:px-4 text-sm font-medium text-white transition-colors hover:bg-gray-700 dark:bg-dark-100 dark:text-dark-950 dark:hover:bg-dark-300"
          >
            {{ authStore.isAuthenticated ? t('home.dashboard') : t('home.login') }}
            <Icon name="arrowRight" size="sm" class="hidden -rotate-45 sm:block" :stroke-width="2" />
          </router-link>
          <button
            ref="menuButton"
            type="button"
            class="grid h-10 w-10 place-items-center rounded-lg hover:bg-gray-100 lg:hidden dark:hover:bg-dark-800"
            aria-controls="site-nav"
            :aria-expanded="menuOpen"
            :aria-label="t('common.toggleMenu')"
            @click="menuOpen = !menuOpen"
          >
            <Icon :name="menuOpen ? 'x' : 'menu'" size="lg" />
          </button>
        </div>
      </div>
    </header>

    <main v-if="compact" class="flow-width flex flex-1 flex-col items-center justify-center py-16 text-center">
      <img :src="siteLogo || '/logo.svg'" alt="" class="mb-6 h-16 w-16 rounded-xl object-contain" />
      <h1 class="max-w-full break-words font-display text-4xl font-bold">{{ siteName }}</h1>
      <p class="mt-4 max-w-full whitespace-pre-wrap break-words text-gray-600 dark:text-dark-300">{{ subtitle || t('home.heroSubtitle') }}</p>
      <router-link :to="destination" class="btn btn-primary mt-8 px-6 py-3">
        {{ authStore.isAuthenticated ? t('home.goToDashboard') : t('home.login') }}
      </router-link>
    </main>

    <main v-else>
      <section class="hero">
        <div class="flow-width relative z-10">
          <div class="hero-copy">
            <div class="eyebrow"><span class="h-px w-9 bg-current"></span>AI API GATEWAY</div>
            <h1 v-if="siteName === DEFAULT_SITE_NAME" class="relative my-4 inline-flex items-end md:my-5">
              <img src="@/assets/wordmark.svg" :alt="siteName" class="wordmark dark:invert" />
              <span aria-hidden="true" class="seal">词流</span>
            </h1>
            <h1 v-else class="my-5 break-words font-display text-5xl font-bold leading-tight lg:text-7xl">{{ siteName }}</h1>
            <p class="text-balance font-display text-[clamp(20px,6.25vw,26px)] font-semibold leading-snug md:text-[clamp(24px,3vw,34px)]">
              {{ t('home.heroSubtitle') }}
            </p>
            <p class="mx-auto mt-4 max-w-[27rem] whitespace-pre-line break-words text-[15px] leading-[1.85] text-gray-600 md:mx-0 lg:text-base dark:text-dark-300">
              {{ subtitle || t('home.heroDescription') }}
            </p>
            <div class="mt-7 flex flex-wrap justify-center gap-3 md:mt-9 md:justify-start md:gap-4">
              <router-link :to="destination" class="btn btn-primary group min-h-12 px-5 sm:px-7 sm:text-base">
                {{ authStore.isAuthenticated ? t('home.goToDashboard') : t('home.getStarted') }}
                <Icon name="arrowRight" size="sm" :stroke-width="2" class="ml-1 motion-safe:transition-transform motion-safe:group-hover:translate-x-1" />
              </router-link>
              <a
                :href="docUrl || '#quickstart'"
                :target="docUrl ? '_blank' : undefined"
                rel="noopener noreferrer"
                class="btn btn-secondary min-h-12 px-5 sm:px-6 sm:text-base"
              >
                <Icon name="book" :stroke-width="1.7" />
                {{ t('home.guide') }}
              </a>
            </div>
          </div>
        </div>
        <img class="landscape" src="@/assets/river.webp" width="2160" height="1200" fetchpriority="high" alt="" />
      </section>

      <section :aria-label="t('home.compatible')" class="border-y bg-white/40 dark:bg-dark-900/60">
        <div class="flow-width grid grid-cols-2 items-center gap-y-6 py-7 sm:grid-cols-4 sm:py-9">
          <div v-for="model in models" :key="model.label" class="model-name" :class="model.style">
            <ModelIcon :model="model.id" size="1.42em" aria-hidden="true" />
            {{ model.label }}
          </div>
        </div>
      </section>

      <section id="features" class="flow-width grid gap-8 py-12 md:grid-cols-3 md:gap-0 md:py-16" :aria-label="t('home.capabilities')">
        <article v-for="item in features" :key="item.id" class="feature">
          <div class="mb-4 inline-flex rounded-xl bg-primary-600/10 p-3 text-primary-600 dark:text-primary-400">
            <Icon :name="item.icon" size="lg" :stroke-width="1.7" />
          </div>
          <h2 class="text-xl font-semibold">{{ t(`home.features.${item.id}`) }}</h2>
          <p class="mt-2 text-[15px] leading-7 text-gray-600 dark:text-dark-300">{{ t(`home.features.${item.id}Desc`) }}</p>
        </article>
      </section>
      <QuickstartPanel id="quickstart" class="flow-width" />
    </main>

    <footer class="border-t text-sm text-gray-500 dark:text-dark-400">
      <div class="flow-width flex flex-wrap items-center justify-between gap-4 py-7">
        <span class="break-all">© {{ new Date().getFullYear() }} {{ siteName }}</span>
        <div class="flex items-center gap-6">
          <a v-if="docUrl" :href="docUrl" target="_blank" rel="noopener noreferrer" class="hover:text-primary-600">{{ t('home.docs') }}</a>
          <a href="https://github.com/Wei-Shaw/sub2api" target="_blank" rel="noopener noreferrer" class="inline-flex items-center gap-1 hover:text-primary-600">
            GitHub <Icon name="externalLink" size="sm" />
          </a>
        </div>
      </div>
    </footer>
  </div>
</template>

<script setup lang="ts">
import { ref, computed, onMounted } from 'vue'
import { onClickOutside } from '@vueuse/core'
import { useI18n } from 'vue-i18n'
import { useAuthStore, useAppStore } from '@/stores'
import LocaleSwitcher from '@/components/common/LocaleSwitcher.vue'
import ModelIcon from '@/components/common/ModelIcon.vue'
import QuickstartPanel from '@/components/home/QuickstartPanel.vue'
import SiteBrand from '@/components/layout/SiteBrand.vue'
import ThemeToggle from '@/components/layout/ThemeToggle.vue'
import Icon from '@/components/icons/Icon.vue'
import { DEFAULT_SITE_NAME, displaySiteName, displaySubtitle } from '@/utils/branding'
import { sanitizeUrl } from '@/utils/url'
import { FeatureFlags, isFeatureFlagEnabled } from '@/utils/featureFlags'

const { t } = useI18n()
const authStore = useAuthStore()
const appStore = useAppStore()
const settings = computed(() => appStore.cachedPublicSettings)
const siteName = computed(() => displaySiteName(settings.value?.site_name || appStore.siteName))
const siteLogo = computed(() => sanitizeUrl(appStore.cachedPublicSettings?.site_logo || appStore.siteLogo || '', { allowRelative: true, allowDataUrl: true }))
const subtitle = computed(() => displaySubtitle(settings.value?.site_subtitle))
const docUrl = computed(() => sanitizeUrl(appStore.cachedPublicSettings?.doc_url || appStore.docUrl || ''))
const homeContent = computed(() => settings.value?.home_content?.trim() || '')
const isHomeContentUrl = computed(() => /^https?:\/\//i.test(homeContent.value))
const compact = computed(() => settings.value?.compact_home_enabled === true)
const showModelPlaza = computed(() => isFeatureFlagEnabled(FeatureFlags.modelPlaza) &&
  (authStore.isAuthenticated || !settings.value?.model_plaza_require_auth))
const destination = computed(() => {
  if (!authStore.isAuthenticated) return '/login'
  return authStore.isAdmin ? '/admin/dashboard' : '/dashboard'
})
const models = [
  { id: 'gpt', label: 'OpenAI' },
  { id: 'claude', label: 'Claude', style: 'font-display' },
  { id: 'gemini', label: 'Gemini', style: 'font-medium' },
  { id: 'grok', label: 'Grok' }
]
const features = [
  { id: 'unifiedGateway', icon: 'key' },
  { id: 'multiAccount', icon: 'swap' },
  { id: 'balanceQuota', icon: 'chart' }
] as const
const menuOpen = ref(false)
const menuButton = ref<HTMLButtonElement>()
const navigation = ref<HTMLElement>()
onClickOutside(navigation, () => { menuOpen.value = false }, { ignore: [menuButton] })
function closeMenu() {
  if (!menuOpen.value) return
  menuOpen.value = false
  menuButton.value?.focus()
}

onMounted(() => {
  authStore.checkAuth()
  if (!appStore.publicSettingsLoaded) appStore.fetchPublicSettings()
})
</script>

<style scoped>
.flow-width {
  width: min(86%, 1200px);
  margin-inline: auto;
}
.nav-item {
  @apply inline-flex items-center gap-1 rounded-md px-3 py-3 transition-colors hover:text-primary-600 lg:px-0 dark:hover:text-primary-400;
}
.nav-item[aria-current] {
  @apply relative font-semibold text-primary-600 dark:text-primary-400;
}
.nav-item[aria-current]::after {
  @apply absolute inset-x-0 bottom-0 mx-auto hidden h-0.5 w-5 rounded-full bg-current lg:block;
  content: '';
}
.hero {
  @apply relative isolate flex items-center overflow-hidden bg-paper dark:bg-dark-950;
  min-height: clamp(520px, 41vw, 638px);
}
.hero-copy {
  width: 48%;
  padding-block: clamp(60px, 5vw, 96px);
}
.eyebrow {
  @apply flex items-center gap-3 text-xs font-semibold text-primary-600 dark:text-primary-400;
  letter-spacing: .2em;
}
.wordmark {
  width: clamp(200px, 17vw, 260px);
  margin-left: -5%;
}
.seal {
  @apply mb-[10%] ml-3 rounded-[3px] bg-primary-600 p-1 font-display text-sm font-semibold leading-tight text-white;
  writing-mode: vertical-rl;
  letter-spacing: .08em;
  transform: rotate(4deg);
}
.landscape {
  @apply pointer-events-none absolute right-0 top-1/2 -z-10 max-w-none -translate-y-1/2 select-none;
  width: min(76%, 1360px);
  mask-image: linear-gradient(to right, transparent, black 34%);
}
.model-name {
  @apply inline-flex items-center justify-center gap-2 font-semibold tracking-tight text-gray-700 dark:text-dark-200;
  font-size: clamp(16px, 1.6vw, 23px);
}
.model-name :deep(path) { fill: currentColor; }
.feature {
  @apply md:border-l md:px-8 md:first:border-0 md:first:pl-0 md:last:pr-0 xl:px-14;
}
@media (min-width: 1680px) {
  .landscape { right: calc(50% - 900px); mask-image: linear-gradient(90deg, transparent, black 34%, black 84%, transparent); }
}
@media (min-width: 768px) and (max-width: 1100px) {
  .hero-copy { width: 53%; }
  .landscape { width: 95%; right: -15%; mask-image: linear-gradient(90deg, transparent 17%, black 46%); }
}
@media (max-width: 767px) {
  .flow-width { width: calc(100% - 40px); }
  .hero { flex-direction: column; min-height: 0; }
  .hero-copy { width: 100%; padding: 44px 0 0; text-align: center; }
  .eyebrow { justify-content: center; font-size: 10px; }
  .eyebrow::after { content: ''; height: 1px; width: 2.25rem; background: currentColor; }
  .wordmark { width: 170px; margin-left: 0; }
  .seal { position: absolute; left: 100%; margin-left: 4px; font-size: 11px; }
  .landscape { position: relative; width: 130%; right: 13%; transform: none; margin: -2% 0 -6%; mask-image: none; }
  .model-name { font-size: clamp(12px, 3.5vw, 17px); gap: .3em; }
  .feature { padding-left: 4rem; position: relative; }
  .feature > div { position: absolute; left: 0; }
}
</style>
