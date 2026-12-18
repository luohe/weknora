<script setup lang="ts">
import { computed, ref, useTemplateRef } from 'vue'
import ChatComposer from './components/ChatComposer.vue'
import SessionSidebar from './components/SessionSidebar.vue'
import ThoughtChain from './components/ThoughtChain.vue'
import TimelineEntry from './components/TimelineEntry.vue'
import { groupTimeline } from './thoughtChain'
import { useGeneralSessionQA } from './useGeneralSessionQA'

const {
  t, sessionId, sessions, moreSessions, loadingSessions, state, historyLoading, moreHistory, historyLoaded,
  question, selected, active, creating, stopping, notice, error, timeline,
  blocked, agents, readyToSend, resources, noticeLabels, selectAgent, listSessions, loadHistory, createSession,
  sendPrompt, stop, refreshHistory, setAttachments, setPinned, renameSessionTitle, clearSessionHistory, deleteSession,
} = useGeneralSessionQA()
const composer = useTemplateRef<InstanceType<typeof ChatComposer>>('composer')
const awayFromEnd = ref(false)
const composerLocked = computed(() => !!active.value || blocked.value || !historyLoaded.value)
const waiting = computed(() => !!active.value && (state.items.length === 0 || state.items.at(-1)?.kind === 'user_message'))
const blocks = computed(() => groupTimeline(state.items))
const streamingId = computed(() => active.value ? state.items.at(-1)?.id : undefined)
const noticeText = computed(() => notice.value ? noticeLabels.value[notice.value] || '' : '')

async function submit() {
  if (await sendPrompt()) composer.value?.clear()
}

function railFor(index: number) {
  const entry = state.items[index]
  if (!entry || entry.kind === 'user_message' || entry.kind === 'assistant_message') return 'none' as const
  const next = state.items[index + 1]
  return !next || next.kind === 'user_message' ? 'end' as const : 'continue' as const
}

function onTimelineScroll() {
  const element = timeline.value
  if (!element) return
  awayFromEnd.value = element.scrollHeight - element.scrollTop - element.clientHeight > 80
}

function jumpToEnd() {
  timeline.value?.scrollTo({ top: timeline.value.scrollHeight, behavior: 'smooth' })
}
</script>

<template>
  <main class="general-qa">
    <SessionSidebar :sessions="sessions" :more="moreSessions" :loading="loadingSessions" :creating="creating"
      :selected="selected" :switching-locked="!!active" :session-id="sessionId" :agents="agents" :all-models="resources.allModels"
      @create="createSession" @load-more="listSessions()" @select="selectAgent"
      @not-ready="labels => error = labels.join(' · ')"
      @pin="setPinned" @rename="renameSessionTitle" @clear="clearSessionHistory" @remove="deleteSession" />
    <section v-if="sessionId" class="general-qa__main">
      <header class="general-qa__header">
        <button type="button" :disabled="!!active" @click="refreshHistory">{{ t('common.refresh') }}</button>
      </header>
      <div ref="timeline" class="general-qa__timeline" @scroll="onTimelineScroll">
        <button v-if="moreHistory" type="button" class="general-qa__more" :disabled="!!active || historyLoading" @click="loadHistory(true)">
          {{ t('generalSessionQA.loadMore') }}
        </button>
        <p v-if="historyLoaded && !state.items.length && !active" class="general-qa__hint">{{ t('generalSessionQA.prompt') }}</p>
        <template v-for="block in blocks" :key="block.key">
          <TimelineEntry v-if="block.type === 'entry'" :entry="block.entry"
            :streaming="streamingId === block.entry.id" :rail="railFor(block.index)" />
          <ThoughtChain v-else :nodes="block.nodes" :streaming-id="streamingId" />
        </template>
        <div v-if="waiting" class="general-qa__waiting" role="status">
          <span class="general-qa__waiting-dot" />
          <span>{{ t('generalSessionQA.waiting') }}</span>
        </div>
      </div>
      <div class="general-qa__dock">
        <button v-if="awayFromEnd" type="button" class="general-qa__jump" :aria-label="t('generalSessionQA.scrollToBottom')" @click="jumpToEnd">↓</button>
        <ChatComposer ref="composer" v-model="question" :session-id="sessionId" :selected="selected"
          :composer-locked="composerLocked" :running="!!active" :stopping="stopping" :ready-to-send="readyToSend"
          :error="error" :notice="noticeText" :permissions="state.permissions"
          @submit="submit" @stop="stop" @update:files="setAttachments" />
      </div>
    </section>
    <section v-else class="general-qa__empty">
      <p role="status">{{ error || t('generalSessionQA.empty') }}</p>
      <button type="button" :disabled="creating || !selected" @click="createSession">{{ t('menu.newChat') }}</button>
    </section>
  </main>
