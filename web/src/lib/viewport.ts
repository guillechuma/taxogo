import { createViewport, definePrimitive, live } from '@ui-sdk/core'
import { createParts } from '@ui-sdk/svelte/primitive'

const map = definePrimitive({
  name: 'branch-map',
  state: () => ({ viewport: { x: 0, y: 0, zoom: 1 } }),
  live: ['viewport'],
  api: (context) => ({
    camera: createViewport(context, {
      key: 'viewport',
      surface: () => context.element('frame'),
      minZoom: () => 0.35,
      maxZoom: () => 4,
    }),
  }),
  slots: (slot) => ({
    frame: slot({
      attrs: () => ({ tabindex: '0' }),
      bind: (el, { api }) => {
        const follow = () => {
          const label = el.querySelector<HTMLButtonElement>('.picked .name')
          if (label) api.camera.reveal(api.camera.rectOf(label), { padding: 25 })
        }
        const locate = () => {
          const label = el.querySelector<HTMLButtonElement>('.picked .name')
          if (label && api.camera.get().zoom < 0.7)
            api.camera.fit(api.camera.rectOf(label), { padding: 24 })
          else follow()
        }
        const fit = () => {
          const nodes = [...el.querySelectorAll<HTMLButtonElement>('.name')].map((node) =>
            api.camera.rectOf(node),
          )
          if (!nodes.length) return
          api.camera.fit(
            {
              left: Math.min(...nodes.map((n) => n.left)),
              right: Math.max(...nodes.map((n) => n.right)),
              top: Math.min(...nodes.map((n) => n.top)),
              bottom: Math.max(...nodes.map((n) => n.bottom)),
            },
            { padding: { top: 10, left: 12, right: 12, bottom: 45 } },
          )
          follow()
        }
        el.addEventListener('locate-node', locate)
        el.addEventListener('fit-tree', fit)
        el.addEventListener('follow-selection', follow)
        return () => {
          el.removeEventListener('follow-selection', follow)
          el.removeEventListener('locate-node', locate)
          el.removeEventListener('fit-tree', fit)
        }
      },
      on: {
        wheel: (e, { api }) => api.camera.wheel(e),
        pointerdown: (e, { api, el }) => {
          if (e.target === el) api.camera.pointerdown(e)
        },
        keydown: (e, { api }) => api.camera.keydown(e),
        focusin: (e, { api }) => {
          if (e.target instanceof HTMLButtonElement)
            api.camera.reveal(api.camera.rectOf(e.target), { padding: 20 })
        },
      },
    }),
    world: slot({
      live: live((state, { api }) => ({
        style: api.camera.style(state),
        'data-detail':
          state.viewport.zoom >= 1.2 ? 'close' : state.viewport.zoom < 0.7 ? 'far' : 'normal',
      })),
    }),
    plus: slot({ on: { click: (_, { api }) => api.camera.zoomBy(1.25) } }),
    minus: slot({ on: { click: (_, { api }) => api.camera.zoomBy(0.8) } }),
    reset: slot({ on: { click: (_, { api }) => api.camera.setViewport({ x: 0, y: 0, zoom: 1 }) } }),
  }),
})
export const { Root, Frame, World, Plus, Minus, Reset } = createParts(map, {
  frame: 'div',
  world: 'div',
  plus: 'button',
  minus: 'button',
  reset: 'button',
})
