import { getApiBaseUrl } from '@/utils/api-base'
import { makeSteerClientId } from '@/utils/steerId'
import { finishTimelineRead, takeTimelineEvent, TimelineError, type TimelineRead } from './read'
import type { TimelineDraft, TimelineEvent, TimelineItem } from './types'

export type { PermissionNotice, TimelineDraft, TimelineEvent, TimelineItem } from './types'
export { TimelineError }

interface TimelineState {
  items: { acknowledged?: boolean }[]
  insertLocalUser(input: { clientMessageId: string; text: string; files: string[] }): void
  apply(event: TimelineEvent): void
  retract(clientMessageId: string): TimelineDraft | undefined
  acknowledge(clientMessageId: string): void
}

export class TimelineClient {
  private readonly stream = new AbortController()
  private readonly stop = new AbortController()
  private readonly base = `${getApiBaseUrl()}/api/v1/session-qa/timeline`

  close() {
    this.stream.abort()
  }

  private headers(): Record<string, string> {
    const token = localStorage.getItem('weknora_token')
    const tenant = localStorage.getItem('weknora_selected_tenant_id')
    return {
      'Content-Type': 'application/json',
      ...(token ? { Authorization: `Bearer ${token}` } : {}),
      ...(tenant ? { 'X-Tenant-ID': tenant } : {}),
    }
  }

  async prompt(
    sessionId: string,
    text: string,
    agent: { id: string; sourceTenantId?: string },
    attachmentIds: string[],
    files: string[],
    state: TimelineState,
  ) {
    const clientMessageId = makeSteerClientId()
    state.insertLocalUser({ clientMessageId, text, files })
    let response: Response
    try {
      response = await fetch(`${this.base}/prompt`, {
        method: 'POST',
        headers: this.headers(),
        body: JSON.stringify({
          sessionId,
          clientMessageId,
          text,
          agentId: agent.id,
          agentSourceTenantId: agent.sourceTenantId,
          attachmentIds,
        }),
        signal: this.stream.signal,
      })
    } catch (error) {
      if (isAbort(error)) throw error
      throw new TimelineError(error instanceof Error ? error.message : 'Network error', state.retract(clientMessageId))
    }
    const contentType = response.headers.get('content-type') || ''
    if (!response.ok || !contentType.includes('text/event-stream') || !response.body) {
      const detail = (await response.text().catch(() => '')).trim().slice(0, 500)
      throw new TimelineError(detail || `HTTP ${response.status}`, state.retract(clientMessageId))
    }
    await this.read(response.body, clientMessageId, state)
  }

  async cancel(sessionId: string) {
    const response = await fetch(`${this.base}/cancel`, {
      method: 'POST',
      headers: this.headers(),
      body: JSON.stringify({ sessionId }),
      signal: this.stop.signal,
    })
    if (!response.ok) throw new TimelineError(`HTTP ${response.status}`)
  }

  async load(sessionId: string, before = ''): Promise<{ items: TimelineItem[]; before: string }> {
    const query = new URLSearchParams({ sessionId })
    if (before) query.set('before', before)
    const response = await fetch(`${this.base}/load?${query}`, {
      headers: this.headers(),
      signal: this.stream.signal,
    })
    if (!response.ok) throw new TimelineError(`HTTP ${response.status}`)
    const body = await response.json() as { items?: TimelineItem[]; before?: string }
    return { items: body.items ?? [], before: body.before ?? '' }
  }

  private async read(body: ReadableStream<Uint8Array>, clientMessageId: string, state: TimelineState) {
    const reader = body.getReader()
    const decoder = new TextDecoder()
    const read: TimelineRead = { state, restored: undefined, failure: undefined, settled: false, accepted: false }
    let buffer = ''
    const consume = (chunk: string) => {
      const dataLine = chunk.split('\n').find(line => line.startsWith('data: '))
      if (!dataLine) return
      takeTimelineEvent(read, JSON.parse(dataLine.slice(6)) as TimelineEvent & { message?: string }, clientMessageId)
    }
    try {
      while (true) {
        const { value, done } = await reader.read()
        if (done) break
        buffer += decoder.decode(value, { stream: true })
        const chunks = buffer.split('\n\n')
        buffer = chunks.pop() ?? ''
        for (const chunk of chunks) consume(chunk)
      }
      if (buffer.trim()) consume(buffer)
    } catch (error) {
      if (isAbort(error)) throw error
      read.settled = false
      finishTimelineRead(read, clientMessageId)
      return
    }
    finishTimelineRead(read, clientMessageId)
  }
}

function isAbort(error: unknown) {
  return error instanceof Error && error.name === 'AbortError'
}
