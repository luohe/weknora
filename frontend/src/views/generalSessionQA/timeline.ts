import type { PermissionNotice, TimelineDraft, TimelineEvent, TimelineItem } from '../../api/timeline/types'

export type { PermissionNotice, TimelineDraft, TimelineEvent, TimelineItem }

const knownKinds = new Set([
  'user_message', 'assistant_message', 'reasoning', 'tool_call', 'todo', 'compaction', 'notification',
])

export function createTimeline() {
  return {
    items: [] as TimelineItem[],
    permissions: [] as PermissionNotice[],
    insertLocalUser(input: { clientMessageId: string; text: string; files: string[] }) {
      this.items.push({
        kind: 'user_message',
        id: input.clientMessageId,
        clientMessageId: input.clientMessageId,
        text: input.text,
        files: [...input.files],
      })
    },
    apply(event: TimelineEvent) {
      if (event.type === 'permission' && event.permission) {
        this.permissions.push({ kind: event.permission.kind })
        return
      }
      if (event.type !== 'timeline.item' || !event.item) return
      const item = normalize(event.item)
      const index = this.items.findIndex(existing =>
        existing.id === item.id || (!!item.clientMessageId && existing.clientMessageId === item.clientMessageId))
      if (index >= 0) {
        const previous = this.items[index]
        this.items[index] = {
          ...previous,
          ...item,
          files: item.files ?? previous.files,
          input: item.input || previous.input,
          displayType: item.displayType || previous.displayType,
          data: item.data ?? previous.data,
          acknowledged: previous.acknowledged,
        }
        return
      }
      this.items.push(item)
    },
    retract(clientMessageId: string): TimelineDraft | undefined {
      const index = this.items.findIndex(item => item.clientMessageId === clientMessageId)
      if (index < 0 || this.items[index].acknowledged) return undefined
      const [removed] = this.items.splice(index, 1)
      return { text: removed.text, files: removed.files ?? [] }
    },
    acknowledge(clientMessageId: string) {
      const item = this.items.find(existing => existing.clientMessageId === clientMessageId)
      if (item) item.acknowledged = true
    },
    prepend(older: TimelineItem[]) {
      const known = new Set(this.items.map(item => item.id))
      const fresh = older.filter(item => item.id && !known.has(item.id))
      this.items.unshift(...fresh)
    },
    reset(next: TimelineItem[]) {
      this.items.splice(0, this.items.length, ...next)
      this.permissions.splice(0, this.permissions.length)
    },
  }
}

function normalize(item: Partial<TimelineItem> & { kind: string }): TimelineItem {
  const kind = knownKinds.has(item.kind) ? item.kind : 'raw'
  return {
    kind,
    id: item.id || item.clientMessageId || '',
    text: item.text ?? '',
    clientMessageId: item.clientMessageId,
    files: item.files,
    toolCallId: item.toolCallId,
    title: item.title,
    status: item.status,
    input: item.input,
    displayType: item.displayType,
    data: item.data,
    entries: item.entries,
    raw: kind === 'raw' ? item : undefined,
  }
}
