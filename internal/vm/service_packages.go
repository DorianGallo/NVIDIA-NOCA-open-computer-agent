// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package vm

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/gofrs/flock"
	"github.com/nvidia/nemocua-cli/internal/config"
)

type ServicePackageRef struct {
	Platform  string
	Version   string
	FileName  string
	LocalPath string
}

type serviceTransportManifest struct {
	Version  int               `json:"version"`
	Services map[string]string `json:"services"`
}

const serviceTransportManifestName = "service-transport.json"

type ServicePackageProgressFunc func(string)

type ServicePackageManager struct {
	CacheDir           string
	Version            string
	AWS                bool
	S3BaseURI          string
	S3Downloader       S3Downloader
	ReleaseAPIURL      string
	HTTPClient         *http.Client
	ResolveGitHubToken func(context.Context) (string, error)
}

type S3Downloader interface {
	Download(context.Context, string, string) error
}

type AWSS3Downloader struct{}

func (AWSS3Downloader) Download(ctx context.Context, sourceURI, destination string) error {
	output, err := exec.CommandContext(ctx, "aws", "s3", "cp", "--only-show-errors", sourceURI, destination).CombinedOutput()
	if err != nil {
		detail := strings.TrimSpace(string(output))
		if detail == "" {
			return fmt.Errorf("aws s3 cp: %w", err)
		}
		return fmt.Errorf("aws s3 cp: %w: %s", err, detail)
	}
	return nil
}

var renameCachedArchive = os.Rename
var servicePackageLockAcquireTimeout = 2 * time.Second

const maxHTTPErrorBodyBytes = 4096
const defaultServiceReleaseAPIURL = "https://api.github.com/repos/NVIDIA/NemoCUA/releases"
const serviceReleaseTagPrefix = "services-v"
const ServicePackageHTTPTimeout = 5 * time.Minute

var newArchiveLock = func(path string) archiveLock {
	return flock.New(path, flock.SetPermissions(0o600))
}

type archiveLock interface {
	TryLockContext(context.Context, time.Duration) (bool, error)
	Unlock() error
}

type invalidServicePackageCacheError struct {
	path   string
	reason string
}

func (e *invalidServicePackageCacheError) Error() string {
	return fmt.Sprintf("invalid service package cache entry %q: %s", e.path, e.reason)
}

func (m ServicePackageManager) Ensure(ctx context.Context, platform, version string) (ServicePackageRef, error) {
	return m.EnsureWithProgress(ctx, platform, version, nil)
}

