package cli

import (
	"bytes"
	"encoding/json"
	"runtime"
	"strings"
	"testing"

	"learningwiki/internal/buildinfo"
)

func TestVersion(t *testing.T) {
	run := func(args ...string) string {
		t.Helper()
		var out, stderr bytes.Buffer
		if err := Run(t.Context(), args, nil, &out, &stderr); err != nil {
			t.Fatalf("%v: %v (%s)", args, err, stderr.String())
		}
		return strings.TrimSpace(out.String())
	}
	if got := run("--version"); got != "learningwiki "+buildinfo.Version {
		t.Fatal(got)
	}
	if got := run("version"); got != buildinfo.Version {
		t.Fatal(got)
	}
	var version string
	if err := json.Unmarshal([]byte(run("version", "--json")), &version); err != nil || version != buildinfo.Version {
		t.Fatalf("version --json 应返回版本字符串，得到 %q (%v)", version, err)
	}
	var info map[string]string
	if err := json.Unmarshal([]byte(run("version", "--verbose", "--json")), &info); err != nil {
		t.Fatal(err)
	}
	if info["version"] != version || info["commit"] != buildinfo.Commit || info["go_version"] != runtime.Version() ||
		info["os"] != runtime.GOOS || info["arch"] != runtime.GOARCH {
		t.Fatal(info)
	}
}

func TestUpdateInvalidTarget(t *testing.T) {
	var stdout, stderr bytes.Buffer
	err := Run(t.Context(), []string{"update", "--to=", "--json", "--config", "missing"}, nil, &stdout, &stderr)
	if err == nil || stdout.Len() != 0 || !json.Valid(stderr.Bytes()) || !strings.Contains(stderr.String(), "--to") {
		t.Fatalf("err=%v stdout=%s stderr=%s", err, stdout.String(), stderr.String())
	}
}
