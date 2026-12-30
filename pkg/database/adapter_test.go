package database

import (
	"context"
	"errors"
	"testing"

	"github.com/LedgerParity/ledger-parity-connectors/pkg/connector"
	"github.com/LedgerParity/ledger-parity-core/pkg/types"
)

func TestDatabaseAdapter_MapRowToPayment(t *testing.T) {
	mapping := DefaultColumnMapping()

	mockFetcher := func(ctx context.Context, filter connector.Filter) ([]RowData, error) {
		return []RowData{
			{
				"id":                "DB-TX-1001",
				"network":           "test",
				"operation_type":    "payment",
				"asset_type":        "credit_alphanum4",
				"asset_issuer":      "GISSUER",
				"sender_address":    "GBSENDERXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXX",
				"recipient_address": "GBRECIPIENTXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXX",
				"amount":            "750.25",
				"currency":          "USDC",
				"created_at":        "2026-08-14T09:00:00Z",
				"status":            "CONFIRMED",
				"tx_hash":           "0xabc123mocktxhash",
			},
			{
				"id":                "DB-TX-1002",
				"network":           "test",
				"operation_type":    "payment",
				"asset_type":        "native",
				"asset_issuer":      "",
				"sender_address":    "GBSENDERXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXX",
				"recipient_address": "GBRECIPIENT2XXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXX",
				"amount":            "100.00",
				"currency":          "XLM",
				"created_at":        "2026-08-14T10:00:00Z",
				"status":            "COMPLETED",
				"tx_hash":           "0xdef456mocktxhash",
			},
		}, nil
	}

	c := NewDatabaseConnector("postgres-payments", "app-db", mapping, mockFetcher)
	payments, err := c.FetchInternalPayments(context.Background(), connector.Filter{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(payments) != 2 {
		t.Fatalf("expected 2 payments, got %d", len(payments))
	}

	p1 := payments[0]
	if p1.ID != "DB-TX-1001" {
		t.Errorf("expected ID DB-TX-1001, got %s", p1.ID)
	}
	if p1.Amount != "750.2500000" {
		t.Errorf("expected Amount 750.2500000, got %s", p1.Amount)
	}
	if p1.Asset != "USDC" {
		t.Errorf("expected Asset USDC, got %s", p1.Asset)
	}
	if p1.ReferenceID != "0xabc123mocktxhash" {
		t.Errorf("expected ReferenceID 0xabc123mocktxhash, got %s", p1.ReferenceID)
	}

	p2 := payments[1]
	if p2.Amount != "100.0000000" {
		t.Errorf("expected Amount 100.0000000, got %s", p2.Amount)
	}
	if p2.Asset != "XLM" {
		t.Errorf("expected Asset XLM, got %s", p2.Asset)
	}
}

func TestRejectLossyDatabaseValues(t *testing.T) {
	c := NewDatabaseConnector("test", "test", DefaultColumnMapping(), nil)
	for _, amount := range []interface{}{float64(1.1), float32(1), nil, "1.00000001", "NaN"} {
		if _, err := c.MapRowToPayment(RowData{"id": "1", "amount": amount, "created_at": "2026-09-01T12:00:00Z"}); err == nil {
			t.Fatalf("accepted %v", amount)
		}
	}
	if _, err := c.MapRowToPayment(RowData{"id": "1", "amount": "1", "created_at": "invalid"}); err == nil {
		t.Fatal("timestamp fabricated")
	}
	p, err := c.MapRowToPayment(RowData{"id": "1", "amount": "922337203685.4775807", "created_at": "2026-09-01T12:00:00Z"})
	if err != nil || p.Amount != "922337203685.4775807" {
		t.Fatal(p, err)
	}
}

func TestFetchValidatesAndFilters(t *testing.T) {
	row := func(id, status string) RowData {
		return RowData{"id": id, "network": "test", "operation_type": "payment", "asset_type": "native", "currency": "XLM",
			"sender_address": []byte("GA"), "recipient_address": "GB", "amount": "1", "created_at": "2026-09-01T12:00:00Z", "status": status}
	}
	fetch := func(ctx context.Context, filter connector.Filter, rows ...RowData) ([]types.InternalPayment, error) {
		return NewDatabaseConnector("t", "t", DefaultColumnMapping(), func(context.Context, connector.Filter) ([]RowData, error) {
			return rows, nil
		}).FetchInternalPayments(ctx, filter)
	}
	ctx := context.Background()

	got, err := fetch(ctx, connector.Filter{Status: "OK", Limit: 1}, row("1", "ok"), row("2", "failed"))
	if err != nil || len(got) != 1 || got[0].ID != "1" || got[0].Sender != "GA" {
		t.Fatal(got, err)
	}
	if _, err := fetch(ctx, connector.Filter{Limit: 1}, row("1", "ok"), row("2", "ok")); err == nil {
		t.Fatal("limit truncated silently")
	}
	for _, column := range []string{"network", "operation_type", "sender_address", "recipient_address", "status", "currency"} {
		bad := row("1", "ok")
		delete(bad, column)
		if _, err := fetch(ctx, connector.Filter{}, bad); err == nil {
			t.Fatalf("accepted row without %s", column)
		}
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := fetch(cancelled, connector.Filter{}, row("1", "ok")); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}
