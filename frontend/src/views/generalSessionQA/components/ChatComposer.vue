<script setup lang="ts">
import { nextTick, ref, useTemplateRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import type { CustomAgent } from '@/api/agent'
import type { PermissionNotice } from '@/api/timeline/types'
import AttachmentUpload, { type AttachmentFile } from '@/components/AttachmentUpload.vue'
import PermissionBanner from './PermissionBanner.vue'

const question = defineModel<string>({ required: true })

const props = defineProps<{
  sessionId: string
  selected?: { agent: CustomAgent; sourceTenantId?: string }
  composerLocked: boolean
  running: boolean
  stopping: boolean
  readyToSend: boolean
  error: string
  notice: string
  permissions: PermissionNotice[]
}>()

const emit = defineEmits<{
  submit: []
  stop: []
  'update:files': [files: AttachmentFile[]]
}>()

const { t } = useI18n()
const upload = useTemplateRef<InstanceType<typeof AttachmentUpload>>('upload')
const field = useTemplateRef<HTMLTextAreaElement>('field')
const dragging = ref(false)

watch(question, async () => {
  await nextTick()
  const element = field.value
  if (!element) return
  element.style.height = 'auto'
  element.style.height = `${Math.min(element.scrollHeight, 160)}px`
})

function onKeydown(event: KeyboardEvent) {
  if (event.key !== 'Enter' || event.shiftKey || event.isComposing) return
  event.preventDefault()
  if (props.readyToSend) emit('submit')
}

function onPaste(event: ClipboardEvent) {
  if (props.composerLocked) return
  const files = Array.from(event.clipboardData?.files ?? []).filter(file => file.type.startsWith('image/'))
  if (!files.length) return
  event.preventDefault()
  void upload.value?.addFiles(files)
}

function onDrop(event: DragEvent) {
  dragging.value = false
  if (props.composerLocked) return
  const files = Array.from(event.dataTransfer?.files ?? [])
  if (files.length) void upload.value?.addFiles(files)
}

defineExpose({
  clear: () => upload.value?.clear(),
})
</script>

<template>
  <form class="composer-wrap" @submit.prevent="emit('submit')" @dragover.prevent="dragging = !composerLocked" @dragleave.prevent="dragging = false" @drop.prevent="onDrop">
    <p v-if="error" role="alert">{{ error }}</p>
    <p v-if="notice" role="status">{{ notice }}</p>
    <PermissionBanner v-if="permissions.length" :permissions="permissions" />
    <div class="composer" :class="{ 'is-locked': composerLocked, 'is-dragging': dragging }">
      <AttachmentUpload :key="sessionId" ref="upload" compact :session-id="sessionId" :agent-id="selected?.agent.id"
        :agent-source-tenant-id="selected?.sourceTenantId" :disabled="composerLocked || !selected" :lock-removal="running"
        @update:files="emit('update:files', $event)" />
      <textarea ref="field" v-model="question" :aria-label="t('generalSessionQA.prompt')" :placeholder="t('generalSessionQA.prompt')"
        :disabled="composerLocked" rows="1" @keydown="onKeydown" @paste="onPaste" />
      <div class="composer__bar">
        <button type="button" class="composer__icon" :aria-label="t('generalSessionQA.attach')"
          :disabled="composerLocked || !selected" @click="upload?.triggerFileSelect()">+</button>
        <span class="composer__spacer" />
        <button v-if="running" type="button" class="composer__send" :aria-label="stopping ? t('generalSessionQA.stopping') : t('generalSessionQA.stop')"
          :disabled="stopping" @click="emit('stop')">■</button>
        <button v-else type="submit" class="composer__send" :aria-label="t('input.send')" :disabled="!readyToSend">↑</button>
      </div>
    </div>
  </form>
</template>

<style scoped>
.composer-wrap { position: relative; max-width: 768px; width: 100%; margin: 0 auto; padding: 0 12px 12px; }
.composer-wrap p { margin: 0 0 8px; font-size: 13px; line-height: 20px; }
.composer-wrap p[role="alert"] { color: var(--td-error-color); }
.composer { overflow: hidden; border: 1px solid var(--td-component-stroke); border-radius: 8px; background: var(--td-bg-color-container); box-shadow: var(--td-shadow-1); }
.composer:focus-within, .composer.is-dragging { border-color: var(--td-brand-color); }
.composer textarea { display: block; width: 100%; min-height: 20px; max-height: 160px; box-sizing: border-box; padding: 6px 8px 2px; border: 0; resize: none; background: transparent; color: inherit; font: inherit; font-size: 13px; line-height: 20px; }
.composer textarea:focus { outline: none; }
.composer textarea:disabled { color: var(--td-text-color-placeholder); }
.composer__bar { display: flex; align-items: center; gap: 4px; min-height: 28px; padding: 2px 6px; border-top: 1px solid var(--td-component-stroke); }
.composer__icon { width: 24px; height: 24px; border: 0; border-radius: 6px; background: transparent; color: var(--td-text-color-secondary); font: inherit; font-size: 16px; line-height: 1; cursor: pointer; }
.composer__icon:hover { background: var(--td-bg-color-container-hover); }
.composer__spacer { flex: 1; }
.composer__send { width: 20px; height: 20px; border: 0; border-radius: 4px; background: var(--td-brand-color); color: var(--td-text-color-anti); font-size: 12px; line-height: 1; cursor: pointer; }
.composer__send:disabled, .composer__icon:disabled { cursor: not-allowed; opacity: .45; }
.composer button:focus-visible { outline: 2px solid var(--td-brand-color); outline-offset: 2px; }
</style>
