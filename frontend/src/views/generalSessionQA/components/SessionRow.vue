<script setup lang="ts">
import { nextTick, ref, useTemplateRef } from 'vue'
import { useI18n } from 'vue-i18n'
import { ClearIcon, DeleteIcon, Edit1Icon, EllipsisIcon, PinFilledIcon, PinIcon } from 'tdesign-icons-vue-next'
import type { SessionSummary } from '@/api/chat'
import { SESSION_TITLE_MAX_LENGTH } from '@/components/sessionTitleEdit'

const props = defineProps<{ session: SessionSummary; active: boolean; locked: boolean }>()
const emit = defineEmits<{
  pin: [pinned: boolean]
  rename: [title: string]
  clear: []
  remove: []
}>()

const { t } = useI18n()
const menuOpen = ref(false)
const confirming = ref<'clear' | 'delete' | ''>('')
const editing = ref(false)
const draft = ref('')
const titleInput = useTemplateRef<HTMLInputElement>('titleInput')

function titleOf(session: SessionSummary) {
  return session.title || t('menu.newSession')
}

function openRename() {
  menuOpen.value = false
  confirming.value = ''
  draft.value = props.session.title || ''
  editing.value = true
  void nextTick(() => {
    titleInput.value?.focus()
    titleInput.value?.select()
  })
}

function cancelRename() {
  editing.value = false
  draft.value = ''
}

function submitRename() {
  if (!editing.value) return
  editing.value = false
  emit('rename', draft.value)
}

function choose(action: 'pin' | 'rename' | 'clear' | 'delete') {
  if (action === 'pin') {
    menuOpen.value = false
    emit('pin', !props.session.is_pinned)
    return
  }
  if (action === 'rename') {
    openRename()
    return
  }
  confirming.value = action
}

function confirmDanger() {
  const action = confirming.value
  menuOpen.value = false
  confirming.value = ''
  if (action === 'clear') emit('clear')
  if (action === 'delete') emit('remove')
}

function onMenuChange(visible: boolean) {
  if (!visible) confirming.value = ''
}
</script>

<template>
  <div class="row" :data-active="active || undefined" :data-open="menuOpen || undefined">
    <form v-if="editing" class="row__edit" @submit.prevent="submitRename">
      <input ref="titleInput" v-model="draft" :maxlength="SESSION_TITLE_MAX_LENGTH" :aria-label="t('chatHeader.renamePlaceholder')"
        @keydown.esc.prevent="cancelRename" @blur="submitRename" />
    </form>
    <router-link v-else :to="{ name: 'generalSessionQA', params: { sessionId: session.id } }" :title="titleOf(session)">
      <PinFilledIcon v-if="session.is_pinned" class="row__pin" />
      <span>{{ titleOf(session) }}</span>
    </router-link>
    <t-popup v-if="!editing" v-model:visible="menuOpen" trigger="click" placement="bottom-right" destroy-on-close @visible-change="onMenuChange">
      <button type="button" class="row__more" :aria-label="t('chatHeader.moreActions')" :aria-expanded="menuOpen" @click.stop>
        <EllipsisIcon />
      </button>
      <template #content>
        <div v-if="!confirming" class="row-menu" role="menu" @click.stop>
          <button type="button" role="menuitem" @click="choose('pin')">
            <PinFilledIcon v-if="session.is_pinned" /><PinIcon v-else />
            <span>{{ session.is_pinned ? t('menu.unpin') : t('menu.pin') }}</span>
          </button>
          <button type="button" role="menuitem" @click="choose('rename')">
            <Edit1Icon /><span>{{ t('menu.renameSession') }}</span>
          </button>
          <button type="button" role="menuitem" :disabled="locked" @click="choose('clear')">
            <ClearIcon /><span>{{ t('menu.clearMessages') }}</span>
          </button>
          <button type="button" role="menuitem" class="is-danger" :disabled="locked" @click="choose('delete')">
            <DeleteIcon /><span>{{ t('chatHeader.deleteSession') }}</span>
          </button>
        </div>
        <div v-else class="row-confirm" @click.stop>
          <p>{{ confirming === 'clear' ? t('chatHeader.clearConfirmBody') : t('chatHeader.deleteConfirmBody') }}</p>
          <div>
            <button type="button" @click="confirming = ''">{{ t('common.cancel') }}</button>
            <button type="button" class="is-danger" @click="confirmDanger">
              {{ confirming === 'clear' ? t('common.clear') : t('common.delete') }}
            </button>
          </div>
        </div>
      </template>
    </t-popup>
  </div>
</template>

<style scoped>
.row { position: relative; display: flex; align-items: center; min-width: 0; border-radius: 6px; }
.row[data-active] { background: var(--qa-surface, var(--td-bg-color-container-hover)); }
.row:hover, .row[data-open], .row:focus-within { background: var(--td-bg-color-container-hover); }
.row a, .row__edit { display: flex; align-items: center; gap: 4px; flex: 1; min-width: 0; padding: 6px 28px 6px 8px; color: var(--td-text-color-secondary); font-size: 13px; line-height: 20px; text-decoration: none; }
.row[data-active] a { color: var(--td-text-color-primary); }
.row a span { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.row__pin { flex: none; width: 12px; height: 12px; color: var(--td-brand-color); }
.row__edit input { width: 100%; min-width: 0; border: 0; border-radius: 4px; background: var(--td-bg-color-container); color: var(--td-text-color-primary); font: inherit; font-size: 13px; line-height: 20px; }
.row__edit input:focus { outline: 2px solid var(--td-brand-color); outline-offset: 1px; }
.row__more { position: absolute; top: 4px; inset-inline-end: 4px; display: inline-flex; align-items: center; justify-content: center; width: 22px; height: 22px; padding: 0; border: 0; border-radius: 4px; background: transparent; color: var(--td-text-color-placeholder); cursor: pointer; opacity: 0; }
.row:hover .row__more, .row[data-open] .row__more, .row:focus-within .row__more { opacity: 1; }
.row__more:hover, .row[data-open] .row__more { background: var(--td-bg-color-container); color: var(--td-text-color-secondary); }
.row__more :deep(svg) { width: 14px; height: 14px; }
.row-menu, .row-confirm { display: grid; min-width: 148px; padding: 4px; }
.row-menu button, .row-confirm button { display: flex; align-items: center; gap: 6px; width: 100%; padding: 6px 8px; border: 0; border-radius: 4px; background: transparent; color: var(--td-text-color-primary); font: inherit; font-size: 13px; line-height: 20px; text-align: start; cursor: pointer; }
.row-menu button:hover, .row-confirm button:hover { background: var(--td-bg-color-container-hover); }
.row-menu button:disabled { cursor: not-allowed; opacity: .45; }
.row-menu button.is-danger, .row-confirm button.is-danger { color: var(--td-error-color); }
.row-menu :deep(svg) { width: 14px; height: 14px; flex: none; }
.row-confirm { gap: 8px; max-width: 220px; padding: 8px; }
.row-confirm p { margin: 0; color: var(--td-text-color-secondary); font-size: 12px; line-height: 18px; }
.row-confirm div { display: flex; justify-content: flex-end; gap: 6px; }
.row-confirm button { width: auto; }
.row button:focus-visible, .row a:focus-visible, .row input:focus-visible { outline: 2px solid var(--td-brand-color); outline-offset: 2px; }
</style>
