package platform

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/netproxy"

	"github.com/ywxzm03/Miora/internal/app"
)

const (
	defaultGitHubWebBase = "https://github.com"
	defaultGitHubAPIBase = "https://api.github.com"
	updateHTTPTimeout    = 15 * time.Second
	updateUserAgent      = "Miora-Updater"
)

// Updater 结合 MyGo 签名自更新器与 GitHub Releases 检查最新版本
type Updater struct {
	repo       string
	webBaseURL string
	apiBaseURL string
	transport  http.RoundTripper

	mu      sync.Mutex
	pending *mygo.Update
}

// NewUpdater 创建指向指定 GitHub 仓库（owner/repo）的跨平台更新服务
func NewUpdater(repo string) *Updater {
	return &Updater{
		repo:       strings.Trim(repo, "/"),
		webBaseURL: defaultGitHubWebBase,
		apiBaseURL: defaultGitHubAPIBase,
		transport:  netproxy.Transport(),
	}
}

func (u *Updater) Check(ctx context.Context, currentVersion string) (*app.UpdateRelease, error) {
	// 1. 若构建启用了签名自更新且安装目录可写，优先使用 MyGo 原生自更新器
	if mygo.Updater.Enabled() {
		up, err := mygo.Updater.Check(ctx)
		if err != nil {
			return nil, err
		}
		if up == nil {
			return nil, nil
		}
		u.mu.Lock()
		u.pending = up
		u.mu.Unlock()
		return &app.UpdateRelease{
			Version:      up.Version,
			ReleaseURL:   u.releaseTagURL(up.Version),
			CanSelfApply: true,
		}, nil
	}

	// 2. 否则从 GitHub Releases 检查最新正式版本，三端无需密钥即可感知更新
	return u.checkGitHubRelease(ctx, currentVersion)
}

func (u *Updater) Install(ctx context.Context, release *app.UpdateRelease, onProgress func(downloaded, total int64)) error {
	u.mu.Lock()
	up := u.pending
	u.mu.Unlock()
	if up == nil || release == nil || up.Version != release.Version {
		return errors.New("update package is no longer available")
	}
	return up.Install(ctx, onProgress)
}

func (u *Updater) Relaunch() {
	mygo.App.Relaunch()
}

func (u *Updater) releaseTagURL(version string) string {
	tag := strings.TrimSpace(version)
	if tag != "" && !strings.HasPrefix(tag, "v") && !strings.HasPrefix(tag, "V") {
		tag = "v" + tag
	}
	return u.webBaseURL + "/" + u.repo + "/releases/tag/" + url.PathEscape(tag)
}

func (u *Updater) checkGitHubRelease(ctx context.Context, currentVersion string) (*app.UpdateRelease, error) {
	if u.repo == "" {
		return nil, errors.New("update repository is not configured")
	}
	// 优先走 releases/latest 重定向，避免触发 GitHub API 匿名每小时 60 次限额
	tag, releaseURL, resolved, err := u.latestReleaseFromRedirect(ctx)
	if err != nil || !resolved {
		apiTag, apiURL, apiErr := u.latestReleaseFromAPI(ctx)
		if apiErr != nil {
			if err != nil {
				return nil, err
			}
			return nil, apiErr
		}
		tag, releaseURL = apiTag, apiURL
	}
	if tag == "" {
		return nil, nil
	}
	if CompareVersions(tag, currentVersion) <= 0 {
		return nil, nil
	}
	if releaseURL == "" {
		releaseURL = u.releaseTagURL(tag)
	}
	return &app.UpdateRelease{
		Version:      tag,
		ReleaseURL:   releaseURL,
		CanSelfApply: false,
	}, nil
}

