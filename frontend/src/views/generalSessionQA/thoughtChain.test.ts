import assert from 'node:assert/strict'
import { test } from 'node:test'
import type { TimelineItem } from '../../api/timeline/types'
import { chainCollapsible, chainStatus, groupTimeline } from './thoughtChain'

function item(partial: Partial<TimelineItem> & Pick<TimelineItem, 'id' | 'kind'>): TimelineItem {
  return { text: '', ...partial }
}

test('process events between messages form one thought chain', () => {
  const blocks = groupTimeline([
    item({ id: 'u1', kind: 'user_message', text: 'hi' }),
    item({ id: 'r1', kind: 'reasoning', text: 'think' }),
    item({ id: 't1', kind: 'tool_call', title: 'search', text: 'result' }),
    item({ id: 'a1', kind: 'assistant_message', text: 'done' }),
    item({ id: 'n1', kind: 'notification', text: 'note' }),
  ])
  assert.deepEqual(blocks.map(block => block.type), ['entry', 'chain', 'entry', 'chain'])
  assert.equal(blocks[1].type === 'chain' && blocks[1].nodes.map(node => node.entry.id).join(), 'r1,t1')
  assert.equal(blocks[3].type === 'chain' && blocks[3].key, 'n1')
})

test('thought chain status follows loading, failure, and completion', () => {
  assert.equal(chainStatus(item({ id: 'r', kind: 'reasoning', text: 'x' }), true), 'loading')
  assert.equal(chainStatus(item({ id: 't', kind: 'tool_call', status: 'failed' }), false), 'error')
  assert.equal(chainStatus(item({ id: 't', kind: 'tool_call', status: 'cancelled' }), false), 'abort')
  assert.equal(chainStatus(item({ id: 'd', kind: 'todo', entries: [{ text: 'a', status: 'completed' }] }), false), 'success')
  assert.equal(chainCollapsible(item({ id: 't', kind: 'tool_call', title: 'search', status: 'in_progress', input: '{"q":"a"}' }), false), true)
  assert.equal(chainCollapsible(item({ id: 't', kind: 'tool_call', title: 'search', status: 'completed', displayType: 'search_results' }), false), true)
  assert.equal(chainCollapsible(item({ id: 't', kind: 'tool_call', title: 'search', status: 'completed', text: 'result' }), false), true)
})
