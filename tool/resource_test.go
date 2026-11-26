package tool

import "testing"

func TestResourceFromArgsFallback(t *testing.T) {
	spec := PermSpec{ResourceFrom: "pattern,path"}
	if got := ResourceFromArgs(spec, map[string]any{"pattern": "foo", "path": "bar"}); got != "foo" {
		t.Fatalf("got %q", got)
	}
	if got := ResourceFromArgs(spec, map[string]any{"path": "bar"}); got != "bar" {
		t.Fatalf("got %q", got)
	}
	if got := ResourceFromArgs(spec, map[string]any{"pattern": ""}); got != "*" {
		t.Fatalf("got %q", got)
	}
}
