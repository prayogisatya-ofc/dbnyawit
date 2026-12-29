import { BookMarked, FilePlus2, FolderOpen, Plus, Sprout, Table2 } from 'lucide-react'
import { useEffect, useState, type ReactNode } from 'react'
import { api, on, type Day, type Profile, type SavedQuery } from '../../bindings/api'
import { composeQuery, connect, newSql, openFile, openMark } from '../../app/actions'
import { CONNECTION } from '../../app/words'
import { Palm, Seedling } from '../../components/Palm'
import { envLabel, set, useApp } from '../../stores/app'
import { openTool, showError } from '../../stores/ui'
import { greeting, harvest, tip, week } from './garden'

const TREES = 7

function useNow() {
  const [now, setNow] = useState(() => new Date())
  useEffect(() => { const t = setInterval(() => setNow(new Date()), 60_000); return () => clearInterval(t) }, [])
  return now
}

function Card({ title, note, children }: { title: string; note?: string; children: ReactNode }) {
  return <section className="flex flex-col gap-2 p-3.5 min-w-0 rounded-lg border border-line bg-panel" aria-label={title}>
    <h2 className="font-semibold">{title}{note && <span className="ml-2 font-normal text-muted">{note}</span>}</h2>{children}</section>
}

/** One tree per connection. Trees of open connections bear fruit. */
function Grove({ profiles, hour }: { profiles: Profile[]; hour: number }) {
  const conns = useApp((s) => s.conns)
  const night = hour < 5 || hour >= 18
  const trees = profiles.slice(0, TREES)
  const step = 760 / Math.max(trees.length + (trees.length < TREES ? 1 : 0), 1)
  const at = (i: number) => ({ x: 20 + step * (i + 0.5), y: 172 + (i % 2) * 12, size: i % 3 === 1 ? 1 : 0.86, discs: 5 + (i % 3 === 1 ? 1 : 0) })
  const last = at(trees.length)
  return (
    <div className="relative rounded-lg border border-line overflow-hidden" style={{ background: 'color-mix(in srgb, var(--accent) 7%, var(--panel))' }}>
      <svg viewBox="0 0 800 226" className="block w-full" role="group" aria-label="Kebun koneksi" fontSize={12}>
        {night ? <g fill="var(--fg)" opacity={0.55}><path d="M733,22a20,20 0 1 0 17,30a16,16 0 1 1 -17,-30z" /><circle cx={640} cy={26} r={1.6} /><circle cx={560} cy={48} r={1.3} /><circle cx={120} cy={22} r={1.6} /><circle cx={330} cy={30} r={1.3} /></g>
          : <circle cx={736} cy={42} r={19} fill="var(--fruit)" opacity={0.85} />}
        <path d="M0,150Q160,112 340,140T800,122V226H0Z" fill="var(--accent)" opacity={0.1} />
        <path d="M0,176Q220,150 430,170T800,160V226H0Z" fill="var(--accent)" opacity={0.16} />
        {trees.map((p, i) => {
          const s = conns[p.id]?.status ?? 'disconnected', live = s === 'connected', t = at(i)
          const go = () => { if (live) void newSql({ profileId: p.id }); else if (s !== 'connecting') void connect(p.id) }
          return (
            <g key={p.id} role="button" tabIndex={0} aria-label={`${p.name}, ${CONNECTION[s]}`} className="tree" onClick={go} onKeyDown={(e) => { if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); go() } }}>
              <title>{`${p.name} (${envLabel(p)}), ${CONNECTION[s]}. ${live ? 'Klik buat tab SQL baru' : 'Klik buat menyambung'}`}</title>
              <rect x={t.x - step / 2} y={60} width={step} height={166} fill="transparent" />
              <Palm {...t} fruits={live ? 5 : 0} idle={!live} delay={i * 0.25} />
              <text x={t.x} y={212} textAnchor="middle" fill="var(--fg)" fontWeight={live ? 600 : 400}>{p.name.length > step / 8 ? p.name.slice(0, Math.floor(step / 8) - 1) + '…' : p.name}</text>
            </g>
          )
        })}
        {trees.length < TREES && (
          <g role="button" tabIndex={0} aria-label="Tanam koneksi baru" className="tree" onClick={() => set({ editing: {} })} onKeyDown={(e) => { if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); set({ editing: {} }) } }}>
            <rect x={last.x - step / 2} y={120} width={step} height={106} fill="transparent" /><Seedling x={last.x} y={last.y + 2} />
            <text x={last.x} y={212} textAnchor="middle" fill="var(--fg)">{trees.length ? 'Tanam lagi' : 'Tanam koneksi pertama'}</text>
          </g>)}
      </svg>
      {profiles.length > TREES && <p className="absolute left-3 top-2 text-muted">{profiles.length - TREES} koneksi lagi ada di panel kiri</p>}
    </div>
  )
}

