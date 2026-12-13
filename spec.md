# spec — caddy-diagrams plugin specification

This document is the full spec for the caddy-diagrams plugin: the `diagram`
Caddyfile directive, supported diagram types, and the `diagraph` GraphQL-backed
Markdown extension. Implement it exactly; do not trim it to match code.

## Caddyfile `diagram` directive

The `diagram` handler directive serves diagram source files as standalone SVG
documents, renders Markdown with diagram support, serves the reference stylesheet,
and renders diagram source from POST body. It is registered as an ordered HTTP
handler and sits ahead of `file_server` in the middleware chain.

### Syntax

```
diagram [<matcher>] <type> [<path>] {
    root <path>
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

- `<type>`: `auto`, `css`, `markdown`, `render`, `sse`, or a diagram language
  (`mermaid`, `d2`, `dot`, `graphviz`, `plantuml`, `chart`, `echarts`).
- `<path>`: exact path, prefix ending in `/`, or glob. When empty, the type
  decides: `css` serves `/_diagrams/diagrams.css`, `markdown` serves `*.md`,
  diagram languages serve known source extensions.
- `root`: directory diagram sources are read from. Default: `{http.vars.root}`.
- `source`: `file` (default) or `graphql`. When `graphql`, the markdown handler
  fetches diagram source from a GraphQL endpoint for `diagraph` fences.
- `endpoint`: default GraphQL endpoint URL. Relative paths resolve
  against the request origin (local loopback).
- `field`: field path in response data containing the diagram source.
  When empty, the first string leaf under `data` is used.
- `header`: alternating key/value pairs sent with each GraphQL request.
  Repeatable.
- `theme`: `auto`, `light`, `dark`, `neutral`. Default: `auto`.
- `errormode`: `svg_card`, `code_block`, `fail`. Default: `svg_card`.
- `timeout`: duration bounding each render/request. Default: `5s`.
- `layout`: `dagre`. Only supported value.
- `languages`: restricts which fence languages are intercepted. Default: all.

### Type behaviors

| Type | Behavior |
|------|----------|
| `auto` | Detects diagram language from file extension or source content. |
| `css` | Serves `/_diagrams/diagrams.css` — the reference stylesheet. |
| `markdown` | Renders a `.md` document with diagram support. Injects stylesheet once when a diagram is present. With `source graphql`, processes `diagraph` fences before rendering. |
| `render` | POST endpoint: accepts diagram source in request body, renders it as SVG, returns `image/svg+xml`. Used by subscription clients to refresh diagrams. |
| `<diagram lang>` | Serves a standalone diagram source file as an HTML document with embedded SVG. |

## Supported diagram types

Every diagram type supported by the `diagram` handler and the `diagraph` GraphQL
extension. Each type lists its fence language, aliases, source shape, and an
example.

### mermaid

Fence language: `mermaid`, `mmd`

Mermaid flowchart, sequence, class, state, entity-relationship, journey, gantt,
pie, mindmap, timeline, gitgraph, quadrant chart, XY chart, kanban, sankey,
block, packet, architecture, radar, treemap, requirement, and C4 diagrams.

mermaid
flowchart TD
    A[Start] --> B{Decision}
    B -->|Yes| C[Done]
    B -->|No| D[Retry]
    D --> B

### d2

Fence language: `d2`

D2 diagrams using the Dagre layout.

d2
user: icon: user
  label: User

server: icon: server
  label: Web Server

db: icon: database
  label: Database

user -> server: HTTPS
server -> db: SQL

### dot / graphviz

Fence language: `dot`, `graphviz`

Graphviz DOT language: directed and undirected graphs.

dot
digraph G {
    rankdir=LR
    A -> B
    B -> C
    C -> A
}

### plantuml

Fence language: `plantuml`, `puml`

PlantUML sequence, class, activity, component, deployment, and state diagrams.

plantuml
@startuml
Alice -> Bob: Hello
Bob -> Alice: Hi!
@enduml

### chart / echarts

Fence language: `chart`, `echarts`

Apache ECharts JSON configuration for bar, line, pie, scatter, and other charts.

chart
{
  "title": { "text": "Sales" },
  "xAxis": { "type": "category", "data": ["Mon", "Tue", "Wed"] },
  "yAxis": { "type": "value" },
  "series": [{ "data": [120, 200, 150], "type": "bar" }]
}

## Auto-detect

When no fence language matches a known type, the renderer inspects the source:

| Source prefix | Detected type |
|---------------|---------------|
| `@startuml` | plantuml |
| `digraph`, `graph`, `strict` | dot |
| `{` or `[` | chart |
| `flowchart`, `graph `, `sequencediagram`, etc. | mermaid |
| anything else | mermaid |

## Type restrictions

The `languages` option on the `diagram` handler restricts which fence languages
are intercepted. All other fences pass through as plain code blocks. Default:
all supported languages.

## diagraph — GraphQL-backed diagrams in Markdown

A `diagraph` fenced code block embeds a GraphQL operation (query or subscription)
whose result becomes a diagram rendered inline in the Markdown output.

### Fence syntax

A `diagraph` fence looks like:

```diagraph
#endpoint=/graphql
#layout=LR
#format=mermaid
#errormode=svg_card
#timeout=5s
subscription diagramName() {
    services {
        name
        dependsOn {
            name
        }
    }
}
```

Lines inside the fence that start with `#` are directives. They must appear before
any non-`#` line (i.e. before the GraphQL operation body). Once a non-`#` line is
seen, all remaining lines are the operation body.

- `diagraph` is the fence language. It tells the renderer to fetch diagram source
  from a GraphQL endpoint instead of treating the body as diagram source directly.
- Directives may appear in any order. Duplicate directives: last wins.
- Unknown directives are ignored.
- The fence language itself (`diagraph`) is not a diagram format; it only selects
  the GraphQL fetch path. The diagram format is set by `#format` or auto-detected
  from the GraphQL response.

### Directives

| Directive | Default | Values | Meaning |
|-----------|---------|--------|---------|
| `#endpoint` | `/graphql` | URL | GraphQL endpoint. Relative paths resolve against the request origin (local loopback). Absolute URLs reach remote backends. |
| `#layout` | unset | `LR`, `RL`, `TB`, `BT`, `dagre` | Diagram layout hint passed to the renderer. |
| `#format` | auto-detect | `mermaid`, `d2`, `dot`, `graphviz`, `plantuml`, `chart`, `echarts` | Diagram language of the source returned by GraphQL. When omitted, the renderer detects the language from the response source. |
| `#errormode` | `svg_card` | `svg_card`, `code_block`, `fail` | How invalid diagrams render. |
| `#timeout` | `5s` | duration | Duration bounding the GraphQL request. |

### Operation types

- `query diagramName() { ... }` — one-shot fetch. Caddy POSTs the query to the endpoint at render time, extracts the diagram source from the response, swaps the `diagraph` fence for a static diagram fence, and goldmark-diagrams renders it as SVG once.
- `subscription diagramName() { ... }` — live feed. The initial result is rendered as SVG; a client-side polling loop re-renders on each interval and swaps `figure.outerHTML` when data changes.

### Data shape

The GraphQL response should return diagram source as a string. The renderer looks
for it in this order:

1. The field named by `#field` (future; reserved).
2. The first string-valued leaf under `data`.

Example response:

{
  "data": {
    "diagramName": "flowchart LR\n    A[Start] --> B[End]\n"
  }
}

For subscriptions, each new publication replaces the previous source and re-renders.

### Query vs subscription lifecycle

Query mode:
1. Request arrives for `.md` page.
2. Handler scans for `diagraph` fences.
3. For each fence: POST GraphQL query to endpoint, extract source string.
4. Replace `diagraph` fence with static fence (e.g. ```mermaid) using extracted source.
5. goldmark-diagrams renders static fence to SVG inline.
6. Response sent; connection closed.

Subscription mode:
1. Request arrives for `.md` page.
2. Steps 2–4 as above for initial render.
3. HTML includes a client script that polls the GraphQL endpoint every 5s,
   re-renders the source via `POST /_diagrams/render`, and swaps
   `figure.outerHTML` when data changes.
4. Connection stays open; diagram updates live.

### Caddyfile integration

The `diagram` markdown handler gains `source graphql` mode:

```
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

The GraphQL query goes inside each `diagraph` fence body, not in the Caddyfile.
Per-fence `#endpoint` overrides the global `endpoint`. When `source` is
`file` (default), `diagraph` fences are passed through unchanged.

### Template integration

The `diagram` template function gains a `source graphql` mode so `{{ diagram }}`
can render GraphQL-backed diagrams in templates. Configuration mirrors the Caddyfile
options above, passed as JSON to the template module.

## Module IDs

- `http.handlers.diagram` — the diagram handler directive.
- `goldmark.extensions.diagram` — the goldmark extension for caddy-templates.

## Render endpoint

`POST /_diagrams/render` with diagram source in the request body returns an SVG
fragment as `image/svg+xml`. Used by subscription clients to refresh diagrams
without reloading the page.

## Spec status

Query mode is implemented. Subscription mode (client-side polling) is implemented.
Both share the fetch + extract + render path.
