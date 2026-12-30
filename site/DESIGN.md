# Design of the website

The gopher in the control room is the one illustrated thing. Everything around it is a quiet, precise interface.

## Rules

- **Artwork.** `static/images/room.webp` is the scene. `.art` fades it into the page: dimmed in the dark theme, bright in the light one. It appears on the homepage, Guides, Blog and the 404 page, never inside an article. Do not redraw the gopher.
- **Type.** Geist for words, Geist Mono for code, commands and names that appear in code. Weights 400, 500 and 600.
- **Colour.** Tokens sit at the top of `assets/css/base.css`, once for each theme. `--accent` marks links and the current place. Green and red belong to verdicts, and a verdict always has its word beside it.
- **Dark panels.** Code and output sit on a dark panel in both themes. Prose, tables and charts follow the theme.
- **Sections.** The homepage pairs a suite with its behavior report, then a passing change with its audit. The interactive framework comparison lives on Compare.
- **Width.** One column of 1216 px, gutters included. Text stays under 43 rem.

## Responsive

- The console, tables and panels answer to their own width with container queries, so they work wherever they stand.
- Up to 780 px of panel width the console shows one framework at a time, as two tabs.
- On phones the homepage keeps the art beside the headline and puts the report above the source. Guides and Blog show their art above the heading.
- Touch targets are at least 40 px high.
- Without JavaScript both parser runs, both cart edits and all three comparisons are visible. The navigation is open.

## Evidence

Code and output on the homepage come from `evidence/` and `assets/evidence/`. `evidence/record.sh` records them again. The build fails when a recording no longer holds a line a page shows. Never type output by hand.

## Release information

Run `site/build.sh --check` from a checkout with release tags, or use `site/build.sh server` for local development. The script picks the highest stable module tag reachable from HEAD. Set `SITE_RELEASE` to build for a specific tag. A direct Hugo build omits the release comparison.

CI reads the latest published release from GitHub. The build compares the CLI flags and Action inputs in that tag with the current tree. New names carry an Unreleased label until the next release includes them. The recordings keep the version pinned in `evidence/go.mod`.

## Pictures for links

`layouts/partials/card.html` sets each page's title beside the scene, from `assets/og/`. The project README uses `static/gopher.png`. The extension keeps its images under `vscode-gotest/static/`. Keep `static/gopher-vscode.png` available for older Marketplace listings.
