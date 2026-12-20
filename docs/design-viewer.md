# Design Viewer workflow

How UI design for this app is reviewed and kept in sync. This replaces
the old Figma flow (Starter plan MCP limits made it unusable).

## Setup

- Designs are [OpenPencil](https://openpencil.dev) `.fig` files, edited
  headlessly by the AI agent with `@open-pencil/cli` (v0.18.0):
  - HTML to `.fig`: `openpencil import`
  - Edit in place: `openpencil eval <file.fig> --write --json -c '<JS>'`
    (JS uses the Figma plugin API)
  - Preview/export: `openpencil export <file.fig> -f png -s 2`
    (also html, jsx, tailwind-jsx, react, vue, svg, pdf, spec, md)
  - Inspect: `openpencil tree|info|find|node`
- A private **Design Viewer** Space renders the frames Figma-style:
  frame list, layers, pan/zoom/fit, tap an element, pinned comments,
  inspector. Desktop and mobile. The owner views and comments; the
  agent edits. No manual vector editing.
- Current frames (synthetic figures only): desktop dashboard, mobile
  dashboard, mobile drilldown, transaction detail (desktop + mobile),
  category year view, category trends, merchant page. The same frames
  are published in the README under `docs/images/` as SVG-wrapped PNGs
  (the push route available to the agent is text-only, so binary PNGs
  cannot be committed directly).

## Standing flow for UI features

Every feature added to the UI is mirrored in the Design Viewer, and
feature discussion starts there:

1. Discuss: owner pins change-request comments on frames in the
   Design Viewer; agent reads them back.
2. Update the `.fig` frames to match the agreed design.
3. Implement in the real Space.
4. Refresh the viewer frames and the repo images if the UI changed
   visibly.

## Rules

- Synthetic figures only in frames and repo images — never real
  finance data (see the hard rule in `AGENTS.md`).
- Recreating or extending the existing UI: read
  `docs/space-build-request.md` and `docs/current-app-brief.md` first
  and inspect the live Space. Never invent a generic template.
- HTML import can lose the page background fill; set the screen
  frame's `fills` explicitly after import.
