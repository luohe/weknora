<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'

const props = defineProps<{ raw: unknown }>()
const { t } = useI18n()
const text = computed(() => JSON.stringify(props.raw, null, 2))
</script>

<template>
  <div class="raw"><span>{{ t('generalSessionQA.raw') }}</span><pre>{{ text }}</pre></div>
</template>

<style scoped>
.raw { display: grid; gap: 4px; font-size: 13px; line-height: 20px; }
.raw span { color: var(--td-text-color-placeholder); }
.raw pre { margin: 0; max-height: 160px; overflow: auto; white-space: pre-wrap; color: var(--td-text-color-secondary); font-size: 11px; line-height: 16px; }
</style>
