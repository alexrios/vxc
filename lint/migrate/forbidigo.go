package migrate

func (d *doc) forbidigoV2(s map[string]any) {
	for i, e := range d.list(s, "forbid") {
		switch entry := e.(type) {
		case map[string]any:
			if entry["pattern"] == nil && entry["p"] == nil {
				entry["pattern"] = ""
			}
		case string:
			d.failf("forbid", "'linters.settings.forbidigo.forbid[%d]' expected a map, got '%T'", i, e)
			return
		}
	}
}
