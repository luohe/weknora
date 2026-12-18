<script setup lang="ts">
import { ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { copyToClipboard } from '@/utils/clipboard'

const props = defineProps<{ html: string; text: string }>()
const { t } = useI18n()
const copied = ref(false)

async function copy() {
  if (!await copyToClipboard(props.text)) return
  copied.value = true
  window.setTimeout(() => { copied.value = false }, 1200)
}
</script>

<template>
  <div class="assistant-message">
    <button type="button" class="assistant-message__copy" :aria-label="t('generalSessionQA.copied')" @click="copy">
      {{ copied ? t('generalSessionQA.copied') : t('common.copy') }}
    </button>
    <div class="assistant-message__body" v-html="html" />
  </div>
</template>

<style scoped lang="less">
@import '../../../components/css/chat-markdown.less';

.assistant-message { position: relative; padding-inline-end: 52px; }
.assistant-message__copy { position: absolute; top: 0; inset-inline-end: 0; border: 0; border-radius: 6px; background: var(--td-bg-color-container); color: var(--td-text-color-secondary); font: inherit; font-size: 12px; line-height: 20px; cursor: pointer; opacity: 0; }
.assistant-message:hover .assistant-message__copy, .assistant-message__copy:focus-visible { opacity: 1; }
.assistant-message__copy:focus-visible { outline: 2px solid var(--td-brand-color); outline-offset: 2px; }
.assistant-message__body {
  .chat-markdown-typography();
  font-size: 14px;
  line-height: 20px;
  color: var(--td-text-color-primary);

  :deep(p) {
    line-height: 20px;
  }

  :deep(pre:not(.chat-code-block__pre):not(.chat-mermaid-block__canvas)),
  :deep(.chat-code-block__pre) {
    background: var(--qa-surface, var(--td-bg-color-container));
    border-color: var(--qa-surface-line, var(--td-component-stroke));
  }

  :deep(.chat-code-block__header) {
    background: var(--qa-surface-strong, var(--td-bg-color-container));
    border-bottom-color: var(--qa-surface-line, var(--td-component-stroke));
  }
}
</style>