func (m ServicePackageManager) EnsureWithProgress(ctx context.Context, platform, version string, progress ServicePackageProgressFunc) (ServicePackageRef, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	platform = strings.TrimSpace(platform)
	version = strings.TrimSpace(version)
	if version == "" {
		version = strings.TrimSpace(m.Version)
	}
	if strings.TrimSpace(m.CacheDir) == "" {
		return ServicePackageRef{}, fmt.Errorf("service package cache dir is required")
	}
	if _, err := serviceArchiveExtension(platform); err != nil {
		return ServicePackageRef{}, err
	}

	github := &githubReleaseClient{manager: m}
	var selectedAsset githubReleaseAsset
	if shouldResolveLatestServicePackageVersion(version) {
		if m.AWS {
			return ServicePackageRef{}, fmt.Errorf("AWS S3 service package downloads require an explicit version; set nemocua_services_version or pass --service-tag")
		}
		var err error
		servicePackageProgress(progress, "Listing NeMoCUA service releases on GitHub")
		version, selectedAsset, err = github.resolveLatestVersion(ctx, platform)
		if err != nil {
			return ServicePackageRef{}, err
		}
		servicePackageProgress(progress, "Latest NeMoCUA services version selected: %s", version)
	} else if err := validateServicePackageVersion(version); err != nil {
		return ServicePackageRef{}, err
	}

	fileName, err := serviceArchiveFileName(platform, version)
	if err != nil {
		return ServicePackageRef{}, err
	}

	cacheDir, err := config.EnsureDir(m.CacheDir)
	if err != nil {
		return ServicePackageRef{}, fmt.Errorf("ensure service package cache dir: %w", err)
	}
	servicePackageProgress(progress, "Using service package cache: %s", cacheDir)

	localPath := filepath.Join(cacheDir, fileName)
	if ref, err := servicePackageRefFromCache(platform, version, fileName, localPath); err == nil {
		servicePackageProgress(progress, "Using cached NeMoCUA services package: %s", ref.LocalPath)
		return ref, nil
	} else if !errors.Is(err, os.ErrNotExist) && !isInvalidServicePackageCacheError(err) {
		return ServicePackageRef{}, err
	}

	servicePackageProgress(progress, "Waiting for service package cache lock")
	lock := newArchiveLock(localPath + ".lock")
	lockCtx, cancel := context.WithTimeout(ctx, servicePackageLockAcquireTimeout)
	defer cancel()
	locked, err := lock.TryLockContext(lockCtx, lockPollInterval)
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) || errors.Is(lockCtx.Err(), context.DeadlineExceeded) {
			return ServicePackageRef{}, fmt.Errorf("acquire service package lock: timed out after %s", servicePackageLockAcquireTimeout)
		}
		return ServicePackageRef{}, fmt.Errorf("acquire service package lock: %w", err)
	}
	if !locked {
		return ServicePackageRef{}, fmt.Errorf("acquire service package lock: timed out after %s", servicePackageLockAcquireTimeout)
	}
	defer func() {
		_ = lock.Unlock()
	}()

	if ref, err := servicePackageRefFromCache(platform, version, fileName, localPath); err == nil {
		servicePackageProgress(progress, "Using cached NeMoCUA services package: %s", ref.LocalPath)
		return ref, nil
	} else if errors.Is(err, os.ErrNotExist) {
	} else if isInvalidServicePackageCacheError(err) {
		servicePackageProgress(progress, "Removing invalid cached NeMoCUA services package: %s", localPath)
		if removeErr := os.RemoveAll(localPath); removeErr != nil {
			return ServicePackageRef{}, fmt.Errorf("remove invalid service package cache entry: %w", removeErr)
		}
	} else {
		return ServicePackageRef{}, err
	}

	if m.AWS {
		servicePackageProgress(progress, "Downloading NeMoCUA services package from S3: %s", fileName)
		if err := m.downloadS3Archive(ctx, fileName, localPath); err != nil {
			return ServicePackageRef{}, err
		}
	} else {
		if strings.TrimSpace(selectedAsset.Name) == "" {
			selectedAsset, err = github.resolveVersionAsset(ctx, version, fileName)
			if err != nil {
				return ServicePackageRef{}, err
			}
		}

		servicePackageProgress(progress, "Downloading NeMoCUA services package from GitHub: %s", fileName)
		if err := github.downloadArchive(ctx, selectedAsset, localPath, progress); err != nil {
			return ServicePackageRef{}, err
		}
	}
	servicePackageProgress(progress, "NeMoCUA services package cached: %s", localPath)

	return servicePackageRefFromCache(platform, version, fileName, localPath)
}

func (m ServicePackageManager) downloadS3Archive(ctx context.Context, fileName, localPath string) error {
	baseURI := strings.TrimSpace(m.S3BaseURI)
	if baseURI == "" {
		return fmt.Errorf("service package S3 base URI is required in AWS mode; set NEMOCUA_SERVICE_PACKAGE_S3_BASE_URI")
	}
	parsed, err := url.Parse(baseURI)
	if err != nil || parsed.Scheme != "s3" || strings.TrimSpace(parsed.Host) == "" {
		return fmt.Errorf("service package S3 base URI must be a valid s3:// URI")
	}
	sourceURI := strings.TrimRight(baseURI, "/") + "/" + fileName

	file, err := os.CreateTemp(filepath.Dir(localPath), filepath.Base(localPath)+".*.tmp")
	if err != nil {
		return fmt.Errorf("create cached service package: %w", err)
	}
	tmpPath := file.Name()
	if err := file.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("close cached service package: %w", err)
	}
	if err := os.Remove(tmpPath); err != nil {
		return fmt.Errorf("prepare cached service package: %w", err)
	}

	downloader := m.S3Downloader
	if downloader == nil {
		downloader = AWSS3Downloader{}
	}
	if err := downloader.Download(ctx, sourceURI, tmpPath); err != nil {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("download service package from %s: %w", sourceURI, err)
	}
	if err := validateDownloadedServicePackage(tmpPath); err != nil {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("validate downloaded service package: %w", err)
	}
	if err := finalizeCachedArchive(tmpPath, localPath); err != nil {
		return fmt.Errorf("finalize cached service package: %w", err)
	}
	return nil
}

