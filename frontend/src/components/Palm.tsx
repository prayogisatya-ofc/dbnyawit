import { CROWN } from './Logo'

/** The palm of the logo, grown to a height: its trunk is a stack of data discs. */
export function Palm({ x, y, size = 1, discs = 5, fruits = 0, idle = false, delay = 0 }: {
  x: number; y: number; size?: number; discs?: number; fruits?: number; idle?: boolean; delay?: number
}) {
  const top = -discs * 13
  return (
    <g transform={`translate(${x},${y}) scale(${size})`} opacity={idle ? 0.42 : 1}>
      <ellipse cx={0} cy={5} rx={30} ry={5} fill="var(--fg)" opacity={0.12} />
      {Array.from({ length: discs }, (_, i) => {
        const w = 15 - (i / discs) * 5, t = -i * 13
        return <path key={i} d={`M${-w},${t - 9}a${w},4 0 0 0 ${w * 2},0v8a${w},4 0 0 1 ${-w * 2},0z`} fill="var(--fruit)" />
      })}
      <g transform={`translate(0,${top + 2})`}><g className="sway" style={{ animationDelay: `${delay}s` }}>
        <path transform="translate(-68,-55) scale(.53)" d={CROWN} fill="var(--accent)" />
        {Array.from({ length: Math.min(fruits, 7) }, (_, i) => {
          const [cx, cy] = [[-7, 3], [7, 3], [0, 6], [-13, -1], [13, -1], [-4, -3], [4, -3]][i]!
          return <circle key={i} cx={cx} cy={cy} r={4.6} fill="var(--fruit)" stroke="var(--panel)" strokeWidth={1.4} />
        })}
      </g></g>
    </g>
  )
}

/** A seedling: a place where a palm could stand. */
export function Seedling({ x, y, size = 1 }: { x: number; y: number; size?: number }) {
  return (
    <g transform={`translate(${x},${y}) scale(${size})`}>
      <ellipse cx={0} cy={2} rx={16} ry={4} fill="var(--fruit)" opacity={0.55} />
      <path d="M0,1V-12M0,-12Q-14,-14 -17,-27Q-3,-26 0,-12M0,-12Q14,-14 17,-27Q3,-26 0,-12" fill="var(--accent)" stroke="var(--accent)" strokeWidth={2} strokeLinejoin="round" />
    </g>
  )
}
