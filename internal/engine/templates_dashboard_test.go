package engine

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestDashboardDataContractRejectsInvalidData(t *testing.T) {
	tpl := templateIndex["dashboard.v1"]
	for _, data := range []string{
		`{}`,
		`{"datasets":[{"id":"miles","kind":"series","points":[{"at":"2026-11-01","value":"75"},{"at":"2026-11-02","value":76}]}]}`,
		`{"datasets":[{"id":"map","kind":"heatmap","points":[{"lat":51.5,"lng":-0.1}]}]}`,
		`{"datasets":[{"id":"improvement","kind":"bars"}]}`,
	} {
		if err := tpl.CheckData([]byte(data)); err == nil {
			t.Errorf("accepted invalid dashboard data: %s", data)
		}
	}
}

func TestDashboardValidationRejectsInvalidParams(t *testing.T) {
	source := []ArtifactSource{{ID: "app", URL: "life-app://garage/dashboard"}}
	invalidDashboard := func(t *testing.T, params, want string) {
		t.Helper()
		err := validateArtifact(ArtifactData{Title: "t", Template: "dashboard.v1", Params: json.RawMessage(params), Sources: source})
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("got %v, want %q", err, want)
		}
	}

	invalidDashboard(t, `{"source":"nope","components":[{"id":"map","kind":"heatmap","dataset":"map"}]}`, "one of the artifact's sources")
	invalidDashboard(t, `{"source":"app","components":[]}`, "1-8 visual components")
	invalidDashboard(t, `{"source":"app","components":[{"id":"x","kind":"pie","dataset":"x"}]}`, "heatmap, series or bars")
	invalidDashboard(t, `{"source":"app","components":[{"id":"map","kind":"heatmap","dataset":"map","style":"line"}]}`, "Only a series component")
}
