export const platforms = ['Terminal', 'GFX'] as const

export type Platform = (typeof platforms)[number]

export const platformRoles = ['quickstart', 'elements', 'styling', 'host', 'testing'] as const

export type PlatformRole = (typeof platformRoles)[number]

export const platformPages: Record<Platform, Record<PlatformRole, string>> = {
  Terminal: {
    quickstart: 'getting-started/quickstart',
    elements: 'core/elements',
    styling: 'core/styling',
    host: 'core/backends-and-terminal',
    testing: 'tooling/testing',
  },
  GFX: {
    quickstart: 'getting-started/gfx',
    elements: 'gfx/widgets',
    styling: 'gfx/styling',
    host: 'gfx/services',
    testing: 'gfx/testing',
  },
}
