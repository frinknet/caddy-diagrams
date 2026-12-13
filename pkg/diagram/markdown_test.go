package diagram

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestRenderMarkdownInjectsCSSOnce(t *testing.T) {
	src := "# Title\n\n```mermaid\nflowchart TD\n  A --> B\n```\n"
	out, err := RenderMarkdown(context.Background(), src)
	if err != nil {
		t.Fatalf("RenderMarkdown() error = %v", err)
	}
	if !strings.Contains(out, "svg-diagram") {
		t.Fatalf("rendered output does not contain a diagram: %s", out)
	}
	if strings.Count(out, "<style>") != 1 {
		t.Fatalf("expected exactly one <style> block, got %d", strings.Count(out, "<style>"))
	}
	if !strings.HasPrefix(out, "<style>") {
		t.Fatalf("expected the stylesheet at the beginning, got: %.40s", out)
	}
}

func TestRenderMarkdownWithoutDiagramHasNoCSS(t *testing.T) {
	out, err := RenderMarkdown(context.Background(), "# Title\n\nplain paragraph\n")
	if err != nil {
		t.Fatalf("RenderMarkdown() error = %v", err)
	}
	if strings.Contains(out, "<style>") {
		t.Fatalf("expected no stylesheet without a diagram, got: %s", out)
	}
}

func TestHasDiagram(t *testing.T) {
	if !HasDiagram(`<figure class="svg-diagram">`) {
		t.Error("HasDiagram() = false, want true")
	}
	if HasDiagram(`<p>plain</p>`) {
		t.Error("HasDiagram() = true, want false")
	}
}

func TestParseDiagraphFence(t *testing.T) {
	for _, tt := range []struct {
		name string
		body string
		gql  *GraphQLSource
		want struct {
			endpoint string
			format   string
			query    string
		}
		wantErr bool
	}{
		{
			name: "query with directives",
			body: `#endpoint=https://api.example.com/graphql
#format=mermaid
query diagramName() {
    services { name }
}`,
			gql: &GraphQLSource{},
			want: struct {
				endpoint string
				format   string
				query    string
			}{
				endpoint: "https://api.example.com/graphql",
				format:   "mermaid",
				query:    "query diagramName() {\n    services { name }\n}",
			},
		},
		{
			name: "uses defaults from gql config",
			body: "query diagramName() { services { name } }",
			gql:  &GraphQLSource{Endpoint: "/graphql", Query: "query default { foo }"},
			want: struct {
				endpoint string
				format   string
				query    string
			}{
				endpoint: "/graphql",
				format:   "",
				query:    "query diagramName() { services { name } }",
			},
		},
		{
			name:    "no query provided",
			body:    "#endpoint=/graphql\n",
			gql:     &GraphQLSource{},
			wantErr: true,
		},
		{
			name: "default endpoint from gql config",
			body: `#format=d2
subscription diagramName() {
    services { name }
}`,
			gql: &GraphQLSource{Endpoint: "/graphql"},
			want: struct {
				endpoint string
				format   string
				query    string
			}{
				endpoint: "/graphql",
				format:   "d2",
				query:    "subscription diagramName() {\n    services { name }\n}",
			},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			endpoint, format, query, err := parseDiagraphFence(tt.body, tt.gql)
			if tt.wantErr {
				if err == nil {
					t.Fatal("parseDiagraphFence() expected an error")
				}
				return
			}
			if err != nil {
				t.Fatalf("parseDiagraphFence() error = %v", err)
			}
			if endpoint != tt.want.endpoint {
				t.Errorf("endpoint = %q, want %q", endpoint, tt.want.endpoint)
			}
			if format != tt.want.format {
				t.Errorf("format = %q, want %q", format, tt.want.format)
			}
			if query != tt.want.query {
				t.Errorf("query = %q, want %q", query, tt.want.query)
			}
		})
	}
}

func TestDetectDiagramFormat(t *testing.T) {
	for _, tt := range []struct {
		name string
		in   string
		want string
	}{
		{"plantuml", "@startuml\nAlice --> Bob\n@enduml", "plantuml"},
		{"dot", "digraph G { A -> B }", "dot"},
		{"graph", "graph G { A -- B }", "dot"},
		{"strict", "strict graph G { A -- B }", "dot"},
		{"chart json", `{ "title": { "text": "Sales" } }`, "chart"},
		{"chart array", `[{ "data": [1] }]`, "chart"},
		{"mermaid flowchart", "flowchart TD\n  A --> B\n", "mermaid"},
		{"mermaid sequence", "sequenceDiagram\n    A->>B: Hello\n", "mermaid"},
		{"unknown defaults to mermaid", "just some random text", "mermaid"},
		{"empty defaults to mermaid", "", "mermaid"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got := DetectDiagramFormat(tt.in)
			if got != tt.want {
				t.Errorf("DetectDiagramFormat(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestProcessDiagraphFencesNoDiagraph(t *testing.T) {
	src := "# Title\n\nplain paragraph\n"
	out, _, err := processDiagraphFences(context.Background(), src, nil)
	if err != nil {
		t.Fatalf("processDiagraphFences() error = %v", err)
	}
	if out != src {
		t.Errorf("output = %q, want %q", out, src)
	}
}

func TestProcessDiagraphFencesWithGraphQLSource(t *testing.T) {
	gql := &GraphQLSource{
		Endpoint: "/graphql",
		Timeout:  5 * time.Second,
	}

	src := "# Page\n\n```diagraph\n#format=mermaid\nquery diagramName() {\n    services { name }\n}\n```\n"
	_, subs, err := processDiagraphFences(context.Background(), src, gql)
	if err == nil {
		t.Fatal("expected error when GraphQL endpoint is unreachable")
	}
	if !strings.Contains(err.Error(), "graphql") {
		t.Errorf("expected graphql error, got: %v", err)
	}
	if subs != nil {
		t.Errorf("expected no subscriptions on error, got %d", len(subs))
	}
}
