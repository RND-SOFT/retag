package registry

import (
	"strings"
	"testing"
)

func TestParseImage(t *testing.T) {
	cases := []struct {
		in      string
		want    Image
		full    string // ожидаемый Full(); пусто — равен входу
		wantErr string
	}{
		{
			in:   "harbor.rnds.pro/aggredator/admin:1f86c981-qa",
			want: Image{Host: "harbor.rnds.pro", Repo: "aggredator/admin", Tag: "1f86c981-qa"},
		},
		{
			in:   "harbor.rnds.pro/aggredator/admin",
			want: Image{Host: "harbor.rnds.pro", Repo: "aggredator/admin", Tag: "latest"},
			full: "harbor.rnds.pro/aggredator/admin:latest",
		},
		{
			in:   "host:5000/a:b",
			want: Image{Host: "host:5000", Repo: "a", Tag: "b"},
		},
		{
			in:   "host:5000/a",
			want: Image{Host: "host:5000", Repo: "a", Tag: "latest"},
			full: "host:5000/a:latest",
		},
		{
			in:   "localhost/x:v1",
			want: Image{Host: "localhost", Repo: "x", Tag: "v1"},
		},
		{
			in:      "foo/bar:tag",
			wantErr: "образ должен включать реестр",
		},
		{
			in:      "foo/bar",
			wantErr: "образ должен включать реестр",
		},
		{
			in:      "harbor.rnds.pro/aggredator/admin:",
			wantErr: "пустой тег",
		},
		{
			in:      "a/b@sha256:abc",
			wantErr: "digest-ссылки не поддерживаются",
		},
		{
			in:      "busybox",
			wantErr: "образ должен включать реестр",
		},
		{
			in:      "harbor.rnds.pro/",
			wantErr: "пустой путь репозитория",
		},
	}
	for _, tc := range cases {
		t.Run(tc.in, func(t *testing.T) {
			got, err := ParseImage(tc.in)
			if tc.wantErr != "" {
				if err == nil {
					t.Fatalf("ParseImage(%q) = %+v, want error %q", tc.in, got, tc.wantErr)
				}
				if !strings.Contains(err.Error(), tc.wantErr) {
					t.Errorf("ParseImage(%q) error = %q, want contains %q", tc.in, err.Error(), tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("ParseImage(%q): %v", tc.in, err)
			}
			if got != tc.want {
				t.Errorf("ParseImage(%q) = %+v, want %+v", tc.in, got, tc.want)
			}

			wantFull := tc.full
			if wantFull == "" {
				wantFull = tc.in
			}
			if got.Full() != wantFull {
				t.Errorf("Full() = %q, want %q", got.Full(), wantFull)
			}

			// Full() разбирается обратно тем же образом (roundtrip).
			back, err := ParseImage(got.Full())
			if err != nil {
				t.Fatalf("ParseImage(Full() = %q): %v", got.Full(), err)
			}
			if back != got {
				t.Errorf("roundtrip: ParseImage(%q) = %+v, want %+v", got.Full(), back, got)
			}
		})
	}
}

func TestFull(t *testing.T) {
	img := Image{Host: "harbor.rnds.pro", Repo: "aggredator/admin", Tag: "v1.2.3"}
	if got, want := img.Full(), "harbor.rnds.pro/aggredator/admin:v1.2.3"; got != want {
		t.Errorf("Full() = %q, want %q", got, want)
	}
}
