/** Texts and dates of the start screen, apart from it so that they can be tested. */
export function greeting(hour: number): string {
  return hour < 4 ? 'Masih melek' : hour < 11 ? 'Selamat pagi' : hour < 15 ? 'Selamat siang' : hour < 18 ? 'Selamat sore' : 'Selamat malam'
}

/** The last seven local midnights, oldest first. Days are not always 24 hours long. */
export function week(now: Date): Date[] {
  return Array.from({ length: 7 }, (_, i) => new Date(now.getFullYear(), now.getMonth(), now.getDate() - 6 + i))
}

export function harvest(today: number, failed: number): string {
  if (today === 0) return 'Belum ada query hari ini. Kebunnya masih adem.'
  const n = today.toLocaleString('id-ID')
  if (failed === today) return `${n} query hari ini, tapi belum ada yang berhasil. Santai, dicoba lagi.`
  return `Hari ini sudah panen ${n} query${failed ? `, ${failed.toLocaleString('id-ID')} di antaranya gagal` : ', semuanya mulus'}.`
}

const TIPS = [
  'Klik kanan hasil query, lalu pilih "Salin buat WhatsApp" kalau ditanya bos, "datanya mana?"',
  'Lupa cara nulis JOIN? Buka Rakit query, tinggal centang.',
  'Salah simpan di tabel? Klik Urungkan di atas tabelnya, isi lamanya kembali.',
  'Ketik selj lalu Tab di editor, kerangka SELECT … JOIN langsung jadi.',
  'Setelah mengetik JOIN di editor, saran sambungannya muncul sendiri kalau tabelnya punya relasi.',
  'Tandai koneksi produksi sebagai production, nanti warnanya merah biar tidak salah kebun.',
  'Baris di tabel tanpa primary key tetap bisa diubah. DBNyawit tanya dulu kolom acuannya.',
  'Query yang sering dipakai bisa disimpan lewat menu Query, lalu muncul di halaman ini.',
]
export const tip = (day: Date) => TIPS[Math.floor(Date.UTC(day.getFullYear(), day.getMonth(), day.getDate()) / 86400000) % TIPS.length]!
