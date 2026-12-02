package config

import (
	"os"
	"strings"
)

// SplitShell splits a preferred_shell value into the program and its
// arguments, so "/bin/bash -l" starts /bin/bash with -l. Arguments are
// separated by whitespace; there is no quoting.
//
// A value that has no whitespace, or that names an existing file as a whole
// (such as "C:\Program Files\PowerShell\pwsh.exe"), is a plain program
// path without arguments.
func SplitShell(spec string) (string, []string) {
	spec = strings.TrimSpace(spec)
	if !strings.ContainsAny(spec, " \t") {
		return spec, nil
	}
	if _, err := os.Stat(spec); err == nil {
		return spec, nil
	}
	fields := strings.Fields(spec)
	return fields[0], fields[1:]
}

// ShellProgram is the program part of a preferred_shell value, without its
// arguments.
func ShellProgram(spec string) string {
	prog, _ := SplitShell(spec)
	return prog
}