/** Statements per day. Every bar has its number, so colour and hover are not needed to read it. */
function Week({ days }: { days: Day[] }) {
  const most = Math.max(1, ...days.map((d) => d.count))
  const total = days.reduce((n, d) => n + d.count, 0)
  if (!total) return <p className="text-muted">Belum ada query minggu ini. Jalankan satu, nanti grafiknya mulai tumbuh.</p>
  return (
    <ol className="flex items-end gap-1.5 h-28" aria-label="Query per hari">
      {days.map((d, i) => {
        const date = new Date(d.start), name = date.toLocaleDateString('id-ID', { weekday: 'long', day: 'numeric', month: 'long' })
        return (
          <li key={d.start} className="flex-1 h-full flex flex-col justify-end items-center gap-1" title={`${i === 6 ? 'Hari ini, ' : ''}${name}: ${d.count.toLocaleString('id-ID')} query${d.failed ? `, ${d.failed.toLocaleString('id-ID')} gagal` : ''}`} aria-label={`${name}: ${d.count} query, ${d.failed} gagal`}>
            <span className={`text-xs tabular-nums ${i === 6 ? 'font-semibold' : 'text-muted'}`}>{d.count > 9999 ? Math.round(d.count / 1000) + 'rb' : d.count || ''}</span>
            <span className="w-full max-w-7 rounded-t" style={{ height: d.count ? `${Math.max(4, (d.count / most) * 68)}%` : 1, background: d.count ? 'var(--accent)' : 'var(--line)' }} />
            <span className={`text-xs ${i === 6 ? 'font-semibold' : 'text-muted'}`}>{date.toLocaleDateString('id-ID', { weekday: 'short' })}</span>
          </li>
        )
      })}
    </ol>
  )
}

const Row = ({ icon, label, note, run }: { icon: ReactNode; label: string; note: string; run: () => void }) => (
  <button className="flex items-center gap-2 h-7 px-1.5 -mx-1.5 rounded text-left hover:bg-hover min-w-0" title={`${label}, ${note}`} onClick={run}>
    <span className="text-accent shrink-0">{icon}</span><span className="truncate">{label}</span><span className="ml-auto pl-2 text-muted text-xs truncate shrink-0 max-w-[45%]">{note}</span></button>
)

export function Dashboard() {
  const now = useNow()
  const profiles = useApp((s) => s.profiles)
  const recent = useApp((s) => s.settings.recentObjects), favorites = useApp((s) => s.settings.favorites)
  const [days, setDays] = useState<Day[] | null>(null)
  const [saved, setSaved] = useState<SavedQuery[]>([])
  const date = now.toDateString()
  useEffect(() => {
    let live = true
    const load = () => void api.activity(week(new Date()).map((d) => d.toISOString())).then((d) => { if (live) setDays(d) }, showError)
    load()
    api.savedQueries().then((q) => { if (live) setSaved(q) }, showError)
    const off = on('history', load)
    return () => { live = false; off() }
  }, [date])
  const none = profiles.length === 0
  const nameOf = (id: string) => profiles.find((p) => p.id === id)?.name
  const marks = [...favorites, ...recent.filter((r) => !favorites.some((f) => f.profileId === r.profileId && JSON.stringify(f.ref) === JSON.stringify(r.ref)))].filter((m) => nameOf(m.profileId)).slice(0, 5)
  const today = days?.[6]
  return (
    <div className="h-full overflow-auto bg-bg"><div className="max-w-4xl mx-auto p-5 flex flex-col gap-4">
      <header className="flex items-end gap-3 flex-wrap">
        <div className="flex-1 min-w-64">
          <h1 className="text-xl font-semibold">{greeting(now.getHours())}, Juragan!</h1>
          <p className="text-muted">{none ? 'Kebunnya masih kosong. Yuk, tanam koneksi pertama ke MySQL, MariaDB, atau SQL Server.' : today ? harvest(today.count, today.failed) : ' '}</p>
        </div>
        <div className="flex gap-2 flex-wrap">
          {none ? <button className="btn btn-primary" onClick={() => set({ editing: {} })}><Plus size={14} />Koneksi baru</button> : <button className="btn btn-primary" onClick={() => composeQuery()}><Sprout size={14} />Rakit query</button>}
          <button className="btn" onClick={() => void newSql()}><FilePlus2 size={14} />Tab SQL baru</button><button className="btn" onClick={() => openFile()}><FolderOpen size={14} />Buka file SQL</button>
        </div>
      </header>
      <Grove profiles={profiles} hour={now.getHours()} />
      {!none && <div className="grid gap-4" style={{ gridTemplateColumns: 'repeat(auto-fit, minmax(210px, 1fr))' }}>
        <Card title="Panen 7 hari" note="query yang jalan">{days && <Week days={days} />}</Card>
        <Card title="Pohon langganan" note="tabel">
          {marks.length ? <div className="flex flex-col">{marks.map((m) => <Row key={m.profileId + JSON.stringify(m.ref)} icon={<Table2 size={14} />} label={m.ref.name} note={nameOf(m.profileId)!} run={() => void openMark(m).catch(showError)} />)}</div>
            : <p className="text-muted">Tabel yang kamu buka atau jadikan favorit muncul di sini.</p>}</Card>
        <Card title="Gudang" note="query tersimpan">
          {saved.length ? <div className="flex flex-col">{saved.slice(0, 5).map((q) => <Row key={q.id} icon={<BookMarked size={14} />} label={q.title} note={new Date(q.updated).toLocaleDateString('id-ID', { day: 'numeric', month: 'short' })} run={() => void newSql({ text: q.sql, title: q.title })} />)}
            {saved.length > 5 && <button className="text-left text-accent h-7" onClick={() => openTool({ kind: 'saved' })}>Lihat semua ({saved.length})</button>}</div>
            : <p className="text-muted">Gudangnya kosong. Query yang kamu simpan lewat menu Query muncul di sini.</p>}</Card>
      </div>}
      <p className="text-muted"><strong className="text-fg">Kata mandor:</strong> {tip(now)}</p>
    </div></div>
  )
}
