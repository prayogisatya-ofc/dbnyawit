import { Component, type ReactNode } from 'react'

/** Keeps a drawing error inside one tab or window, so that other work stays reachable. */
export class Boundary extends Component<{ name: string; onClose?: () => void; children: ReactNode }, { error: string }> {
  override state = { error: '' }
  static getDerivedStateFromError(e: unknown) { return { error: e instanceof Error ? e.message : String(e) } }
  override render() {
    if (!this.state.error) return this.props.children
    const { name, onClose } = this.props
    return (
      <div role="alert" className={onClose ? 'fixed inset-0 z-40 grid place-items-center bg-black/40' : 'p-6'}>
        <div className="max-w-lg p-4 bg-panel border border-line rounded-md">
          <p className="font-semibold">{name} could not be shown</p>
          <p className="text-danger select-text my-2 break-words">{this.state.error}</p>
          <p className="text-muted mb-3">This is a fault in DBNyawit. Your other tabs are not affected.</p>
          <button className="btn" onClick={() => { this.setState({ error: '' }); onClose?.() }}>{onClose ? 'Close' : 'Try again'}</button>
        </div>
      </div>
    )
  }
}
