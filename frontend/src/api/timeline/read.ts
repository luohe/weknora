import type { TimelineDraft, TimelineEvent } from './types'

export class TimelineError extends Error {
  constructor(
    message: string,
    readonly restored?: TimelineDraft,
    readonly code?: 'disconnected',
  ) {
    super(message)
  }
}

export interface TimelineRead {
  state: {
    items: { acknowledged?: boolean }[]
    apply(event: TimelineEvent): void
    retract(clientMessageId: string): TimelineDraft | undefined
    acknowledge(clientMessageId: string): void
  }
  restored?: TimelineDraft
  failure?: string
  settled: boolean
  accepted: boolean
}

export function takeTimelineEvent(
  read: TimelineRead,
  payload: TimelineEvent & { message?: string },
  clientMessageId: string,
) {
  if (payload.type === 'timeline.retract') {
    read.restored = read.state.retract(payload.clientMessageId || clientMessageId) ?? read.restored
    return
  }
  if (payload.type === 'session.error') {
    read.state.acknowledge(clientMessageId)
    read.accepted = true
    read.failure = payload.message || 'The turn failed'
    return
  }
  if (payload.type === 'turn.settled') {
    read.settled = true
    return
  }
  if (payload.type !== 'timeline.item' && payload.type !== 'permission') return
  if (payload.item?.kind !== 'user_message') read.accepted = true
  read.state.apply(payload)
}

export function finishTimelineRead(read: TimelineRead, clientMessageId: string) {
  if (read.failure) throw new TimelineError(read.failure, read.restored)
  if (read.settled) {
    read.state.acknowledge(clientMessageId)
    return
  }
  if (!read.accepted) {
    read.restored = read.state.retract(clientMessageId) ?? read.restored
  } else {
    read.state.acknowledge(clientMessageId)
  }
  throw new TimelineError('disconnected', read.accepted ? undefined : read.restored, 'disconnected')
}
