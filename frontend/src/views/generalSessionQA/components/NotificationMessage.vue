<script setup lang="ts">
import { useI18n } from 'vue-i18n'

defineProps<{ text: string }>()
const { t } = useI18n()
</script>

<template>
  <p class="notice"><span>{{ t('generalSessionQA.notification') }}</span><span>{{ text }}</span></p>
</template>

<style scoped>
.notice { display: flex; gap: 6px; margin: 0; font-size: 13px; line-height: 20px; color: var(--td-text-color-secondary); }
.notice span:first-child { flex: none; color: var(--td-text-color-placeholder); }
</style>
