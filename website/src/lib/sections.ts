export const sections = [
  { label: 'Learn', slug: 'learn' },
  { label: 'Reference', slug: 'core/elements' },
  { label: 'Ecosystem', slug: 'ecosystem/kites' },
  { label: 'Examples', slug: 'examples' },
] as const

export function sectionFor(id: string) {
  const [group] = id.split('/')
  if (group === 'examples') return 'Examples'
  if (group === 'learn' || group === 'getting-started' || group === 'platforms') return 'Learn'
  if (group === 'ecosystem') return 'Ecosystem'
  if (['core', 'gfx', 'kitex', 'inline-cli', 'tooling', 'architecture'].includes(group)) return 'Reference'
}
