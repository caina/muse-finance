package dedupe

import "testing"

func txn(id, statement, description string) Txn {
	return Txn{
		ID: id, AccountID: "acc", StatementID: statement,
		BookedOn: "2026-11-06", AmountCents: -15000,
		Description: description, Counterparty: "DEPOT BANK",
		CreatedAt: "2026-11-07 10:00:00", Splits: 1,
	}
}

func TestEREFDuplicateAcrossMasking(t *testing.T) {
	groups := FindGroups([]Txn{
		txn("a", "s1", "1234567890 IE00B4L5Y983 Kauf EREF: DT1/42 MREF: X"),
		txn("b", "s2", "1234567890 IE00****Y983 Kauf EREF: DT1/42 MREF: X"),
	})
	if len(groups) != 1 || groups[0].Rule != "eref" || len(groups[0].Removed) != 1 {
		t.Fatalf("groups = %+v", groups)
	}
}

func TestMaskedDescriptionDuplicate(t *testing.T) {
	groups := FindGroups([]Txn{
		txn("a", "s1", "Rent "+"DE00"+"123456789012345678"+" November"),
		txn("b", "s2", "Rent DE00**************5678 November"),
	})
	if len(groups) != 1 || groups[0].Rule != "masked-description" {
		t.Fatalf("groups = %+v", groups)
	}
}

func TestIdenticalRowsInOneStatementAreReal(t *testing.T) {
	groups := FindGroups([]Txn{
		txn("a", "s1", "COFFEE SHOP"),
		txn("b", "s1", "COFFEE SHOP"),
	})
	if len(groups) != 0 {
		t.Fatalf("groups = %+v", groups)
	}
}

func TestKeeperPrefersCategorised(t *testing.T) {
	plain := txn("a", "s1", "SHOP EREF: R1")
	categorised := txn("b", "s2", "SHOP EREF: R1")
	categorised.Categorised = 1
	groups := FindGroups([]Txn{plain, categorised})
	if len(groups) != 1 || groups[0].Keeper.ID != "b" {
		t.Fatalf("groups = %+v", groups)
	}
}

func TestRecurringEREFOnDifferentDatesIsReal(t *testing.T) {
	a := txn("a", "s1", "TELECOM EREF: CUSTOMER42")
	b := txn("b", "s2", "TELECOM EREF: CUSTOMER42")
	b.BookedOn = "2026-12-06"
	if groups := FindGroups([]Txn{a, b}); len(groups) != 0 {
		t.Fatalf("groups = %+v", groups)
	}
}

func TestDifferentAmountsAreNotDuplicates(t *testing.T) {
	a := txn("a", "s1", "SHOP EREF: R1")
	b := txn("b", "s2", "SHOP EREF: R1")
	b.AmountCents = -16000
	if groups := FindGroups([]Txn{a, b}); len(groups) != 0 {
		t.Fatalf("groups = %+v", groups)
	}
}
