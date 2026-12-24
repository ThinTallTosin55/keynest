const SMALL_WORDS = new Set(['the', 'of', 'a', 'an', 'and'])

/** "Red Dead Redemption 2" -> "RDR2", "The Witcher 3: Wild Hunt" -> "W3". */
export function monogram(title: string) {
  const main = title.split(':')[0]
  const words = main.split(/[^A-Za-z0-9']+/).filter((w) => w && !SMALL_WORDS.has(w.toLowerCase()))
  const letters = words
    .filter((w) => !/^\d+$/.test(w))
    .slice(0, 3)
    .map((w) => w[0].toUpperCase())
    .join('')
  const number = words.find((w) => /^\d+$/.test(w)) ?? ''
  return letters + number
}
