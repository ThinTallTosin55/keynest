// Generated cover art: a gradient from the game's cover_hue plus a large
// monogram (SF6, RDR2). We use no real box art, to avoid copyrighted images
// (DECISIONS.md #10). The title itself is shown next to the cover, not on it.

import { monogram } from '../lib/monogram'

interface Props {
  title: string
  hue: number
  platformLabel?: string
  size?: 'card' | 'large'
}

export default function Cover({ title, hue, platformLabel, size = 'card' }: Props) {
  const style = {
    background: `radial-gradient(circle at 80% 15%, hsl(${(hue + 40) % 360} 85% 62% / 0.55), transparent 55%),
                 linear-gradient(150deg, hsl(${hue} 65% 42%), hsl(${(hue + 30) % 360} 70% 16%))`,
  }
  return (
    <div className={`cover cover-${size}`} style={style} aria-hidden="true">
      {platformLabel && <span className="cover-platform">{platformLabel}</span>}
      <span className="cover-mark">{monogram(title)}</span>
    </div>
  )
}
