package fetch

import (
	"context"

	"golang.org/x/sync/errgroup"

	"github.com/jvzantvoort/awxlog/internal/report"
	"github.com/jvzantvoort/awxlog/internal/resolve"
)

// Job is one unit of work for the runner.
type Job struct {
	Fetcher *Fetcher
	Top     resolve.TopLevelRun
}

// Run fetches all jobs with bounded parallelism (R11). One failing run never
// stops the others (FR-019); every outcome is added to rep.
func Run(ctx context.Context, jobs []Job, concurrency int, rep *report.RequestReport) {
	if concurrency < 1 {
		concurrency = 1
	}
	var g errgroup.Group
	g.SetLimit(concurrency)
	for _, j := range jobs {
		g.Go(func() error {
			if ctx.Err() != nil {
				return nil
			}
			rep.Add(j.Top.Server, j.Fetcher.TopLevel(ctx, j.Top))
			return nil
		})
	}
	_ = g.Wait()
}
