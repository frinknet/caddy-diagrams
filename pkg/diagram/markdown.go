package diagram

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"

	diagrams "github.com/frinknet/goldmark-diagrams"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	gmhtml "github.com/yuin/goldmark/renderer/html"
)

// GraphQLSource holds the configuration for fetching diagram source from a
// GraphQL endpoint.
type GraphQLSource struct {
	// Endpoint is the GraphQL endpoint URL.
	Endpoint string

	// Query is the default GraphQL query string.
	Query string

	// Field is the field path in response data containing the diagram source.
	Field string

	// Headers are alternating key/value pairs sent with each request.
	Headers []string

	// Timeout bounds each GraphQL request. Default: 5s.
	Timeout time.Duration
}

// SubscriptionInfo holds metadata about a diagraph subscription fence for
// client-side live updates.
type SubscriptionInfo struct {
	// ID is a unique identifier for this subscription.
	ID string

	// Endpoint is the GraphQL endpoint URL.
	Endpoint string

	// Query is the GraphQL subscription operation.
	Query string

	// Format is the diagram language of the response source.
	Format string

	// Index is the position of this subscription's figure in the rendered HTML.
	Index int
}

// processDiagraphFences scans source for diagraph fences, fetches diagram source
// from the GraphQL endpoint, and replaces each diagraph fence with a static
// diagram fence using the fetched source. Returns the processed source and
// metadata for any subscription fences found.
func processDiagraphFences(ctx context.Context, source string, gql *GraphQLSource) (string, []SubscriptionInfo, error) {
	if gql == nil {
		return source, nil, nil
	}

	var result strings.Builder
	remaining := source
	var subscriptions []SubscriptionInfo
	subIndex := 0

	for {
		start := strings.Index(remaining, "```diagraph")
		if start < 0 {
			result.WriteString(remaining)
			break
		}

		// Write everything before the fence
		result.WriteString(remaining[:start])

		// Find the closing fence
		afterOpen := remaining[start+len("```diagraph"):]
		closeIdx := strings.Index(afterOpen, "\n```")
		if closeIdx < 0 {
			// No closing fence found; write the rest as-is
			result.WriteString("```diagraph")
			result.WriteString(afterOpen)
			break
		}

		fenceBody := afterOpen[:closeIdx]
		afterClose := afterOpen[closeIdx+len("\n```"):]

		// Parse directives and query body from the fence
		endpoint, format, query, err := parseDiagraphFence(fenceBody, gql)
		if err != nil {
			return "", nil, fmt.Errorf("parsing diagraph fence: %w", err)
		}

		// Fetch diagram source from GraphQL
		diagramSource, err := fetchGraphQL(ctx, endpoint, query, gql.Headers, gql.Timeout)
		if err != nil {
			return "", nil, fmt.Errorf("fetching graphql diagram source: %w", err)
		}

		// Detect format if not specified
		if format == "" {
			format = DetectDiagramFormat(diagramSource)
		}

		// Check if this is a subscription operation
		isSub := strings.HasPrefix(strings.TrimSpace(query), "subscription")

		// Emit a static diagram fence
		result.WriteString("```" + format + "\n")
		result.WriteString(diagramSource)
		if !strings.HasSuffix(diagramSource, "\n") {
			result.WriteString("\n")
		}
		result.WriteString("```\n")

		if isSub {
			subID := fmt.Sprintf("diagraph-sub-%d", subIndex)
			// Emit an HTML comment marker so the rendered HTML can be
			// post-processed to attach subscription client behavior.
			result.WriteString(fmt.Sprintf("<!-- diagraph-subscription id=%q endpoint=%q format=%q -->\n", subID, endpoint, format))
			subscriptions = append(subscriptions, SubscriptionInfo{
				ID:       subID,
				Endpoint: endpoint,
				Query:    query,
				Format:   format,
				Index:    subIndex,
			})
			subIndex++
		}

		remaining = afterClose
	}

	return result.String(), subscriptions, nil
}

