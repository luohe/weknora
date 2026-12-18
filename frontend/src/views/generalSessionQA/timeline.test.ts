import assert from 'node:assert/strict'
import { test } from 'node:test'
import { createTimeline } from './timeline'

test('echoed user message merges on clientMessageId and pre-ack failure restores the draft', () => {
  const state = createTimeline()
  state.insertLocalUser({ clientMessageId: 'c1', text: 'Read', files: ['a.pdf'] })
  state.apply({ type: 'timeline.item', item: { kind: 'user_message', id: 'c1', clientMessageId: 'c1', text: 'Read' } })
  assert.equal(state.items.filter(item => item.kind === 'user_message').length, 1)
  const restored = state.retract('c1')
  assert.equal(restored?.text, 'Read')
  assert.deepEqual(restored?.files, ['a.pdf'])
  assert.equal(state.items.length, 0)
})

test('post-ack failure keeps the user message', () => {
  const state = createTimeline()
  state.insertLocalUser({ clientMessageId: 'c1', text: 'Read', files: [] })
  state.acknowledge('c1')
  assert.equal(state.retract('c1'), undefined)
  assert.equal(state.items.length, 1)
})

test('older history is inserted once ahead of the current items', () => {
  const state = createTimeline()
  state.reset([{ kind: 'user_message', id: 'new', text: 'now' }])
  state.prepend([
    { kind: 'user_message', id: 'old', text: 'then' },
    { kind: 'user_message', id: 'new', text: 'duplicate' },
  ])
  assert.deepEqual(state.items.map(item => item.id), ['old', 'new'])
  assert.equal(state.items[1].text, 'now')
})

test('permission stays outside the timeline and an unknown kind is kept raw', () => {
  const state = createTimeline()
  state.apply({ type: 'permission', permission: { kind: 'tool_approval_required' } })
  state.apply({ type: 'timeline.item', item: { kind: 'vendor_trace', id: 'v1', text: 'later' } })
  assert.equal(state.items.length, 1)
  assert.equal(state.items[0].kind, 'raw')
  assert.deepEqual(state.permissions.map(item => item.kind), ['tool_approval_required'])
})
