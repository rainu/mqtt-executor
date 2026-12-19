package main

import (
	"io/ioutil"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestResolvePassword(t *testing.T) {
	cases := []struct {
		name, content, want string
		bad                 bool
	}{
		{"exact", "abc:$'\"; \t", "abc:$'\"; \t", false},
		{"spaces", "  secret  ", "  secret  ", false},
		{"lf", "secret\n", "secret", false},
		{"crlf", "secret\r\n", "secret", false},
		{"empty", "", "", true},
		{"newline-only", "\n", "", true},
		{"multiline", "one\ntwo", "", true},
		{"double-newline", "one\n\n", "", true},
		{"bare-cr", "secret\r", "", true},
		{"nul", "one\x00two", "", true},
		{"oversize", strings.Repeat("x", 65537), "", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir, err := ioutil.TempDir("", "mqtt-password-test-")
			if err != nil {
				t.Fatal(err)
			}
			defer os.RemoveAll(dir)
			path := filepath.Join(dir, "password")
			if err := ioutil.WriteFile(path, []byte(tc.content), 0600); err != nil {
				t.Fatal(err)
			}
			got, err := resolvePassword("", path)
			if (err != nil) != tc.bad {
				t.Fatal("unexpected success/error")
			}
			if !tc.bad && got != tc.want {
				t.Fatal("password bytes changed")
			}
			if err != nil && tc.content != "" && strings.Contains(err.Error(), tc.content) {
				t.Fatal("secret leaked")
			}
		})
	}
}
func TestResolvePasswordErrorsAndLegacy(t *testing.T) {
	if got, err := resolvePassword("legacy", ""); err != nil || got != "legacy" {
		t.Fatal("legacy failed")
	}
	for _, path := range []string{"/definitely/missing/password", "."} {
		if _, err := resolvePassword("", path); err == nil {
			t.Fatal("expected failure")
		}
	}
	if _, err := resolvePassword("secret", "/unused"); err == nil {
		t.Fatal("conflict accepted")
	}
}
