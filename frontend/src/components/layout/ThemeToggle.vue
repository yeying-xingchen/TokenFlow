<template>
  <button
    type="button"
    class="grid h-10 w-10 shrink-0 place-items-center rounded-lg text-gray-700 transition-colors hover:bg-gray-100 dark:text-dark-200 dark:hover:bg-dark-800"
    :aria-label="label"
    :title="label"
    @click="toggle"
  >
    <Icon :name="dark ? 'sun' : 'moon'" :stroke-width="1.8" />
  </button>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'

const emit = defineEmits<{ change: [dark: boolean] }>()
const { t } = useI18n()
const dark = ref(document.documentElement.classList.contains('dark'))
const label = computed(() => t(dark.value ? 'home.switchToLight' : 'home.switchToDark'))

function toggle() {
  dark.value = document.documentElement.classList.toggle('dark')
  localStorage.setItem('theme', dark.value ? 'dark' : 'light')
  emit('change', dark.value)
}
</script>
