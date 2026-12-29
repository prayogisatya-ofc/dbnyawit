// Drawn by design/logo/work/final.py: the full mark, and the simpler cut for 32 px and below.
const FULL = ['M128 88Q104 48 128 8Q152 48 128 88ZM138.2 90Q143.1 12.6 219.4 26.6Q182.5 63 138.2 90ZM117.8 90Q112.9 12.6 36.6 26.6Q73.5 63 117.8 90ZM140.9 99.8Q199.9 49.5 242.9 114.1Q191 112.9 140.9 99.8ZM115.1 99.8Q56.1 49.5 13.1 114.1Q65 112.9 115.1 99.8Z', 'M88 121A40 13 0 0 0 168 121V141A40 13 0 0 1 88 141ZM84 161A44 14 0 0 0 172 161V182A44 14 0 0 1 84 182ZM80 202A48 15 0 0 0 176 202V225A48 15 0 0 1 80 225Z']
const SMALL = ['M136.6 101Q113.4 10.5 206.8 11.1Q174.9 58.5 136.6 101ZM119.4 101Q142.6 10.5 49.2 11.1Q81.1 58.5 119.4 101ZM142 111Q193.7 33.2 255.7 103.1Q199.1 111 142 111ZM114 111Q62.3 33.2 0.3 103.1Q56.9 111 114 111Z', 'M76 134A52 14 0 0 0 180 134V168A52 14 0 0 1 76 168ZM70 194A58 16 0 0 0 186 194V226A58 16 0 0 1 70 226Z']

/** The leaves of the full mark, on its 256 grid. */
export const CROWN = FULL[0]!

export function Logo({ size }: { size: number }) {
  const [fronds, trunk] = size > 32 ? FULL : SMALL
  return <svg viewBox="0 0 256 256" width={size} height={size} className="shrink-0" aria-hidden><path d={fronds} fill="var(--accent)" /><path d={trunk} fill="var(--fruit)" /></svg>
}
