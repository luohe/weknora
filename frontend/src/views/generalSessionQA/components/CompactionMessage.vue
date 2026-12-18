<script setup lang="ts">
import { useI18n } from 'vue-i18n'

defineProps<{ text: string }>()
const { t } = useI18n()
</script>

<template>
  <p class="compaction"><span>{{ t('generalSessionQA.compaction') }}</span><span>{{ text || t('generalSessionQA.completed') }}</span></p>
</template>

<style scoped>
.compaction { display: flex; gap: 6px; margin: 0; font-size: 13px; line-height: 20px; color: var(--td-text-color-secondary); }
.compaction span:first-child { flex: none; color: var(--td-text-color-placeholder); }
</style>
