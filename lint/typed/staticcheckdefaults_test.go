package typed

import (
	"slices"
	"testing"

	"github.com/versatile-sh/vxc/tools/staticcheck/config"
)

func TestStaticcheckConfigKeepsDefaultsForOmittedKeys(t *testing.T) {
	s, cfg, err := StaticcheckConfig(map[string]any{"initialisms": []any{"API"}})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(s.Initialisms, []string{"API"}) || !slices.Equal(cfg.Initialisms, []string{"API"}) {
		t.Errorf("initialisms = %v / %v", s.Initialisms, cfg.Initialisms)
	}
	if !slices.Equal(cfg.HTTPStatusCodeWhitelist, config.DefaultConfig.HTTPStatusCodeWhitelist) {
		t.Errorf("an omitted key lost its default: %v", cfg.HTTPStatusCodeWhitelist)
	}
	if _, _, err := StaticcheckConfig(map[string]any{"nope": 1}); err == nil {
		t.Error("an unknown key was accepted")
	}
}
