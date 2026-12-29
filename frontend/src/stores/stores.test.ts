import { beforeEach, describe, expect, it } from 'vitest'
import { toError, type Job } from '../bindings/api'
import { blank, validate } from '../features/connections/ConnectionDialog'
import { adoptJob, applyJob, get, set, type SqlTab } from './app'
import { ask, CANCEL, useUi } from './ui'

const job = (id: string, state: Job['state'], x: Partial<Job> = {}): Job => ({ id, kind: 'sql', tabId: 't', profileId: 'p', database: 'd', state, startedAt: '', elapsedMs: 0, units: 1, unitsDone: 0, results: [], messages: [], error: null, session: null, ddl: false, ...x })
const tab = (id: string): SqlTab => ({ id, type: 'sql', title: id, profileId: 'p', database: 'd', initial: '', file: null, dirty: false, job: null, session: null })
const state = (id: string) => (get().tabs.find((t) => t.id === id)?.job as Job | null)?.state

describe('job events', () => {
  beforeEach(() => set({ tabs: [tab('t'), tab('other')] }))
  it('uses an event that came before the reply', () => {
    applyJob(job('1', 'completed'))
    adoptJob('t', 'job', job('1', 'queued'))
    expect(state('t')).toBe('completed')
    expect(state('other')).toBeUndefined()
  })
  it('keeps a final state that came early when an older event overtakes the reply', () => {
    applyJob(job('5', 'completed'))
    applyJob(job('5', 'running'))
    adoptJob('t', 'job', job('5', 'queued'))
    expect(state('t')).toBe('completed')
  })
  it('ignores late events of an older job and out-of-order events', () => {
    adoptJob('t', 'job', job('2', 'queued'))
    adoptJob('t', 'job', job('3', 'running'))
    applyJob(job('2', 'failed'))
    expect(state('t')).toBe('running')
    applyJob(job('3', 'completed'))
    applyJob(job('3', 'streaming'))
    expect(state('t')).toBe('completed')
  })
  it('follows a USE statement', () => {
    adoptJob('t', 'job', job('4', 'running'))
    applyJob(job('4', 'completed', { session: { tabId: 't', profileId: 'p', database: 'moved', sessionId: '9', tx: 'active', autoCommit: true, open: true } }))
    const t = get().tabs[0] as SqlTab
    expect([t.database, t.session?.tx]).toEqual(['moved', 'active'])
  })
})

describe('errors from the backend', () => {
  it('keeps the code, whatever the bridge wraps it in', () => {
    expect(toError(new Error('{"code":"read-only","message":"m"}')).code).toBe('read-only')
    expect(toError('{"code":"sql","message":"m","engineCode":1064}').engineCode).toBe(1064)
    expect(toError(new Error('plain'))).toEqual({ code: 'internal', message: 'plain' })
    expect(toError('null').message).toBe('null')
  })
})

describe('dialogs', () => {
  it('queues questions and never answers one with another', async () => {
    const a = ask({ title: 'one', choices: [CANCEL] }), b = ask({ title: 'two', choices: [CANCEL] })
    expect(useUi.getState().dialog?.title).toBe('one')
    useUi.getState().dialog!.resolve({ id: 'x', text: '', checked: false })
    expect((await a).id).toBe('x')
    await new Promise((r) => setTimeout(r, 5))
    expect(useUi.getState().dialog?.title).toBe('two')
    useUi.getState().dialog!.resolve({ id: 'cancel', text: '', checked: false })
    expect((await b).id).toBe('cancel')
  })
})

describe('connection form', () => {
  it('rejects unusable values', () => {
    expect(Object.keys(validate({ ...blank, name: ' ', host: 'db:3306/x', port: NaN, user: '', maxConns: 1 }))).toEqual(['name', 'host', 'port', 'user', 'maxConns'])
    expect(validate({ ...blank, name: 'ok' })).toEqual({})
  })
  it('is encrypted and checked unless the user says otherwise', () => {
    expect([blank.tlsMode, blank.tlsCompat, blank.savePassword]).toEqual(['verify', '', false])
  })
})
