export const sections = [
  { label: 'Learn', slug: 'learn' },
  { label: 'Reference', slug: 'core/layout' },
  { label: 'Ecosystem', slug: 'ecosystem' },
  { label: 'Examples', slug: 'examples' },
] as const

export function sectionFor(id: string) {
  const [group] = id.split('/')
  if (group === 'examples') return 'Examples'
  if (group === 'learn' || group === 'getting-started') return 'Learn'
  if (group === 'ecosystem') return 'Ecosystem'
  if (['core', 'platforms', 'term', 'gfx', 'kitex', 'tooling', 'architecture'].includes(group)) return 'Reference'
}
