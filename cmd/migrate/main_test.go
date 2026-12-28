package main

import "testing"

func TestParseArgs(t *testing.T) {
	cases := []struct {
		args    []string
		command string
		steps   int
		invalid bool
	}{
		{[]string{"up"}, "up", 0, false},
		{[]string{"version"}, "version", 0, false},
		{[]string{"down"}, "down", 1, false},
		{[]string{"down", "3"}, "down", 3, false},
		{nil, "", 0, true},
		{[]string{"down", "0"}, "", 0, true},
		{[]string{"down", "-1"}, "", 0, true},
		{[]string{"down", "all"}, "", 0, true},
		{[]string{"up", "1"}, "", 0, true},
		{[]string{"reset"}, "", 0, true},
	}
	for _, tc := range cases {
		command, steps, err := parseArgs(tc.args)
		if (err != nil) != tc.invalid || command != tc.command || steps != tc.steps {
			t.Errorf("parseArgs(%v) = %q, %d, %v", tc.args, command, steps, err)
		}
	}
}

func TestConnectionConfigEscapesCredentialsAndUsesUTC(t *testing.T) {
	t.Setenv("DB_NAME", "mk_test")
	t.Setenv("DB_USER", "tester")
	t.Setenv("DB_PASSWORD", "special@:/?#password")
	t.Setenv("DB_HOST", "::1")
	t.Setenv("DB_PORT", "3306")
	cfg, err := connectionConfig()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Addr != "[::1]:3306" || cfg.Passwd != "special@:/?#password" || cfg.Params["time_zone"] != "'+00:00'" || !cfg.MultiStatements {
		t.Fatal("konfigurasi koneksi tidak sesuai")
	}
	t.Setenv("DB_PORT", "invalid")
	if _, err := connectionConfig(); err == nil {
		t.Fatal("port tidak valid harus ditolak")
	}
	t.Setenv("DB_PORT", "3306")
	t.Setenv("DB_NAME", "")
	if _, err := connectionConfig(); err == nil {
		t.Fatal("database kosong harus ditolak")
	}
}
