import { describe, expect, it } from 'vitest'
import { greeting, harvest, tip, week } from './garden'

describe('start screen', () => {
  it('greets by the hour', () => {
    expect([0, 3, 4, 10, 11, 14, 15, 17, 18, 23].map(greeting)).toEqual(['Masih melek', 'Masih melek', 'Selamat pagi', 'Selamat pagi', 'Selamat siang', 'Selamat siang', 'Selamat sore', 'Selamat sore', 'Selamat malam', 'Selamat malam'])
  })
  it('counts seven local days, across a month', () => {
    const w = week(new Date(2026, 2, 3, 23, 59))
    expect(w.map((d) => `${d.getMonth() + 1}/${d.getDate()} ${d.getHours()}`)).toEqual(['2/25 0', '2/26 0', '2/27 0', '2/28 0', '3/1 0', '3/2 0', '3/3 0'])
  })
  it('says how the day went', () => {
    expect(harvest(0, 0)).toMatch(/Belum ada/)
    expect(harvest(1200, 3)).toBe('Hari ini sudah panen 1.200 query, 3 di antaranya gagal.')
    expect(harvest(2, 2)).toMatch(/belum ada yang berhasil/)
    expect(harvest(5, 0)).toMatch(/semuanya mulus/)
  })
  it('gives the same tip all day', () => expect(tip(new Date(2026, 1, 1, 1))).toBe(tip(new Date(2026, 1, 1, 23))))
})
