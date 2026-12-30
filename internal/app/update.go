package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"
)

// githubAPIBase is a variable so a test can point the check at a local server
// instead of the real API.
var githubAPIBase = "https://api.github.com"

// openExternal is a variable so tests do not launch a browser.
var openExternal = func(url string) error { return mygo.Shell.OpenExternal(url) }

// updateRepoSlug accepts "owner/repo" or a full GitHub URL and returns
// "owner/repo". The settings field says "仓库", and users paste either form.
func updateRepoSlug(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", errors.New(T("未配置更新仓库"))
	}
	s = strings.TrimSuffix(s, "/")
	s = strings.TrimSuffix(s, ".git")
	if strings.Contains(s, "://") {
		i := strings.Index(s, "github.com/")
		if i < 0 {
			return "", fmt.Errorf(T("只支持 GitHub 仓库：%s"), raw)
		}
		s = s[i+len("github.com/"):]
	} else if strings.HasPrefix(strings.ToLower(s), "github.com/") {
		// A user typing "github.com/owner/repo" without the scheme got
		// "github.com/owner" back, because the prefix was not stripped when
		// there was no "://". The request then hit
		// /repos/github.com/owner/releases/latest and 404 read as "no release".
		s = s[len("github.com/"):]
	}
	parts := strings.Split(s, "/")
	if len(parts) < 2 || parts[0] == "" || parts[1] == "" {
		return "", fmt.Errorf(T("仓库格式应为 owner/repo：%s"), raw)
	}
	return parts[0] + "/" + parts[1], nil
}

// compareVersions compares two dotted versions, ignoring a leading v and any
// pre-release suffix. It returns -1, 0 or 1. Numeric comparison per segment is
// what makes v0.10.0 newer than v0.9.9, which string order gets wrong.
func compareVersions(a, b string) int {
	parse := func(s string) []int {
		s = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(s), "v"))
		if i := strings.IndexAny(s, "-+"); i >= 0 {
			s = s[:i]
		}
		var out []int
		for _, seg := range strings.Split(s, ".") {
			n, err := strconv.Atoi(strings.TrimSpace(seg))
			if err != nil {
				n = 0
			}
			out = append(out, n)
		}
		return out
	}
	x, y := parse(a), parse(b)
	n := len(x)
	if len(y) > n {
		n = len(y)
	}
	for i := 0; i < n; i++ {
		var xv, yv int
		if i < len(x) {
			xv = x[i]
		}
		if i < len(y) {
			yv = y[i]
		}
		if xv != yv {
			if xv < yv {
				return -1
			}
			return 1
		}
	}
	return 0
}

// latestRelease asks GitHub for the newest release. A repository with no
// releases answers 404; that is "nothing published", not an error worth a red
// status line.
func latestRelease(ctx context.Context, slug string) (tag, page string, err error) {
	url := githubAPIBase + "/repos/" + slug + "/releases/latest"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", "", err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return "", "", nil
	}
	if resp.StatusCode != http.StatusOK {
		return "", "", fmt.Errorf(T("GitHub 返回 %d"), resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return "", "", err
	}
	var rel struct {
		TagName string `json:"tag_name"`
		HTMLURL string `json:"html_url"`
	}
	if err := json.Unmarshal(body, &rel); err != nil {
		return "", "", err
	}
	return rel.TagName, rel.HTMLURL, nil
}

// checkUpdates compares the running version with the newest GitHub release and
// remembers the page to open. It only opens a browser when the user asks, so a
// background check never steals focus.
func (a *app) checkUpdates() {
	a.updateURL = ""
	slug, err := updateRepoSlug(a.prefs.UpdateRepo)
	if err != nil {
		// No repository configured: fall back to the updater plugin if the
		// build has one, otherwise say plainly that nothing is configured.
		if mygo.Updater.Enabled() {
			a.checkUpdatesViaUpdater()
			return
		}
		a.aboutStatus = T("更新仓库不可用：") + err.Error() + T("；在设置里填 owner/repo 后可检查。")
		a.aboutStatusSignal().Set(a.aboutStatus)
		a.setStatus(a.aboutStatus, false)
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	tag, page, err := latestRelease(ctx, slug)
	if err != nil {
		a.aboutStatus = T("检查更新失败：") + err.Error()
		a.aboutStatusSignal().Set(a.aboutStatus)
		a.setStatus(a.aboutStatus, true)
		return
	}
	if tag == "" {
		a.aboutStatus = T("仓库还没有发布版本。")
		a.aboutStatusSignal().Set(a.aboutStatus)
		a.setStatus(a.aboutStatus, false)
		return
	}
	if compareVersions(appVersion, tag) >= 0 {
		a.aboutStatus = T("已是最新版本（") + appVersion + "）。"
		a.aboutStatusSignal().Set(a.aboutStatus)
		a.setStatus(a.aboutStatus, false)
		return
	}
	a.updateURL = page
	a.aboutStatus = T("发现新版本 ") + tag + T("（当前 ") + appVersion + T("），可打开发布页。")
	a.aboutStatusSignal().Set(a.aboutStatus)
	a.setStatus(a.aboutStatus, false)
}

// checkUpdatesViaUpdater is the plugin path: it knows the feed the release
// build was configured with.
func (a *app) checkUpdatesViaUpdater() {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	update, err := mygo.Updater.Check(ctx)
	if err != nil {
		a.aboutStatus = T("检查更新失败：") + err.Error()
		a.aboutStatusSignal().Set(a.aboutStatus)
		a.setStatus(a.aboutStatus, true)
		return
	}
	if update == nil {
		a.aboutStatus = T("已是最新版本。")
		a.aboutStatusSignal().Set(a.aboutStatus)
	} else {
		a.aboutStatus = T("发现新版本：") + update.Version
		a.aboutStatusSignal().Set(a.aboutStatus)
		// prefs.UpdateRepo is "owner/repo"; putting it in updateURL made
		// "打开发布页" hand a non-URL to the browser. Build the release URL from
		// the slug instead.
		if slug, err := updateRepoSlug(a.prefs.UpdateRepo); err == nil {
			a.updateURL = "https://github.com/" + slug + "/releases/latest"
		}
	}
	a.setStatus(a.aboutStatus, false)
}

// openReleasePage opens the remembered release page, if any.
func (a *app) openReleasePage() {
	if a.updateURL == "" {
		return
	}
	if err := openExternal(a.updateURL); err != nil {
		a.setStatus(T("打开失败：")+err.Error(), true)
		return
	}
	a.setStatus(T("已在浏览器打开发布页"), false)
}