func servicePackageProgress(progress ServicePackageProgressFunc, format string, args ...any) {
	if progress == nil {
		return
	}
	progress(fmt.Sprintf(format, args...))
}

func shouldResolveLatestServicePackageVersion(version string) bool {
	version = strings.TrimSpace(version)
	return version == "" || strings.EqualFold(version, "latest")
}

func servicePackageRefFromCache(platform, version, fileName, localPath string) (ServicePackageRef, error) {
	if err := validateDownloadedServicePackage(localPath); err != nil {
		return ServicePackageRef{}, &invalidServicePackageCacheError{path: localPath, reason: err.Error()}
	}
	if err := validateServiceTransportManifest(localPath); err != nil {
		return ServicePackageRef{}, &invalidServicePackageCacheError{path: localPath, reason: err.Error()}
	}
	return ServicePackageRef{
		Platform:  platform,
		Version:   version,
		FileName:  fileName,
		LocalPath: localPath,
	}, nil
}

func validateServiceTransportManifest(archivePath string) error {
	var manifest []byte
	var err error
	switch {
	case strings.HasSuffix(archivePath, ".tar.gz"):
		manifest, err = readTarGzEntry(archivePath, serviceTransportManifestName)
	case strings.HasSuffix(archivePath, ".zip"):
		manifest, err = readZipEntry(archivePath, serviceTransportManifestName)
	default:
		return fmt.Errorf("unsupported service package archive format")
	}
	if err != nil {
		return err
	}
	if len(manifest) == 0 {
		return fmt.Errorf("missing required %s", serviceTransportManifestName)
	}

	var decoded serviceTransportManifest
	if err := json.Unmarshal(manifest, &decoded); err != nil {
		return fmt.Errorf("decode %s: %w", serviceTransportManifestName, err)
	}
	if decoded.Version != 1 {
		return fmt.Errorf("unsupported %s version %d", serviceTransportManifestName, decoded.Version)
	}
	if len(decoded.Services) != 3 ||
		decoded.Services["computer_use"] != "http" ||
		decoded.Services["browser_use"] != "https" ||
		decoded.Services["terminal_use"] != "https" {
		return fmt.Errorf("unsupported service mapping in %s", serviceTransportManifestName)
	}
	return nil
}

func readTarGzEntry(archivePath, entryName string) ([]byte, error) {
	file, err := os.Open(archivePath)
	if err != nil {
		return nil, err
	}
	defer func() { _ = file.Close() }()
	gz, err := gzip.NewReader(file)
	if err != nil {
		return nil, err
	}
	defer func() { _ = gz.Close() }()

	reader := tar.NewReader(gz)
	for {
		header, err := reader.Next()
		if errors.Is(err, io.EOF) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		if path.Base(header.Name) != entryName || header.FileInfo().IsDir() {
			continue
		}
		return io.ReadAll(io.LimitReader(reader, 64*1024))
	}
}

func readZipEntry(archivePath, entryName string) ([]byte, error) {
	reader, err := zip.OpenReader(archivePath)
	if err != nil {
		return nil, err
	}
	defer func() { _ = reader.Close() }()
	for _, file := range reader.File {
		if path.Base(file.Name) != entryName || file.FileInfo().IsDir() {
			continue
		}
		entry, err := file.Open()
		if err != nil {
			return nil, err
		}
		contents, readErr := io.ReadAll(io.LimitReader(entry, 64*1024))
		closeErr := entry.Close()
		if readErr != nil {
			return nil, readErr
		}
		if closeErr != nil {
			return nil, closeErr
		}
		return contents, nil
	}
	return nil, nil
}

