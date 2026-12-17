package app

import "testing"

func TestIdempotentOperations(t *testing.T) {
	found := false
	for _, m := range defaults.middleware {
		if m.name == "idempotency" && m.order == Idempotency {
			found = true
		}
	}
	if !found {
		t.Fatal("the idempotency stage is not registered")
	}
	ops, err := idempotentOperations()
	if err != nil {
		t.Fatal(err)
	}
	if len(ops) < 10 {
		t.Fatalf("only %d operations take Idempotency-Key", len(ops))
	}
	// createOwnToken returns the token once, so its response is never stored
	// (SEC-023, OQ-M1-03).
	if ops["POST /api/v1/auth/tokens"] {
		t.Fatal("createOwnToken is stored")
	}
	if !ops["POST /api/v1/discovery-scopes"] {
		t.Fatalf("createDiscoveryScope is not stored: %v", ops)
	}
}
