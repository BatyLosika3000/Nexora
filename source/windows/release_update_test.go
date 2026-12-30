package main

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"testing"
)

type mockGit func(*http.Request) (*http.Response, error)

func (m mockGit) RoundTrip(r *http.Request) (*http.Response, error) { return m(r) }
func releaseFixture(v string, data []byte) gitRelease {
	return gitRelease{Tag: "v" + v, Assets: []gitAsset{{ID: 123, State: "uploaded", Name: "Nexora-" + v + "-Windows.zip", Size: int64(len(data)), Digest: fmt.Sprintf("sha256:%x", sha256.Sum256(data))}}}
}
func TestReleasePolicy(t *testing.T) {
	data := []byte("test")
	older := releaseFixture("1.2.0-alpha8", data)
	next := releaseFixture("1.2.0-alpha10", data)
	draft := releaseFixture("2.0.0", data)
	draft.Draft = true
	pre := releaseFixture("1.2.1-beta1", data)
	pre.Prerelease = true
	invalid := releaseFixture("../../x", data)
	for _, tc := range []struct {
		from, want string
		items      []gitRelease
	}{
		{"1.2.0-alpha9", "1.2.0-alpha10", []gitRelease{draft, invalid, next, older}},
		{"1.2.0", "", []gitRelease{next, pre}},
		{"1.2.0-alpha10", "", []gitRelease{next, older}},
		{"1.2.0-rc3", "1.2.0", []gitRelease{releaseFixture("1.2.0", data), next}},
	} {
		o, e := chooseRelease(tc.items, tc.from)
		if e != nil || o.Version != tc.want {
			t.Fatal(o, e)
		}
	}
	next.Assets[0].Digest = ""
	if _, e := chooseRelease([]gitRelease{next}, "1.2.0-alpha9"); e != errUnsafe {
		t.Fatal("missing digest")
	}
	for _, url := range []string{"http://github.com/x", "https://github.com.evil.example/x", "https://example.com@github.com", "https://github.com:8080"} {
		r, _ := http.NewRequest("GET", url, nil)
		if updateRedirect(r, nil) == nil {
			t.Fatal(url)
		}
	}
}
func TestUpdateRollback(t *testing.T) {
	dir, dest := t.TempDir(), t.TempDir()
	for path, data := range map[string]string{filepath.Join(dir, appBinary): "new", filepath.Join(dir, radioBinary): "dll", filepath.Join(dest, appBinary): "old", filepath.Join(dest, radioBinary): "oldDLL"} {
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	failure := errors.New("launch failed")
	e := installAndStart(filepath.Join(dir, appBinary), dest, fmt.Sprintf("%x", sha256.Sum256([]byte("dll"))), func() error { return failure })
	if e != failure {
		t.Fatal(e)
	}
	for path, want := range map[string]string{appBinary: "old", radioBinary: "oldDLL"} {
		b, _ := os.ReadFile(filepath.Join(dest, path))
		if string(b) != want {
			t.Fatal(path)
		}
	}
}
func TestUpdateTransport(t *testing.T) {
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	v := "9.0.0"
	real := os.Getenv("NEXORA_TEST_EXE")
	for name, path := range map[string]string{"Nexora-" + v + ".exe": real, radioBinary: os.Getenv("NEXORA_TEST_DLL"), "docs.txt": ""} {
		out, e := w.Create(name)
		if e != nil {
			t.Fatal(e)
		}
		if path == "" {
			out.Write([]byte("invalid PE"))
			continue
		}
		b, e := os.ReadFile(path)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = out.Write(b); e != nil {
			t.Fatal(e)
		}
	}
	if e := w.Close(); e != nil {
		t.Fatal(e)
	}
	data := buf.Bytes()
	list, _ := json.Marshal([]gitRelease{releaseFixture(v, data)})
	old := gitClient
	defer func() { gitClient = old }()
	id := updateRepoID
	gitClient = &http.Client{Transport: mockGit(func(r *http.Request) (*http.Response, error) {
		var b []byte
		switch r.URL.String() {
		case updateAPI:
			b = []byte(fmt.Sprintf(`{"id":%d,"full_name":"%s"}`, id, updateRepo))
		case updateAPI + "/releases?per_page=30":
			b = list
		case updateAPI + "/releases/assets/123":
			if r.Header.Get("Accept") != "application/octet-stream" {
				t.Fatal("binary accept")
			}
			b = data
		default:
			t.Fatal(r.URL)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(b)), ContentLength: int64(len(b))}, nil
	})}
	ctx := context.Background()
	o, e := findUpdate(ctx)
	if e != nil || o.Version != v {
		t.Fatal(o, e)
	}
	dir, e := downloadRelease(ctx, o, t.TempDir())
	if real == "" {
		if e != errUnsafe {
			t.Fatal("accepted invalid image")
		}
	} else {
		if e != nil {
			t.Fatal(e)
		}
		files, e := os.ReadDir(dir)
		if e != nil || len(files) != 2 {
			t.Fatal(files, e)
		}
		for _, name := range []string{appBinary, radioBinary} {
			if _, e = os.Stat(filepath.Join(dir, name)); e != nil {
				t.Fatal(e)
			}
		}
	}
	data[5] ^= 1
	if _, e = downloadRelease(ctx, o, t.TempDir()); e != errUnsafe {
		t.Fatal("digest mismatch accepted")
	}
	id++
	if _, e = findUpdate(ctx); e != errUnsafe {
		t.Fatal("incorrect repo")
	}
}

