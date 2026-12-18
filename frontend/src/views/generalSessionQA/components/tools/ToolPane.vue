<script setup lang="ts">
import { useTemplateRef } from 'vue'
import { useI18n } from 'vue-i18n'
import { FileCopyIcon, FullscreenIcon } from 'tdesign-icons-vue-next'
import { copyToClipboard } from '@/utils/clipboard'

const props = defineProps<{ label: string; text?: string; error?: boolean; compact?: boolean }>()
const { t } = useI18n()
const dialog = useTemplateRef<HTMLDialogElement>('dialog')

function copyText() {
  void copyToClipboard(props.text || '')
}

function expand() {
  dialog.value?.showModal()
}
</script>

<template>
  <div class="pane" :style="compact ? { '--pane-max': '128px' } : undefined">
    <span class="pane__label">{{ label }}</span>
    <div class="pane__body">
      <slot>
        <pre :class="{ 'is-error': error }">{{ text }}</pre>
      </slot>
    </div>
    <div class="pane__actions">
      <button type="button" :aria-label="`${t('common.copy')} ${label}`" @click="copyText">
        <FileCopyIcon />
      </button>
      <button type="button" :aria-label="`${t('common.expand')} ${label}`" @click="expand">
        <FullscreenIcon />
      </button>
    </div>
    <dialog ref="dialog" class="pane__dialog" @click.self="dialog?.close()">
      <header>
        <span>{{ label }}</span>
        <button type="button" :aria-label="`${t('common.copy')} ${label}`" @click="copyText">
          <FileCopyIcon />
        </button>
        <button type="button" :aria-label="t('common.close')" @click="dialog?.close()">{{ t('common.close') }}</button>
      </header>
      <div class="pane__expanded">
        <slot name="expanded">
          <pre :class="{ 'is-error': error }">{{ text }}</pre>
        </slot>
      </div>
    </dialog>
  </div>
</template>

<style scoped>
.pane { position: relative; display: flex; align-items: flex-start; margin-top: 6px; padding-top: 6px; border-top: 1px solid var(--td-component-stroke); }
.pane:first-child { margin-top: 0; padding-top: 0; border-top: 0; }
.pane__label { width: 32px; flex: none; color: var(--td-text-color-placeholder); font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace; font-size: 11px; line-height: 16px; }
.pane__body { min-width: 0; flex: 1; max-height: var(--pane-max, 256px); padding-inline-end: 48px; overflow: auto; }
.pane__body pre, .pane__expanded pre { margin: 0; color: var(--td-text-color-secondary); font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace; font-size: 11px; line-height: 16px; white-space: pre-wrap; overflow-wrap: anywhere; }
.pane__expanded pre { font-size: 12px; line-height: 20px; }
.pane__body pre.is-error, .pane__expanded pre.is-error { color: var(--td-error-color); }
.pane__actions { position: absolute; top: 0; inset-inline-end: 0; display: flex; gap: 2px; opacity: 0; }
.pane:first-child .pane__actions { top: 0; }
.pane:hover .pane__actions, .pane__actions:focus-within { opacity: 1; }
.pane__actions button, .pane__dialog header button { display: inline-flex; align-items: center; justify-content: center; width: 20px; height: 20px; padding: 0; border: 0; border-radius: 4px; background: transparent; color: var(--td-text-color-placeholder); cursor: pointer; }
.pane__dialog header button:last-child { width: auto; padding: 0 6px; font: inherit; font-size: 12px; line-height: 16px; }
.pane__actions button:hover, .pane__dialog header button:hover { background: var(--td-bg-color-container-hover); color: var(--td-text-color-secondary); }
.pane__actions :deep(svg), .pane__dialog header :deep(svg) { width: 14px; height: 14px; }
.pane button:focus-visible { outline: 2px solid var(--td-brand-color); outline-offset: 2px; opacity: 1; }
.pane__dialog { width: min(896px, 90vw); max-height: 80vh; padding: 24px; border: 1px solid var(--td-component-stroke); border-radius: 12px; background: var(--td-bg-color-container); color: var(--td-text-color-primary); }
.pane__dialog::backdrop { background: var(--td-mask-active); }
.pane__dialog header { display: flex; align-items: center; gap: 8px; margin-bottom: 8px; font-size: 14px; font-weight: 600; }
.pane__dialog header span { margin-inline-end: auto; }
.pane__expanded { min-height: 0; max-height: calc(80vh - 96px); overflow: auto; }
</style>
