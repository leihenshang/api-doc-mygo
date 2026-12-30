package app

// 基线快照：每次成功推送或拉取后，给接口和文档记下服务器与本机一致时的那一版。
// 冲突时用「基线 / 本机版 / 服务端版」做三方比较，不冲突的改动自动合并，只有
// 两边都改了且不一样的部分才留给用户选。快照放在冲突目录同级的
// `.conflicts/<来源>/baseline.json`，不参与同步、导出和 Git。

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"api-doc-mygo/internal/syncing"
)

const (
	baselineFileName = "baseline.json"
	// baselineLimit caps how many snapshots one source keeps. The oldest are
	// dropped when a save goes over it.
	baselineLimit = 500
)

// baselineSnapshot is one item's last known sync baseline. Payload reuses the
// sync payload shape so API fields and document content are compared the same
// way the server sends them.
type baselineSnapshot struct {
	Kind    string          `json:"kind"`
	UID     string          `json:"uid"`
	Name    string          `json:"name,omitempty"`
	Payload syncing.Payload `json:"payload"`
	SavedAt time.Time       `json:"savedAt"`
}

func baselineKey(kind, uid string) string { return kind + ":" + uid }

func baselineSourceDir(col *collection, sourceID string) string {
	if sourceID == "" && col != nil {
		sourceID = bindingSourceID(&col.Binding)
	}
	return conflictSourceDir(col, sourceID)
}

func loadBaselines(dir string) (map[string]baselineSnapshot, error) {
	path := filepath.Join(dir, baselineFileName)
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return map[string]baselineSnapshot{}, nil
		}
		return nil, err
	}
	out := map[string]baselineSnapshot{}
	if err := json.Unmarshal(data, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func saveBaselines(dir string, data map[string]baselineSnapshot) error {
	b, err := json.MarshalIndent(data, "", "  ")
	if err != nil {
		return err
	}
	path := filepath.Join(dir, baselineFileName)
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// requestBaselinePayload captures what a request's content looked like when it
// synced, in the same payload shape the server stores.
func requestBaselinePayload(c *collection, r *Request) syncing.Payload {
	if r == nil {
		return syncing.Payload{}
	}
	raw, err := syncPayloadFor(c, r)
	if err != nil {
		return syncing.Payload{Name: r.Name, Method: r.Method, URL: r.URL}
	}
	var p syncing.Payload
	_ = json.Unmarshal(raw, &p)
	return p
}

func docBaselinePayload(d *mdDoc) syncing.Payload {
	if d == nil {
		return syncing.Payload{}
	}
	return syncing.Payload{Title: d.Name, Name: d.Name, Content: d.Content, DocSeq: d.Seq}
}

// docBaselinePayloadFor adds the folder uid the document sat under when the
// baseline was recorded, so a move back to the collection root (payload has no
// group_uid) can be told apart from a partial payload.
func docBaselinePayloadFor(c *collection, d *mdDoc) syncing.Payload {
	p := docBaselinePayload(d)
	if c != nil && d != nil {
		p.GroupUID = folderUIDForPath(c, d.Folder)
	}
	return p
}

// saveRequestBaseline records a request's synced content as its new baseline.
// A write failure never interrupts sync: the merge falls back to comparing
// only the two versions.
func (a *app) saveRequestBaseline(col *collection, sourceID string, r *Request) {
	if col == nil || col.Dir == "" || r == nil || r.UID == "" {
		return
	}
	a.saveBaseline(col, sourceID, baselineSnapshot{
		Kind: syncing.TypeAPI, UID: r.UID, Name: r.Name,
		Payload: requestBaselinePayload(col, r), SavedAt: time.Now(),
	})
}

func (a *app) saveDocBaseline(col *collection, sourceID string, d *mdDoc) {
	if col == nil || col.Dir == "" || d == nil || d.ID == "" {
		return
	}
	a.saveBaseline(col, sourceID, baselineSnapshot{
		Kind: syncing.TypeDoc, UID: d.ID, Name: d.Name,
		Payload: docBaselinePayloadFor(col, d), SavedAt: time.Now(),
	})
}

func (a *app) saveBaseline(col *collection, sourceID string, snap baselineSnapshot) {
	if col == nil || col.Dir == "" || snap.UID == "" {
		return
	}
	dir := baselineSourceDir(col, sourceID)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return
	}
	all, err := loadBaselines(dir)
	if err != nil {
		all = map[string]baselineSnapshot{}
	}
	key := baselineKey(snap.Kind, snap.UID)
	all[key] = snap
	pruneBaselines(col, all, key)
	_ = saveBaselines(dir, all)
}

// pruneBaselines drops snapshots for items no longer in the collection and
// trims the oldest beyond baselineLimit.
func pruneBaselines(col *collection, all map[string]baselineSnapshot, keep ...string) {
	if col != nil {
		present := map[string]bool{}
		for _, k := range keep {
			present[k] = true
		}
		for _, r := range allRequests(col) {
			if r != nil && r.UID != "" {
				present[baselineKey(syncing.TypeAPI, r.UID)] = true
			}
		}
		for _, d := range allDocs(col) {
			if d != nil && d.ID != "" {
				present[baselineKey(syncing.TypeDoc, d.ID)] = true
			}
		}
		for k := range all {
			if !present[k] {
				delete(all, k)
			}
		}
	}
	if len(all) <= baselineLimit {
		return
	}
	keys := make([]string, 0, len(all))
	for k := range all {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		return all[keys[i]].SavedAt.Before(all[keys[j]].SavedAt)
	})
	for _, k := range keys[:len(all)-baselineLimit] {
		delete(all, k)
	}
}

