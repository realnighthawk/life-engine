package engine

import (
	"encoding/json"
)

// App is a live, app-backed screen made from a small set of visual components. The app returns datasets;
// the artifact only chooses which datasets to draw and how to label them.
type AppComponent struct {
	ID      string `json:"id" jsonschema:"stable lowercase identifier, unique within the app"`
	Kind    string `json:"kind" jsonschema:"heatmap, series or bars"`
	Dataset string `json:"dataset" jsonschema:"the id of a dataset returned by the source"`
	Title   string `json:"title,omitempty" jsonschema:"optional heading, up to 60 characters"`
	Unit    string `json:"unit,omitempty" jsonschema:"optional unit shown with values, up to 24 characters"`
	Style   string `json:"style,omitempty" jsonschema:"series only: line or column"`
}

type DashboardTimeWindow struct {
	ID    string `json:"id" jsonschema:"stable lowercase identifier"`
	Label string `json:"label" jsonschema:"label shown in the time-window control, up to 24 characters"`
	Days  int    `json:"days" jsonschema:"number of calendar days, 1-365"`
}

type AppParams struct {
	Source            string                `json:"source" jsonschema:"the id of the artifact's source; it returns the datasets"`
	Title             string                `json:"title,omitempty" jsonschema:"optional app title, up to 90 characters"`
	Subline           string                `json:"subline,omitempty" jsonschema:"optional supporting line, up to 140 characters"`
	TimeWindows       []DashboardTimeWindow `json:"timeWindows,omitempty" jsonschema:"optional 1-6 selectable time windows"`
	DefaultTimeWindow string                `json:"defaultTimeWindow,omitempty" jsonschema:"optional id of the initially selected time window"`
	Components        []AppComponent        `json:"components" jsonschema:"1-8 visual components in display order"`
}

var appKinds = map[string]bool{"heatmap": true, "series": true, "bars": true}

func checkApp(raw json.RawMessage, sources []ArtifactSource) error {
	var p AppParams
	if err := json.Unmarshal(raw, &p); err != nil {
		return invalid("params: " + err.Error())
	}
	if !declared(sources, p.Source) {
		return invalid("params.source must be the id of one of the artifact's sources")
	}
	if len(p.Title) > 90 || len(p.Subline) > 140 {
		return invalid("An app title is up to 90 characters and its subline up to 140")
	}
	if len(p.TimeWindows) > 6 {
		return invalid("A dashboard has at most 6 selectable time windows")
	}
	windowIDs := map[string]bool{}
	for _, w := range p.TimeWindows {
		if !artifactIdentifier.MatchString(w.ID) || windowIDs[w.ID] || len(w.Label) < 1 || len(w.Label) > 24 || w.Days < 1 || w.Days > 365 {
			return invalid("A dashboard time window has a unique identifier, a label up to 24 characters and 1-365 days")
		}
		windowIDs[w.ID] = true
	}
	if p.DefaultTimeWindow != "" && !windowIDs[p.DefaultTimeWindow] {
		return invalid("params.defaultTimeWindow must match a time window id")
	}
	if len(p.Components) < 1 || len(p.Components) > 8 {
		return invalid("An app has 1-8 visual components")
	}
	seen := map[string]bool{}
	for _, c := range p.Components {
		if !artifactIdentifier.MatchString(c.ID) || seen[c.ID] || !appKinds[c.Kind] || !artifactIdentifier.MatchString(c.Dataset) ||
			len(c.Title) > 60 || len(c.Unit) > 24 {
			return invalid("An app component has a unique identifier, kind heatmap, series or bars, a dataset identifier, a title up to 60 and a unit up to 24")
		}
		seen[c.ID] = true
		if c.Kind == "series" {
			if !oneOf(c.Style, "", "line", "column") {
				return invalid("A series component's style is line or column")
			}
		} else if c.Style != "" {
			return invalid("Only a series component takes style")
		}
	}
	return nil
}

// Dataset contracts are intentionally open to extra metadata so the app can add labels or source details without
// invalidating older clients. The discriminated shapes below are the fields every visual client needs.
const appContract = `{"type":"object","required":["datasets"],"properties":{"datasets":{"type":"array","minItems":1,"maxItems":8,"items":{"oneOf":[
{"type":"object","required":["id","kind","points"],"properties":{"id":{"type":"string","minLength":1},"kind":{"type":"string","enum":["heatmap"]},"points":{"type":"array","minItems":1,"maxItems":5000,"items":{"type":"object","required":["lat","lng","weight"],"properties":{"lat":{"type":"number","minimum":-90,"maximum":90},"lng":{"type":"number","minimum":-180,"maximum":180},"weight":{"type":"number","minimum":0},"label":{"type":"string"}}}}}},
{"type":"object","required":["id","kind","points"],"properties":{"id":{"type":"string","minLength":1},"kind":{"type":"string","enum":["series"]},"points":{"type":"array","minItems":2,"maxItems":2000,"items":{"type":"object","required":["at","value"],"properties":{"at":{"type":"string","minLength":8},"value":{"type":"number"}}}}}},
{"type":"object","required":["id","kind","items"],"properties":{"id":{"type":"string","minLength":1},"kind":{"type":"string","enum":["bars"]},"items":{"type":"array","minItems":2,"maxItems":24,"items":{"type":"object","required":["label","value"],"properties":{"label":{"type":"string","minLength":1},"value":{"type":"number","minimum":0},"display":{"type":"string"}}}}}}
]}}}}`

const appExample = `{"source":"garage","title":"Driving patterns","subline":"Recent movement and energy signals.","timeWindows":[
{"id":"week","label":"7 days","days":7},{"id":"month","label":"30 days","days":30},{"id":"quarter","label":"90 days","days":90}],"defaultTimeWindow":"month","components":[
{"id":"driving_heatmap","kind":"heatmap","dataset":"driving_heatmap","title":"Where movement clusters"},
{"id":"miles","kind":"series","dataset":"miles","title":"Distance over time","unit":"mi","style":"line"},
{"id":"improvement","kind":"bars","dataset":"improvement","title":"Patterns to inspect","unit":"%"},
{"id":"charging","kind":"series","dataset":"charging","title":"Charging over time","unit":"kWh","style":"column"}]}`

const appData = `{"datasets":[
{"id":"driving_heatmap","kind":"heatmap","points":[{"lat":51.5074,"lng":-0.1278,"weight":4},{"lat":51.515,"lng":-0.09,"weight":2}]},
{"id":"miles","kind":"series","points":[{"at":"2026-11-01","value":182},{"at":"2026-11-08","value":241},{"at":"2026-11-15","value":199}]},
{"id":"improvement","kind":"bars","items":[{"label":"Short trips","value":42,"display":"42%"},{"label":"Idle time","value":18,"display":"18%"}]},
{"id":"charging","kind":"series","points":[{"at":"2026-11-01","value":34},{"at":"2026-11-08","value":51},{"at":"2026-11-15","value":39}]}
]}`

func appTemplate() *Template {
	params, resolved := mustSchema[AppParams]()
	raw, contractResolved := contract(appContract)
	return &Template{
		ID: "app.v1", Title: "App",
		Description:  "A live, app-backed screen of visual components: a geographic heatmap, time series and comparison bars. The source returns datasets; the artifact only configures their presentation.",
		ParamsSchema: params, DataContract: raw, Example: json.RawMessage(appExample),
		ExampleSources: []ArtifactSource{{ID: "garage", URL: "life-app://garage/dashboard"}}, DataExample: json.RawMessage(appData),
		Clients: []string{"web", "ios"}, schema: resolved, contract: contractResolved, check: checkApp,
	}
}
