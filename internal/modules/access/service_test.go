package access

import "testing"

func TestPaymentPermissionOnlyForCashierPOS(t *testing.T) {
	for _, tc := range []struct {
		name  string
		actor Identity
		want  bool
	}{
		{"kasir", Identity{Permissions: map[string]bool{"parking.pay": true, "shifts.manage": true}}, true},
		{"superadmin", Identity{Superadmin: true}, false},
		{"admin", Identity{Permissions: map[string]bool{"parking.pay": true, "users.manage": true}}, false},
		{"spv", Identity{Permissions: map[string]bool{"parking.pay": true, "shifts.approve": true}}, false},
		{"lintas store", Identity{CrossStoreReports: true, Permissions: map[string]bool{"parking.pay": true}}, false},
		{"tanpa izin", Identity{}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.actor.Can("parking.pay"); got != tc.want {
				t.Fatalf("payment permission = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestShiftOperationOnlyForCashierPOS(t *testing.T) {
	for _, actor := range []Identity{
		{Superadmin: true},
		{Permissions: map[string]bool{"parking.pay": true, "shifts.manage": true, "users.manage": true}},
		{Permissions: map[string]bool{"parking.pay": true, "shifts.manage": true, "shifts.approve": true}},
	} {
		if actor.Can("shifts.manage") {
			t.Fatal("management account can operate cashier shifts")
		}
		if !actor.Can("shifts.view") {
			t.Fatal("management account lost shift visibility")
		}
	}
	actor := Identity{Permissions: map[string]bool{"parking.pay": true, "shifts.manage": true}}
	if !actor.Can("shifts.manage") {
		t.Fatal("cashier cannot operate POS shifts")
	}
}
