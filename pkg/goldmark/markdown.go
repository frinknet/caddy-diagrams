// Package goldmark registers caddy-diagrams as a goldmark extension for use
// with caddy-templates' markdown function. It requires no build tag and no
// dependency on caddy-templates: the MarkdownExtension interface is matched
// structurally, so caddy-templates discovers and applies the extension
// whenever both plugins are built into the same Caddy binary.
//
// Enable it with:
//
//	templates {
//		markdown {
//			extension diagram {
//				theme dark
//			}
//		}
//	}
package goldmark

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/caddyserver/caddy/v2"
	"github.com/caddyserver/caddy/v2/caddyconfig/caddyfile"
	diagrams "github.com/frinknet/goldmark-diagrams"
	"github.com/yuin/goldmark"
)

// Extension applies goldmark-diagrams to a goldmark processor. caddy-templates
// loads modules in the goldmark.extensions namespace under its `markdown {
// extension ... }` subdirective, provisions them, and calls Extend. Register
// as goldmark.extensions.diagram so it is discovered automatically.
type Extension struct {
	// Theme is one of auto, light, dark, or neutral. Default: auto.
	Theme string `json:"theme,omitempty"`

	// ErrorMode controls how invalid diagrams are rendered: svg_card (default),
	// code_block, or fail.
	ErrorMode string `json:"error_mode,omitempty"`

	// Timeout bounds each render. Default: 5s.
	Timeout caddy.Duration `json:"timeout,omitempty"`

	// D2Layout selects the D2 layout. Only dagre is supported.
	D2Layout string `json:"d2_layout,omitempty"`

	// Languages restricts which fence languages are intercepted. Default: all.
	Languages []string `json:"languages,omitempty"`
}

func init() {
	caddy.RegisterModule(Extension{})
}

// CaddyModule returns the Caddy module information.
func (Extension) CaddyModule() caddy.ModuleInfo {
	return caddy.ModuleInfo{
		ID:  "goldmark.extensions.diagram",
		New: func() caddy.Module { return new(Extension) },
	}
}

// UnmarshalCaddyfile parses the extension block:
//
//	extension diagram {
//		theme dark
//		error_mode fail
//		timeout 10s
//		d2_layout dagre
//		languages mermaid d2
//	}
func (e *Extension) UnmarshalCaddyfile(d *caddyfile.Dispenser) error {
	d.Next() // consume module name

	for nesting := d.Nesting(); d.NextBlock(nesting); {
		switch d.Val() {
		case "theme":
			if !d.NextArg() {
				return d.ArgErr()
			}
			e.Theme = d.Val()
		case "error_mode":
			if !d.NextArg() {
				return d.ArgErr()
			}
			e.ErrorMode = d.Val()
		case "timeout":
			if !d.NextArg() {
				return d.ArgErr()
			}
			dur, err := caddy.ParseDuration(d.Val())
			if err != nil {
				return d.Errf("invalid timeout: %v", err)
			}
			e.Timeout = caddy.Duration(dur)
		case "d2_layout":
			if !d.NextArg() {
				return d.ArgErr()
			}
			e.D2Layout = d.Val()
		case "languages":
			e.Languages = d.RemainingArgs()
		default:
			return d.Errf("unrecognized option %q", d.Val())
		}
	}
	return nil
}

// Provision validates the configuration.
func (e *Extension) Provision(_ caddy.Context) error {
	return e.Validate()
}

// Validate checks the configuration values.
func (e *Extension) Validate() error {
	switch strings.ToLower(e.Theme) {
	case "", "auto", "light", "dark", "neutral":
	default:
		return fmt.Errorf("invalid theme %q: must be auto, light, dark, or neutral", e.Theme)
	}

	switch strings.ToLower(e.ErrorMode) {
	case "", string(diagrams.ErrorSVGCard), string(diagrams.ErrorCodeBlock), string(diagrams.ErrorFail):
	default:
		return fmt.Errorf("invalid error_mode %q: must be svg_card, code_block, or fail", e.ErrorMode)
	}

	if e.Timeout < 0 {
		return fmt.Errorf("timeout must not be negative")
	}

	if e.D2Layout != "" && e.D2Layout != "dagre" {
		return fmt.Errorf("invalid d2_layout %q: only dagre is supported", e.D2Layout)
	}

	return nil
}

// Extend applies goldmark-diagrams to md so fenced diagram blocks render as
// inline SVG. raw is the extension's configuration as JSON; the parsed fields
// are populated by Provision before Extend is called.
func (e *Extension) Extend(md goldmark.Markdown, _ json.RawMessage) error {
	diagrams.New(e.options()...).Extend(md)
	return nil
}

func (e *Extension) options() []diagrams.Option {
	var opts []diagrams.Option
	if e.Theme != "" {
		opts = append(opts, diagrams.WithTheme(e.Theme))
	}
	if e.ErrorMode != "" {
		opts = append(opts, diagrams.WithErrorMode(diagrams.ErrorMode(e.ErrorMode)))
	}
	if e.Timeout > 0 {
		opts = append(opts, diagrams.WithTimeout(time.Duration(e.Timeout)))
	}
	if e.D2Layout != "" {
		opts = append(opts, diagrams.WithD2Layout(e.D2Layout))
	}
	if len(e.Languages) > 0 {
		opts = append(opts, diagrams.WithLanguages(e.Languages...))
	}
	return opts
}
