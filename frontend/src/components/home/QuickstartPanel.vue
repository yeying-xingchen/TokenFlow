<template>
  <section class="grid min-w-0 gap-8 border-t py-12 md:grid-cols-[2fr_3fr] md:py-16">
    <div class="self-center">
      <h2 class="font-display text-3xl font-bold">{{ t('home.quickstart') }}</h2>
      <p class="mt-4 max-w-sm break-words text-sm leading-7 text-gray-600 dark:text-dark-300">{{ t('home.exampleHint') }}</p>
      <router-link to="/keys" class="mt-5 inline-flex items-center gap-2 text-sm font-semibold text-primary-600 hover:underline dark:text-primary-400">
        {{ t('home.createKey') }} <Icon name="arrowRight" size="sm" />
      </router-link>
    </div>
    <div class="min-w-0 overflow-hidden rounded-xl bg-gray-900 text-sm text-gray-100 dark:bg-dark-800">
      <div class="flex items-center justify-between border-b border-white/10 px-3">
        <div role="group" :aria-label="t('home.example')">
          <button
            v-for="option in languages" :key="option" type="button"
            class="border-b-2 px-3 py-3 font-medium transition-colors hover:text-white"
            :aria-pressed="language === option"
            :class="language === option ? 'border-primary-400 text-white' : 'border-transparent text-gray-400'"
            @click="language = option; copied = false"
          >{{ option }}</button>
        </div>
        <button
          type="button" class="flex items-center gap-2 rounded-md p-2 hover:bg-white/10"
          :aria-label="t('home.copyExample')" :title="t('home.copyExample')" @click="copyToClipboard(example)"
        >
          <Icon :name="copied ? 'check' : 'copy'" size="sm" />
          <span class="hidden text-xs sm:block">{{ copied ? t('common.copied') : t('home.copyExample') }}</span>
        </button>
      </div>
      <pre tabindex="0" class="overflow-auto p-5 text-[13px] leading-6"><code>{{ example }}</code></pre>
    </div>
  </section>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import { useClipboard } from '@/composables/useClipboard'
import { useAppStore } from '@/stores'
import { sanitizeUrl } from '@/utils/url'

const { t } = useI18n()
const appStore = useAppStore()
const { copyToClipboard, copied } = useClipboard()
const languages = ['cURL', 'Python'] as const
const language = ref<typeof languages[number]>('cURL')
const example = computed(() => {
  const url = new URL(sanitizeUrl(appStore.apiBaseUrl || '') || window.location.origin)
  const base = url.origin + url.pathname.replace(/(?:\/v1)?\/*$/, '') + '/v1'
  if (language.value === 'Python') {
    return `from openai import OpenAI

client = OpenAI(base_url=${JSON.stringify(base)})
reply = client.chat.completions.create(
    model="gpt-4o-mini",
    messages=[{"role": "user", "content": "Hello!"}]
)
print(reply.choices[0].message.content)`
  }
  return `curl '${base.replace(/'/g, '%27')}/chat/completions' \\
  -H "Authorization: Bearer $OPENAI_API_KEY" \\
  -H "Content-Type: application/json" \\
  -d '{
    "model": "gpt-4o-mini",
    "messages": [{"role": "user", "content": "Hello!"}]
  }'`
})
</script>