// Validate a built release against the updater without running any Windows code.
func TestPackagedUpdate(t *testing.T) {
	path := os.Getenv("NEXORA_TEST_ARCHIVE")
	if path == "" {
		t.Skip("set NEXORA_TEST_ARCHIVE to the built ZIP")
	}
	data, e := os.ReadFile(path)
	if e != nil {
		t.Fatal(e)
	}
	f := releaseFixture(appVersion, data)
	if filepath.Base(path) != f.Assets[0].Name {
		t.Fatal("unexpected archive name")
	}
	dir, e := stageUpdate(data, updateOffer{appVersion, f.Assets[0]}, t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	exe := filepath.Join(dir, appBinary)
	dll, e := os.ReadFile(filepath.Join(dir, radioBinary))
	if e != nil {
		t.Fatal(e)
	}
	dest := t.TempDir()
	if e = installRelease(exe, dest, fmt.Sprintf("%x", sha256.Sum256(dll))); e != nil {
		t.Fatal(e)
	}
	for _, name := range []string{appBinary, radioBinary} {
		a, e := os.ReadFile(filepath.Join(dir, name))
		if e != nil {
			t.Fatal(e)
		}
		b, e := os.ReadFile(filepath.Join(dest, name))
		if e != nil || !bytes.Equal(a, b) {
			t.Fatal(name, e)
		}
	}
}

func TestPublicDownloadURL(t *testing.T) {
	r := releaseFixture("2.0.0", []byte("test"))
	a := &r.Assets[0]
	a.BrowserDownloadURL = releasePage + "/download/" + r.Tag + "/" + a.Name
	if _, e := chooseRelease([]gitRelease{r}, appVersion); e != nil {
		t.Fatal(e)
	}
	a.BrowserDownloadURL = "https://github.com/other/project/releases/download/" + r.Tag + "/" + a.Name
	if _, e := chooseRelease([]gitRelease{r}, appVersion); e != errUnsafe {
		t.Fatal(e)
	}
}
func TestGitFailureDetails(t *testing.T) {
	for _, c := range []struct {
		code            int
		remaining, kind string
	}{{403, "0", "rate_limit"}, {403, "3", "http_403"}, {429, "", "rate_limit"}, {404, "", "http_404"}, {503, "", "http_503"}} {
		if got := gitError(gitHTTP(c.code, c.remaining)); got != c.kind {
			t.Fatal(got, c.kind)
		}
	}
	if gitError(context.DeadlineExceeded) != "timeout" || gitError(errUnsafe) != "verification" {
		t.Fatal("classification")
	}
}
func TestLiveRepository(t *testing.T) {
	if os.Getenv("NEXORA_LIVE_GITHUB") != "1" {
		t.Skip("live GitHub check is optional")
	}
	o, e := findUpdate(context.Background())
	if e != nil {
		t.Fatal(e, gitError(e))
	}
	t.Logf("Available release: %q", o.Version)
}

func TestConfiguredUpdateProxy(t *testing.T) {
	for _, c := range []struct{ server, bypass, want string }{
		{"127.0.0.1:7890", "", "http://127.0.0.1:7890"},
		{"http=127.0.0.1:8080;https=127.0.0.1:7890", "<local>", "http://127.0.0.1:7890"},
		{"127.0.0.1:7890", "*.github.com", ""},
		{"http=127.0.0.1:8080", "", ""},
		{"http://user:pass@127.0.0.1:7890", "", ""},
	} {
		got := ""
		if u := configuredUpdateProxy(c.server, c.bypass, "api.github.com"); u != nil {
			got = u.String()
		}
		if got != c.want {
			t.Fatal(got, c.want)
		}
	}
}
