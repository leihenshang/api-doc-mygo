package app

import (
	"fmt"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Lifecycle status values, matching the server's api_status column.
const (
	lifecycleDraft      = 1
	lifecyclePublished  = 2
	lifecycleDeprecated = 3
)

// lifecycleLabel is the short badge text for a request. An empty string means
// "no opinion": most local requests have never been near the server, and a
// badge on every row would be noise.
func lifecycleLabel(r *Request) (string, string) {
	if r == nil {
		return "", ""
	}
	switch r.LifecycleStatus {
	case lifecycleDraft:
		return T("草稿"), "draft"
	case lifecyclePublished:
		return T("已发布"), "published"
	case lifecycleDeprecated:
		return T("已废弃"), "deprecated"
	}
	return "", ""
}

// lifecycleBadge draws the badge after the request name. Deprecated wins over
// the version tag because it changes what a reader should do with the request.
func lifecycleBadge(r *Request) {
	label, kind := lifecycleLabel(r)
	if label == "" && r != nil && r.Version != "" {
		label, kind = "v"+r.Version, "version"
	}
	if label == "" {
		return
	}
	color := s.Palette.TextMuted
	switch kind {
	case "deprecated":
		color = s.Palette.Danger
	case "published":
		color = s.Palette.Success
	}
	// TODO(mygo 1.0): .Background(color.Alpha(0.12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Text(label).Style(s.FontSize(9.5), s.Padding(1, 5), s.Radius(4), s.Background(color.Alpha(0.12)), s.TextColor(color), s.NoShrink(true)).
		Tooltip(lifecycleTooltip(r))
}

// lifecycleTooltip explains where the state comes from, so a user does not go
// looking for a toggle that this build deliberately does not have.
func lifecycleTooltip(r *Request) string {
	if r == nil {
		return ""
	}
	label, _ := lifecycleLabel(r)
	if label == "" {
		return ""
	}
	tip := T("生命周期：") + label + T("（服务端权威，客户端只读）")
	if r.Version != "" {
		tip += "\n版本：" + r.Version
	}
	if r.DeprecatedAt != "" {
		tip += "\n废弃时间：" + r.DeprecatedAt
	}
	return tip
}

// applyLifecycle copies server-side lifecycle metadata onto a request. A zero
// value means "the server said nothing", so it must not clear a local mirror:
// a partial payload would otherwise erase the badge.
func applyLifecycle(r *Request, status int, version, deprecatedAt string) bool {
	if r == nil {
		return false
	}
	changed := false
	if status != 0 && status != r.LifecycleStatus {
		r.LifecycleStatus = status
		changed = true
	}
	if version != "" && version != r.Version {
		r.Version = version
		changed = true
	}
	if deprecatedAt != "" && deprecatedAt != r.DeprecatedAt {
		r.DeprecatedAt = deprecatedAt
		changed = true
	}
	return changed
}

// lifecycleSummary is used by the overview page to show how many requests are
// published or deprecated without opening each one.
func lifecycleSummary(col *collection) string {
	var draft, published, deprecated int
	for _, r := range allRequests(col) {
		switch r.LifecycleStatus {
		case lifecycleDraft:
			draft++
		case lifecyclePublished:
			published++
		case lifecycleDeprecated:
			deprecated++
		}
	}
	if draft+published+deprecated == 0 {
		return T("无生命周期标记")
	}
	return fmt.Sprintf(T("草稿 %d · 已发布 %d · 已废弃 %d"), draft, published, deprecated)
}
