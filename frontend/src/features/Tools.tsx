import { lazy, Suspense } from 'react'
import { Boundary } from '../components/Boundary'
import { Modal } from '../components/Overlay'
import { openTool, useUi, type Tool } from '../stores/ui'
import { Diagram } from './admin/Diagram'
import { InfoTable } from './admin/InfoTable'
import { Sessions } from './admin/Sessions'
import { ComposeDialog } from './compose/ComposeDialog'
import { Palette, Saved } from './palette/Palette'
import { ImportDialog } from './transfer/ImportDialog'
import { Report } from './transfer/Report'
import { ScriptDialog } from './transfer/ScriptDialog'

const Guide = lazy(() => import('./Guide').then((m) => ({ default: m.Guide })))

export function Tools() {
  const t = useUi((s) => s.tool)
  return t && <Boundary key={t.kind} name="This window" onClose={() => openTool(null)}><Body t={t} /></Boundary>
}

function Body({ t }: { t: Tool }) {
  switch (t.kind) {
    case 'import': return <ImportDialog key={t.path} profileId={t.profileId} target={t.ref} path={t.path} />
    case 'script': return <ScriptDialog key={t.path} path={t.path} profileId={t.profileId} database={t.database} />
    case 'sessions': return <Sessions profileId={t.profileId} />
    case 'diagram': return <Diagram profileId={t.profileId} database={t.database} schema={t.schema} />
    case 'compose': return <ComposeDialog profileId={t.profileId} database={t.database} schema={t.schema} table={t.table} />
    case 'palette': return <Palette />
    case 'saved': return <Saved />
    case 'guide': return <Suspense><Guide /></Suspense>
    case 'report': return <Report t={t.transfer} />
    case 'plan': return (
      <Modal title="Perkiraan plan" width={1100} onClose={() => openTool(null)} footer={<button className="btn btn-primary" data-autofocus onClick={() => openTool(null)}>Tutup</button>}>
        <InfoTable t={t.table} label="Perkiraan plan" /><p className="text-muted mt-2">{t.table.note}</p></Modal>)
  }
}
