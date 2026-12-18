<script setup lang="ts">
import { computed, onBeforeUnmount, ref, useTemplateRef, watch } from 'vue'
import { AddIcon, ChevronDownIcon } from 'tdesign-icons-vue-next'
import { useI18n } from 'vue-i18n'
import type { CustomAgent } from '@/api/agent'
import type { SessionSummary } from '@/api/chat'
import type { ModelConfig } from '@/api/model'
import AgentSelector from '@/components/AgentSelector.vue'
import PanelResizeHandle from '@/components/PanelResizeHandle.vue'
import SessionRow from './SessionRow.vue'

const collapsedWidth = 48
const minWidth = 140
const maxWidth = 420
const collapseThreshold = 140
const defaultWidth = 240

const props = defineProps<{
  sessions: SessionSummary[]
  more: boolean
  loading: boolean
  creating: boolean
  selected?: { agent: CustomAgent; sourceTenantId?: string }
  switchingLocked: boolean
  sessionId: string
  agents: CustomAgent[]
  allModels: ModelConfig[]
}>()

const emit = defineEmits<{
  create: []
  loadMore: []
  select: [agent: CustomAgent, sourceTenantId?: string]
  notReady: [labels: string[]]
  pin: [session: SessionSummary, pinned: boolean]
  rename: [session: SessionSummary, title: string]
  clear: [id: string]
  remove: [id: string]
}>()

const collapsedKey = 'weknora.generalSessionQA.sidebarCollapsed'
const widthKey = 'weknora.generalSessionQA.sidebarWidth'
const { t } = useI18n()
const anchor = useTemplateRef<HTMLButtonElement>('anchor')
const selectorOpen = ref(false)
const collapsed = ref(sessionStorage.getItem(collapsedKey) === '1')
const resizing = ref(false)
const width = ref(storedWidth())
const displayWidth = computed(() => collapsed.value ? collapsedWidth : width.value)
let resizeStart = 0
let collapseFrame = 0

function storedWidth() {
  const stored = Number(sessionStorage.getItem(widthKey))
  if (!Number.isFinite(stored) || stored <= 0) return defaultWidth
  return Math.min(maxWidth, Math.max(minWidth, Math.round(stored)))
}

watch(collapsed, (value) => {
  sessionStorage.setItem(collapsedKey, value ? '1' : '0')
  if (value) selectorOpen.value = false
})

function startResize() {
  resizeStart = displayWidth.value
  resizing.value = true
}

function animateCollapse() {
  if (collapsed.value || collapseFrame) return
  resizing.value = false
  if (window.matchMedia('(prefers-reduced-motion: reduce)').matches) {
    collapsed.value = true
    return
  }
  collapseFrame = requestAnimationFrame(() => {
    collapseFrame = 0
    collapsed.value = true
  })
}

function resize(delta: number, keyboard: boolean) {
  if (keyboard && collapsed.value && delta > 0) {
    collapsed.value = false
    return
  }
  if (keyboard && !collapsed.value && width.value <= minWidth && delta < 0) {
    animateCollapse()
    return
  }
  const next = resizeStart + delta
  if (!keyboard && next < collapseThreshold) {
    animateCollapse()
    return
  }
  if (collapseFrame) cancelAnimationFrame(collapseFrame)
  collapseFrame = 0
  resizing.value = true
  collapsed.value = false
  width.value = Math.min(maxWidth, Math.max(minWidth, Math.round(next)))
  sessionStorage.setItem(widthKey, String(width.value))
}

onBeforeUnmount(() => {
  if (collapseFrame) cancelAnimationFrame(collapseFrame)
})

function choose(agent: CustomAgent, sourceTenantId?: string) {
  selectorOpen.value = false
  emit('select', agent, sourceTenantId)
}
</script>

