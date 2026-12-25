// Round-trip APR, limit, minimumPayment, and plannedPayment through Accounts.List
// (read) and Accounts.Update (write) against a mock Monarch GraphQL server.
//
//	go run ./examples/account_debt_fields
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"time"

	"github.com/eshaffer321/monarch-go/v2/pkg/monarch"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	var lastWrite json.RawMessage
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		var req struct {
			Query         string         `json:"query"`
			Variables     map[string]any `json:"variables"`
			OperationName string         `json:"operationName"`
		}
		if err := json.Unmarshal(body, &req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.Contains(req.Query, "query GetAccounts"):
			_, _ = w.Write([]byte(`{"data":{"accounts":[{
				"id":"acc-card",
				"displayName":"Visa",
				"currentBalance":-1250.5,
				"apr":24.99,
				"limit":15000,
				"minimumPayment":35,
				"plannedPayment":200
			}]}}`))
		case strings.Contains(req.Query, "mutation Common_UpdateAccount"):
			input, _ := req.Variables["input"].(map[string]any)
			lastWrite, _ = json.Marshal(input)
			resp := map[string]any{
				"data": map[string]any{
					"updateAccount": map[string]any{
						"account": map[string]any{
							"id":             input["id"],
							"displayName":    "Visa",
							"currentBalance": -1250.5,
							"apr":            input["apr"],
							"limit":          input["limit"],
							"minimumPayment": input["minimumPayment"],
							"plannedPayment": input["plannedPayment"],
						},
						"errors": []any{},
					},
				},
			}
			_ = json.NewEncoder(w).Encode(resp)
		default:
			http.Error(w, "unexpected operation: "+req.OperationName, http.StatusBadRequest)
		}
	}))
	defer srv.Close()

	client, err := monarch.NewClient(&monarch.ClientOptions{
		BaseURL: srv.URL,
		Token:   "test-token",
		Timeout: 5 * time.Second,
	})
	if err != nil {
		return err
	}

	ctx := context.Background()
	accounts, err := client.Accounts.List(ctx)
	if err != nil {
		return fmt.Errorf("list: %w", err)
	}
	if len(accounts) != 1 {
		return fmt.Errorf("list: got %d accounts, want 1", len(accounts))
	}
	got := accounts[0]
	fmt.Printf("READ  id=%s apr=%s limit=%s minimumPayment=%s plannedPayment=%s\n",
		got.ID, fmtFloat(got.APR), fmtFloat(got.Limit), fmtFloat(got.MinimumPayment), fmtFloat(got.PlannedPayment))
	if err := wantFloats(got, 24.99, 15000, 35, 200); err != nil {
		return fmt.Errorf("list: %w", err)
	}

	apr, limit, minPay, planned := 19.99, 12000.0, 40.0, 250.0
	updated, err := client.Accounts.Update(ctx, got.ID, &monarch.UpdateAccountParams{
		APR:            &apr,
		Limit:          &limit,
		MinimumPayment: &minPay,
		PlannedPayment: &planned,
	})
	if err != nil {
		return fmt.Errorf("update: %w", err)
	}
	fmt.Printf("WRITE %s\n", compactJSON(lastWrite))
	fmt.Printf("READ-BACK apr=%s limit=%s minimumPayment=%s plannedPayment=%s\n",
		fmtFloat(updated.APR), fmtFloat(updated.Limit), fmtFloat(updated.MinimumPayment), fmtFloat(updated.PlannedPayment))
	if err := wantFloats(updated, 19.99, 12000, 40, 250); err != nil {
		return fmt.Errorf("update: %w", err)
	}
	if !bytes.Contains(lastWrite, []byte(`"apr":19.99`)) ||
		!bytes.Contains(lastWrite, []byte(`"limit":12000`)) ||
		!bytes.Contains(lastWrite, []byte(`"minimumPayment":40`)) ||
		!bytes.Contains(lastWrite, []byte(`"plannedPayment":250`)) {
		return fmt.Errorf("update payload missing fields: %s", lastWrite)
	}
	fmt.Println("ROUND-TRIP OK")
	return nil
}

func fmtFloat(v *float64) string {
	if v == nil {
		return "<nil>"
	}
	return fmt.Sprintf("%g", *v)
}

func wantFloats(a *monarch.Account, apr, limit, minPay, planned float64) error {
	switch {
	case a.APR == nil || *a.APR != apr:
		return fmt.Errorf("apr=%s want %g", fmtFloat(a.APR), apr)
	case a.Limit == nil || *a.Limit != limit:
		return fmt.Errorf("limit=%s want %g", fmtFloat(a.Limit), limit)
	case a.MinimumPayment == nil || *a.MinimumPayment != minPay:
		return fmt.Errorf("minimumPayment=%s want %g", fmtFloat(a.MinimumPayment), minPay)
	case a.PlannedPayment == nil || *a.PlannedPayment != planned:
		return fmt.Errorf("plannedPayment=%s want %g", fmtFloat(a.PlannedPayment), planned)
	}
	return nil
}

func compactJSON(raw []byte) string {
	if len(raw) == 0 {
		return "{}"
	}
	var buf bytes.Buffer
	if err := json.Compact(&buf, raw); err != nil {
		return string(raw)
	}
	return buf.String()
}
