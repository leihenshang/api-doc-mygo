package app

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"api-doc-mygo/internal/explorer"
	"api-doc-mygo/internal/syncing"

	syncapi "github.com/leihenshang/api-doc-go-share/syncapi"
)

// osHostname is a variable so tests can pin the device name.
var osHostname = os.Hostname

// syncRequestHash is the dirty check for pushing: the same request serialized
// twice yields the same hash, so an unchanged collection sends no ops.
func syncRequestHash(r *Request) string {
	if r == nil {
		return ""
	}
	h := sha256.New()
	fmt.Fprintf(h, "%s\n%s\n%s\n%s\n%s\n", r.UID, r.Name, r.Method, r.URL, r.Folder)
	b, _ := json.Marshal(syncExtraValues(r))
	h.Write(b)
	return hex.EncodeToString(h.Sum(nil))[:16]
}

// syncPayloadFor builds one api payload in the server's shape. Extra is the
// same aggregate JSON the shared contract specifies, so the server and Web end
// read mygo's pushes exactly like the reference client's.
func syncPayloadFor(c *collection, r *Request) (json.RawMessage, error) {
	if r == nil {
		return nil, errors.New(T("请求为空"))
	}
	p := syncing.Payload{
		Name:     r.Name,
		Method:   r.Method,
		URL:      r.URL,
		GroupUID: folderUIDForPath(c, r.Folder),
	}
	b, err := json.Marshal(syncExtraValues(r))
	if err != nil {
		return nil, err
	}
	p.Extra = string(b)
	return json.Marshal(p)
}

// folderUIDForPath walks the tree to the folder's uid, which is what the
// server stores as group_uid. A folder that exists on disk but has no
// folder.yml (docs, hand-made) gets one written so it can sync as a group.
func folderUIDForPath(c *collection, path string) string {
	if c == nil || path == "" {
		return ""
	}
	f := findFolder(c, path)
	if f == nil {
		return ""
	}
	if f.UID != "" {
		return f.UID
	}
	if c.Dir == "" {
		return ""
	}
	dir := filepath.Join(c.Dir, filepath.FromSlash(f.Path))
	if err := ensureFolderMeta(dir, f.Name, f.Seq); err != nil {
		return ""
	}
	ff, err := explorer.ReadFolder(filepath.Join(dir, "folder.yml"))
	if err != nil {
		return ""
	}
	f.UID = ff.Meta.UID
	return f.UID
}

// syncExtraValues is the aggregate the server stores in api.extras and hands
// back on pull. Keys follow the shared contract exactly:
// desc/summary/headers/params/ret*/body*/auth/settings/script/vars/asserts.
// Empty lists and absent blocks are encoded as empty strings (clear), never
// "[]" or zero-valued objects, so clearing propagates to the server.
//
// Field coverage (Request field → wire key):
//
//	Docs→desc, Summary→summary, Headers→headers, Params+JSON body→params,
//	RespDoc.Type/Params/Sample/ContentType→retType/retParams/retSample/retContentType,
//	BodyType→bodyType, BodyData/BodyRaw→body (json/text only), BodyForm→bodyForm,
//	BodyDescs→bodyDescs, Fields→bodyFields, Auth*→auth,
//	TimeoutSec/FollowRedirects/MaxRedirects/InsecureSSL/EncodeURL→settings,
//	ScriptPre/ScriptPost→script, Vars→vars, Assertions→asserts.
//
// Local-only (not part of the server contract): Mock, Extract, ReadOnly, Globals,
// Default*, Root/ID/DiskHash, RespDoc.Status/Headers, example headers/note;
// lifecycle metadata and protocol are server-owned (lifecycle pulled only,
// protocol left untouched by omitting the key).
func syncExtraValues(r *Request) map[string]any {
	extra := map[string]any{
		syncapi.ExtraKeyDesc:      r.Docs,
		syncapi.ExtraKeySummary:   r.Summary,
		syncapi.ExtraKeyHeaders:   "",
		syncapi.ExtraKeyParams:    "",
		syncapi.ExtraKeyRetType:   "",
		syncapi.ExtraKeyRetParams: "",
		syncapi.ExtraKeyRetSample: "",
	}
	if r.Kind == "grpc" {
		return extra
	}
	extra[syncapi.ExtraKeyRetContentType] = ""
	extra[syncapi.ExtraKeyHeaders] = syncHeadersJSON(r.Headers)
	extra[syncapi.ExtraKeyParams] = syncParamsJSON(r)
	if d := r.RespDoc; d != nil {
		extra[syncapi.ExtraKeyRetType] = d.Type
		extra[syncapi.ExtraKeyRetSample] = d.Sample
		extra[syncapi.ExtraKeyRetContentType] = d.ContentType
		extra[syncapi.ExtraKeyRetParams] = syncResponseParamsJSON(d.Params)
	}
	extra[syncapi.ExtraKeyBodyType] = r.BodyType
	extra[syncapi.ExtraKeyBody] = bodyTextForSync(r)
	extra[syncapi.ExtraKeyBodyForm] = syncBodyFormJSON(r.BodyForm)
	extra[syncapi.ExtraKeyBodyDescs] = syncBodyDescsJSON(r.BodyDescs)
	extra[syncapi.ExtraKeyBodyFields] = syncBodyFieldsJSON(r)
	extra[syncapi.ExtraKeyAuth] = syncAuthJSON(r)
	extra[syncapi.ExtraKeySettings] = syncSettingsJSON(r)
	extra[syncapi.ExtraKeyScript] = syncScriptJSON(r)
	extra[syncapi.ExtraKeyVars] = syncVarsJSON(r.Vars)
	extra[syncapi.ExtraKeyAsserts] = syncAssertsJSON(r.Assertions)
	return extra
}
