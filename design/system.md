# Centro de estudiantes · incumbent digital system

Source for all digital rules: `web/src/styles.css`. OS light/dark by default; the pinned theme overrides it. This is an inventory, not a proposed palette.

## Colors

| Token | Value | Use | Source |
| --- | --- | --- | --- |
| `--page` | `light-dark(#fafafa, #0a0a0a)` | Canvas | `web/src/styles.css` |
| `--surface` | `light-dark(#ffffff, #141414)` | Panel | `web/src/styles.css` |
| `--surface-2` | `light-dark(#f4f4f5, #1f1f1f)` | Hover | `web/src/styles.css` |
| `--border` | `light-dark(#e7e7e7, #2a2a2a)` | Dividers | `web/src/styles.css` |
| `--input-border` | `light-dark(#8c8c8c, #737373)` | Field outline | `web/src/styles.css` |
| `--text` | `light-dark(#0a0a0a, #ededed)` | Body | `web/src/styles.css` |
| `--muted` | `light-dark(#6b6b6b, #a1a1a1)` | Secondary copy | `web/src/styles.css` |
| `--primary` | `light-dark(#0a0a0a, #ededed)` | Main action | `web/src/styles.css` |
| `--on-primary` | `light-dark(#ffffff, #0a0a0a)` | Main action label | `web/src/styles.css` |
| `--accent` | `light-dark(#2563eb, #60a5fa)` | Links and focus | `web/src/styles.css` |
| `--danger` | `light-dark(#b42318, #fda29b)` | Error | `web/src/styles.css` |
| `--danger-bg` | `light-dark(#fef3f2, #2a1211)` | Error fill | `web/src/styles.css` |
| `--ok` | `light-dark(#157f3d, #75e0a7)` | Success | `web/src/styles.css` |
| `--ok-bg` | `light-dark(#effaf3, #0d2116)` | Success fill | `web/src/styles.css` |
| `--backdrop` | `rgb(0 0 0 / 0.5)` | Dialog veil | `web/src/styles.css` |

## Typography

| Token | Value | Use | Source |
| --- | --- | --- | --- |
| `--font-sans` | `"Geist Variable", system-ui, -apple-system, "Segoe UI", Roboto, sans-serif` | Headings and body | `web/src/styles.css` |
| `--font-mono` | `"Geist Mono Variable", ui-monospace, "SFMono-Regular", Menlo, monospace` | Data and labels | `web/src/styles.css` |

H1 1.625rem/1.2 at 600, H2 1rem at 600, body 1rem/1.5, buttons 0.9375rem at 500, small 0.8125rem. The offline board uses system fallbacks only.

## Spacing and layout

| Token | Value | Use | Source |
| --- | --- | --- | --- |
| `--sidebar` | `15rem` | Desktop navigation | `web/src/styles.css` |
| `--drawer-width` | `min(18rem, 85dvw, 100dvw - 24px)` | Mobile drawer | `web/src/styles.css` |

Button gap 0.5rem, padding 0.5rem 1rem, minimum height 2.75rem.

## Radius

| Token | Value | Use | Source |
| --- | --- | --- | --- |
| `--radius` | `10px` | Buttons | `web/src/styles.css` |
| `--radius-sm` | `8px` | Compact controls | `web/src/styles.css` |

## Shadows

| Token | Value | Use | Source |
| --- | --- | --- | --- |
| `--shadow` | `0 1px 2px light-dark(rgb(0 0 0 / 0.04), rgb(0 0 0 / 0.4)), 0 8px 24px light-dark(rgb(0 0 0 / 0.04), transparent)` | Elevated panels | `web/src/styles.css` |

Secondary button: `0 1px 1px rgb(0 0 0 / 0.03)`.

## Motion

| Token | Value | Use | Source |
| --- | --- | --- | --- |
| `--ease-out` | `cubic-bezier(0.23, 1, 0.32, 1)` | Press curve | `web/src/styles.css` |
| `--drawer-backdrop` | `0` | Drawer opacity from 0 to 1 | `web/src/styles.css` |

Press scales to 0.97 with 160ms easing; colors use 150ms ease. Drawer fade is linear and scroll driven. No stagger. Reduced motion removes press transforms and drawer animation, retaining color feedback.

## Components

Use high contrast for the main action, an outlined surface for secondary actions and a 2px accent outline with 2px offset for keyboard focus. Pair status colors with text. Keep fields labeled and distinguish input borders from panel borders.

## Campaign only

| Token | Value | Use | Source |
| --- | --- | --- | --- |
| `--edge` | `5.4vw` | Stage inset | `presentacion/entre-gestiones/stage.css`, `presentacion/la-voz-prestada/stage.css` |
| `--ink` | `color-mix(in srgb, var(--accent), white 60%)` | Stage tint (contextual accent) | `presentacion/entre-gestiones/stage.css`, `presentacion/la-voz-prestada/stage.css` |
| `--mono` | `'SFMono-Regular', Consolas, 'Liberation Mono', monospace` | Captions | `presentacion/entre-gestiones/stage.css`, `presentacion/la-voz-prestada/stage.css` |

Both stage stylesheets (paths relative to the original checkout) pair Georgia headlines in `#fff2d7` with a `#08080a` backdrop. Keep these presentation choices separate from the digital action and status palette.
