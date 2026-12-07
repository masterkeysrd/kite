export const platforms = ['Terminal', 'GFX'] as const

export type Platform = (typeof platforms)[number]

export const platformRoles = ['quickstart', 'elements', 'styling', 'hooks', 'host', 'testing'] as const

export type PlatformRole = (typeof platformRoles)[number]

export const platformPages: Record<Platform, Record<PlatformRole, string>> = {
  Terminal: {
    quickstart: 'getting-started/quickstart',
    elements: 'term/elements',
    styling: 'term/styling',
    hooks: 'term/hooks',
    host: 'term/backends-and-terminal',
    testing: 'term/testing',
  },
  GFX: {
    quickstart: 'getting-started/gfx',
    elements: 'gfx/elements',
    styling: 'gfx/styling',
    hooks: 'gfx/hooks',
    host: 'gfx/services',
    testing: 'gfx/testing',
  },
}
