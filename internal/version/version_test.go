package version

import "testing"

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
