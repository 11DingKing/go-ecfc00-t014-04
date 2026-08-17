package api

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/hualong/patrol/internal/domain"
)

// TestHTTPMaterialCheckoutConflictStatus describes the expected REST behaviour
// when two patrol groups compete for one item.
//
// Input: POST /api/materials registers radio HM-1; group U1 checks it out; group
// U2 tries to check out the same radio; U1 then resends its own checkout.
//
// Expected output: U2 gets 409 Conflict and the ledger still shows U1, while U1's
// resend answers 200 OK without changing the holder.
func TestHTTPMaterialCheckoutConflictStatus(t *testing.T) {
	h, _ := newRouter(t)
	do(t, h, "POST", "/api/materials", map[string]string{"id": "HM-1", "name": "对讲机"})

	if rec := do(t, h, "POST", "/api/materials/HM-1/checkout", map[string]string{"borrower_id": "U1"}); rec.Code != http.StatusOK {
		t.Fatalf("checkout by U1: %d %s", rec.Code, rec.Body.String())
	}

	rec := do(t, h, "POST", "/api/materials/HM-1/checkout", map[string]string{"borrower_id": "U2"})
	if rec.Code != http.StatusConflict {
		t.Fatalf("checkout by a second borrower should be 409, got %d %s", rec.Code, rec.Body.String())
	}

	// Resending the same borrower's checkout stays an idempotent success.
	if rec := do(t, h, "POST", "/api/materials/HM-1/checkout", map[string]string{"borrower_id": "U1"}); rec.Code != http.StatusOK {
		t.Fatalf("resent checkout by U1 should be 200, got %d %s", rec.Code, rec.Body.String())
	}

	rec2 := do(t, h, "GET", "/api/materials", nil)
	var list []*domain.Material
	if err := json.Unmarshal(rec2.Body.Bytes(), &list); err != nil {
		t.Fatalf("decode materials: %v", err)
	}
	if len(list) != 1 {
		t.Fatalf("expected 1 material, got %d", len(list))
	}
	if list[0].BorrowerID != "U1" || list[0].Status != domain.MaterialCheckedOut {
		t.Fatalf("expected the ledger to still show U1 holding HM-1, got %+v", list[0])
	}
}
