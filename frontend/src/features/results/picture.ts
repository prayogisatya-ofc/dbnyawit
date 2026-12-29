import { CROWN } from '../../components/Logo'

/** Draws rows as a picture for a chat. Always in light colours, whatever the theme. */
export interface Table { title: string; columns: { name: string; right: boolean }[]; rows: (string | null)[][]; note: string }

export const MAX_ROWS = 50
export const MAX_COLS = 12
const PAD = 12, ROW = 30, HEAD = 34, MAX_W = 300, SCALE = 2
const FONT = "system-ui, 'Segoe UI', Ubuntu, sans-serif"

/** One line, without control characters. Values are never rounded or reformatted. */
export const oneLine = (v: string | null) => (v === null ? '–' : v.replace(/[\r\n\t]+/g, ' ').trim())

/** The longest beginning that fits, with an ellipsis when something is missing. */
export function fit(text: string, width: number, measure: (s: string) => number): string {
  if (measure(text) <= width) return text
  const c = [...text.slice(0, 400)]
  let lo = 0, hi = c.length
  while (lo < hi) {
    const mid = Math.ceil((lo + hi) / 2)
    if (measure(c.slice(0, mid).join('') + '…') <= width) lo = mid
    else hi = mid - 1
  }
  return c.slice(0, lo).join('').trimEnd() + '…'
}

export function draw(canvas: HTMLCanvasElement, t: Table): void {
  const g = canvas.getContext('2d')!
  const body = `15px ${FONT}`, bold = `600 15px ${FONT}`
  const measure = (font: string) => (s: string) => { g.font = font; return g.measureText(s).width }
  const cells = t.rows.map((r) => r.map(oneLine))
  const widths = t.columns.map((c, i) => Math.ceil(Math.min(MAX_W, Math.max(28, measure(bold)(c.name.slice(0, 200)), ...cells.map((r) => measure(body)((r[i] ?? '').slice(0, 200)))))) + PAD * 2)
  const w = Math.max(260, widths.reduce((a, b) => a + b, 0)), top = t.title ? 46 : 0
  const spare = (w - widths.reduce((a, b) => a + b, 0)) / widths.length
  const h = top + HEAD + ROW * cells.length + 32
  canvas.width = w * SCALE
  canvas.height = h * SCALE
  g.scale(SCALE, SCALE)
  g.textBaseline = 'middle'
  g.fillStyle = '#ffffff'
  g.fillRect(0, 0, w, h)
  if (t.title) {
    g.save()
    g.translate(PAD, 11)
    g.scale(0.17, 0.17)
    g.translate(0, 10)
    g.fillStyle = '#0b5a3e'
    g.fill(new Path2D(CROWN))
    g.restore()
    g.fillStyle = '#f0701f'
    g.fillRect(PAD + 17, 32, 10, 4)
    g.fillStyle = '#14241c'
    const f = `600 18px ${FONT}`, text = fit(t.title, w - PAD * 2 - 52, measure(f))
    g.font = f
    g.fillText(text, PAD + 52, 24)
  }
  g.fillStyle = '#0b5a3e'
  g.fillRect(0, top, w, HEAD)
  const line = (y: number, height: number, font: string, value: (i: number) => string, colour: (i: number) => string) => {
    let x = 0
    t.columns.forEach((c, i) => {
      const cw = widths[i]! + spare, text = fit(value(i), cw - PAD * 2 + 0.5, measure(font))
      g.font = font
      g.fillStyle = colour(i)
      g.textAlign = c.right ? 'right' : 'left'
      g.fillText(text, c.right ? x + cw - PAD : x + PAD, y + height / 2 + 1)
      x += cw
    })
    g.textAlign = 'left'
  }
  line(top, HEAD, bold, (i) => t.columns[i]!.name, () => '#ffffff')
  cells.forEach((r, k) => {
    const y = top + HEAD + k * ROW
    if (k % 2) { g.fillStyle = '#eef6f1'; g.fillRect(0, y, w, ROW) }
    line(y, ROW, body, (i) => r[i] ?? '', (i) => (t.rows[k]![i] === null ? '#7b8b83' : '#14241c'))
  })
  g.fillStyle = '#506359'
  g.font = `12px ${FONT}`
  g.fillText(t.note, PAD, h - 15)
}

/** The PNG as base64. Not toBlob: Chromium, so WebView2 too, encodes that when idle, up to 6 seconds later. */
export const toPng = (canvas: HTMLCanvasElement) => canvas.toDataURL('image/png').split(',')[1]!
export const toBlob = (base64: string) => new Blob([Uint8Array.from(atob(base64), (c) => c.charCodeAt(0))], { type: 'image/png' })
