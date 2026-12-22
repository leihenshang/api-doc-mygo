package syncing

// 修订历史接口（/api/v1/item/*）。同步走的是 /api/sync/*，而历史与回滚是
// REST 接口：客户端在覆盖服务端之后要能「撤销覆盖」，就得按同一个 PAT 调
// 这两个接口。它们用数字 id 寻址（同步协议只有 uid），所以这里还带一个
// uid → id 的反查：拿条目名做关键字查一页列表，再按 ext_uid 精确匹配。

import (
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

// Revision is one entry of an item's server-side history.
//
// ID is the content-snapshot id, which is what revision-restore takes;
// Revision is the change-log id the sync protocol reports as ItemRev (and the
// value the client keeps in .sync.json revs), so the two can be matched up.
type Revision struct {
	ID         uint64 `json:"id"`
	Revision   int64  `json:"revision"`
	Action     string `json:"action"`
	Source     string `json:"source,omitempty"`
	Device     string `json:"device,omitempty"`
	ActorID    uint64 `json:"actor_id"`
	CreateTime string `json:"create_time"`
}

// Revisions lists an item's recent server revisions, newest first.
func (c *Client) Revisions(entityType string, id uint64) ([]Revision, error) {
	if id == 0 {
		return nil, fmt.Errorf("缺少服务端条目 id")
	}
	if entityType != TypeAPI && entityType != TypeDoc {
		return nil, fmt.Errorf("不支持的历史版本类型: %s", entityType)
	}
	var list []Revision
	path := fmt.Sprintf("/api/v1/item/revisions?type=%s&id=%d", entityType, id)
	if err := c.doRetry(http.MethodGet, path, nil, &list); err != nil {
		return nil, err
	}
	return list, nil
}

// RestoreRevision rolls an item back to one of its history snapshots.
// revisionID is Revision.ID (the content-snapshot id), not Revision.Revision.
func (c *Client) RestoreRevision(entityType string, id, revisionID uint64) error {
	if id == 0 || revisionID == 0 {
		return fmt.Errorf("缺少回滚所需的 id")
	}
	body := struct {
		Type       string `json:"type"`
		ID         uint64 `json:"id"`
		RevisionID uint64 `json:"revision_id"`
	}{Type: entityType, ID: id, RevisionID: revisionID}
	return c.doRetry(http.MethodPost, "/api/v1/item/revision-restore", body, nil)
}

// FindItemID resolves the server's numeric id for a synced item from its sync
// uid (the server's ext_uid). The sync protocol only ever names items by uid,
// while the revision endpoints are addressed by numeric id, so the id is
// looked up through the item list.
//
// keyword is tried first: a search on the item's own name returns it on the
// first page. An empty keyword pass (a few pages, 200 rows each) covers a
// rename made elsewhere, which the name search would miss.
func (c *Client) FindItemID(entityType string, projectID uint64, keyword, uid string) (uint64, error) {
	if strings.TrimSpace(uid) == "" {
		return 0, fmt.Errorf("缺少条目 UID")
	}
	base := "/api/v1/item"
	if entityType == TypeDoc {
		base = "/api/v1/doc"
	}
	passes := []struct {
		keyword string
		pages   int
	}{{strings.TrimSpace(keyword), 1}, {"", 5}}
	for i, pass := range passes {
		if i == 1 && passes[0].keyword == "" {
			continue // 关键字为空时第一轮已经按空关键字查过
		}
		id, found, err := c.findItemIDPage(base, projectID, uid, pass.keyword, pass.pages)
		if err != nil {
			return 0, err
		}
		if found {
			return id, nil
		}
	}
	return 0, fmt.Errorf("服务端找不到 UID 为 %s 的条目", uid)
}

// findItemIDPage walks up to pages pages of the list endpoint and returns the
// numeric id whose ext_uid matches uid.
func (c *Client) findItemIDPage(base string, projectID uint64, uid, keyword string, pages int) (uint64, bool, error) {
	const pageSize = 200
	for pageNum := 1; pageNum <= pages; pageNum++ {
		q := url.Values{}
		q.Set("project_id", strconv.FormatUint(projectID, 10))
		q.Set("page_num", strconv.Itoa(pageNum))
		q.Set("page_size", strconv.Itoa(pageSize))
		if keyword != "" {
			q.Set("keyword", keyword)
		}
		var res struct {
			Items []struct {
				ID     uint64 `json:"id"`
				ExtUID string `json:"ext_uid"`
			} `json:"items"`
		}
		if err := c.doRetry(http.MethodGet, base+"?"+q.Encode(), nil, &res); err != nil {
			return 0, false, err
		}
		for _, row := range res.Items {
			if row.ExtUID == uid && row.ID != 0 {
				return row.ID, true, nil
			}
		}
		if len(res.Items) < pageSize {
			break
		}
	}
	return 0, false, nil
}
