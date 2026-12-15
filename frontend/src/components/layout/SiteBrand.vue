<template>
  <router-link to="/home" class="inline-flex min-w-0 items-center gap-2 text-gray-900 sm:gap-2.5 dark:text-white" :aria-label="name">
    <img :src="logo || '/logo.svg'" alt="" class="h-8 w-8 shrink-0 rounded-lg object-contain sm:h-9 sm:w-9" />
    <span class="truncate text-lg font-bold tracking-wide sm:text-[21px]">{{ name }}</span>
    <span v-if="name === DEFAULT_SITE_NAME" class="hidden text-lg font-semibold tracking-tight sm:inline">TokenFlow</span>
  </router-link>
</template>

<script setup lang="ts">
import { DEFAULT_SITE_NAME } from '@/utils/branding'

defineProps<{ name: string; logo: string }>()
</script>