// parseDiagraphFence extracts directives and the GraphQL query from a diagraph
// fence body. It returns the endpoint, format, query, and any error.
func parseDiagraphFence(body string, gql *GraphQLSource) (endpoint, format, query string, err error) {
	endpoint = gql.Endpoint
	query = gql.Query

	lines := strings.Split(body, "\n")
	var queryLines []string
	inQuery := false

	for _, line := range lines {
		if !inQuery && strings.HasPrefix(line, "#") {
			parts := strings.SplitN(line[1:], "=", 2)
			if len(parts) == 2 {
				switch strings.TrimSpace(parts[0]) {
				case "endpoint":
					endpoint = strings.TrimSpace(parts[1])
				case "format":
					format = strings.TrimSpace(parts[1])
				case "layout":
					// layout is passed through via the fence language; ignored here
				case "errormode", "timeout":
					// handled by rendering options; ignored here
				}
			}
			continue
		}
		inQuery = true
		queryLines = append(queryLines, line)
	}

	if len(queryLines) > 0 {
		query = strings.Join(queryLines, "\n")
	} else if gql.Query != "" {
		query = gql.Query
	}

	query = strings.TrimSpace(query)
	if query == "" {
		return "", "", "", fmt.Errorf("no graphql query provided")
	}

	return endpoint, format, query, nil
}

// fetchGraphQL POSTs the query to the endpoint and extracts the diagram source
// string from the response.
func fetchGraphQL(ctx context.Context, endpoint, query string, headers []string, timeout time.Duration) (string, error) {
	reqBody, err := json.Marshal(map[string]string{"query": query})
	if err != nil {
		return "", err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(reqBody))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")

	for i := 0; i+1 < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}

	client := &http.Client{Timeout: timeout}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("graphql request failed: %s", resp.Status)
	}

	var result struct {
		Data   json.RawMessage   `json:"data"`
		Errors []json.RawMessage `json:"errors"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		return "", err
	}

	if len(result.Errors) > 0 {
		return "", fmt.Errorf("graphql errors: %s", string(result.Errors[0]))
	}

	return extractDiagramSource(result.Data, "")
}

// extractDiagramSource extracts the diagram source string from GraphQL response
// data. It looks for the named field first, then falls back to the first
// string-valued leaf.
func extractDiagramSource(data json.RawMessage, field string) (string, error) {
	if len(data) == 0 {
		return "", fmt.Errorf("empty graphql response data")
	}

	var parsed map[string]json.RawMessage
	if err := json.Unmarshal(data, &parsed); err != nil {
		return "", err
	}

	if field != "" {
		if v, ok := parsed[field]; ok {
			var s string
			if err := json.Unmarshal(v, &s); err != nil {
				return "", fmt.Errorf("graphql field %q is not a string: %w", field, err)
			}
			return s, nil
		}
		return "", fmt.Errorf("graphql field %q not found in response", field)
	}

	// Find the first string-valued leaf
	for _, v := range parsed {
		var s string
		if err := json.Unmarshal(v, &s); err == nil {
			return s, nil
		}
	}

	return "", fmt.Errorf("no string field found in graphql response data")
}

// DetectDiagramFormat detects the diagram language from source content.
func DetectDiagramFormat(source string) string {
	trimmed := strings.TrimSpace(source)
	lower := strings.ToLower(trimmed)

	switch {
	case strings.HasPrefix(lower, "@startuml"):
		return "plantuml"
	case strings.HasPrefix(lower, "digraph"), strings.HasPrefix(lower, "graph"), strings.HasPrefix(lower, "strict"):
		return "dot"
	case strings.HasPrefix(lower, "{"), strings.HasPrefix(lower, "["):
		return "chart"
	}

	for _, prefix := range []string{
		"flowchart", "graph ", "sequencediagram", "classdiagram",
		"statediagram", "erdiagram", "journey", "gantt", "pie",
		"mindmap", "timeline", "gitgraph", "quadrantchart",
		"xychart", "kanban", "sankey", "block", "packet",
		"architecture", "radar", "treemap", "requirement", "c4context",
	} {
		if strings.HasPrefix(lower, prefix) {
			return "mermaid"
		}
	}

	return "mermaid"
}

// RenderMarkdown renders a markdown document with diagram support. When the
// output contains a diagram, the reference stylesheet is prepended exactly once
// so the rendered page styles itself without a second request.
func RenderMarkdown(ctx context.Context, source string, opts ...diagrams.Option) (string, error) {
	md := goldmark.New(
		goldmark.WithExtensions(
			extension.GFM,
			extension.Footnote,
			diagrams.New(opts...),
		),
		goldmark.WithParserOptions(
			parser.WithAutoHeadingID(),
		),
		goldmark.WithRendererOptions(
			gmhtml.WithUnsafe(),
		),
	)

	var buf bytes.Buffer
	if err := md.Convert([]byte(source), &buf); err != nil {
		return "", err
	}

	out := buf.String()
	if strings.Contains(out, "svg-diagram") {
		out = "<style>" + diagrams.DefaultCSS() + "</style>\n" + out
	}
	return out, nil
}

// HasDiagram reports whether rendered HTML contains a diagram figure.
func HasDiagram(html string) bool {
	return strings.Contains(html, "svg-diagram")
}

// subscriptionCommentRe matches the HTML comment markers emitted for
// subscription diagraph fences, followed by the rendered figure element.
var subscriptionCommentRe = regexp.MustCompile(
	`<!-- diagraph-subscription id="([^"]+)" endpoint="([^"]+)" format="([^"]+)" -->\s*` +
		`<figure class="svg-diagram"([^>]*)>`,
)

