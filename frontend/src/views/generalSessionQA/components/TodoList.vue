<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'

const props = defineProps<{ entries: { text: string; status?: string }[]; plain?: boolean }>()
const { t } = useI18n()
const done = computed(() => props.entries.filter(row => row.status === 'completed').length)
const running = computed(() => props.entries.some(row => row.status === 'in_progress' || row.status === 'pending'))

function mark(status?: string) {
  if (status === 'completed') return 'done'
  if (status === 'failed') return 'failed'
  if (status === 'in_progress' || status === 'pending') return 'running'
  return 'pending'
}

function statusText(status?: string) {
  const current = mark(status)
  if (current === 'done') return t('generalSessionQA.completed')
  if (current === 'failed') return t('generalSessionQA.failed')
  if (current === 'running') return t('generalSessionQA.running')
  return ''
}
</script>

<template>
  <section class="todo" :class="{ 'is-plain': plain }" :aria-label="t('generalSessionQA.todos')">
    <header v-if="!plain">
      <span class="todo__title" :data-done="!running && done === entries.length">{{ t('generalSessionQA.todos') }}</span>
      <small>{{ done }}/{{ entries.length }}</small>
    </header>
    <ol>
      <li v-for="(row, index) in entries" :key="index" :data-status="mark(row.status)">
        <span class="sr-only">{{ statusText(row.status) }}</span>
        <span class="todo__mark" aria-hidden="true" />
        <span class="todo__text">{{ row.text }}</span>
      </li>
    </ol>
  </section>
</template>

<style scoped>
.todo { border: 1px solid var(--qa-surface-line, var(--td-component-stroke)); border-radius: 8px; background: var(--qa-surface, var(--td-bg-color-container)); padding: 10px 12px; }
.todo.is-plain { border: 0; background: transparent; padding: 0; }
.todo.is-plain ol { margin-top: 0; }
.todo header { display: flex; justify-content: space-between; align-items: center; gap: 8px; }
.todo__title { font-size: 13px; line-height: 20px; font-weight: 500; }
.todo__title[data-done="true"] { color: var(--td-success-color); }
.todo header small { color: var(--td-text-color-placeholder); font-size: 12px; line-height: 16px; }
.todo ol { margin: 8px 0 0; padding: 0; list-style: none; display: grid; gap: 6px; }
.todo li { display: flex; gap: 8px; align-items: flex-start; font-size: 13px; line-height: 20px; }
.todo__mark { width: 16px; height: 16px; margin-top: 2px; border-radius: 50%; border: 1px solid var(--td-text-color-placeholder); box-sizing: border-box; flex: none; }
.todo li[data-status="done"] .todo__mark { background: var(--td-success-color); border-color: var(--td-success-color); }
.todo li[data-status="failed"] .todo__mark { background: var(--td-error-color); border-color: var(--td-error-color); }
.todo li[data-status="running"] .todo__mark { border-right-color: transparent; animation: spin .8s linear infinite; }
.todo li[data-status="done"] .todo__text { color: var(--td-text-color-placeholder); text-decoration: line-through; }
.sr-only { position: absolute; width: 1px; height: 1px; padding: 0; margin: -1px; overflow: hidden; clip: rect(0, 0, 0, 0); white-space: nowrap; border: 0; }
@media (prefers-reduced-motion: reduce) {
  .todo li[data-status="running"] .todo__mark { animation: none; background: var(--td-text-color-placeholder); }
}
@keyframes spin { to { transform: rotate(360deg); } }
</style>
