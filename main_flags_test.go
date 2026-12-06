package main

import (
	"bytes"
	"flag"
	"strings"
	"testing"
)

func TestParseArgs(t *testing.T) {
	tests := []struct {
		name     string
		args     []string
		want     cliOptions
		wantHelp bool
		wantErr  string
	}{
		{
			name: "defaults",
			args: nil,
			want: cliOptions{filename: "db.xml"},
		},
		{
			name: "positional filename",
			args: []string{"tests/db.xml"},
			want: cliOptions{filename: "tests/db.xml", fileSet: true},
		},
		{
			name: "serve short flag",
			args: []string{"-s"},
			want: cliOptions{serve: true, filename: "db.xml"},
		},
		{
			name: "serve long flag with filename",
			args: []string{"--serve", "tests/db.xml"},
			want: cliOptions{serve: true, filename: "tests/db.xml", fileSet: true},
		},
		{
			name: "serve with explicit addr",
			args: []string{"--serve", "--addr", "127.0.0.1:9090"},
			want: cliOptions{
				serve:    true,
				addr:     "127.0.0.1:9090",
				addrSet:  true,
				filename: "db.xml",
			},
		},
		{
			name:    "addr without serve",
			args:    []string{"--addr", "127.0.0.1:9090"},
			wantErr: "--addr requires --serve",
		},
		{
			name: "version long flag",
			args: []string{"--version"},
			want: cliOptions{version: true, filename: "db.xml"},
		},
		{
			name: "version short flag",
			args: []string{"-v"},
			want: cliOptions{version: true, filename: "db.xml"},
		},
		{
			name: "version wins over addr validation",
			args: []string{"--version", "--addr", "127.0.0.1:9090"},
			want: cliOptions{
				version:  true,
				addr:     "127.0.0.1:9090",
				addrSet:  true,
				filename: "db.xml",
			},
		},
		{
			name:     "help",
			args:     []string{"--help"},
			wantHelp: true,
		},
		{
			name:    "unknown flag",
			args:    []string{"--nope"},
			wantErr: "flag provided but not defined",
		},
		{
			name:    "too many filenames",
			args:    []string{"one.xml", "two.xml"},
			wantErr: "at most one filename",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseArgs(tt.args)

			if tt.wantHelp {
				if err != flag.ErrHelp {
					t.Fatalf("parseArgs() error = %v, want flag.ErrHelp", err)
				}
				return
			}
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("parseArgs() error = %v, want containing %q", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("parseArgs() failed: %v", err)
			}
			if got != tt.want {
				t.Errorf("parseArgs() = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestMainRunVersion(t *testing.T) {
	var stdout, stderr bytes.Buffer

	code := mainRun([]string{"--version"}, &stdout, &stderr)

	if code != 0 {
		t.Errorf("mainRun() = %d, want 0", code)
	}
	want := "fg-char-extract version " + version
	if !strings.Contains(stdout.String(), want) {
		t.Errorf("stdout = %q, want containing %q", stdout.String(), want)
	}
	if stderr.Len() != 0 {
		t.Errorf("stderr = %q, want empty", stderr.String())
	}
}

func TestMainRunVersionWinsOverUsageError(t *testing.T) {
	var stdout, stderr bytes.Buffer

	code := mainRun([]string{"-v", "--addr", "127.0.0.1:9090"}, &stdout, &stderr)

	if code != 0 {
		t.Errorf("mainRun() = %d, want 0", code)
	}
	if !strings.Contains(stdout.String(), "fg-char-extract version") {
		t.Errorf("stdout = %q, want version line", stdout.String())
	}
}

func TestMainRunUsageError(t *testing.T) {
	var stdout, stderr bytes.Buffer

	code := mainRun([]string{"--addr", "127.0.0.1:9090"}, &stdout, &stderr)

	if code != 2 {
		t.Errorf("mainRun() = %d, want 2", code)
	}
	if !strings.Contains(stderr.String(), "--addr requires --serve") {
		t.Errorf("stderr = %q, want --addr guidance", stderr.String())
	}
}

func TestMainRunHelp(t *testing.T) {
	var stdout, stderr bytes.Buffer

	code := mainRun([]string{"--help"}, &stdout, &stderr)

	if code != 0 {
		t.Errorf("mainRun() = %d, want 0", code)
	}
	if !strings.Contains(stdout.String(), "Usage:") {
		t.Errorf("stdout = %q, want usage text", stdout.String())
	}
}
