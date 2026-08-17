package app

import (
	"errors"
	"testing"

	"github.com/hualong/patrol/internal/domain"
)

// TestCheckoutMaterialRejectsSecondBorrower describes the expected public
// behaviour of 物资出库登记 when two patrol groups want the same item.
//
// Input: radio M-RADIO-01 is checked out by group U1. Group U2 then tries to
// check out the very same radio, and afterwards U1 resends its own checkout
// because its terminal lost the link.
//
// Expected output: U2's attempt is refused and the refusal is classifiable as a
// material-busy conflict naming the current holder, while the stored record
// still shows U1 as the borrower. U1 resending its own checkout is an idempotent
// success that does not change the holder. After U1 returns the radio, U2 can
// take it.
func TestCheckoutMaterialRejectsSecondBorrower(t *testing.T) {
	svc, _ := newService(t)
	if err := svc.AddMaterial(&domain.Material{ID: "M-RADIO-01", Name: "对讲机"}); err != nil {
		t.Fatalf("add material: %v", err)
	}

	if err := svc.CheckoutMaterial("M-RADIO-01", "U1"); err != nil {
		t.Fatalf("first checkout by U1: %v", err)
	}

	err := svc.CheckoutMaterial("M-RADIO-01", "U2")
	if err == nil {
		t.Fatal("a second borrower must not be able to check out an item that is already on loan")
	}
	var busy domain.MaterialBusyError
	if !errors.As(err, &busy) {
		t.Fatalf("expected the refusal to be classifiable as domain.MaterialBusyError, got %#v (%v)", err, err)
	}
	if busy.Borrower != "U1" {
		t.Fatalf("expected the conflict to name the current holder U1, got %q", busy.Borrower)
	}
	if busy.ID != "M-RADIO-01" {
		t.Fatalf("expected the conflict to name material M-RADIO-01, got %q", busy.ID)
	}

	m := svc.Material("M-RADIO-01")
	if m.Status != domain.MaterialCheckedOut || m.BorrowerID != "U1" {
		t.Fatalf("the stored record must still show U1 as the holder, got %+v", m)
	}

	// The original borrower resending its own checkout is an idempotent success.
	if err := svc.CheckoutMaterial("M-RADIO-01", "U1"); err != nil {
		t.Fatalf("a resent checkout by the same borrower must succeed: %v", err)
	}
	if m := svc.Material("M-RADIO-01"); m.BorrowerID != "U1" {
		t.Fatalf("the holder must stay U1 after the resend, got %q", m.BorrowerID)
	}

	// Once returned, the item becomes available to the other group.
	if err := svc.ReturnMaterial("M-RADIO-01", "U1"); err != nil {
		t.Fatalf("return by U1: %v", err)
	}
	if err := svc.CheckoutMaterial("M-RADIO-01", "U2"); err != nil {
		t.Fatalf("checkout by U2 after the return: %v", err)
	}
	if m := svc.Material("M-RADIO-01"); m.BorrowerID != "U2" {
		t.Fatalf("expected U2 to hold the radio, got %q", m.BorrowerID)
	}
}

// TestReturnMaterialAfterConflictKeepsAccountability checks that a refused
// checkout leaves no trace on the ledger: only the real holder can write the
// item off.
func TestReturnMaterialAfterConflictKeepsAccountability(t *testing.T) {
	svc, _ := newService(t)
	if err := svc.AddMaterial(&domain.Material{ID: "M-FIRST-AID-01", Name: "急救包"}); err != nil {
		t.Fatalf("add material: %v", err)
	}
	if err := svc.CheckoutMaterial("M-FIRST-AID-01", "U1"); err != nil {
		t.Fatalf("checkout by U1: %v", err)
	}
	if err := svc.CheckoutMaterial("M-FIRST-AID-01", "U2"); err == nil {
		t.Fatal("expected the second borrower to be refused")
	}
	// U2 never held the item, so U2 must not be able to write it off.
	if err := svc.ReturnMaterial("M-FIRST-AID-01", "U2"); err == nil {
		t.Fatal("a group that never held the item must not be able to return it")
	}
	if err := svc.ReturnMaterial("M-FIRST-AID-01", "U1"); err != nil {
		t.Fatalf("return by the real holder U1: %v", err)
	}
	if m := svc.Material("M-FIRST-AID-01"); m.Status != domain.MaterialAvailable || m.BorrowerID != "" {
		t.Fatalf("expected the item to be available with no holder, got %+v", m)
	}
}
