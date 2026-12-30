package update

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

const (
	githubAPI        = "https://api.github.com"
	latestPathFormat = "%s/repos/%s/releases/latest"
	acceptHeader     = "Accept"
	githubJSON       = "application/vnd.github+json"
	userAgentHeader  = "User-Agent"
	userAgentFormat  = "xbox-desk/%s"
	tagPrefix        = "v"
	assetFormat      = "xbox-desk-%s.exe"
	checksumsAsset   = "SHA256SUMS.txt"
	StagedSuffix     = ".new"
	OldSuffix        = ".old"
	versionParts     = 3
	maxChecksumsSize = 64 << 10
	versionSeparator = "."
	checksumFields   = 2
	hexDigitsPerByte = 2
	binaryFileMark   = "*"
	stagedDirMode    = 0o755
)

var ErrNotNewer = errors.New("no newer release")

type Release struct {
	Version  string
	Exe      string
	Checksum string
}

type Updater struct {
	HTTP       *http.Client
	Repository string
	Current    string
	API        string
}

func New(httpClient *http.Client, repository, current string) *Updater {
	return &Updater{HTTP: httpClient, Repository: repository, Current: current, API: githubAPI}
}

type githubRelease struct {
	TagName string `json:"tag_name"`
	Draft   bool   `json:"draft"`
	Assets  []struct {
		Name string `json:"name"`
		URL  string `json:"browser_download_url"`
	} `json:"assets"`
}

func ParseVersion(text string) ([versionParts]int, bool) {
	var parsed [versionParts]int
	parts := strings.Split(strings.TrimPrefix(text, tagPrefix), versionSeparator)
	if len(parts) != versionParts {
		return parsed, false
	}
	for i, part := range parts {
		n, err := strconv.Atoi(part)
		if err != nil || n < 0 || part != strconv.Itoa(n) {
			return parsed, false
		}
		parsed[i] = n
	}
	return parsed, true
}

func Newer(candidate, current string) bool {
	next, okNext := ParseVersion(candidate)
	now, okNow := ParseVersion(current)
	if !okNext || !okNow {
		return false
	}
	for i := range versionParts {
		if next[i] != now[i] {
			return next[i] > now[i]
		}
	}
	return false
}

func (u *Updater) Latest(ctx context.Context) (Release, error) {
	var release githubRelease
	if err := u.getJSON(ctx, fmt.Sprintf(latestPathFormat, u.API, u.Repository), &release); err != nil {
		return Release{}, err
	}
	version := strings.TrimPrefix(release.TagName, tagPrefix)
	if release.Draft || !Newer(version, u.Current) {
		return Release{Version: version}, ErrNotNewer
	}
	found := Release{Version: version}
	want := fmt.Sprintf(assetFormat, version)
	for _, asset := range release.Assets {
		switch asset.Name {
		case want:
			found.Exe = asset.URL
		case checksumsAsset:
			found.Checksum = asset.URL
		}
	}
	if found.Exe == "" || found.Checksum == "" {
		return found, fmt.Errorf("release %s lacks %s or %s", release.TagName, want, checksumsAsset)
	}
	return found, nil
}

func (u *Updater) Stage(ctx context.Context, release Release, exePath string) (string, error) {
	sums, err := u.download(ctx, release.Checksum, maxChecksumsSize)
	if err != nil {
		return "", err
	}
	name := fmt.Sprintf(assetFormat, release.Version)
	want, err := ChecksumFor(string(sums), name)
	if err != nil {
		return "", err
	}

	staged := exePath + StagedSuffix
	if err := u.downloadTo(ctx, release.Exe, staged, want); err != nil {
		_ = os.Remove(staged)
		return "", err
	}
	return staged, nil
}

func ChecksumFor(sums, asset string) (string, error) {
	scanner := bufio.NewScanner(strings.NewReader(sums))
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) == checksumFields && strings.TrimPrefix(fields[1], binaryFileMark) == asset {
			if _, err := hex.DecodeString(fields[0]); err != nil || len(fields[0]) != sha256.Size*hexDigitsPerByte {
				return "", fmt.Errorf("%s: malformed checksum for %s", checksumsAsset, asset)
			}
			return strings.ToLower(fields[0]), nil
		}
	}
	return "", fmt.Errorf("%s has no line for %s", checksumsAsset, asset)
}

func Swap(exePath, stagedPath string) error {
	old := exePath + OldSuffix
	_ = os.Remove(old)
	if err := os.Rename(exePath, old); err != nil {
		return err
	}
	if err := os.Rename(stagedPath, exePath); err != nil {
		_ = os.Rename(old, exePath)
		return err
	}
	return nil
}

func Cleanup(exePath string) {
	_ = os.Remove(exePath + OldSuffix)
	_ = os.Remove(exePath + StagedSuffix)
}

func (u *Updater) getJSON(ctx context.Context, url string, into any) error {
	response, err := u.get(ctx, url, githubJSON)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	return json.NewDecoder(response.Body).Decode(into)
}

func (u *Updater) download(ctx context.Context, url string, limit int64) ([]byte, error) {
	response, err := u.get(ctx, url, "")
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	return io.ReadAll(io.LimitReader(response.Body, limit))
}

func (u *Updater) downloadTo(ctx context.Context, url, path, wantSHA256 string) error {
	response, err := u.get(ctx, url, "")
	if err != nil {
		return err
	}
	defer response.Body.Close()

	if err := os.MkdirAll(filepath.Dir(path), stagedDirMode); err != nil {
		return err
	}
	file, err := os.Create(path)
	if err != nil {
		return err
	}
	hash := sha256.New()
	_, copyErr := io.Copy(io.MultiWriter(file, hash), response.Body)
	closeErr := file.Close()
	if err := errors.Join(copyErr, closeErr); err != nil {
		return err
	}
	if got := hex.EncodeToString(hash.Sum(nil)); got != wantSHA256 {
		return fmt.Errorf("checksum mismatch for %s: got %s, want %s", filepath.Base(url), got, wantSHA256)
	}
	return nil
}

func (u *Updater) get(ctx context.Context, url, accept string) (*http.Response, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	request.Header.Set(userAgentHeader, fmt.Sprintf(userAgentFormat, u.Current))
	if accept != "" {
		request.Header.Set(acceptHeader, accept)
	}
	response, err := u.HTTP.Do(request)
	if err != nil {
		return nil, err
	}
	if response.StatusCode != http.StatusOK {
		response.Body.Close()
		return nil, fmt.Errorf("GET %s: %s", url, response.Status)
	}
	return response, nil
}
