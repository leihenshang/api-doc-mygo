package main

import (
	"fmt"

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
func lifecycleBadge(c *ui.Context, r *Request) {
	t := c.Theme()
	label, kind := lifecycleLabel(r)
	if label == "" && r != nil && r.Version != "" {
		label, kind = "v"+r.Version, "version"
	}
	if label == "" {
		return
	}
	color := t.TextMuted
	switch kind {
	case "deprecated":
		color = t.Danger
	case "published":
		color = t.Success
	}
	ui.Text(c, label).FontSize(9.5).Padding(1, 5).Radius(4).
		Background(color.Alpha(0.12)).TextColor(color).Shrink(0).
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

// lifecycleLine is the read-only summary shown in the request settings dialog.
func lifecycleLine(r *Request) string {
	label, _ := lifecycleLabel(r)
	if label == "" && r.Version == "" {
		return T("未标记（本地请求；发布/废弃状态由服务端维护）")
	}
	out := label
	if out == "" {
		out = T("未标记")
	}
	if r.Version != "" {
		out += " · 版本 " + r.Version
	}
	if r.DeprecatedAt != "" {
		out += " · 废弃于 " + r.DeprecatedAt
	}
	return out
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
