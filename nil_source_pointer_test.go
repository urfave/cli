package cli

import "testing"

func TestMapSourceNilPointerFallback(t *testing.T) {
	var port *int
	config := NewMapSource("config", map[any]any{"server": map[string]*int{"port": port}})
	defaults := NewMapSource("defaults", map[any]any{"port": 8080})
	sources := NewValueSourceChain(NewMapValueSource("server.port", config), NewMapValueSource("port", defaults))
	if got, ok := sources.Lookup(); !ok || got != "8080" {
		t.Fatalf("got %q, %t, want fallback port 8080", got, ok)
	}
}
