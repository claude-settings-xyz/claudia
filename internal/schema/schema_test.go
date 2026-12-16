package schema

import (
	"encoding/json"
	"testing"
)

// Runs against the Claude Code on this computer, when there is one.
func TestInstalledClaudeCode(t *testing.T) {
	if testing.Short() || len(candidates()) == 0 {
		t.Skip("Claude Code is not installed")
	}
	loader := NewLoader()
	result, err := loader.Load()
	if err != nil {
		t.Fatal(err)
	}
	var schema struct {
		Properties map[string]json.RawMessage `json:"properties"`
	}
	json.Unmarshal(result.Schema, &schema)
	for _, key := range []string{"permissions", "env", "model", "hooks"} {
		if _, ok := schema.Properties[key]; !ok {
			t.Errorf("missing %s", key)
		}
	}
	t.Logf("Claude Code %s: %d settings", result.Version, len(schema.Properties))
}
