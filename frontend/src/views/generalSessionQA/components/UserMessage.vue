<script setup lang="ts">
defineProps<{ text: string; files: string[] }>()
</script>

<template>
  <div class="user-message">
    <div v-if="files.length" class="user-message__files">
      <span v-for="(file, index) in files" :key="index" class="user-message__file" :title="file">{{ file }}</span>
    </div>
    <p v-if="text">{{ text }}</p>
  </div>
</template>

<style scoped>
.user-message { border: 1px solid var(--qa-surface-line, var(--td-component-stroke)); border-radius: 8px; background: var(--qa-surface, var(--td-bg-color-container)); padding: 6px 8px; color: var(--td-text-color-primary); font-size: 13px; line-height: 20px; font-weight: 400; }
.user-message p { margin: 0; white-space: pre-wrap; }
.user-message__files { display: flex; flex-wrap: wrap; gap: 6px; }
.user-message__files + p { margin-top: 6px; padding-top: 6px; border-top: 1px solid var(--qa-surface-line, var(--td-component-stroke)); }
.user-message__file { display: inline-flex; align-items: center; max-width: 176px; height: 24px; padding: 0 6px; border: 1px solid var(--qa-surface-line, var(--td-component-stroke)); border-radius: 6px; background: var(--td-bg-color-container); color: var(--td-text-color-secondary); font-size: 11px; line-height: 16px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
</style>
