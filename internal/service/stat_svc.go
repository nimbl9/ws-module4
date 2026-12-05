package service

import (
	"context"
	"math"

	"libapi/internal/model"
	"libapi/internal/repo"
)

type StatSvc struct {
	loans repo.LoanStore
}

func NewStatSvc(loans repo.LoanStore) *StatSvc {
	return &StatSvc{loans: loans}
}

func percentOf(part, whole int) float64 {
	if whole == 0 {
		return 0
	}
	raw := float64(part) * 100 / float64(whole)
	return math.Round(raw*100) / 100
}

func (s *StatSvc) Collect(ctx context.Context) (*model.Stats, error) {
	raw, err := s.loans.CollectStats(ctx)
	if err != nil {
		return nil, mapRepoErr(err, "STATS_ERROR", "статистика недоступна", "")
	}
	top := raw.TopBooks
	if top == nil {
		top = make([]model.TopBook, 0)
	}
	return &model.Stats{
		TotalBooks:          raw.TotalBooks,
		TotalCopies:         raw.TotalCopies,
		AvailableCopies:     raw.AvailableCopies,
		AvailabilityPercent: percentOf(raw.AvailableCopies, raw.TotalCopies),
		ReadersCount:        raw.ReadersCount,
		ActiveLoans:         raw.ActiveLoans,
		OverdueLoans:        raw.OverdueLoans,
		TopBooks:            top,
		LoansByMonth:        raw.LoansByMonth,
	}, nil
}
