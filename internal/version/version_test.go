package version

import (
	"strings"
	"testing"
)

func TestVersionNotEmpty(t *testing.T) {
	if Version == "" {
		t.Fatal("Version must not be empty (fallback required)")
	}
}

func TestParseVersion(t *testing.T) {
	cases := []struct {
		in, want string
	}{
		{"0.1.0\n", "0.1.0"},
		{"0.3.0", "0.3.0"},
		{"", "dev"},
		{"   \n", "dev"},
	}
	for _, c := range cases {
		if got := parseVersion(c.in); got != c.want {
			t.Errorf("parseVersion(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestDefaults(t *testing.T) {
	if GitCommit == "" || BuildTime == "" || GoVersion == "" {
		t.Fatal("metadata defaults must not be empty")
	}
}

func TestGetters(t *testing.T) {
	if GetVersion() != Version {
		t.Errorf("GetVersion() = %q, want %q", GetVersion(), Version)
	}
	if GetGitCommit() != GitCommit {
		t.Errorf("GetGitCommit() = %q, want %q", GetGitCommit(), GitCommit)
	}
	if GetBuildTime() != BuildTime {
		t.Errorf("GetBuildTime() = %q, want %q", GetBuildTime(), BuildTime)
	}
	if GetGoVersion() != GoVersion {
		t.Errorf("GetGoVersion() = %q, want %q", GetGoVersion(), GoVersion)
	}
}

func TestLine(t *testing.T) {
	origCommit, origBuild := GitCommit, BuildTime
	defer func() { GitCommit, BuildTime = origCommit, origBuild }()

	cases := []struct {
		name         string
		commit       string
		buildTime    string
		wantContains string
	}{
		{
			name:         "полные метаданные",
			commit:       "1234567890abcdef",
			buildTime:    "2026-11-25T21:13:45Z",
			wantContains: "retag version " + Version + " (commit 1234567, built 2026-11-26T00:13 MSK)",
		},
		{
			name:         "короткий коммит",
			commit:       "abc1234",
			buildTime:    "2026-11-25T21:13:45Z",
			wantContains: "commit abc1234",
		},
		{
			name:         "unknown-время как есть",
			commit:       "abc1234",
			buildTime:    "unknown",
			wantContains: "built unknown",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			GitCommit, BuildTime = c.commit, c.buildTime
			got := Line("retag")
			if !strings.Contains(got, c.wantContains) {
				t.Errorf("Line(\"retag\") = %q, want contains %q", got, c.wantContains)
			}
		})
	}
}
