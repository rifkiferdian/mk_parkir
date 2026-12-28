package store

import (
	"strings"
	"testing"
)

func validInput() Input {
	return Input{Code: "MK1", Name: "MK Mart", Address: "Jalan Merdeka 1", Timezone: "Asia/Jakarta", Status: "1"}
}

func TestNormalizeAndValidate(t *testing.T) {
	input := validInput()
	input.Code = " mk-jkt "
	input.Name = " MK Mart "
	input.ReceiptFooter = " Terima kasih "
	input = Normalize(input)
	if input.Code != "MK-JKT" || input.Name != "MK Mart" || input.ReceiptFooter != "Terima kasih" || len(Validate(input)) != 0 {
		t.Fatalf("normalization failed: %+v", input)
	}
	for _, tc := range []struct {
		name   string
		change func(*Input)
		field  string
	}{
		{"kode kosong", func(i *Input) { i.Code = "" }, "code"},
		{"kode invalid", func(i *Input) { i.Code = "MK 1" }, "code"},
		{"kode panjang", func(i *Input) { i.Code = strings.Repeat("M", 33) }, "code"},
		{"nama kosong", func(i *Input) { i.Name = "" }, "name"},
		{"nama unicode", func(i *Input) { i.Name = strings.Repeat("店", 151) }, "name"},
		{"alamat kosong", func(i *Input) { i.Address = "" }, "address"},
		{"alamat panjang", func(i *Input) { i.Address = strings.Repeat("a", 2001) }, "address"},
		{"zona invalid", func(i *Input) { i.Timezone = "UTC" }, "timezone"},
		{"footer panjang", func(i *Input) { i.ReceiptFooter = strings.Repeat("a", 501) }, "receipt_footer"},
		{"status invalid", func(i *Input) { i.Status = "true" }, "is_active"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			input := validInput()
			tc.change(&input)
			if Validate(input)[tc.field] == "" {
				t.Fatalf("missing validation for %s", tc.field)
			}
		})
	}
	for _, zone := range Zones {
		input := validInput()
		input.Timezone = zone.Value
		if len(Validate(input)) != 0 {
			t.Fatalf("zone rejected: %s", zone.Value)
		}
	}
}
