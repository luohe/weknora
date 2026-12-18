import { computed, nextTick, onMounted, onUnmounted, reactive, ref, shallowRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import type { CustomAgent } from '@/api/agent'
import { clearSessionMessages, createSessions, delSession, getSession, getSessionsList, pinSession, unpinSession, updateSession, type SessionSummary } from '@/api/chat'
import { TimelineClient, TimelineError } from '@/api/timeline'
import type { AttachmentFile } from '@/components/AttachmentUpload.vue'
import { useChatResourcesStore } from '@/stores/chatResources'
import { normalizeSessionTitleDraft } from '@/components/sessionTitleEdit'
import { getAgentNotReadyReasonKeys } from '@/utils/agent-readiness'
import { createTimeline } from './timeline'

export function useGeneralSessionQA() {
  const { t } = useI18n()
  const route = useRoute()
  const router = useRouter()
  const resources = useChatResourcesStore()
  const sessionId = computed(() => String(route.params.sessionId || ''))
  const sessions = ref<SessionSummary[]>([])
  const sessionPage = ref(0)
  const moreSessions = ref(true)
  const loadingSessions = ref(false)
  const state = reactive(createTimeline())
  const historyCursor = ref('')
  const historyLoading = ref(false)
  const moreHistory = ref(false)
  const historyLoaded = ref(false)
  const question = ref('')
  const attachments = ref<AttachmentFile[]>([])
  const selected = shallowRef<{ agent: CustomAgent; sourceTenantId?: string }>()
  const selector = ref(false)
  const selectorAnchor = ref<HTMLElement>()
  const active = shallowRef<TimelineClient>()
  const creating = ref(false)
  const stopping = ref(false)
  const notice = ref('')
  const error = ref('')
  const timeline = ref<HTMLElement>()
  const blocked = computed(() => state.permissions.length > 0 || notice.value === 'actionRequired')
  const agents = computed(() => resources.agents.filter(agent => !resources.disabledOwnAgentIds.includes(agent.id)))
  const readyToSend = computed(() => historyLoaded.value && !!selected.value && !!question.value.trim() &&
    !active.value && !blocked.value && attachments.value.every(file => file.status === 'ready' && file.documentId))
  const pageSize = 30
  let generation = 0
  let listGeneration = 0
  let disposed = false
  let stopTimer: ReturnType<typeof setTimeout> | undefined

  const noticeLabels = computed<Record<string, string>>(() => ({
    actionRequired: t('generalSessionQA.actionRequired'),
    stopped: t('generalSessionQA.stopped'),
    stopUnconfirmed: t('generalSessionQA.stopUnconfirmed'),
    disconnected: t('generalSessionQA.disconnected'),
  }))

  function isSelectable(agent: CustomAgent) {
    return getAgentNotReadyReasonKeys(agent.config, resources.allModels, {
      isAgentMode: agent.config?.agent_mode === 'smart-reasoning',
      isSharedAgent: false,
    }).length === 0
  }

  function firstSelectableAgent() {
    const ordered = [
      ...agents.value.filter(agent => agent.is_builtin),
      ...agents.value.filter(agent => !agent.is_builtin),
    ]
    return ordered.find(isSelectable)
  }

  function scrollToEnd() {
    void nextTick(() => {
      if (timeline.value) timeline.value.scrollTop = timeline.value.scrollHeight
    })
  }

  function selectAgent(agent: CustomAgent, sourceTenantId?: string, restore = false) {
    const same = selected.value?.agent.id === agent.id && (selected.value.sourceTenantId || '') === (sourceTenantId || '')
    selected.value = { agent, sourceTenantId }
    selector.value = false
    error.value = ''
    if (same) return
    const current = sessions.value.find(session => session.id === sessionId.value)
    if (!restore && sessionId.value && current?.last_request_state?.agent_id !== agent.id) {
      void router.push({ name: 'generalSessionQA' })
    }
    void listSessions(true)
  }

  async function listSessions(reset = false) {
    const current = ++listGeneration
    const agentId = selected.value?.agent.id
    if (!agentId) {
      sessions.value = []
      sessionPage.value = 0
      moreSessions.value = false
      return
    }
    loadingSessions.value = true
    try {
      const page = reset ? 1 : sessionPage.value + 1
      const result = await getSessionsList(page, pageSize, undefined, undefined, agentId) as { data?: SessionSummary[]; total?: number }
      if (current !== listGeneration || disposed) return
      const batch = result.data ?? []
      const combined = reset ? batch : [...sessions.value, ...batch]
      sessions.value = sortSessions([...new Map(combined.map(session => [session.id, session])).values()])
      sessionPage.value = page
      moreSessions.value = batch.length === pageSize && page * pageSize < (result.total ?? Infinity)
    } catch {
      if (current === listGeneration && !disposed) error.value = t('generalSessionQA.loadFailed')
    } finally {
      if (current === listGeneration) loadingSessions.value = false
    }
  }

  async function loadHistory(older = false) {
    if (!sessionId.value || historyLoading.value) return
    const current = generation
    const id = sessionId.value
    const previousHeight = timeline.value?.scrollHeight ?? 0
    historyLoading.value = true
    const client = new TimelineClient()
    try {
      const page = await client.load(id, older ? historyCursor.value : '')
      if (current !== generation) return
      if (older) state.prepend(page.items)
      else state.reset(page.items)
      historyCursor.value = page.before
      moreHistory.value = page.items.length >= 20 && !!page.before
      historyLoaded.value = true
      if (older) {
        await nextTick()
        if (current === generation && timeline.value) timeline.value.scrollTop += timeline.value.scrollHeight - previousHeight
      } else scrollToEnd()
    } catch {
      if (current === generation) error.value = t('generalSessionQA.loadFailed')
    } finally {
      client.close()
      if (current === generation) historyLoading.value = false
    }
  }

  watch(sessionId, () => {
    generation++
    clearTimeout(stopTimer)
    active.value?.close()
    active.value = undefined
    stopping.value = false
    notice.value = ''
    error.value = ''
    state.reset([])
    question.value = ''
    attachments.value = []
    historyCursor.value = ''
    historyLoading.value = false
    historyLoaded.value = false
    moreHistory.value = false
    void loadHistory()
  }, { immediate: true, flush: 'sync' })

  onMounted(() => {
    void (async () => {
      try {
        await Promise.all([resources.ensureAgents(), resources.ensureModels()])
      } catch {
        if (!disposed) error.value = t('generalSessionQA.loadFailed')
        return
      }
      if (disposed) return
      let sessionAgentId = ''
      if (sessionId.value) {
        try {
          const detail = await getSession(sessionId.value) as { data?: SessionSummary }
          sessionAgentId = detail.data?.last_request_state?.agent_id || ''
          const match = agents.value.find(agent => agent.id === sessionAgentId)
          if (match && isSelectable(match)) {
            selectAgent(match, undefined, true)
            return
          }
        } catch {
          if (!disposed) error.value = t('generalSessionQA.loadFailed')
        }
      }
      const first = firstSelectableAgent()
      if (!first || disposed) return
      selectAgent(first, undefined, !sessionAgentId || sessionAgentId === first.id)
    })()
  })
  onUnmounted(() => {
    generation++
    disposed = true
    clearTimeout(stopTimer)
    active.value?.close()
  })

  async function createSession() {
    const agent = selected.value
    if (creating.value || !agent) return
    const current = generation
    creating.value = true
    error.value = ''
    try {
      const created = await createSessions({ agent_id: agent.agent.id })
      const id = created?.data?.id
      if (!id || current !== generation) return
      await router.push({ name: 'generalSessionQA', params: { sessionId: id } })
      void listSessions(true)
    } catch {
      if (current === generation) error.value = t('generalSessionQA.createFailed')
    } finally {
      creating.value = false
    }
  }

  async function sendPrompt() {
    const agent = selected.value
    if (!readyToSend.value || !agent) return
    const current = generation
    const id = sessionId.value
    const client = new TimelineClient()
    const text = question.value.trim()
    const files = attachments.value.map(file => file.name)
    const ids = attachments.value.flatMap(file => file.documentId ? [file.documentId] : [])
    active.value = client
    notice.value = ''
    error.value = ''
    question.value = ''
    scrollToEnd()
    try {
      await client.prompt(id, text, { id: agent.agent.id, sourceTenantId: agent.sourceTenantId }, ids, files, state)
      if (current !== generation) return
      attachments.value = []
      void listSessions(true)
      scrollToEnd()
      return true
    } catch (failure) {
      if (current !== generation) return false
      if (failure instanceof TimelineError && failure.code === 'disconnected') {
        if (failure.restored) question.value = failure.restored.text
        notice.value = 'disconnected'
      } else if (failure instanceof TimelineError && failure.restored) {
        question.value = failure.restored.text
        error.value = failure.message
      } else if (state.permissions.length) {
        notice.value = 'actionRequired'
        attachments.value = []
        return true
      } else {
        error.value = failure instanceof Error ? failure.message : t('generalSessionQA.runFailed')
      }
      return false
    } finally {
      client.close()
      if (current === generation) {
        clearTimeout(stopTimer)
        active.value = undefined
        stopping.value = false
      }
    }
  }

  async function stop() {
    const client = active.value
    if (!client || stopping.value) return
    stopping.value = true
    stopTimer = setTimeout(() => {
      if (active.value === client) notice.value = 'stopUnconfirmed'
    }, 12000)
    try {
      await client.cancel(sessionId.value)
    } catch {
      if (active.value === client) notice.value = 'stopUnconfirmed'
    }
  }

  function sortSessions(list: SessionSummary[]) {
    return list.sort((left, right) => {
      if (!!left.is_pinned !== !!right.is_pinned) return left.is_pinned ? -1 : 1
      if (left.is_pinned && right.is_pinned) return String(right.pinned_at || '').localeCompare(String(left.pinned_at || ''))
      return String(right.updated_at || '').localeCompare(String(left.updated_at || ''))
    })
  }

  function patchSession(id: string, patch: Partial<SessionSummary>) {
    sessions.value = sortSessions(sessions.value.map(session => session.id === id ? { ...session, ...patch } : session))
  }

  async function setPinned(session: SessionSummary, pinned: boolean) {
    try {
      if (pinned) await pinSession(session.id)
      else await unpinSession(session.id)
      patchSession(session.id, { is_pinned: pinned, pinned_at: pinned ? new Date().toISOString() : null })
    } catch {
      error.value = t(pinned ? 'menu.pinFailed' : 'menu.unpinFailed')
    }
  }

  async function renameSessionTitle(session: SessionSummary, title: string) {
    const next = normalizeSessionTitleDraft(title)
    if (!next || next === normalizeSessionTitleDraft(session.title || '')) return
    try {
      await updateSession(session.id, { title: next, description: session.description || '' })
      patchSession(session.id, { title: next })
    } catch {
      error.value = t('menu.renameSessionFailed')
    }
  }

  async function clearSessionHistory(id: string) {
    try {
      await clearSessionMessages(id)
      if (sessionId.value === id) {
        state.reset([])
        historyCursor.value = ''
        moreHistory.value = false
        void loadHistory()
      }
    } catch {
      error.value = t('menu.clearMessagesFailed')
    }
  }

  async function deleteSession(id: string) {
    try {
      await delSession(id)
      sessions.value = sessions.value.filter(session => session.id !== id)
      if (sessionId.value === id) await router.push({ name: 'generalSessionQA' })
    } catch {
      error.value = t('chat.deleteSessionFailed')
    }
  }

  function refreshHistory() {
    notice.value = ''
    error.value = ''
    void loadHistory()
  }

  function setAttachments(files: AttachmentFile[]) {
    attachments.value = files
  }

  return {
    t, sessionId, sessions, moreSessions, loadingSessions, state, historyLoading, moreHistory, historyLoaded,
    question, attachments, selected, selector, selectorAnchor, active, creating, stopping, notice, error, timeline,
    blocked, agents, readyToSend, resources, noticeLabels, selectAgent, listSessions, loadHistory, createSession,
    sendPrompt, stop, refreshHistory, setAttachments, setPinned, renameSessionTitle, clearSessionHistory, deleteSession,
  }
}
