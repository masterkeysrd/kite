import { defineRouteMiddleware } from '@astrojs/starlight/route-data'
import { sectionFor } from './lib/sections'

const reference = ['Core', 'Platforms', 'Terminal', 'GFX', 'Kitex', 'Tooling', 'Architecture']
const groups = {
  Learn: ['Learn Kite', 'Get Started'],
  Reference: reference,
  Ecosystem: ['Ecosystem'],
  Examples: ['Examples'],
}

export const onRequest = defineRouteMiddleware(({ locals }) => {
  const route = locals.starlightRoute
  const section = sectionFor(route.id)
  if (section) route.sidebar = route.sidebar.filter(entry => groups[section].includes(entry.label))
})
