package erlang

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/xmirrorsecurity/opensca-cli/v3/opensca/model"
)

func TestParseRebarLockPreservesSemVerVersions(t *testing.T) {
	content := `{"1.2.0",
[{<<"cowlib">>,{pkg,<<"cowlib">>,<<"2.11.0">>},1},
 {<<"gun">>,{pkg,<<"gun">>,<<"2.0.0-rc.2">>},0},
 {<<"jsx">>,{pkg,<<"jsx">>,<<"3.1.0+build.7">>},0}]}.
`
	path := filepath.Join(t.TempDir(), "rebar.lock")
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	graph := ParseRebarLock(model.NewFile(path, "rebar.lock"))
	if got, want := len(graph.Children), 3; got != want {
		t.Fatalf("children=%d, want %d", got, want)
	}
	want := []struct{ name, version string }{
		{"cowlib", "2.11.0"},
		{"gun", "2.0.0-rc.2"},
		{"jsx", "3.1.0+build.7"},
	}
	for i, expected := range want {
		if got := graph.Children[i]; got.Name != expected.name || got.Version != expected.version {
			t.Errorf("child[%d]=(%q, %q), want (%q, %q)", i, got.Name, got.Version, expected.name, expected.version)
		}
	}
}