func serviceArchiveFileName(platform, version string) (string, error) {
	platform = strings.TrimSpace(platform)
	version = strings.TrimSpace(version)
	if platform == "" {
		return "", fmt.Errorf("service package platform is required")
	}
	if version == "" {
		return "", fmt.Errorf("service package version is required")
	}
	if err := validateServicePackageVersion(version); err != nil {
		return "", err
	}

	ext, err := serviceArchiveExtension(platform)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("nemocua-services-%s-v%s.%s", platform, version, ext), nil
}

func serviceArchiveExtension(platform string) (string, error) {
	switch strings.TrimSpace(platform) {
	case "linux-x86_64", "linux-arm64":
		return "tar.gz", nil
	case "windows":
		return "zip", nil
	default:
		return "", fmt.Errorf("unsupported service package platform %q", platform)
	}
}

func validateServicePackageVersion(version string) error {
	if strings.ContainsAny(version, `/\`) {
		return fmt.Errorf("invalid service package version %q: contains path separator", version)
	}
	if strings.Contains(version, "..") {
		return fmt.Errorf("invalid service package version %q: contains path traversal", version)
	}
	for _, r := range version {
		switch {
		case r >= 'a' && r <= 'z':
		case r >= 'A' && r <= 'Z':
		case r >= '0' && r <= '9':
		case r == '.', r == '-', r == '_':
		default:
			return fmt.Errorf("invalid service package version %q: contains unsupported characters", version)
		}
	}
	return nil
}

type githubRelease struct {
	TagName    string               `json:"tag_name"`
	Draft      bool                 `json:"draft"`
	Prerelease bool                 `json:"prerelease"`
	Assets     []githubReleaseAsset `json:"assets"`
}

type githubReleaseAsset struct {
	Name               string `json:"name"`
	State              string `json:"state"`
	Digest             string `json:"digest"`
	URL                string `json:"url"`
	BrowserDownloadURL string `json:"browser_download_url"`
}

type githubServiceRelease struct {
	version string
	asset   githubReleaseAsset
}

type githubReleaseClient struct {
	manager              ServicePackageManager
	token                string
	tokenLookupAttempted bool
}

func (c *githubReleaseClient) resolveLatestVersion(ctx context.Context, platform string) (string, githubReleaseAsset, error) {
	releases, err := c.listGitHubReleases(ctx)
	if err != nil {
		return "", githubReleaseAsset{}, err
	}

	var candidates []githubServiceRelease
	for _, release := range releases {
		if release.Draft {
			continue
		}
		version, ok := serviceVersionFromReleaseTag(release.TagName)
		if !ok {
			continue
		}
		if _, ok := parseServicePackageSemver(version); !ok {
			continue
		}
		fileName, err := serviceArchiveFileName(platform, version)
		if err != nil {
			return "", githubReleaseAsset{}, err
		}
		if asset, ok := findGitHubReleaseAsset(release, fileName); ok {
			candidates = append(candidates, githubServiceRelease{version: version, asset: asset})
		}
	}
	sort.SliceStable(candidates, func(i, j int) bool {
		return compareServicePackageVersions(candidates[i].version, candidates[j].version) > 0
	})
	if len(candidates) == 0 {
		return "", githubReleaseAsset{}, fmt.Errorf("resolve latest service package version for %s: no matching GitHub release asset found", platform)
	}
	return candidates[0].version, candidates[0].asset, nil
}

func (c *githubReleaseClient) resolveVersionAsset(ctx context.Context, version, fileName string) (githubReleaseAsset, error) {
	baseURL, err := c.manager.releaseAPIURL()
	if err != nil {
		return githubReleaseAsset{}, err
	}
	releaseURL, err := url.JoinPath(baseURL, "tags", serviceReleaseTag(version))
	if err != nil {
		return githubReleaseAsset{}, fmt.Errorf("build GitHub service release URL: %w", err)
	}
	var release githubRelease
	if err := c.fetchGitHubJSON(ctx, releaseURL, "get GitHub service release", &release); err != nil {
		return githubReleaseAsset{}, err
	}
	if release.Draft {
		return githubReleaseAsset{}, fmt.Errorf("GitHub service release %s is a draft", serviceReleaseTag(version))
	}
	asset, ok := findGitHubReleaseAsset(release, fileName)
	if !ok {
		return githubReleaseAsset{}, fmt.Errorf("GitHub service release %s does not contain asset %s", serviceReleaseTag(version), fileName)
	}
	return asset, nil
}

func (c *githubReleaseClient) listGitHubReleases(ctx context.Context) ([]githubRelease, error) {
	baseURL, err := c.manager.releaseAPIURL()
	if err != nil {
		return nil, err
	}
	var releases []githubRelease
	for page := 1; ; page++ {
		listURL, err := withGitHubPaginationQuery(baseURL, page)
		if err != nil {
			return nil, fmt.Errorf("list GitHub service releases: %w", err)
		}
		var pageReleases []githubRelease
		if err := c.fetchGitHubJSON(ctx, listURL, "list GitHub service releases", &pageReleases); err != nil {
			return nil, err
		}
		releases = append(releases, pageReleases...)
		if len(pageReleases) < 100 {
			break
		}
	}
	return releases, nil
}

func (c *githubReleaseClient) fetchGitHubJSON(ctx context.Context, requestURL, operation string, target any) error {
	resp, err := c.doRequest(ctx, requestURL, "application/vnd.github+json")
	if err != nil {
		return fmt.Errorf("%s: %w", operation, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		statusErr := httpStatusError(operation, "", requestURL, resp.StatusCode, resp.Body)
		if isGitHubAuthenticationStatus(resp.StatusCode) && isGitHubAuthenticationURL(requestURL) && c.token == "" {
			return fmt.Errorf("%w; if the repository is private, authenticate with `gh auth login` or set GH_TOKEN", statusErr)
		}
		return statusErr
	}
	if err := json.NewDecoder(resp.Body).Decode(target); err != nil {
		return fmt.Errorf("%s: decode response: %w", operation, err)
	}
	return nil
}

func (c *githubReleaseClient) doRequest(ctx context.Context, requestURL, accept string) (*http.Response, error) {
	resp, err := c.doRequestOnce(ctx, requestURL, accept)
	if err != nil {
		return nil, err
	}
	if c.token != "" || !isGitHubAuthenticationStatus(resp.StatusCode) || !isGitHubAuthenticationURL(requestURL) {
		return resp, nil
	}

	token := c.resolveToken(ctx)
	if token == "" {
		return resp, nil
	}
	_ = resp.Body.Close()
	return c.doRequestOnce(ctx, requestURL, accept)
}

func (c *githubReleaseClient) doRequestOnce(ctx context.Context, requestURL, accept string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, requestURL, nil)
	if err != nil {
		return nil, err
	}
	if accept != "" {
		req.Header.Set("Accept", accept)
	}
	if c.token != "" && isGitHubAuthenticationURL(requestURL) {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	return c.manager.httpClient().Do(req)
}

func (c *githubReleaseClient) resolveToken(ctx context.Context) string {
	if c.tokenLookupAttempted {
		return c.token
	}
	c.tokenLookupAttempted = true

	for _, name := range []string{"GH_TOKEN", "GITHUB_TOKEN"} {
		if token := strings.TrimSpace(os.Getenv(name)); token != "" {
			c.token = token
			return c.token
		}
	}

	resolver := c.manager.ResolveGitHubToken
	if resolver == nil {
		resolver = githubCLIToken
	}
	token, err := resolver(ctx)
	if err == nil {
		c.token = strings.TrimSpace(token)
	}
	return c.token
}

func githubCLIToken(ctx context.Context) (string, error) {
	output, err := exec.CommandContext(ctx, "gh", "auth", "token", "--hostname", "github.com").Output()
	if err != nil {
		return "", err
	}
	token := strings.TrimSpace(string(output))
	if token == "" {
		return "", fmt.Errorf("GitHub CLI returned an empty authentication token")
	}
	return token, nil
}

func isGitHubAuthenticationStatus(status int) bool {
	return status == http.StatusUnauthorized || status == http.StatusForbidden || status == http.StatusNotFound
}

func isGitHubAuthenticationURL(value string) bool {
	parsed, err := url.Parse(value)
	if err != nil || !strings.EqualFold(parsed.Scheme, "https") {
		return false
	}
	switch strings.ToLower(parsed.Hostname()) {
	case "api.github.com", "github.com":
		return true
	default:
		return false
	}
}

func (m ServicePackageManager) releaseAPIURL() (string, error) {
	value := strings.TrimSpace(m.ReleaseAPIURL)
	if value == "" {
		value = defaultServiceReleaseAPIURL
	}
	parsed, err := url.Parse(value)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return "", fmt.Errorf("service release API URL must be an absolute URL")
	}
	return strings.TrimRight(value, "/"), nil
}

func withGitHubPaginationQuery(baseURL string, page int) (string, error) {
	parsed, err := url.Parse(baseURL)
	if err != nil {
		return "", err
	}
	query := parsed.Query()
	query.Set("per_page", "100")
	query.Set("page", strconv.Itoa(page))
	parsed.RawQuery = query.Encode()
	return parsed.String(), nil
}

func serviceReleaseTag(version string) string {
	return serviceReleaseTagPrefix + strings.TrimSpace(version)
}

func serviceVersionFromReleaseTag(tag string) (string, bool) {
	tag = strings.TrimSpace(tag)
	if !strings.HasPrefix(tag, serviceReleaseTagPrefix) {
		return "", false
	}
	version := strings.TrimSpace(strings.TrimPrefix(tag, serviceReleaseTagPrefix))
	if version == "" || validateServicePackageVersion(version) != nil {
		return "", false
	}
	return version, true
}

func findGitHubReleaseAsset(release githubRelease, fileName string) (githubReleaseAsset, bool) {
	for _, asset := range release.Assets {
		if strings.TrimSpace(asset.Name) == fileName &&
			(strings.TrimSpace(asset.State) == "" || strings.EqualFold(strings.TrimSpace(asset.State), "uploaded")) &&
			(strings.TrimSpace(asset.URL) != "" || strings.TrimSpace(asset.BrowserDownloadURL) != "") {
			return asset, true
		}
	}
	return githubReleaseAsset{}, false
}

func compareServicePackageVersions(left, right string) int {
	leftParts, leftOK := parseServicePackageSemver(left)
	rightParts, rightOK := parseServicePackageSemver(right)
	if leftOK && rightOK {
		for i := range leftParts {
			switch {
			case leftParts[i] > rightParts[i]:
				return 1
			case leftParts[i] < rightParts[i]:
				return -1
			}
		}
		leftPrerelease := servicePackagePrerelease(left)
		rightPrerelease := servicePackagePrerelease(right)
		switch {
		case leftPrerelease == "" && rightPrerelease != "":
			return 1
		case leftPrerelease != "" && rightPrerelease == "":
			return -1
		default:
			return compareServicePackagePrereleases(leftPrerelease, rightPrerelease)
		}
	}
	return strings.Compare(left, right)
}

func parseServicePackageSemver(version string) ([3]int, bool) {
	version = strings.TrimPrefix(strings.TrimSpace(version), "v")
	core, _, _ := strings.Cut(version, "-")
	return parseServicePackageVersionCore(core)
}

func parseServicePackageVersionCore(version string) ([3]int, bool) {
	var parts [3]int
	segments := strings.Split(strings.TrimSpace(version), ".")
	if len(segments) != len(parts) {
		return parts, false
	}
	for i, segment := range segments {
		if segment == "" {
			return parts, false
		}
		value, err := strconv.Atoi(segment)
		if err != nil {
			return parts, false
		}
		parts[i] = value
	}
	return parts, true
}

func servicePackagePrerelease(version string) string {
	version = strings.TrimPrefix(strings.TrimSpace(version), "v")
	_, prerelease, ok := strings.Cut(version, "-")
	if !ok {
		return ""
	}
	return prerelease
}

func compareServicePackagePrereleases(left, right string) int {
	leftParts := strings.Split(left, "-")
	rightParts := strings.Split(right, "-")
	for index := 0; index < len(leftParts) && index < len(rightParts); index++ {
		leftPart, rightPart := leftParts[index], rightParts[index]
		if leftPart == rightPart {
			continue
		}
		leftNumber, leftNumeric := servicePackagePrereleaseNumber(leftPart)
		rightNumber, rightNumeric := servicePackagePrereleaseNumber(rightPart)
		if leftNumeric && rightNumeric {
			switch {
			case leftNumber > rightNumber:
				return 1
			case leftNumber < rightNumber:
				return -1
			}
		}
		return strings.Compare(leftPart, rightPart)
	}
	switch {
	case len(leftParts) > len(rightParts):
		return 1
	case len(leftParts) < len(rightParts):
		return -1
	default:
		return 0
	}
}

func servicePackagePrereleaseNumber(value string) (int, bool) {
	value = strings.TrimPrefix(strings.TrimSpace(value), "v")
	if value == "" {
		return 0, false
	}
	number, err := strconv.Atoi(value)
	return number, err == nil
}

func (c *githubReleaseClient) downloadArchive(ctx context.Context, asset githubReleaseAsset, localPath string, progress ServicePackageProgressFunc) error {
	downloadURL := strings.TrimSpace(asset.URL)
	accept := "application/octet-stream"
	if downloadURL == "" {
		downloadURL = strings.TrimSpace(asset.BrowserDownloadURL)
		accept = ""
	}
	if downloadURL == "" {
		return fmt.Errorf("GitHub release asset download URL is required")
	}

	resp, err := c.doRequest(ctx, downloadURL, accept)
	if err != nil {
		return fmt.Errorf("download service package: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return httpStatusError("download service package", asset.Name, downloadURL, resp.StatusCode, resp.Body)
	}

	file, err := os.CreateTemp(filepath.Dir(localPath), filepath.Base(localPath)+".*.tmp")
	if err != nil {
		return fmt.Errorf("create cached service package: %w", err)
	}
	tmpPath := file.Name()

	if _, err := copyWithProgress(file, resp.Body, resp.ContentLength, "Downloaded NeMoCUA services package", progress); err != nil {
		_ = file.Close()
		_ = os.Remove(tmpPath)
		return fmt.Errorf("write cached service package: %w", err)
	}
	if err := file.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("close cached service package: %w", err)
	}
	if err := verifyGitHubAssetDigest(tmpPath, asset.Digest); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	if err := validateDownloadedServicePackage(tmpPath); err != nil {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("validate downloaded service package: %w", err)
	}

	if err := finalizeCachedArchive(tmpPath, localPath); err != nil {
		return fmt.Errorf("finalize cached service package: %w", err)
	}

	return nil
}

func verifyGitHubAssetDigest(archivePath, digest string) error {
	digest = strings.TrimSpace(digest)
	if digest == "" {
		return nil
	}
	algorithm, expected, ok := strings.Cut(digest, ":")
	if !ok || !strings.EqualFold(strings.TrimSpace(algorithm), "sha256") {
		return fmt.Errorf("unsupported GitHub release asset digest %q", digest)
	}
	expected = strings.ToLower(strings.TrimSpace(expected))
	if len(expected) != sha256.Size*2 {
		return fmt.Errorf("invalid GitHub release asset SHA-256 digest %q", digest)
	}
	if _, err := hex.DecodeString(expected); err != nil {
		return fmt.Errorf("invalid GitHub release asset SHA-256 digest %q", digest)
	}

	file, err := os.Open(archivePath)
	if err != nil {
		return fmt.Errorf("verify GitHub release asset digest: %w", err)
	}
	defer func() { _ = file.Close() }()
	hash := sha256.New()
	if _, err := io.Copy(hash, file); err != nil {
		return fmt.Errorf("verify GitHub release asset digest: %w", err)
	}
	actual := hex.EncodeToString(hash.Sum(nil))
	if actual != expected {
		return fmt.Errorf("verify GitHub release asset digest: SHA-256 mismatch: got %s, want %s", actual, expected)
	}
	return nil
}

func finalizeCachedArchive(tmpPath, localPath string) error {
	if err := renameCachedArchive(tmpPath, localPath); err != nil {
		if !errors.Is(err, os.ErrExist) {
			_ = os.Remove(tmpPath)
			return err
		}

		info, statErr := os.Lstat(localPath)
		if statErr != nil {
			_ = os.Remove(tmpPath)
			return err
		}
		if !info.Mode().IsRegular() {
			_ = os.Remove(tmpPath)
			return fmt.Errorf("invalid service package cache entry %q: not a regular file", localPath)
		}
		if info.Size() == 0 {
			_ = os.Remove(tmpPath)
			return fmt.Errorf("invalid service package cache entry %q: empty file", localPath)
		}
		_ = os.Remove(tmpPath)
		return nil
	}
	if err := validateDownloadedServicePackage(localPath); err != nil {
		_ = os.Remove(localPath)
		return err
	}
	return nil
}

func validateDownloadedServicePackage(path string) error {
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("invalid service package cache entry %q: not a regular file", path)
	}
	if info.Size() == 0 {
		return fmt.Errorf("invalid service package cache entry %q: empty file", path)
	}
	switch {
	case strings.HasSuffix(path, ".tar.gz"):
		return validateTarGzServicePackage(path)
	case strings.HasSuffix(path, ".zip"):
		return validateZipServicePackage(path)
	}
	return nil
}

func validateTarGzServicePackage(path string) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer func() { _ = file.Close() }()

	gz, err := gzip.NewReader(file)
	if err != nil {
		return fmt.Errorf("invalid tar.gz archive %q: %w", path, err)
	}
	defer func() { _ = gz.Close() }()

	tr := tar.NewReader(gz)
	if _, err := tr.Next(); err != nil {
		if errors.Is(err, io.EOF) {
			return fmt.Errorf("invalid tar.gz archive %q: empty archive", path)
		}
		return fmt.Errorf("invalid tar.gz archive %q: %w", path, err)
	}
	return nil
}

func validateZipServicePackage(path string) error {
	reader, err := zip.OpenReader(path)
	if err != nil {
		return fmt.Errorf("invalid zip archive %q: %w", path, err)
	}
	defer func() { _ = reader.Close() }()

	if len(reader.File) == 0 {
		return fmt.Errorf("invalid zip archive %q: empty archive", path)
	}
	return nil
}

func isInvalidServicePackageCacheError(err error) bool {
	var invalid *invalidServicePackageCacheError
	return errors.As(err, &invalid)
}

func (m ServicePackageManager) httpClient() *http.Client {
	if m.HTTPClient != nil {
		return m.HTTPClient
	}
	return &http.Client{Timeout: ServicePackageHTTPTimeout}
}

func httpStatusError(operation, subject, requestURL string, statusCode int, body io.Reader) error {
	if subject != "" {
		message := fmt.Sprintf("%s %q from %s: unexpected status %d", operation, subject, requestURL, statusCode)
		if snippet := readHTTPErrorBodySnippet(body); snippet != "" {
			message = fmt.Sprintf("%s: %s", message, snippet)
		}
		return fmt.Errorf("%s", message)
	}

	message := fmt.Sprintf("%s: unexpected status %d from %s", operation, statusCode, requestURL)
	if snippet := readHTTPErrorBodySnippet(body); snippet != "" {
		message = fmt.Sprintf("%s: %s", message, snippet)
	}
	return fmt.Errorf("%s", message)
}

func readHTTPErrorBodySnippet(body io.Reader) string {
	if body == nil {
		return ""
	}
	data, err := io.ReadAll(io.LimitReader(body, maxHTTPErrorBodyBytes+1))
	if err != nil {
		return ""
	}
	truncated := len(data) > maxHTTPErrorBodyBytes
	if truncated {
		data = data[:maxHTTPErrorBodyBytes]
	}
	snippet := strings.TrimSpace(string(data))
	if snippet == "" {
		return ""
	}
	if truncated {
		return snippet + "...<truncated>"
	}
	return snippet
}