// injectSubscriptionScripts post-processes rendered HTML to attach
// subscription client behavior to diagram figures and injects a polling
// script that keeps subscription diagrams up to date.
func injectSubscriptionScripts(html string, subscriptions []SubscriptionInfo) string {
	if len(subscriptions) == 0 {
		return html
	}

	// Add data-subscription-id to figures that follow subscription comments
	html = subscriptionCommentRe.ReplaceAllStringFunc(html, func(match string) string {
		parts := subscriptionCommentRe.FindStringSubmatch(match)
		if len(parts) < 5 {
			return match
		}
		subID := parts[1]
		attrs := parts[4]
		return fmt.Sprintf(`<figure class="svg-diagram"%s data-subscription-id="%s">`, attrs, subID)
	})

	// Build and inject the client script
	script := buildSubscriptionScript(subscriptions)

	if idx := strings.LastIndex(html, "</body>"); idx >= 0 {
		html = html[:idx] + script + html[idx:]
	} else {
		html += script
	}

	return html
}

// buildSubscriptionScript generates a client-side script that polls GraphQL
// endpoints for subscription updates and swaps figure.outerHTML when data
// changes.
func buildSubscriptionScript(subscriptions []SubscriptionInfo) string {
	var subs []string
	for _, sub := range subscriptions {
		subs = append(subs, fmt.Sprintf(`{id: %q, endpoint: %q, query: %q}`, sub.ID, sub.Endpoint, sub.Query))
	}

	return fmt.Sprintf(`<script>
(function() {
  var subs = [%s];
  var interval = 5000;
  function fetchDiagram(endpoint, query) {
    return fetch(endpoint, {
      method: 'POST',
      headers: {'Content-Type': 'application/json'},
      body: JSON.stringify({query: query})
    }).then(function(r) { return r.json(); })
      .then(function(data) {
        var source = null;
        if (data.data) {
          for (var k in data.data) {
            if (typeof data.data[k] === 'string') { source = data.data[k]; break; }
          }
        }
        return source;
      });
  }
  function renderDiagram(source) {
    return fetch('/_diagrams/render', {
      method: 'POST',
      body: source
    }).then(function(r) { return r.text(); });
  }
  function update() {
    subs.forEach(function(sub) {
      var fig = document.querySelector('figure[data-subscription-id="'+sub.id+'"]');
      if (!fig) return;
      fetchDiagram(sub.endpoint, sub.query).then(function(source) {
        if (!source) return;
        renderDiagram(source).then(function(svg) {
          var temp = document.createElement('div');
          temp.innerHTML = svg;
          var newFig = temp.querySelector('figure');
          if (newFig) {
            fig.outerHTML = newFig.outerHTML;
          }
        });
      });
    });
  }
  setInterval(update, interval);
  update();
})();
</script>`, strings.Join(subs, ","))
}
