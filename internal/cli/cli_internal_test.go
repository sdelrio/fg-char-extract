package cli

import (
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
			args: []string{"testdata/db.xml"},
			want: cliOptions{filename: "testdata/db.xml", fileSet: true},
		},
		{
			name: "serve short flag",
			args: []string{"-s"},
			want: cliOptions{serve: true, filename: "db.xml"},
		},
		{
			name: "serve long flag with filename",
			args: []string{"--serve", "testdata/db.xml"},
			want: cliOptions{serve: true, filename: "testdata/db.xml", fileSet: true},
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
			t.Parallel()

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
