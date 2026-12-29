import { useCallback, useEffect, useState } from 'react'
import { api, type InfoTable as T } from '../../bindings/api'
import { Modal } from '../../components/Overlay'
import { errorText, useApp } from '../../stores/app'
import { openTool } from '../../stores/ui'
import { InfoTable } from './InfoTable'

export function Sessions({ profileId }: { profileId: string }) {
  const name = useApp((s) => s.profiles.find((p) => p.id === profileId)?.name)
  const info = useApp((s) => s.conns[profileId]?.info)
  const [t, setT] = useState<T | null>(null)
  const [error, setError] = useState('')
  const [at, setAt] = useState('')
  const [every, setEvery] = useState(0)
  const load = useCallback(() => api.serverSessions(profileId).then((x) => { setT(x); setError(''); setAt(new Date().toLocaleTimeString('id-ID')) }, (e) => { setError(errorText(e)); setEvery(0) }), [profileId])
  useEffect(() => { void load() }, [load])
  useEffect(() => {
    if (!every) return
    let on = true, timer = 0
    const next = () => { timer = window.setTimeout(() => void load().then(() => { if (on) next() }), every * 1000) }
    next()
    return () => { on = false; clearTimeout(timer) }
  }, [every, load])
  return (
    <Modal title={`Sesi di ${name}`} width={1180} onClose={() => openTool(null)} footer={<button className="btn btn-primary" data-autofocus onClick={() => openTool(null)}>Tutup</button>}>
      <div className="flex items-center gap-3 mb-3"><button className="btn" onClick={() => void load()}>Refresh</button>
        <label className="flex items-center gap-2">Tiap <select className="field w-28" value={every} onChange={(e) => setEvery(Number(e.target.value))}><option value={0}>(manual)</option><option value={5}>5 detik</option><option value={15}>15 detik</option><option value={60}>60 detik</option></select></label>
        <span className="text-muted">{t && `${t.rows.length} sesi per pukul ${at}. `}{info && `${info.product} ${info.version}, masuk sebagai ${info.user}`}</span></div>
      {error && <p className="text-danger mb-3 select-text">{error}</p>}
      {t && <InfoTable t={t} label="Sesi server" />}
      {t && <p className="text-muted mt-2">{t.note}</p>}
    </Modal>
  )
}
