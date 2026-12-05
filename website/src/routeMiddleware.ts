import { defineRouteMiddleware } from '@astrojs/starlight/route-data'
import { sectionFor } from './lib/sections'

const reference = ['Core', 'GFX', 'Kitex', 'Inline CLI', 'Tooling', 'Architecture']
const groups = {
  Learn: ['Platforms', 'Get Started', 'Learn Kite'],
  Reference: reference,
  Ecosystem: ['Ecosystem'],
  Examples: ['Examples'],
}

export const onRequest = defineRouteMiddleware(({ locals }) => {
  const route = locals.starlightRoute
  const section = sectionFor(route.id)
  if (section) route.sidebar = route.sidebar.filter(entry => groups[section].includes(entry.label))
})
