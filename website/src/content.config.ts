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
    `${guides}{getting-started,platforms,core,term,gfx,kitex,ecosystem,tooling,examples,architecture}/*.md`,
    `${guides}examples/*/*.md`,
  ],
  generateId: ({ entry }) => entry.replaceAll('\\', '/').replace(/^(?:website\/src\/content\/docs|docs)\//, '').replace(/\.mdx?$/, '').replace(/\/index$/, ''),
})

export const collections = { docs: defineCollection({ loader, schema: docsSchema({ extend: z.object({ platforms: z.array(z.enum(platforms)).optional() }) }) }) }
