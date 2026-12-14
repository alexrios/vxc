package main

import (
	"context"
	"os"

	"github.com/versatile-sh/vxc/audit/internal/telemetry"
	"github.com/versatile-sh/vxc/audit/report"
)

func exportTelemetry(ctx context.Context, rep *report.Report) error {
	endpoint, headers := telemetry.FromEnv(os.Getenv)
	if endpoint == "" {
		return nil
	}
	return telemetry.Export(ctx, endpoint, headers, rep)
}
