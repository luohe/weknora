import type { TimelineItem } from '../../api/timeline/types'

const chainKinds = new Set(['reasoning', 'tool_call', 'todo', 'notification', 'compaction'])

export interface TimelineNode {
  entry: TimelineItem
  index: number
}

export type TimelineBlock =
  | { type: 'entry'; key: string; entry: TimelineItem; index: number }
  | { type: 'chain'; key: string; nodes: TimelineNode[] }

export type ChainStatus = 'loading' | 'success' | 'error' | 'abort'

export function groupTimeline(items: TimelineItem[]): TimelineBlock[] {
  const blocks: TimelineBlock[] = []
  let chain: TimelineNode[] | undefined
  items.forEach((entry, index) => {
    if (chainKinds.has(entry.kind)) {
      chain ??= []
      chain.push({ entry, index })
      return
    }
    if (chain?.length) {
      blocks.push({ type: 'chain', key: chain[0].entry.id, nodes: chain })
      chain = undefined
    }
    blocks.push({ type: 'entry', key: entry.id, entry, index })
  })
  if (chain?.length) blocks.push({ type: 'chain', key: chain[0].entry.id, nodes: chain })
  return blocks
}

function runningStatus(status?: string) {
  return status === 'in_progress' || status === 'pending' || status === 'loading'
}

export function chainStatus(entry: TimelineItem, streaming: boolean): ChainStatus | undefined {
  if (streaming || runningStatus(entry.status)) return 'loading'
  if (entry.status === 'failed' || entry.status === 'error') return 'error'
  if (entry.status === 'cancelled' || entry.status === 'canceled' || entry.status === 'aborted') return 'abort'
  if (entry.kind === 'todo') {
    const rows = entry.entries ?? []
    if (rows.some(row => row.status === 'failed')) return 'error'
    if (rows.some(row => runningStatus(row.status))) return 'loading'
    if (rows.length > 0 && rows.every(row => row.status === 'completed')) return 'success'
    return undefined
  }
  if (entry.kind === 'notification' && !entry.status) return undefined
  if (entry.kind === 'reasoning' || entry.kind === 'tool_call' || entry.kind === 'compaction' || entry.status === 'completed') {
    return 'success'
  }
  return undefined
}

export function toolDetail(entry: TimelineItem) {
  const name = entry.title || entry.toolCallId || ''
  return entry.text && entry.text !== name ? entry.text : ''
}

export function chainCollapsible(entry: TimelineItem, streaming: boolean) {
  if (entry.kind === 'reasoning') return entry.text.trim().length > 0
  if (entry.kind === 'tool_call') return !!(entry.input || entry.displayType || toolDetail(entry))
  if (entry.kind === 'todo') return (entry.entries?.length ?? 0) > 0
  return entry.text.includes('\n') || entry.text.length > 80
}
