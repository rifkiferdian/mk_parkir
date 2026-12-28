package user

import "testing"

func TestValidateUser(t *testing.T) {
	valid := Input{Name: "Kasir", Username: "kasir.mk1", Password: "testpw", Confirmation: "testpw", Status: "1"}
	if fields := Validate(valid, true); len(fields) != 0 {
		t.Fatal(fields)
	}
	for _, tc := range []struct {
		name   string
		change func(*Input)
		field  string
	}{
		{"short password", func(i *Input) { i.Password = "short"; i.Confirmation = "short" }, "password"},
		{"confirmation", func(i *Input) { i.Confirmation = "different" }, "confirmation"},
		{"invalid username", func(i *Input) { i.Username = "admin user" }, "username"},
		{"empty name", func(i *Input) { i.Name = " " }, "name"},
		{"status", func(i *Input) { i.Status = "bad" }, "is_active"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			input := valid
			tc.change(&input)
			if Validate(input, true)[tc.field] == "" {
				t.Fatalf("missing %s", tc.field)
			}
		})
	}
	valid.Password = ""
	valid.Confirmation = ""
	if fields := Validate(valid, false); len(fields) != 0 {
		t.Fatal("blank password must preserve password on edit", fields)
	}
}
