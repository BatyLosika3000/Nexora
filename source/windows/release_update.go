package main

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"debug/pe"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Both the repository identity and the release channel are part of the trust
// policy. A moved or re-created repository requires a new manual build.
const appVersion = "1.3.0"
const updateRepo = "BatyLosika3000/Nexora"
const updateRepoID int64 = 1514643169
const updateAPI = "https://api.github.com/repos/" + updateRepo
const releasePage = "https://github.com/" + updateRepo + "/releases"
const maxReleaseBytes = 128 << 20

var versionPattern = regexp.MustCompile(`^v?(0|[1-9][0-9]{0,5})\.(0|[1-9][0-9]{0,5})\.(0|[1-9][0-9]{0,5})(?:-(alpha|beta|rc)\.?([1-9][0-9]{0,5}))?$`)

type releaseVersion [5]int

func parseRelease(s string) (v releaseVersion, ok bool) {
	m := versionPattern.FindStringSubmatch(s)
	if m == nil {
		return v, false
	}
	for i := 0; i < 3; i++ {
		v[i], _ = strconv.Atoi(m[i+1])
	}
	v[3] = map[string]int{"alpha": 1, "beta": 2, "rc": 3, "": 4}[m[4]]
	v[4], _ = strconv.Atoi(m[5])
	return v, true
}
func (v releaseVersion) newer(old releaseVersion) bool {
	for i, n := range v {
		if n != old[i] {
			return n > old[i]
		}
	}
	return false
}

type gitAsset struct {
	ID                  int64
	Name, Digest, State string
	BrowserDownloadURL  string `json:"browser_download_url"`
	Size                int64
}
type gitRelease struct {
	Tag               string `json:"tag_name"`
	Draft, Prerelease bool
	Assets            []gitAsset
}
type updateOffer struct {
	Version string
	Asset   gitAsset
}

var errUnsafe = errors.New("release verification failed")

func chooseRelease(items []gitRelease, current string) (out updateOffer, err error) {
	base, ok := parseRelease(current)
	if !ok {
		return out, errUnsafe
	}
	best := base
	for _, item := range items {
		v, valid := parseRelease(item.Tag)
		if !valid || item.Draft || !v.newer(best) || base[3] == 4 && (item.Prerelease || v[3] != 4) {
			continue
		}
		version := strings.TrimPrefix(item.Tag, "v")
		for _, a := range item.Assets {
			if a.Name != "Nexora-"+version+"-Windows.zip" || a.State != "uploaded" {
				continue
			}
			raw, e := hex.DecodeString(strings.TrimPrefix(a.Digest, "sha256:"))
			if e != nil || len(raw) != 32 || !strings.HasPrefix(a.Digest, "sha256:") || a.ID <= 0 || a.Size <= 0 || a.Size > maxReleaseBytes {
				return updateOffer{}, errUnsafe
			}
			expected := releasePage + "/download/" + item.Tag + "/" + a.Name
			if a.BrowserDownloadURL != "" && a.BrowserDownloadURL != expected {
				return updateOffer{}, errUnsafe
			}
			best = v
			out = updateOffer{version, a}
		}
	}
	return out, nil
}
func updateRedirect(req *http.Request, via []*http.Request) error {
	if req.URL.Scheme != "https" || req.URL.User != nil || req.URL.Port() != "" || len(via) >= 5 {
		return errUnsafe
	}
	switch req.URL.Hostname() {
	case "api.github.com", "github.com", "release-assets.githubusercontent.com", "objects.githubusercontent.com", "github-releases.githubusercontent.com":
		return nil
	}
	return errUnsafe
}

var gitClient = &http.Client{Timeout: 2 * time.Minute, CheckRedirect: updateRedirect}

type gitFailure struct {
	Kind string
	HTTP int
}

func (e *gitFailure) Error() string { return fmt.Sprintf("GitHub: %s (%d)", e.Kind, e.HTTP) }
func gitError(err error) string {
	if errors.Is(err, errUnsafe) {
		return "verification"
	}
	var f *gitFailure
	if errors.As(err, &f) {
		return f.Kind
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return "timeout"
	}
	var n net.Error
	if errors.As(err, &n) && n.Timeout() {
		return "timeout"
	}
	var dns *net.DNSError
	if errors.As(err, &dns) {
		return "dns"
	}
	var cert x509.UnknownAuthorityError
	var hostname x509.HostnameError
	var invalid x509.CertificateInvalidError
	var tlsErr *tls.CertificateVerificationError
	if errors.As(err, &cert) || errors.As(err, &hostname) || errors.As(err, &invalid) || errors.As(err, &tlsErr) {
		return "tls"
	}
	return "network"
}
func gitHTTP(code int, remaining string) *gitFailure {
	kind := fmt.Sprintf("http_%d", code)
	if code == 429 || code == 403 && remaining == "0" {
		kind = "rate_limit"
	}
	return &gitFailure{kind, code}
}

