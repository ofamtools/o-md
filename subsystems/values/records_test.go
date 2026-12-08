package values

import "testing"

func TestRecordOwnsNestedTypedCollections(t *testing.T) {
	nested := []map[string]any{{"name": "before", "labels": []string{"one"}}}
	r := NewRecord("document", "id", map[string]any{"nested": nested})
	nested[0]["name"] = "after"
	nested[0]["labels"].([]string)[0] = "two"
	got := r.Value("nested").([]map[string]any)
	if got[0]["name"] != "before" || got[0]["labels"].([]string)[0] != "one" {
		t.Fatalf("record aliases input: %v", got)
	}
	got[0]["name"] = "mutated"
	if r.Value("nested").([]map[string]any)[0]["name"] != "before" {
		t.Fatal("record aliases output")
	}
}
