package http

import (
	"os"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

// TestOpenAPIMatchesRoutes keeps api/openapi.yaml and the router in lockstep.
func TestOpenAPIMatchesRoutes(t *testing.T) {
	raw, err := os.ReadFile("../../../api/openapi.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var spec struct {
		Paths map[string]map[string]any `yaml:"paths"`
	}
	if err := yaml.Unmarshal(raw, &spec); err != nil {
		t.Fatal(err)
	}
	inSpec := map[string]bool{}
	for path, ops := range spec.Paths {
		for m := range ops {
			if m == "parameters" {
				continue
			}
			inSpec[strings.ToUpper(m)+" "+path] = true
		}
	}
	inCode := map[string]bool{}
	for _, r := range (&Server{}).Routes() {
		k := r.Method + " " + r.Pattern
		inCode[k] = true
		if !inSpec[k] {
			t.Errorf("route %s is missing from api/openapi.yaml", k)
		}
	}
	for k := range inSpec {
		if !inCode[k] {
			t.Errorf("api/openapi.yaml documents %s, but no such route exists", k)
		}
	}
}
