<script setup lang="ts">
defineProps<{ html: string }>()
</script>

<template>
  <div class="reasoning" v-html="html" />
</template>

<style scoped lang="less">
@import '../../../components/css/chat-markdown.less';

.reasoning {
  .chat-markdown-typography();
  color: var(--td-text-color-secondary);
  font-size: 13px;
  line-height: 20px;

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
