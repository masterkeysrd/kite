import { defineCollection } from 'astro:content'
import { glob } from 'astro/loaders'
import { docsSchema } from '@astrojs/starlight/schema'

const interactive = 'website/src/content/docs/'
const guides = 'docs/'
const loader = glob({
  base: '../',
  pattern: [
    `${interactive}**/*.mdx`,
    `${guides}architecture.md`,
    `${guides}{getting-started,core,kitex,ecosystem,inline-cli,tooling}/*.md`,
    `${guides}tooling/examples/*.md`,
  ],
  generateId: ({ entry }) => entry.replaceAll('\\', '/').replace(/^(?:website\/src\/content\/docs|docs)\//, '').replace(/\.mdx?$/, '').replace(/\/index$/, ''),
})

export const collections = { docs: defineCollection({ loader, schema: docsSchema() }) }
