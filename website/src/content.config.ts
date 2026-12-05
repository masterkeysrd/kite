import { defineCollection } from 'astro:content'
import { glob } from 'astro/loaders'
import { docsSchema } from '@astrojs/starlight/schema'
import { z } from 'astro/zod'
import { platforms } from './lib/platforms'

const interactive = 'website/src/content/docs/'
const guides = 'docs/'
const loader = glob({
  base: '../',
  pattern: [
    `${interactive}**/*.mdx`,
    `${guides}architecture.md`,
    `${guides}{getting-started,platforms,gfx,core,kitex,ecosystem,inline-cli,tooling,examples}/*.md`,
    `${guides}examples/*/*.md`,
  ],
  generateId: ({ entry }) => entry.replaceAll('\\', '/').replace(/^(?:website\/src\/content\/docs|docs)\//, '').replace(/\.mdx?$/, '').replace(/\/index$/, ''),
})

export const collections = { docs: defineCollection({ loader, schema: docsSchema({ extend: z.object({ platforms: z.array(z.enum(platforms)).optional() }) }) }) }