// baselineFor reads the last synced snapshot for an item.
func (a *app) baselineFor(col *collection, sourceID, kind, uid string) (baselineSnapshot, bool) {
	if col == nil || col.Dir == "" || uid == "" {
		return baselineSnapshot{}, false
	}
	dir := baselineSourceDir(col, sourceID)
	all, err := loadBaselines(dir)
	if err != nil {
		return baselineSnapshot{}, false
	}
	snap, ok := all[baselineKey(kind, uid)]
	return snap, ok
}

// payloadExtraMap decodes a payload's aggregate extra object.
func payloadExtraMap(p syncing.Payload) map[string]any {
	out := map[string]any{}
	if raw := strings.TrimSpace(p.Extra); raw != "" {
		_ = json.Unmarshal([]byte(raw), &out)
	}
	return out
}

// apiFieldAutoServer reports which fields a baseline can settle without
// asking: the server moved the field while local still equals the baseline,
// so taking the server value keeps both changes. A field both sides moved to
// the same value is not a conflict either and stays as-is.
func apiFieldAutoServer(local, base, server syncing.Payload) map[string]bool {
	auto := map[string]bool{}
	if server.Name != local.Name && local.Name == base.Name {
		auto["name"] = true
	}
	if server.Method != local.Method && local.Method == base.Method {
		auto["method"] = true
	}
	if server.URL != local.URL && local.URL == base.URL {
		auto["url"] = true
	}
	localExtra, baseExtra, serverExtra := payloadExtraMap(local), payloadExtraMap(base), payloadExtraMap(server)
	keys := map[string]bool{}
	for k := range localExtra {
		keys[k] = true
	}
	for k := range serverExtra {
		keys[k] = true
	}
	for k := range keys {
		lv, sv, bv := extraString(localExtra, k), extraString(serverExtra, k), extraString(baseExtra, k)
		if sv != lv && lv == bv {
			auto[k] = true
		}
	}
	return auto
}

func extraString(m map[string]any, key string) string {
	v, ok := m[key]
	if !ok || v == nil {
		return ""
	}
	if s, ok := v.(string); ok {
		return s
	}
	b, err := json.Marshal(v)
	if err != nil {
		return ""
	}
	return string(b)
}

// docMergeStat summarizes a three-way document merge.
type docMergeStat struct {
	Auto      int // regions only the server changed, applied automatically
	Conflicts int // regions both sides changed differently, kept local
}

// threeWayMergeText merges two document versions against their common
// baseline. Regions one side changed are applied; regions both sides changed
// differently keep the local lines and count as conflicts for the user.
func threeWayMergeText(base, local, server string) (string, docMergeStat) {
	if base == "" {
		return local, docMergeStat{}
	}
	baseLines := splitDiffLines(base)
	localChanges := diffChanges(baseLines, splitDiffLines(local))
	serverChanges := diffChanges(baseLines, splitDiffLines(server))
	var out []string
	var stat docMergeStat
	ia, ib := 0, 0
	pos := 0
	for pos <= len(baseLines) {
		var lc, sc *lineChange
		if ia < len(localChanges) {
			lc = &localChanges[ia]
		}
		if ib < len(serverChanges) {
			sc = &serverChanges[ib]
		}
		if lc == nil && sc == nil {
			if pos < len(baseLines) {
				out = append(out, baseLines[pos:]...)
			}
			break
		}
		next := len(baseLines) + 1
		if lc != nil && lc.start < next {
			next = lc.start
		}
		if sc != nil && sc.start < next {
			next = sc.start
		}
		if next > len(baseLines) {
			if pos < len(baseLines) {
				out = append(out, baseLines[pos:]...)
			}
			break
		}
		if next > pos {
			out = append(out, baseLines[pos:next]...)
			pos = next
			continue
		}
		atLocal := lc != nil && lc.start == pos
		atServer := sc != nil && sc.start == pos
		switch {
		case atLocal && atServer:
			if equalStrings(lc.lines, sc.lines) {
				out = append(out, lc.lines...)
				stat.Auto++
			} else {
				out = append(out, lc.lines...)
				stat.Conflicts++
			}
			end := lc.end
			if sc.end > end {
				end = sc.end
			}
			ia++
			ib++
			pos = end
		case atLocal:
			out = append(out, lc.lines...)
			stat.Auto++
			ia++
			pos = lc.end
		case atServer:
			out = append(out, sc.lines...)
			stat.Auto++
			ib++
			pos = sc.end
		default:
			if pos < len(baseLines) {
				out = append(out, baseLines[pos])
			}
			pos++
		}
	}
	return strings.Join(out, "\n"), stat
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// lineChange replaces base[start:end] with lines. A pure insertion has
// start == end.
type lineChange struct {
	start, end int
	lines      []string
}

// diffChanges lists in base order the regions that turn base into other.
func diffChanges(base, other []string) []lineChange {
	ops := lineDiff(strings.Join(base, "\n"), strings.Join(other, "\n"))
	var out []lineChange
	baseIdx := 0
	var cur *lineChange
	flush := func() {
		if cur != nil {
			out = append(out, *cur)
			cur = nil
		}
	}
	for _, op := range ops {
		switch op.Kind {
		case diffSame:
			flush()
			baseIdx++
		case diffDel:
			if cur == nil {
				cur = &lineChange{start: baseIdx}
			}
			baseIdx++
			cur.end = baseIdx
		case diffAdd:
			if cur == nil {
				cur = &lineChange{start: baseIdx, end: baseIdx}
			}
			cur.lines = append(cur.lines, op.Text)
		}
	}
	flush()
	return out
}