func fetchGit(ctx context.Context, path string, limit int64, binary bool) ([]byte, error) {
	return fetchGitURL(ctx, updateAPI+path, limit, binary)
}
func fetchGitURL(ctx context.Context, url string, limit int64, binary bool) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return nil, err
	}
	if updateRedirect(req, nil) != nil {
		return nil, errUnsafe
	}
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	req.Header.Set("User-Agent", "Nexora-Windows/"+appVersion)
	req.Header.Set("Accept", "application/vnd.github+json")
	if binary {
		req.Header.Set("Accept", "application/octet-stream")
	}
	res, err := gitClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return nil, gitHTTP(res.StatusCode, res.Header.Get("X-RateLimit-Remaining"))
	}
	if res.ContentLength > limit {
		return nil, errUnsafe
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, errUnsafe
	}
	return data, nil
}
func fetchGitMetadata(ctx context.Context, path string, limit int64) ([]byte, error) {
	data, e := fetchGit(ctx, path, limit, false)
	if e == nil {
		return data, nil
	}
	var f *gitFailure
	if errors.As(e, &f) && f.HTTP >= 500 && f.HTTP <= 599 || gitError(e) == "network" {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(750 * time.Millisecond):
		}
		return fetchGit(ctx, path, limit, false)
	}
	return nil, e
}
func findUpdate(ctx context.Context) (updateOffer, error) {
	ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	var repo struct {
		ID       int64
		FullName string `json:"full_name"`
	}
	raw, err := fetchGitMetadata(ctx, "", 512<<10)
	if err != nil {
		return updateOffer{}, err
	}
	if json.Unmarshal(raw, &repo) != nil || repo.ID != updateRepoID || !strings.EqualFold(repo.FullName, updateRepo) {
		return updateOffer{}, errUnsafe
	}
	raw, err = fetchGitMetadata(ctx, "/releases?per_page=30", 4<<20)
	if err != nil {
		return updateOffer{}, err
	}
	var list []gitRelease
	if json.Unmarshal(raw, &list) != nil {
		return updateOffer{}, errUnsafe
	}
	return chooseRelease(list, appVersion)
}
func stageUpdate(data []byte, o updateOffer, root string) (dir string, err error) {
	if int64(len(data)) != o.Asset.Size || len(data) > maxReleaseBytes || fmt.Sprintf("sha256:%x", sha256.Sum256(data)) != o.Asset.Digest {
		return "", errUnsafe
	}
	z, e := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if e != nil || len(z.File) > 4096 {
		return "", errUnsafe
	}
	files := map[string][]byte{}
	exe := "Nexora-" + o.Version + ".exe"
	for _, f := range z.File {
		if f.Name != exe && f.Name != radioBinary {
			continue
		}
		if !f.Mode().IsRegular() || files[f.Name] != nil || f.UncompressedSize64 > 64<<20 {
			return "", errUnsafe
		}
		rd, e := f.Open()
		if e != nil {
			return "", errUnsafe
		}
		b, e := io.ReadAll(io.LimitReader(rd, (64<<20)+1))
		rd.Close()
		if e != nil || len(b) > 64<<20 {
			return "", errUnsafe
		}
		image, e := pe.NewFile(bytes.NewReader(b))
		if e != nil {
			return "", errUnsafe
		}
		valid := image.Machine == pe.IMAGE_FILE_MACHINE_AMD64 && (image.Characteristics&pe.IMAGE_FILE_DLL != 0) == (f.Name == radioBinary)
		image.Close()
		if !valid {
			return "", errUnsafe
		}
		files[f.Name] = b
	}
	if len(files) != 2 {
		return "", errUnsafe
	}
	if err = os.MkdirAll(root, 0700); err != nil {
		return "", err
	}
	d, err := os.MkdirTemp(root, "release-")
	if err != nil {
		return "", err
	}
	defer func() {
		if err != nil {
			os.RemoveAll(d)
		}
	}()
	// Never extract arbitrary names, paths, scripts or links from a ZIP.
	for name, b := range files {
		if name == exe {
			name = appBinary
		}
		if err = os.WriteFile(filepath.Join(d, name), b, 0700); err != nil {
			return "", err
		}
	}
	return d, nil
}
func downloadRelease(ctx context.Context, o updateOffer, root string) (string, error) {
	url := o.Asset.BrowserDownloadURL
	if url == "" {
		url = updateAPI + fmt.Sprintf("/releases/assets/%d", o.Asset.ID)
	}
	data, err := fetchGitURL(ctx, url, o.Asset.Size, true)
	if err != nil {
		return "", err
	}
	return stageUpdate(data, o, root)
}
