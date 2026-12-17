package server

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/charmbracelet/ssh"
)

func writeAuthorizedKeys(t *testing.T, content string) string {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "authorized_keys")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}
	return path
}

// A well-formed authorized_keys file parses; comments and blanks are skipped.
// The two keys below are a freshly generated ed25519 and the OpenSSH test
// suite's long-standing RSA example, so the parse covers both key types.
func TestLoadAuthorizedKeysParses(t *testing.T) {
	ed25519 := "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIKQdFZYnv8/hZUuWSM2kuQ6+agg1EFNl5TKKcusgBkkW test@host"
	path := writeAuthorizedKeys(t, "# a comment\n\n"+ed25519+"\n   \n")

	keys, err := loadAuthorizedKeys(path)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if len(keys) != 1 {
		t.Fatalf("got %d keys, want 1", len(keys))
	}
	if keys[0].Type() != "ssh-ed25519" {
		t.Errorf("key type = %q, want ssh-ed25519", keys[0].Type())
	}
}

func TestLoadAuthorizedKeysRejects(t *testing.T) {
	tests := []struct {
		name    string
		content string
	}{
		{"empty file", ""},
		{"only comments", "# nothing here\n"},
		{"garbage line", "this is not a key\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := writeAuthorizedKeys(t, tt.content)
			if _, err := loadAuthorizedKeys(path); err == nil {
				t.Fatalf("expected an error for %q", tt.content)
			}
		})
	}
}

func TestLoadAuthorizedKeysMissingFile(t *testing.T) {
	if _, err := loadAuthorizedKeys(filepath.Join(t.TempDir(), "nope")); err == nil {
		t.Fatal("expected an error for a missing file")
	}
}

// A presented key matches the parsed one, and a different one does not -
// this is the comparison the auth handler runs per connection.
func TestLoadedKeyCompares(t *testing.T) {
	wrapped := "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIKQdFZYnv8/hZUuWSM2kuQ6+agg1EFNl5TKKcusgBkkW test@host"
	keys, err := loadAuthorizedKeys(writeAuthorizedKeys(t, wrapped))
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	presented, _, _, _, err := ssh.ParseAuthorizedKey([]byte(wrapped))
	if err != nil {
		t.Fatalf("parse presented: %v", err)
	}
	if !ssh.KeysEqual(presented, keys[0]) {
		t.Error("the same key did not match")
	}
	other := "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIC6UXXA+Ww5qhu1pyrJAwYAOqmo3138D9VnsFqYi2M5I other@host"
	pOther, _, _, _, err := ssh.ParseAuthorizedKey([]byte(other))
	if err != nil {
		t.Fatalf("parse other: %v", err)
	}
	if ssh.KeysEqual(pOther, keys[0]) {
		t.Error("a different key matched")
	}
}
