export const sections = [
  { label: 'Learn', slug: 'learn' },
  { label: 'Reference', slug: 'core/elements' },
  { label: 'Ecosystem', slug: 'ecosystem/kites' },
  { label: 'Examples', slug: 'tooling/examples' },
] as const

export function sectionFor(id: string) {
  const [group] = id.split('/')
  if (id === 'tooling/examples' || id.startsWith('tooling/examples/')) return 'Examples'
  if (group === 'learn' || group === 'getting-started') return 'Learn'
  if (group === 'ecosystem') return 'Ecosystem'
  if (['core', 'kitex', 'inline-cli', 'tooling', 'architecture'].includes(group)) return 'Reference'
}
