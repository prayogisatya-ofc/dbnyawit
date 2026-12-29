import { describe, expect, it } from 'vitest'
import { ACTIONS, combo, conflict, keysOf, type Action } from './shortcuts'

const press = (key: string, m: Partial<KeyboardEvent> = {}) => combo({ key, ctrlKey: false, metaKey: false, altKey: false, shiftKey: false, ...m })

describe('shortcuts', () => {
  it('names key presses', () => {
    expect(press('f', { ctrlKey: true, shiftKey: true })).toBe('Ctrl+Shift+F')
    expect(press('Shift', { shiftKey: true })).toBe('')
    expect(press(' ', { ctrlKey: true })).toBe('Ctrl+Space')
    expect(press('F5')).toBe('F5')
  })
  it('has no conflicting defaults', () => {
    for (const a of Object.keys(ACTIONS) as Action[]) expect(conflict(a, keysOf(a, {}), {})).toBe('')
  })
  it('refuses typing keys, reserved keys and duplicates', () => {
    expect(conflict('run', 'A', {})).toMatch(/Pakai Ctrl/)
    expect(conflict('run', 'Ctrl+C', {})).toMatch(/hal lain/)
    expect(conflict('run', 'Ctrl+S', {})).toMatch(/sudah dipakai buat: Simpan/)
    expect(conflict('run', 'Ctrl+S', { save: 'Ctrl+Alt+S' })).toBe('')
  })
})
