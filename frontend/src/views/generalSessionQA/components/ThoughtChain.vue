<script setup lang="ts">
import { ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import type { TimelineItem } from '@/api/timeline/types'
import { createChatMarkdownRenderer, renderChatMarkdown } from '@/utils/chatMarkdownRenderer'
import { safeMarkdownToHTML, sanitizeMarkdownHTML } from '@/utils/security'
import { chainCollapsible, chainStatus, toolDetail, type ChainStatus, type TimelineNode } from '../thoughtChain'
import ReasoningMessage from './ReasoningMessage.vue'
import TodoList from './TodoList.vue'
import ToolCallMessage from './ToolCallMessage.vue'

const props = defineProps<{ nodes: TimelineNode[]; streamingId?: string }>()
const { t } = useI18n()
const openIds = ref<string[]>([])
const renderer = createChatMarkdownRenderer()

watch(() => props.streamingId, (id) => {
  if (!id || openIds.value.includes(id)) return
  const node = props.nodes.find(item => item.entry.id === id)
  if (!node || node.entry.kind === 'tool_call') return
  openIds.value = [...openIds.value, id]
}, { immediate: true })

function streaming(entry: TimelineItem) {
  return entry.id === props.streamingId
}

function statusOf(entry: TimelineItem): ChainStatus | undefined {
  return chainStatus(entry, streaming(entry))
}

function collapsible(entry: TimelineItem) {
  return chainCollapsible(entry, streaming(entry))
}

function isOpen(entry: TimelineItem) {
  return openIds.value.includes(entry.id)
}

function toggle(entry: TimelineItem) {
  openIds.value = isOpen(entry)
    ? openIds.value.filter(id => id !== entry.id)
    : [...openIds.value, entry.id]
}

function title(entry: TimelineItem) {
  if (entry.kind === 'reasoning') return streaming(entry) ? t('generalSessionQA.thinking') : t('generalSessionQA.reasoning')
  if (entry.kind === 'tool_call') return entry.title || entry.toolCallId || t('generalSessionQA.running')
  if (entry.kind === 'todo') return t('generalSessionQA.todos')
  if (entry.kind === 'compaction') return t('generalSessionQA.compaction')
  if (entry.kind === 'notification') return t('generalSessionQA.notification')
  return entry.kind
}

function description(entry: TimelineItem) {
  if (entry.kind === 'tool_call') return toolDetail(entry).split('\n')[0] || ''
  if (entry.kind === 'todo') {
    const rows = entry.entries ?? []
    const done = rows.filter(row => row.status === 'completed').length
    return `${done}/${rows.length}`
  }
  if (entry.kind === 'notification' || entry.kind === 'compaction') {
    return (collapsible(entry) ? entry.text.split('\n')[0] : entry.text) || (entry.kind === 'compaction' ? t('generalSessionQA.completed') : '')
  }
  return ''
}

function statusLabel(status?: ChainStatus) {
  if (status === 'loading') return t('generalSessionQA.running')
  if (status === 'success') return t('generalSessionQA.completed')
  if (status === 'error') return t('generalSessionQA.failed')
  if (status === 'abort') return t('generalSessionQA.stopped')
  return ''
}

function htmlFor(entry: TimelineItem) {
  return renderChatMarkdown(entry.text, {
    renderer,
    escapeMarkdown: safeMarkdownToHTML,
    sanitizeHtml: sanitizeMarkdownHTML,
    streaming: streaming(entry),
  })
}
</script>

<template>
  <ol class="chain" :aria-label="t('generalSessionQA.thoughtChain')">
    <li v-for="(node, index) in nodes" :key="node.entry.id" class="node" :data-status="statusOf(node.entry)">
      <div class="node__icon" aria-hidden="true">
        <span class="node__badge">
          <span v-if="statusOf(node.entry) === 'loading'" class="node__spin" />
          <svg v-else-if="statusOf(node.entry) === 'success'" viewBox="0 0 16 16"><path d="M3.5 8.5l3 3 6-6.5" /></svg>
          <svg v-else-if="statusOf(node.entry) === 'error'" viewBox="0 0 16 16"><path d="M8 4.2v4.2M8 11.2v.4" /></svg>
          <svg v-else-if="statusOf(node.entry) === 'abort'" viewBox="0 0 16 16"><path d="M4.5 8h7" /></svg>
          <template v-else>{{ index + 1 }}</template>
        </span>
      </div>
      <div class="node__main">
        <button v-if="collapsible(node.entry)" type="button" class="node__header" :aria-expanded="isOpen(node.entry)" @click="toggle(node.entry)">
          <span class="node__title">{{ title(node.entry) }}</span>
          <svg class="node__caret" :data-open="isOpen(node.entry)" viewBox="0 0 16 16" aria-hidden="true"><path d="M4 6l4 4 4-4" /></svg>
        </button>
        <div v-else class="node__header">
          <span class="node__title">{{ title(node.entry) }}</span>
        </div>
        <p v-if="description(node.entry)" class="node__desc">{{ description(node.entry) }}</p>
        <span v-if="statusLabel(statusOf(node.entry))" class="sr-only">{{ statusLabel(statusOf(node.entry)) }}</span>
        <div v-if="collapsible(node.entry) && isOpen(node.entry)" class="node__content">
          <ReasoningMessage v-if="node.entry.kind === 'reasoning'" :html="htmlFor(node.entry)" />
          <ToolCallMessage v-else-if="node.entry.kind === 'tool_call'" :entry="node.entry" headless />
          <TodoList v-else-if="node.entry.kind === 'todo'" :entries="node.entry.entries ?? []" plain />
          <p v-else class="node__text">{{ node.entry.text }}</p>
        </div>
      </div>
    </li>
  </ol>
</template>

<style scoped>
.chain { max-width: 768px; margin: 0 auto; padding: 4px 24px 8px; list-style: none; }
.node { display: flex; align-items: stretch; gap: 12px; }
.node__icon { position: relative; width: 22px; flex: none; }
.node__icon::after { content: ""; position: absolute; top: 22px; bottom: 0; left: 50%; width: 1px; transform: translateX(-50%); background: var(--td-component-stroke); }
.node:last-child .node__icon::after { display: none; }
.node__badge { position: relative; z-index: 1; display: inline-flex; align-items: center; justify-content: center; width: 22px; height: 22px; border-radius: 50%; background: var(--td-bg-color-secondarycontainer, var(--td-bg-color-container-hover)); color: var(--td-text-color-secondary); font-size: 12px; line-height: 1; }
.node[data-status="loading"] .node__badge { color: var(--td-brand-color); }
.node[data-status="success"] .node__badge { color: var(--td-success-color); }
.node[data-status="error"] .node__badge { color: var(--td-error-color); }
.node__badge svg { width: 14px; height: 14px; fill: none; stroke: currentColor; stroke-width: 1.6; stroke-linecap: round; stroke-linejoin: round; }
.node__spin { width: 12px; height: 12px; box-sizing: border-box; border: 1.5px solid var(--td-brand-color); border-right-color: transparent; border-radius: 50%; animation: spin .8s linear infinite; }
.node__main { min-width: 0; flex: 1; padding-bottom: 16px; }
.node:last-child .node__main { padding-bottom: 0; }
.node__header { display: inline-flex; align-items: center; gap: 4px; max-width: 100%; padding: 0; border: 0; background: transparent; color: var(--td-text-color-primary); font: inherit; text-align: start; }
button.node__header { cursor: pointer; }
.node__title { font-size: 13px; line-height: 22px; font-weight: 500; }
.node[data-status="loading"] .node__title { animation: blink 1.2s ease-in-out infinite; }
.node__caret { width: 12px; height: 12px; flex: none; fill: none; stroke: var(--td-text-color-placeholder); stroke-width: 1.6; stroke-linecap: round; stroke-linejoin: round; transform: rotate(-90deg); transition: transform .2s; }
.node__caret[data-open="true"] { transform: rotate(0deg); }
.node__desc, .node__text { margin: 2px 0 0; overflow: hidden; color: var(--td-text-color-secondary); font-size: 13px; line-height: 20px; text-overflow: ellipsis; white-space: nowrap; }
.node__text { white-space: pre-wrap; }
.node__content { margin-top: 8px; }
.node__header:focus-visible { outline: 2px solid var(--td-brand-color); outline-offset: 2px; }
.sr-only { position: absolute; width: 1px; height: 1px; padding: 0; margin: -1px; overflow: hidden; clip: rect(0, 0, 0, 0); white-space: nowrap; border: 0; }
@media (prefers-reduced-motion: reduce) {
  .node__spin, .node[data-status="loading"] .node__title { animation: none; }
  .node__caret { transition: none; }
}
@keyframes spin { to { transform: rotate(360deg); } }
@keyframes blink { 50% { opacity: .45; } }
</style>
