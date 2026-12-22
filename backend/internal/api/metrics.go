package api

import (
	"context"
	"net/http"
	"time"

	"github.com/august-dev/august/backend/internal/maintenance"
	"github.com/august-dev/august/backend/internal/store"
)

const day = 24 * time.Hour

// metricsRanges is how each range is divided: periods of a number of days.
var metricsRanges = map[MetricsRange]struct{ periods, days int32 }{
	MetricsRangeWeek:    {7, 1},
	MetricsRangeMonth:   {30, 1},
	MetricsRangeQuarter: {13, 7},
}

// GetMetrics returns how the org's runs went over a range that ends today.
func (s *Server) GetMetrics(ctx context.Context, req GetMetricsRequestObject) (GetMetricsResponseObject, error) {
	a, err := access(ctx)
	if err != nil {
		return nil, err
	}
	name := MetricsRangeMonth
	if req.Params.Range != nil {
		name = *req.Params.Range
	}
	r, ok := metricsRanges[name]
	if !ok {
		return nil, problem(http.StatusBadRequest, "unknown range")
	}
	length := r.periods * r.days
	since := time.Now().UTC().Truncate(day).AddDate(0, 0, 1-int(length))
	p := store.RunMetricsParams{OrgID: a.Org.ID, RepoID: req.Params.RepoId, Since: since, Periods: r.periods, PeriodDays: r.days}
	rows, err := s.Store.RunMetrics(ctx, p)
	if err != nil {
		return nil, err
	}
	p.Periods, p.PeriodDays = 1, length // one period: the median and distinct problems don't add up
	total, err := s.Store.RunMetrics(ctx, p)
	if err != nil {
		return nil, err
	}
	out := Metrics{
		BucketDays: int(r.days), KeptDays: int(maintenance.RunRetention[a.Org.Plan] / day),
		Total: toMetricsPoint(total[0]), Points: make([]MetricsPoint, len(rows)),
	}
	for i, row := range rows {
		out.Points[i] = toMetricsPoint(row)
	}
	return GetMetrics200JSONResponse(out), nil
}

// toMetricsPoint maps one period to the API shape.
func toMetricsPoint(r store.RunMetricsRow) MetricsPoint {
	p := MetricsPoint{
		StartsAt: r.StartsAt, Runs: r.Runs, Passed: r.Passed, Failed: r.Failed, Flaky: r.Flaky,
		CostUsd: r.CostUsd.StringFixed(6), NewProblems: r.NewProblems,
	}
	if r.Passed+r.Failed > 0 {
		p.MedianSeconds = &r.MedianSeconds
	}
	return p
}
