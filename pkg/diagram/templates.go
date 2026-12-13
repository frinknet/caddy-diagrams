package diagram

import (
	"context"
	"fmt"
	"html/template"

	"github.com/caddyserver/caddy/v2"
	diagrams "github.com/frinknet/goldmark-diagrams"
)

func init() {
	caddy.RegisterModule(TemplateFunctions{})
}

// TemplateFunctions adds the {{ diagram }} action and {{ diagramCSS }} helper to
// the templates handler. Register it from the Caddyfile with:
//
//	templates {
//		extensions {
//			diagram
//		}
//	}
type TemplateFunctions struct {
	Config
}

// CaddyModule returns the Caddy module information.
func (TemplateFunctions) CaddyModule() caddy.ModuleInfo {
	return caddy.ModuleInfo{
		ID:  "http.handlers.templates.functions.diagram",
		New: func() caddy.Module { return new(TemplateFunctions) },
	}
}

// Provision validates the template extension configuration.
func (t *TemplateFunctions) Provision(_ caddy.Context) error {
	return t.Config.Validate()
}

// Validate validates the template extension configuration.
func (t *TemplateFunctions) Validate() error {
	return t.Config.Validate()
}

// CustomTemplateFunctions implements the templates.CustomFunctions interface.
func (t *TemplateFunctions) CustomTemplateFunctions() template.FuncMap {
	return template.FuncMap{
		"diagram":    t.funcDiagram,
		"diagramCSS": t.funcDiagramCSS,
	}
}

// funcDiagram renders {{ diagram type body }}. The css type returns the
// reference stylesheet wrapped in a style element; auto detects the fence
// flavor from the body; every diagram language (mermaid, d2, dot, ...) renders
// a standalone figure. When source is graphql, body is treated as a GraphQL
// query and diagram source is fetched from the configured endpoint.
func (t *TemplateFunctions) funcDiagram(typ, body string) (template.HTML, error) {
	typ = NormalizeType(typ)

	if t.Source == "graphql" {
		ctx, cancel := context.WithTimeout(context.Background(), t.timeout())
		defer cancel()

		source, err := fetchGraphQL(ctx, t.Endpoint, body, t.Headers, t.timeout())
		if err != nil {
			return "", fmt.Errorf("fetching graphql diagram source: %w", err)
		}

		if typ == TypeAuto {
			typ = DetectDiagramFormat(source)
		}

		if !IsDiagramLanguage(typ) {
			return "", fmt.Errorf("unsupported diagram type %q", typ)
		}

		ctx, cancel = context.WithTimeout(context.Background(), t.timeout())
		defer cancel()

		fragment, err := diagrams.RenderStandalone(ctx, typ, source, t.Config.options()...)
		if err != nil {
			return "", err
		}
		return template.HTML("<style>" + diagrams.DefaultCSS() + "</style>\n" + fragment), nil
	}

	switch typ {
	case TypeCSS:
		return template.HTML("<style>" + diagrams.DefaultCSS() + "</style>"), nil
	case TypeAuto:
		typ = DetectLanguage("", body)
	}

	if !IsDiagramLanguage(typ) {
		return "", fmt.Errorf("unsupported diagram type %q", typ)
	}

	ctx, cancel := context.WithTimeout(context.Background(), t.timeout())
	defer cancel()

	fragment, err := diagrams.RenderStandalone(ctx, typ, body, t.Config.options()...)
	if err != nil {
		return "", err
	}
	return template.HTML("<style>" + diagrams.DefaultCSS() + "</style>\n" + fragment), nil
}

// funcDiagramCSS returns the reference stylesheet wrapped in a style element.
func (t *TemplateFunctions) funcDiagramCSS() template.HTML {
	return template.HTML("<style>" + diagrams.DefaultCSS() + "</style>")
}
