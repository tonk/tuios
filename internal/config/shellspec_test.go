package config

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestSplitShell(t *testing.T) {
	dir := t.TempDir()
	spaced := filepath.Join(dir, "my shell")
	if err := os.WriteFile(spaced, nil, 0o755); err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name, spec, prog string
		args             []string
	}{
		{"plain", "/bin/bash", "/bin/bash", nil},
		{"login flag", "/bin/bash -l", "/bin/bash", []string{"-l"}},
		{"extra spaces", "  /bin/bash   -l  -i ", "/bin/bash", []string{"-l", "-i"}},
		{"existing path with a space", spaced, spaced, nil},
		{"empty", "", "", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			prog, args := SplitShell(tt.spec)
			if prog != tt.prog || !reflect.DeepEqual(args, tt.args) {
				t.Errorf("SplitShell(%q) = %q, %v; want %q, %v", tt.spec, prog, args, tt.prog, tt.args)
			}
		})
	}
}