</template>

<style scoped>
.general-qa { --qa-surface: color-mix(in srgb, var(--td-bg-color-page) 35%, transparent); --qa-surface-strong: color-mix(in srgb, var(--td-bg-color-page) 48%, transparent); --qa-surface-line: color-mix(in srgb, var(--td-text-color-primary) 8%, transparent); display: grid; grid-template-columns: auto minmax(0, 1fr); grid-template-rows: minmax(0, 1fr); flex: 1; min-width: 0; min-height: 0; overflow: hidden; color: var(--td-text-color-primary); background: var(--td-bg-color-container); }
.general-qa__main { min-height: 0; min-width: 0; height: 100%; overflow: hidden; display: grid; grid-template-rows: auto minmax(0, 1fr) auto; }
.general-qa__header { display: flex; justify-content: flex-end; align-items: center; gap: 8px; padding: 10px 20px; }
.general-qa__header button, .general-qa__more, .general-qa__empty button { border: 1px solid var(--td-component-stroke); border-radius: 6px; background: var(--td-bg-color-container); color: var(--td-text-color-secondary); font: inherit; font-size: 12px; line-height: 20px; padding: 4px 8px; cursor: pointer; }
.general-qa__header button:disabled, .general-qa__more:disabled, .general-qa__empty button:disabled { cursor: not-allowed; opacity: .5; }
.general-qa__header button:focus-visible, .general-qa__more:focus-visible, .general-qa__jump:focus-visible, .general-qa__empty button:focus-visible { outline: 2px solid var(--td-brand-color); outline-offset: 2px; }
.general-qa__timeline { min-height: 0; overflow: auto; overscroll-behavior: contain; padding: 16px 0 24px; }
.general-qa__more, .general-qa__hint { display: block; margin: 0 auto 12px; }
.general-qa__hint { max-width: 768px; padding: 48px 24px; color: var(--td-text-color-placeholder); text-align: center; }
.general-qa__waiting { display: flex; gap: 10px; align-items: center; max-width: 768px; margin: 0 auto; padding: 0 24px; color: var(--td-text-color-secondary); font-size: 14px; line-height: 20px; font-weight: 500; }
.general-qa__waiting-dot { width: 8px; height: 8px; border-radius: 50%; background: var(--td-warning-color); animation: pulse 1.2s ease-in-out infinite; }
.general-qa__dock { position: relative; }
.general-qa__dock::before { content: ""; position: absolute; right: 0; bottom: 100%; left: 0; height: 48px; pointer-events: none; background: linear-gradient(to top, var(--td-bg-color-container), transparent); }
.general-qa__jump { position: absolute; top: -40px; left: 50%; z-index: 1; width: 36px; height: 36px; transform: translateX(-50%); border: 1px solid var(--td-component-stroke); border-radius: 50%; background: var(--td-bg-color-container); color: var(--td-text-color-secondary); cursor: pointer; box-shadow: var(--td-shadow-2); }
.general-qa__empty { place-self: center; display: grid; justify-items: center; gap: 12px; padding: 24px; color: var(--td-text-color-secondary); }
@media (max-width: 720px) {
  .general-qa { grid-template-columns: minmax(0, 1fr); grid-template-rows: auto minmax(0, 1fr); }
  .general-qa :deep(.sessions) { max-height: 168px; border-inline-end: 0; border-bottom: 1px solid var(--td-component-stroke); }
  .general-qa:has(.sessions.is-collapsed) :deep(.sessions) { max-height: none; }
}
@media (prefers-reduced-motion: reduce) {
  .general-qa__waiting-dot { animation: none; }
}
@keyframes pulse { 50% { opacity: .35; } }
</style>
