import assert from 'node:assert/strict'
import { test } from 'node:test'
import { createTimeline } from '../../views/generalSessionQA/timeline'
import { finishTimelineRead, takeTimelineEvent, TimelineError, type TimelineRead } from './read'

test('a rejection restores the draft and keeps the host error', () => {
  const read = openRead()
  takeTimelineEvent(read, { type: 'timeline.retract', clientMessageId: 'c1' }, 'c1')
  takeTimelineEvent(read, { type: 'session.error', message: 'a smart-reasoning agent is required' }, 'c1')
  const error = finishError(read)
  assert.equal(error.message, 'a smart-reasoning agent is required')
  assert.equal(error.restored?.text, 'Read this')
  assert.equal(read.state.items.length, 0)
})

test('an accepted failure keeps the bubble and the host error', () => {
  const read = openRead()
  takeTimelineEvent(read, { type: 'timeline.item', item: { kind: 'assistant_message', id: 'a1', text: 'Hi' } }, 'c1')
  takeTimelineEvent(read, { type: 'session.error', message: 'agent chat status 500' }, 'c1')
  const error = finishError(read)
  assert.equal(error.message, 'agent chat status 500')
  assert.equal(error.restored, undefined)
  assert.equal(read.state.items.length, 2)
  assert.equal(read.state.items[0].acknowledged, true)
})

test('a settled turn is success', () => {
  const read = openRead()
  takeTimelineEvent(read, { type: 'timeline.item', item: { kind: 'assistant_message', id: 'a1', text: 'Hi' } }, 'c1')
  takeTimelineEvent(read, { type: 'turn.settled' }, 'c1')
  finishTimelineRead(read, 'c1')
  assert.equal(read.state.items[0].acknowledged, true)
})

test('a drop before acceptance restores the draft and is not success', () => {
  const read = openRead()
  takeTimelineEvent(read, { type: 'timeline.item', item: { kind: 'user_message', id: 'c1', clientMessageId: 'c1', text: 'Read this' } }, 'c1')
  const error = finishError(read)
  assert.equal(error.code, 'disconnected')
  assert.equal(error.restored?.text, 'Read this')
  assert.equal(read.state.items.length, 0)
})

test('a drop after acceptance keeps the bubble and is not success', () => {
  const read = openRead()
  takeTimelineEvent(read, { type: 'timeline.item', item: { kind: 'assistant_message', id: 'a1', text: 'Hi' } }, 'c1')
  const error = finishError(read)
  assert.equal(error.code, 'disconnected')
  assert.equal(error.restored, undefined)
  assert.equal(read.state.items.length, 2)
})

function openRead(): TimelineRead {
  const state = createTimeline()
  state.insertLocalUser({ clientMessageId: 'c1', text: 'Read this', files: [] })
  return { state, restored: undefined, failure: undefined, settled: false, accepted: false }
}

function finishError(read: TimelineRead) {
  try {
    finishTimelineRead(read, 'c1')
  } catch (error) {
    assert.ok(error instanceof TimelineError)
    return error
  }
  assert.fail('expected the turn to fail')
}
