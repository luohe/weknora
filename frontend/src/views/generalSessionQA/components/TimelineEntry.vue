<script setup lang="ts">
import { computed } from 'vue'
import type { TimelineItem } from '@/api/timeline/types'
import { createChatMarkdownRenderer, renderChatMarkdown } from '@/utils/chatMarkdownRenderer'
import { safeMarkdownToHTML, sanitizeMarkdownHTML } from '@/utils/security'
import AssistantMessage from './AssistantMessage.vue'
import RawMessage from './RawMessage.vue'
import UserMessage from './UserMessage.vue'

const props = defineProps<{ entry: TimelineItem; streaming: boolean; rail: 'none' | 'continue' | 'end' }>()
const renderer = createChatMarkdownRenderer()
const html = computed(() => renderChatMarkdown(props.entry.text, {
  renderer,
  escapeMarkdown: safeMarkdownToHTML,
  sanitizeHtml: sanitizeMarkdownHTML,
  streaming: props.streaming,
}))
const dot = computed(() => {
  if (props.streaming || props.entry.status === 'in_progress' || props.entry.status === 'pending' || props.entry.status === 'loading') return 'running'
  if (props.entry.status === 'failed') return 'error'
  if (props.entry.kind === 'assistant_message' || props.entry.kind === 'reasoning' || props.entry.kind === 'raw') return 'text'
  return 'done'
})
</script>

<template>
  <div class="entry" :data-kind="entry.kind" :data-rail="rail">
    <div v-if="rail !== 'none'" class="rail" :data-dot="dot" aria-hidden="true"><span class="dot" /></div>
    <div class="body">
      <UserMessage v-if="entry.kind === 'user_message'" :text="entry.text" :files="entry.files ?? []" />
      <RawMessage v-else-if="entry.kind === 'raw'" :raw="entry.raw ?? entry" />
      <AssistantMessage v-else :html="html" :text="entry.text" />
    </div>
  </div>
</template>

<style scoped>
.entry { display: flex; gap: 10px; max-width: 768px; margin: 0 auto; padding: 8px 24px 16px; }
.entry[data-rail="none"] { display: block; padding-top: 8px; padding-bottom: 8px; }
.entry[data-rail="end"] { padding-bottom: 8px; }
.rail { position: relative; width: 12px; flex: none; display: flex; justify-content: center; padding-top: 2px; }
.rail::before { content: ""; position: absolute; top: 11px; bottom: -17px; left: 50%; width: 1px; transform: translateX(-50%); background: var(--td-component-stroke); }
.entry[data-rail="end"] .rail::before { display: none; }
.dot { width: 8px; height: 8px; margin-top: 7px; border-radius: 50%; position: relative; z-index: 1; box-sizing: border-box; box-shadow: 0 0 0 3px var(--td-bg-color-container); }
.rail[data-dot="text"] .dot { background: var(--td-bg-color-container); border: 1.5px solid var(--td-text-color-primary); }
.rail[data-dot="running"] .dot { background: var(--td-text-color-placeholder); border-color: var(--td-text-color-placeholder); border-style: solid; border-width: 1px; }
.rail[data-dot="done"] .dot { background: var(--td-success-color); border: 1px solid var(--td-success-color); }
.rail[data-dot="error"] .dot { background: var(--td-error-color); border: 1px solid var(--td-error-color); }
.body { min-width: 0; flex: 1; padding-top: 2px; }
</style>
