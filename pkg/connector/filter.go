package connector

import (
	"fmt"
	"strings"

	"github.com/LedgerParity/ledger-parity-core/pkg/types"
)

// Apply validates every record, then applies the time window, Status and Limit.
// A Limit that would truncate the result is an error, never a silent cut.
func (f Filter) Apply(records []types.InternalPayment) ([]types.InternalPayment, error) {
	if f.Limit < 0 || (!f.TimeEnd.IsZero() && f.TimeEnd.Before(f.TimeStart)) {
		return nil, fmt.Errorf("invalid filter")
	}
	rows := []types.InternalPayment{}
	for i, p := range records {
		if err := types.ValidateInternal(p); err != nil {
			return nil, fmt.Errorf("record %d: %w", i+1, err)
		}
		if !p.InWindow(f.TimeStart, f.TimeEnd) {
			if !p.SettlementStart.IsZero() && (f.TimeStart.IsZero() || !p.SettlementEnd.Before(f.TimeStart)) && (f.TimeEnd.IsZero() || !p.SettlementStart.After(f.TimeEnd)) {
				return nil, fmt.Errorf("record %d: settlement interval crosses filter boundary", i+1)
			}
			continue
		}
		if f.Status != "" && !strings.EqualFold(p.Status, f.Status) {
			continue
		}
		rows = append(rows, p)
	}
	if f.Limit > 0 && len(rows) > f.Limit {
		return nil, fmt.Errorf("filter limit would truncate export; use a narrower window or no limit")
	}
	return rows, nil
}