<template>
  <aside class="sessions" :class="{ 'is-collapsed': collapsed, 'is-resizing': resizing }" :style="{ '--sessions-width': `${displayWidth}px` }">
    <PanelResizeHandle class="sessions__resize" edge="right" :label="t('knowledgeStages.resizeDrawer')"
      :value="displayWidth" :min="collapsedWidth" :max="maxWidth"
      @start="startResize" @resize="resize" @end="resizing = false" />
    <div v-if="!collapsed" class="sessions__head">
      <button ref="anchor" type="button" class="sessions__select" :class="{ 'is-open': selectorOpen, 'is-empty': !selected }"
        :disabled="switchingLocked" :aria-expanded="selectorOpen" aria-haspopup="listbox" @click="selectorOpen = !selectorOpen">
        <span class="sessions__select-text">{{ selected?.agent.name || t('generalSessionQA.selectAgent') }}</span>
        <ChevronDownIcon class="sessions__select-caret" size="14px" />
      </button>
      <button type="button" class="sessions__new" :disabled="creating || !selected || switchingLocked" @click="emit('create')">
        {{ t('menu.newChat') }}
      </button>
      <AgentSelector :visible="selectorOpen" :anchor-el="anchor ?? undefined" :agents="agents" :all-models="allModels"
        :current-agent-id="selected?.agent.id || ''" :current-source-tenant-id="selected?.sourceTenantId ?? null"
        @close="selectorOpen = false" @select="choose" @not-ready="(_agent, labels) => emit('notReady', labels)" />
    </div>
    <div v-else class="sessions__rail">
      <t-tooltip :content="t('menu.expandSidebar')" placement="right">
        <button type="button" class="sessions__rail-item" :aria-label="t('menu.expandSidebar')" @click="collapsed = false">
          <svg class="sessions__toggle-icon" viewBox="0 0 20 20" width="16" height="16" fill="none" aria-hidden="true">
            <rect x="1.5" y="1.5" width="17" height="17" rx="3" stroke="currentColor" stroke-width="1.5" />
            <line x1="7.5" y1="1.5" x2="7.5" y2="18.5" stroke="currentColor" stroke-width="1.5" />
            <line x1="5" y1="10" x2="3" y2="8" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" />
            <line x1="5" y1="10" x2="3" y2="12" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" />
          </svg>
        </button>
      </t-tooltip>
      <t-tooltip :content="t('menu.newChat')" placement="right">
        <button type="button" class="sessions__rail-item" :disabled="creating || !selected || switchingLocked"
          :aria-label="t('menu.newChat')" @click="emit('create')">
          <AddIcon />
        </button>
      </t-tooltip>
    </div>
    <nav v-if="!collapsed" :aria-label="t('generalSessionQA.title')">
      <SessionRow v-for="session in sessions" :key="session.id" :session="session"
        :active="session.id === sessionId" :locked="switchingLocked && session.id === sessionId"
        @pin="emit('pin', session, $event)" @rename="emit('rename', session, $event)"
        @clear="emit('clear', session.id)" @remove="emit('remove', session.id)" />
      <button v-if="more" type="button" class="sessions__more" :disabled="loading" @click="emit('loadMore')">
        {{ t('generalSessionQA.loadMore') }}
      </button>
    </nav>
  </aside>
</template>

<style scoped>
.sessions { position: relative; width: var(--sessions-width, 240px); min-width: var(--sessions-width, 240px); min-height: 0; height: 100%; overflow: hidden; display: flex; flex-direction: column; border-inline-end: 1px solid var(--td-component-stroke); transition: width 0.28s cubic-bezier(0.22, 1, 0.36, 1), min-width 0.28s cubic-bezier(0.22, 1, 0.36, 1); }
.sessions.is-resizing { transition: none; }
.sessions.is-collapsed { overflow: visible; padding: 8px 0; }
.sessions__head { display: flex; align-items: center; gap: 6px; height: 39px; padding: 0 8px 0 12px; }
.sessions__rail { display: flex; flex-direction: column; align-items: center; }
.sessions__rail-item, .sessions__new, .sessions__more { border: 0; background: transparent; color: var(--td-text-color-secondary); font: inherit; cursor: pointer; }
.sessions__rail-item { display: inline-flex; align-items: center; justify-content: center; width: 32px; height: 32px; margin: 0 auto 6px; padding: 0; border-radius: var(--app-radius-sm, 6px); transition: background-color var(--app-motion-base, 200ms) ease; }
.sessions__rail-item :deep(svg) { width: 16px; height: 16px; }
.sessions__rail-item:hover, .sessions__new:hover, .sessions__more:hover { background: var(--td-bg-color-container-hover); color: var(--td-text-color-primary); }
.sessions__new { flex: none; padding: 4px 8px; border-radius: 6px; font-size: 12px; line-height: 20px; }
.sessions__new:disabled, .sessions__rail-item:disabled, .sessions__more:disabled, .sessions__select:disabled { cursor: not-allowed; opacity: .5; }
.sessions__select { display: flex; align-items: center; gap: 4px; box-sizing: border-box; flex: 1; min-width: 0; height: 28px; padding: 0 8px; border: 1px solid var(--td-component-stroke); border-radius: 6px; background: var(--td-bg-color-container); color: var(--td-text-color-primary); font: inherit; font-size: 13px; line-height: 20px; font-weight: 600; cursor: pointer; text-align: start; }
.sessions__select:hover:not(:disabled) { background: var(--td-bg-color-container-hover); }
.sessions__select.is-open { border-color: var(--td-brand-color); }
.sessions__select.is-empty { color: var(--td-text-color-placeholder); }
.sessions__select-text { flex: 1; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.sessions__select-caret { flex: none; color: var(--td-text-color-placeholder); transition: transform .15s ease; }
.sessions__select.is-open .sessions__select-caret { transform: rotate(180deg); }
.sessions nav { flex: 1; min-height: 0; overflow: auto; overscroll-behavior: contain; display: grid; align-content: start; gap: 2px; padding: 4px 8px 12px; }
.sessions__more { padding: 6px 8px; font-size: 13px; line-height: 20px; text-align: start; }
.sessions button:focus-visible { outline: 2px solid var(--td-brand-color); outline-offset: 2px; }
@media (max-width: 720px) {
  .sessions, .sessions.is-collapsed { width: 100%; min-width: 0; }
  .sessions__resize { display: none; }
}
@media (prefers-reduced-motion: reduce) {
  .sessions, .sessions__select-caret { transition: none; }
}
</style>
