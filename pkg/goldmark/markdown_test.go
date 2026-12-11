package goldmark

import (
	"bytes"
	"strings"
	"testing"

	"github.com/caddyserver/caddy/v2"
	"github.com/yuin/goldmark"
)

func TestExtensionCaddyModule(t *testing.T) {
	var e Extension
	info := e.CaddyModule()
	if info.ID != "goldmark.extensions.diagram" {
		t.Errorf("CaddyModule().ID = %q, want goldmark.extensions.diagram", info.ID)
	}
	if info.New == nil {
		t.Fatal("CaddyModule().New is nil")
	}
	if _, ok := info.New().(*Extension); !ok {
		t.Errorf("CaddyModule().New() = %T, want *Extension", info.New())
	}
}

func TestExtensionProvisionDefaults(t *testing.T) {
	e := &Extension{}
	if err := e.Provision(caddy.Context{}); err != nil {
		t.Fatalf("Provision() error = %v", err)
	}
}

func TestExtensionValidate(t *testing.T) {
	for _, tt := range []struct {
		name    string
		ext     Extension
		wantErr bool
	}{
		{"zero", Extension{}, false},
		{"theme auto", Extension{Theme: "auto"}, false},
		{"theme dark", Extension{Theme: "dark"}, false},
		{"theme neutral", Extension{Theme: "neutral"}, false},
		{"theme bad", Extension{Theme: "neon"}, true},
		{"error mode svg_card", Extension{ErrorMode: "svg_card"}, false},
		{"error mode code_block", Extension{ErrorMode: "code_block"}, false},
		{"error mode fail", Extension{ErrorMode: "fail"}, false},
		{"error mode bad", Extension{ErrorMode: "nope"}, true},
		{"negative timeout", Extension{Timeout: -1}, true},
		{"d2 dagre", Extension{D2Layout: "dagre"}, false},
		{"d2 elk", Extension{D2Layout: "elk"}, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.ext.Validate()
			if (err != nil) != tt.wantErr {
				t.Errorf("Validate() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestExtensionExtendRendersDiagram(t *testing.T) {
	md := goldmark.New()
	e := &Extension{}
	if err := e.Provision(caddy.Context{}); err != nil {
		t.Fatalf("Provision() error = %v", err)
	}
	if err := e.Extend(md, nil); err != nil {
		t.Fatalf("Extend() error = %v", err)
	}

	src := "# Title\n\n```mermaid\nflowchart TD\n  A --> B\n```\n"
	var buf bytes.Buffer
	if err := md.Convert([]byte(src), &buf); err != nil {
		t.Fatalf("md.Convert() error = %v", err)
	}
	out := buf.String()
	if !strings.Contains(out, "svg-diagram") {
		t.Fatalf("expected diagram output, got: %s", out)
	}
	if !strings.Contains(out, "<svg") {
		t.Fatalf("expected inline SVG, got: %s", out)
	}
}

func TestExtensionExtendNoDiagram(t *testing.T) {
	md := goldmark.New()
	e := &Extension{}
	if err := e.Extend(md, nil); err != nil {
		t.Fatalf("Extend() error = %v", err)
	}

	src := "# Title\n\nplain paragraph\n"
	var buf bytes.Buffer
	if err := md.Convert([]byte(src), &buf); err != nil {
		t.Fatalf("md.Convert() error = %v", err)
	}
	out := buf.String()
	if strings.Contains(out, "svg-diagram") {
		t.Fatalf("expected no diagram without a fence, got: %s", out)
	}
}
