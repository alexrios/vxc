package migrate

import (
	"fmt"
	"regexp"
)

func (p *plan) formatterExclusions(d *doc, m map[string]any, source string) {
	ex := d.obj(m, "exclusions")
	if ex["paths"] != nil {
		for i, re := range d.strs(ex, "paths") {
			if _, err := regexp.Compile(re); err != nil && d.err == nil {
				d.err = fmt.Errorf("%s: error in exclude rule #%d: invalid path regex: %w", d.path, i, err)
			}
		}
		p.add(source, "formatters.exclusions.paths", "", Migrated, "applied by vxfmt and by vxlint when reading the original config")
	}
	for _, k := range []string{"generated", "warn-unused"} {
		if ex[k] != nil {
			p.add(source, "formatters.exclusions."+k, "", Unsupported, "golangci-lint run does not apply it; vxfmt reads it for formatting")
		}
	}
}
