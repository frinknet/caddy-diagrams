package diagram

import (
	"testing"
	"time"

	"github.com/caddyserver/caddy/v2"
	"github.com/caddyserver/caddy/v2/caddyconfig/caddyfile"
)

func TestHandlerUnmarshalCaddyfile(t *testing.T) {
	for _, tt := range []struct {
		name string
		in   string
		want Handler
	}{
		{
			name: "type only",
			in:   "diagram auto",
			want: Handler{Type: "auto"},
		},
		{
			name: "type and path",
			in:   "diagram mermaid /docs/",
			want: Handler{Type: "mermaid", Path: "/docs/"},
		},
		{
			name: "block options",
			in: `diagram dot {
				theme dark
				errormode fail
				timeout 2s
				layout dagre
			}`,
			want: Handler{
				Type: "dot",
				Config: Config{
					Theme:     "dark",
					Errormode: "fail",
					Timeout:   caddy.Duration(2 * time.Second),
					Layout:    "dagre",
				},
			},
		},
		{
			name: "graphql source block options",
			in: `diagram markdown /docs/*.md {
				source graphql
				endpoint /graphql
				field diagramName
				header Authorization "Bearer xxx"
				theme dark
				errormode svg_card
				timeout 5s
				layout dagre
			}`,
			want: Handler{
				Type: "markdown",
				Path: "/docs/*.md",
				Config: Config{
					Source:    "graphql",
					Endpoint:  "/graphql",
					Field:     "diagramName",
					Headers:   []string{"Authorization", "Bearer xxx"},
					Theme:     "dark",
					Errormode: "svg_card",
					Timeout:   caddy.Duration(5 * time.Second),
					Layout:    "dagre",
				},
			},
		},
		{
			name: "sse with endpoint and layout",
			in: `diagram sse /_diagrams/stream {
				endpoint https://api.example.com/graphql
				layout dagre
			}`,
			want: Handler{
				Type: "sse",
				Path: "/_diagrams/stream",
				Config: Config{
					Endpoint: "https://api.example.com/graphql",
					Layout:   "dagre",
				},
			},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var h Handler
			if err := h.UnmarshalCaddyfile(caddyfile.NewTestDispenser(tt.in)); err != nil {
				t.Fatalf("UnmarshalCaddyfile() error = %v", err)
			}
			if h.Type != tt.want.Type {
				t.Errorf("Type = %q, want %q", h.Type, tt.want.Type)
			}
			if h.Path != tt.want.Path {
				t.Errorf("Path = %q, want %q", h.Path, tt.want.Path)
			}
			if h.Theme != tt.want.Theme {
				t.Errorf("Theme = %q, want %q", h.Theme, tt.want.Theme)
			}
			if h.Errormode != tt.want.Errormode {
				t.Errorf("Errormode = %q, want %q", h.Errormode, tt.want.Errormode)
			}
			if h.Timeout != tt.want.Timeout {
				t.Errorf("Timeout = %v, want %v", h.Timeout, tt.want.Timeout)
			}
			if h.Layout != tt.want.Layout {
				t.Errorf("Layout = %q, want %q", h.Layout, tt.want.Layout)
			}
		})
	}
}

func TestHandlerUnmarshalCaddyfileRejectsExtraArgs(t *testing.T) {
	var h Handler
	if err := h.UnmarshalCaddyfile(caddyfile.NewTestDispenser("diagram auto one two")); err == nil {
		t.Fatal("UnmarshalCaddyfile() expected an error for extra arguments")
	}
}

func TestTemplateFunctionsUnmarshalCaddyfile(t *testing.T) {
	var tf TemplateFunctions
	if err := tf.UnmarshalCaddyfile(caddyfile.NewTestDispenser(`diagram {
		theme dark
		errormode code_block
		timeout 3s
	}`)); err != nil {
		t.Fatalf("UnmarshalCaddyfile() error = %v", err)
	}
	if tf.Theme != "dark" {
		t.Errorf("Theme = %q, want dark", tf.Theme)
	}
	if tf.Errormode != "code_block" {
		t.Errorf("Errormode = %q, want code_block", tf.Errormode)
	}
	if tf.Timeout != caddy.Duration(3*time.Second) {
		t.Errorf("Timeout = %v, want 3s", tf.Timeout)
	}
}