func (u *Updater) latestReleaseFromRedirect(ctx context.Context) (tag, releaseURL string, resolved bool, err error) {
	client := &http.Client{
		Transport: u.transport,
		Timeout:   updateHTTPTimeout,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	endpoint := u.webBaseURL + "/" + u.repo + "/releases/latest"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return "", "", false, err
	}
	req.Header.Set("User-Agent", updateUserAgent)
	resp, err := client.Do(req)
	if err != nil {
		return "", "", false, err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))

	if resp.StatusCode == http.StatusNotFound {
		return "", "", true, nil
	}
	if resp.StatusCode < 300 || resp.StatusCode >= 400 {
		return "", "", false, nil
	}
	loc := strings.TrimSpace(resp.Header.Get("Location"))
	if loc == "" {
		return "", "", false, nil
	}
	target, err := req.URL.Parse(loc)
	if err != nil {
		return "", "", false, nil
	}
	const marker = "/releases/tag/"
	if idx := strings.Index(target.Path, marker); idx >= 0 {
		rawTag := strings.Trim(target.Path[idx+len(marker):], "/")
		if decoded, decErr := url.PathUnescape(rawTag); decErr == nil && decoded != "" {
			return decoded, target.String(), true, nil
		}
	}
	if strings.HasSuffix(strings.TrimRight(target.Path, "/"), "/releases") {
		return "", "", true, nil
	}
	return "", "", false, nil
}

func (u *Updater) latestReleaseFromAPI(ctx context.Context) (tag, releaseURL string, err error) {
	client := &http.Client{
		Transport: u.transport,
		Timeout:   updateHTTPTimeout,
	}
	endpoint := u.apiBaseURL + "/repos/" + u.repo + "/releases/latest"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return "", "", err
	}
	req.Header.Set("User-Agent", updateUserAgent)
	req.Header.Set("Accept", "application/vnd.github+json")

	resp, err := client.Do(req)
	if err != nil {
		return "", "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return "", "", nil
	}
	if resp.StatusCode != http.StatusOK {
		return "", "", fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	var payload struct {
		TagName    string `json:"tag_name"`
		HTMLURL    string `json:"html_url"`
		Draft      bool   `json:"draft"`
		Prerelease bool   `json:"prerelease"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&payload); err != nil {
		return "", "", err
	}
	if payload.Draft || payload.Prerelease {
		return "", "", nil
	}
	return strings.TrimSpace(payload.TagName), strings.TrimSpace(payload.HTMLURL), nil
}

// CompareVersions 按语义化版本规则比较 a 与 b（返回 -1、0 或 1），空版本视为最旧
func CompareVersions(a, b string) int {
	na := normalizeSemver(a)
	nb := normalizeSemver(b)
	if na == "" && nb == "" {
		return 0
	}
	if na == "" {
		return -1
	}
	if nb == "" {
		return 1
	}
	aCore, aPre, _ := strings.Cut(na, "-")
	bCore, bPre, _ := strings.Cut(nb, "-")

	aParts := strings.Split(aCore, ".")
	bParts := strings.Split(bCore, ".")
	for i := range max(len(aParts), len(bParts)) {
		av := versionPartAt(aParts, i)
		bv := versionPartAt(bParts, i)
		if av != bv {
			if av < bv {
				return -1
			}
			return 1
		}
	}

	if aPre == bPre {
		return 0
	}
	if aPre == "" {
		return 1
	}
	if bPre == "" {
		return -1
	}
	aIds := strings.Split(aPre, ".")
	bIds := strings.Split(bPre, ".")
	for i := range min(len(aIds), len(bIds)) {
		if c := comparePreID(aIds[i], bIds[i]); c != 0 {
			return c
		}
	}
	if len(aIds) < len(bIds) {
		return -1
	}
	if len(aIds) > len(bIds) {
		return 1
	}
	return 0
}

func normalizeSemver(raw string) string {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(strings.TrimPrefix(s, "v"), "V")
	s, _, _ = strings.Cut(s, "+")
	return strings.TrimSpace(s)
}

func versionPartAt(parts []string, idx int) int {
	if idx >= len(parts) {
		return 0
	}
	n, err := strconv.Atoi(parts[idx])
	if err != nil {
		return 0
	}
	return n
}

func comparePreID(a, b string) int {
	an, aErr := strconv.Atoi(a)
	bn, bErr := strconv.Atoi(b)
	switch {
	case aErr == nil && bErr == nil:
		if an < bn {
			return -1
		}
		if an > bn {
			return 1
		}
		return 0
	case aErr == nil:
		return -1
	case bErr == nil:
		return 1
	default:
		return strings.Compare(a, b)
	}
}
