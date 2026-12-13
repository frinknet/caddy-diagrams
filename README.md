# caddy-diagrams

A Caddy v2 plugin that renders [goldmark-diagrams](https://github.com/frinknet/goldmark-diagrams)
fences into inline SVG. It serves standalone diagrams, renders markdown with
diagram support, and exposes the reference stylesheet as a standalone file or a
template helper.

Three surfaces, one renderer:

| Surface | Module ID | Use |
| --- | --- | --- |
| Handler directive | `http.handlers.diagram` | serve diagram sources, markdown, or CSS |
| Template extension | `http.handlers.templates.functions.diagram` | `{{ diagram }}`, `{{ diagramCSS }}` |
| Markdown renderer | (inside the handler) | injects the stylesheet once per page |

## Install

```sh
xcaddy build --with github.com/frinknet/caddy-diagrams
```

The repository also builds a scratch image tagged `caddy-diagrams:test` with
`./build.sh`. The image ships `www/` at `/srv/www` and starts there.

## Handler directive

```caddyfile
diagram [<matcher>] <type> [<path>] {
	root <dir>
	source <file|graphql>
	endpoint <url>
	field <field>
	header <key> <value>
	theme <auto|light|dark|neutral>
	errormode <svg_card|code_block|fail>
	timeout <duration>
	layout <dagre>
	languages <lang...>
}
```

`<type>` is one of:

- `auto` — detect the language from the file extension or source content.
- `mermaid`, `mmd`, `d2`, `plantuml`, `puml`, `dot`, `graphviz`, `chart`, `echarts` — a specific language.
- `markdown` — render a markdown document with diagram support.
- `css` — serve the reference stylesheet.
- `render` — POST endpoint: accepts diagram source in request body, returns `image/svg+xml`. Used by `diagraph` subscription clients to refresh diagrams.

`<path>` is optional. Without it, the handler matches:

- `css` at `/_diagrams/diagrams.css`
- `markdown` at `*.md`
- diagram languages at known source extensions (`.mmd`, `.mermaid`, `.d2`, `.puml`, `.plantuml`, `.dot`, `.gv`, `.graphviz`, `.chart`, `.echarts`)

With it, the handler matches that path exactly, as a prefix when it ends in `/`,
or as a glob when it contains `*`.

### GraphQL source (`diagraph` fences)

When `source graphql` is set on a `markdown` handler, `diagraph` fenced code
blocks in Markdown are resolved through a GraphQL endpoint instead of treated as
diagram source directly:

```caddyfile
diagram markdown /docs/*.md {
    source graphql
    endpoint /graphql
    field diagramName
    header Authorization "Bearer xxx"
    theme dark
    errormode svg_card
    timeout 5s
    layout dagre
    languages mermaid d2
}
```

```markdown
```diagraph
#endpoint=/graphql
#layout=LR
#format=mermaid
subscription diagramName() {
    services {
        name
        dependsOn {
            name
        }
    }
}
```
```

- Lines starting with `#` inside the fence are directives (`#endpoint`,
  `#layout`, `#format`, `#errormode`, `#timeout`).
- Everything after the last `#` line is the GraphQL operation body (`query` or
  `subscription`).
- `#endpoint` defaults to `/graphql` (local loopback). Per-fence overrides the
  Caddyfile `endpoint`.
- `query diagramName() { ... }` renders once as static SVG.
- `subscription diagramName() { ... }` renders initially, then a client script
  polls the endpoint every 5s, re-renders via `POST /_diagrams/render`, and swaps
  `figure.outerHTML` when data changes.
- The GraphQL response must return diagram source as a string — either the field
  named by `field`/`#field`, or the first string leaf under `data`.

A typical route puts the handler ahead of `file_server`:

```caddyfile
:80 {
	root * /srv/www

	handle /_diagrams/diagrams.css {
		diagram css
	}

	handle /flow.mmd {
		diagram auto
	}

	handle /page.md {
		diagram markdown
	}

	handle {
		file_server
	}
}
```

### CSS delivery

The reference stylesheet is delivered in three ways:

- **Independent file.** `diagram css` serves the raw stylesheet as `text/css`.
- **Template.** `{{ diagramCSS }}` or `{{ diagram "css" "" }}` returns a `<style>` block. Put it once in the page head.
- **Markdown.** `diagram markdown` prepends the stylesheet to the rendered HTML once, and only when a diagram is present.

Standalone diagram and markdown responses embed the stylesheet in the page, so
they render without a separate request.

## Template extension

```caddyfile
templates {
	extensions {
		diagram {
			theme dark
			errormode fail
		}
	}
}
```

Then, in a template:

```html
<head></head>
<body>
  {{ diagram "mermaid" "flowchart TD\n  A --> B" }}
  {{ diagram "auto" "digraph { a -> b }" }}
</body>
```

`{{ diagram <type> <body> }}` renders a standalone figure and embeds the
stylesheet, so no separate CSS call is needed. `auto` detects the language from
the body. `css` returns the stylesheet on its own. Every supported fence flavor
(`mermaid`, `d2`, `dot`, `graphviz`, `plantuml`, `chart`, `echarts`) renders the
body directly as that diagram type. `{{ diagramCSS }}` is optional; use it only
when you want the stylesheet separate from the figures.

## Markdown

The handler's `markdown` type renders fenced blocks in the supported languages:

````markdown
```mermaid
flowchart TD
  A --> B
```
````

The stylesheet is inserted once at the top of the response. Fences in other
languages are left as ordinary code blocks.

## Goldmark extension (caddy-templates)

When caddy-templates is used instead of Caddy's stock templates handler, the
`markdown` template function renders Markdown with Goldmark. caddy-diagrams
registers a `goldmark.extensions.diagram` module, so diagram fences render in
that processor too:

```caddyfile
templates {
	markdown {
		extension diagram {
			theme dark
			errormode fail
			timeout 10s
		}
	}
}
```

The extension is matched structurally, so no build tag or caddy-templates
import is required in caddy-diagrams; it is discovered automatically whenever
both plugins are built into the same Caddy binary. Stock Caddy never looks in
the `goldmark.extensions` namespace, so the module registers harmlessly but is
never applied without caddy-templates.

## Options

All options are available in the handler block and the template extension block:

| Option | Default | Notes |
| --- | --- | --- |
| `theme` | `auto` | `auto`, `light`, `dark`, or `neutral` |
| `errormode` | `svg_card` | `svg_card`, `code_block`, or `fail` |
| `timeout` | `5s` | per-render timeout |
| `layout` | `dagre` | only `dagre` is accepted |
| `languages` | all | restrict which fences are intercepted |
| `source` | `file` | `file` or `graphql` |
| `endpoint` | `/graphql` | GraphQL endpoint URL |
| `field` | unset | field path in response data containing diagram source |
| `header` | unset | alternating key/value pairs, repeatable |

## Build and test

All Go tooling runs in the builder container. Do not use the host toolchain.

```sh
sh test/unit.sh       # gofmt, go vet, go test
./build.sh            # build caddy-diagrams:test
sh test/e2e.sh        # run the image against the fixtures
```

The e2e suite compares response bodies byte for byte with
`test/e2e/fixtures/expected/`. Regenerate those files after an intentional
output change:

```sh
E2E_UPDATE=1 sh test/e2e.sh
```

The race detector needs cgo:

```sh
docker run --rm -v caddy-sf-mod:/mod -v "$PWD":/src -w /src \
  -e GOMODCACHE=/mod -e GOCACHE=/mod/gocache -e CGO_ENABLED=1 \
  caddy:2.11.9-builder-alpine \
  sh -c 'apk add --no-cache gcc musl-dev && go test -race -timeout=180s ./...'
```

## Renderer dependency

The renderer is the upstream
[`goldmark-diagrams`](https://github.com/frinknet/goldmark-diagrams) module,

`xcaddy` builds the plugin as a dependency, and Go ignores `replace` directives
from dependency modules, so the image build passes the same mapping explicitly:

```sh
xcaddy build \
  --with github.com/frinknet/caddy-diagrams \
  --replace github.com/frinknet/caddy-diagrams=/src \
```

To upgrade the renderer, bump the `require` version, run
`go mod tidy` in the builder container, then run `sh test/unit.sh`, `./build.sh`,
and `sh test/e2e.sh`.

## License

Apache-2.0. See `LICENSE` and `NOTICE`.
