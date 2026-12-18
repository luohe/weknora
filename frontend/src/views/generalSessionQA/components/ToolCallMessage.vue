<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import type { TimelineItem } from '@/api/timeline/types'
import ToolOutput from './tools/ToolOutput.vue'
import ToolPane from './tools/ToolPane.vue'

const props = defineProps<{ entry: TimelineItem; headless?: boolean }>()
const { t } = useI18n()
const name = computed(() => props.entry.title || props.entry.toolCallId || t('generalSessionQA.running'))
const input = computed(() => props.entry.input?.trim() || '')
const output = computed(() => props.entry.text && props.entry.text !== name.value ? props.entry.text : '')
const summary = computed(() => output.value.split('\n')[0] || '')
const failed = computed(() => props.entry.status === 'failed')
const running = computed(() => props.entry.status === 'in_progress' || props.entry.status === 'pending' || props.entry.status === 'loading')
const structured = computed(() => !!props.entry.displayType)
const showDetails = computed(() => !!(input.value || output.value || structured.value))
const parsedArgs = computed(() => {
  if (!input.value) return {}
  try {
    const value = JSON.parse(input.value) as unknown
    return value && typeof value === 'object' && !Array.isArray(value) ? value as Record<string, unknown> : {}
  } catch {
    return {}
  }
})
const status = computed(() => {
  if (running.value) return t('generalSessionQA.running')
  if (failed.value) return t('generalSessionQA.failed')
  if (props.entry.status === 'completed') return t('generalSessionQA.completed')
  return ''
})
</script>

<template>
  <div class="tool" :data-failed="failed || undefined">
    <div v-if="!headless" class="tool__head">
      <span class="tool__name">{{ name }}</span>
      <span v-if="summary" class="tool__summary">{{ summary }}</span>
      <span v-if="status" class="sr-only">{{ status }}</span>
    </div>
    <div v-if="showDetails" class="tool__card">
      <ToolPane v-if="input" :label="t('generalSessionQA.toolInput')" :text="input" compact />
      <ToolPane v-if="structured" :label="t('generalSessionQA.toolOutput')" :text="output" :error="failed">
        <ToolOutput
          :display-type="entry.displayType"
          :data="entry.data"
          :output="output"
          :arguments="parsedArgs"
          :success="!failed"
        />
        <template #expanded>
          <ToolOutput
            :display-type="entry.displayType"
            :data="entry.data"
            :output="output"
            :arguments="parsedArgs"
            :success="!failed"
          />
        </template>
      </ToolPane>
      <ToolPane v-else-if="output" :label="t('generalSessionQA.toolOutput')" :text="output" :error="failed" />
    </div>
  </div>
</template>

<style scoped>
.tool { min-width: 0; font-size: 13px; line-height: 20px; color: var(--td-text-color-placeholder); }
.tool__head { display: flex; gap: 6px; align-items: baseline; min-width: 0; color: var(--td-text-color-primary); font-weight: 500; }
.tool__name { flex: none; }
.tool__summary { min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; color: var(--td-text-color-placeholder); font-weight: 400; }
.tool__card { margin-top: 4px; padding: 6px 8px; border: 1px solid var(--qa-surface-line, var(--td-component-stroke)); border-radius: 6px; background: var(--qa-surface, var(--td-bg-color-container)); }
.sr-only { position: absolute; width: 1px; height: 1px; padding: 0; margin: -1px; overflow: hidden; clip: rect(0, 0, 0, 0); white-space: nowrap; border: 0; }
</style>
