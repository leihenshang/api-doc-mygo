package app

import (
	"api-doc-mygo/internal/channel"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"api-doc-mygo/internal/mcp"

	"github.com/egoist/mygo"
)

func (a *app) mcpConfigPath() string {
	dir, err := channel.ConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, channel.AppDir(), "mcp.json")
}

func (a *app) mcpAuditPath() string {
	dir, err := channel.ConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, channel.AppDir(), "mcp-audit.jsonl")
}

func (a *app) loadMCPConfig() {
	path := a.mcpConfigPath()
	if path == "" {
		return
	}
	cfg, err := mcp.LoadConfig(path)
	if err != nil {
		return
	}
	a.mcpRoots = append([]string(nil), cfg.Roots...)
	a.mcpWritable = cfg.Writable
	a.mcpReadOnly = append([]string(nil), cfg.ReadOnly...)
}

func (a *app) saveMCPConfig() {
	path := a.mcpConfigPath()
	if path == "" {
		return
	}
	_ = mcp.SaveConfig(path, mcp.Config{Roots: a.mcpRoots, Writable: a.mcpWritable, ReadOnly: a.mcpReadOnly})
}

func (a *app) startMCP() error {
	if a.mcpSrv != nil {
		return nil
	}
	addr := strings.TrimSpace(a.prefs.MCPAddr)
	if addr == "" {
		addr = channel.DefaultMCPAddr()
	}
	if strings.TrimSpace(a.prefs.MCPToken) == "" {
		a.newMCPToken()
		if a.prefs.MCPToken == "" {
			err := errors.New(T("无法生成 MCP 访问令牌"))
			a.mcpErr = err.Error()
			return err
		}
		a.saveSettings()
	}
	srv := mcp.NewServer()
	srv.Token = a.prefs.MCPToken
	srv.ReadOnly = a.prefs.MCPReadOnly
	srv.Groups = append([]string(nil), a.prefs.MCPGroups...)
	srv.AllowTools = append([]string(nil), a.prefs.MCPAllow...)
	srv.Origins = append([]string(nil), a.prefs.MCPAllowOrigins...)
	srv.Audit = mcp.NewAuditLog(a.mcpAuditPath())
	srv.Confirm = a.confirmMCP
	srv.ConfirmErr = a.confirmMCPErr
	srv.Guard = a.mcpWriteGuard
	srv.SetTools(a.mcpTools(srv))
	ln, httpSrv, err := mcp.Listen(addr, srv.Handler())
	if err != nil {
		a.mcpErr = err.Error()
		return err
	}
	a.mcpSrv, a.mcpHTTP, a.mcpListener = srv, httpSrv, ln
	a.mcpOn = true
	a.mcpErr = ""
	a.setStatus(T("MCP 服务已启动：")+ln.Addr().String(), false)
	a.bumpMCPPanel()
	return nil
}

func (a *app) stopMCP() {
	if a.mcpHTTP != nil {
		_ = a.mcpHTTP.Close()
	}
	if a.mcpListener != nil {
		_ = a.mcpListener.Close()
	}
	// The audit log keeps its file open between writes; releasing it here is
	// what lets a restart reopen the same path on Windows.
	if a.mcpSrv != nil {
		_ = a.mcpSrv.Audit.Close()
	}
	a.mcpSrv, a.mcpHTTP, a.mcpListener = nil, nil, nil
	a.mcpOn = false
	a.setStatus(T("MCP 服务已停止"), false)
	a.bumpMCPPanel()
}

// restartMCP applies token/permission changes without leaving an old listener.
func (a *app) restartMCP() {
	if a.mcpSrv != nil {
		a.stopMCP()
	}
	if a.prefs.MCPEnabled {
		if err := a.startMCP(); err != nil {
			a.setStatus(T("MCP 启动失败：")+err.Error(), true)
		}
	}
}

// newMCPToken is the only Bearer secret on the MCP server, so it has to be
// unpredictable: crypto/rand, and an empty string (which authorized refuses)
// when the system source fails rather than falling back to a guessable value.
func (a *app) newMCPToken() string {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		a.prefs.MCPToken = ""
		return ""
	}
	token := "mcp_" + hex.EncodeToString(buf)
	a.prefs.MCPToken = token
	return token
}

// mcpRootAllowed implements the collection whitelist. An empty list means all
// currently opened roots are visible, which is the least surprising default.
func (a *app) mcpRootAllowed(c *collection) bool {
	if c == nil {
		return false
	}
	if len(a.mcpRoots) == 0 {
		return true
	}
	for _, root := range a.mcpRoots {
		root = strings.TrimSpace(root)
		if root == "" {
			continue
		}
		if root == c.Dir || root == c.Name {
			return true
		}
		if c.Dir != "" && strings.HasPrefix(filepath.Clean(c.Dir), filepath.Clean(root)+string(filepath.Separator)) {
			return true
		}
	}
	return false
}

func (a *app) mcpCollections() []*collection {
	out := make([]*collection, 0, len(a.collections))
	for _, c := range a.collections {
		if a.mcpRootAllowed(c) {
			out = append(out, c)
		}
	}
	return out
}

// mcpGrantTTL is how long "允许 15 分钟" lasts. Long enough to do a batch of
// edits, short enough that an unattended session does not stay writable.
const mcpGrantTTL = 15 * time.Minute

// mcpConfirmTimeout is how long a pending write confirmation waits before it is
// refused. The dialog quotes this number in its sentence, so the two agree.
const mcpConfirmTimeout = 30 * time.Second

// mcpConfirmTimeoutSeconds is mcpConfirmTimeout in whole seconds, for the text.
const mcpConfirmTimeoutSeconds = int(mcpConfirmTimeout / time.Second)

// mcpToolGroup resolves a tool's group from the registry, which is what the
// grants are keyed by: trusting "write" should not also trust "send".
// mcpToolGroup names the group a tool belongs to, or "" when the tool is not
// registered. Returning the tool's own name made "unknown" indistinguishable
// from a real group in the audit panel, which then showed the tool name where
// the risk label goes.
func (a *app) mcpToolGroup(tool string) string {
	if a.mcpSrv == nil {
		return ""
	}
	for _, t := range a.mcpSrv.Tools() {
		if t.Name == tool {
			if t.Group == "" {
				return "write"
			}
			return t.Group
		}
	}
	return ""
}

// mcpGroupTrusted reports whether a write may skip the confirmation dialog:
// permanently trusted groups, or a group granted in the last 15 minutes.
func (a *app) mcpGroupTrusted(group string) bool {
	for _, g := range a.prefs.MCPAlwaysGroups {
		if g == group {
			return true
		}
	}
	a.mcpGrantsMu.RLock()
	exp, ok := a.mcpGrants[group]
	a.mcpGrantsMu.RUnlock()
	return ok && time.Now().Before(exp)
}

// mcpWriteGuard is the pre-check a write goes through before the confirmation
// dialog: the global write switch and the per-collection read-only flag. The
// tool's own handler checks them again — this runs first so the user is not
// asked to approve a write that is already forbidden.
func (a *app) mcpWriteGuard(tool string, args map[string]any) error {
	if err := a.requireWritable(); err != nil {
		return err
	}
	return a.requireWritableCollection(args)
}

func (a *app) confirmMCP(tool string, args map[string]any) bool {
	ok, _ := a.confirmMCPResult(tool, args)
	return ok
}

// confirmMCPResult is confirmMCP that also reports whether the wait timed out,
// so the MCP layer can answer CONSENT_TIMEOUT instead of a plain refusal.
func (a *app) confirmMCPResult(tool string, args map[string]any) (bool, bool) {
	if a.prefs.MCPConsentDisabled {
		return true, false
	}
	if a.mcpGroupTrusted(a.mcpToolGroup(tool)) {
		return true, false
	}
	if a.win == nil {
		return false, false
	}
	// One dialog at a time. The HTTP server runs a goroutine per request, so two
	// writes could reach here together and the later one overwrote the earlier
	// channel, leaving the first waiting out its full minute. Serializing means
	// the second waits its turn and then asks, instead of silently stealing the
	// dialog. The wait shares one deadline: a call that spent the whole budget
	// queued is refused instead of asking for another minute.
	deadline := time.Now().Add(mcpConfirmTimeout)
	a.mcpConfirmMu.Lock()
	defer a.mcpConfirmMu.Unlock()
	if !time.Now().Before(deadline) {
		return false, true
	}
	raw, _ := json.MarshalIndent(args, "", "  ")
	ch := make(chan bool, 1)
	a.win.Update(func() {
		a.mcpConfirmOpen.Set(true)
		a.mcpConfirmTool = tool
		a.mcpConfirmGroup = a.mcpToolGroup(tool)
		a.mcpConfirmArgs = string(raw)
		a.mcpConfirmCh = ch
		a.mcpConfirmDeadline = deadline
	})
	left := time.Until(deadline)
	if left <= 0 {
		return false, true
	}
	select {
	case ok := <-ch:
		return ok, false
	case <-time.After(left):
		a.win.Update(func() {
			a.mcpConfirmOpen.Set(false)
			a.mcpConfirmCh = nil
		})
		return false, true
	}
}

// confirmMCPErr is the ConfirmErr callback for the MCP server: refusal is
// CONSENT_DENIED, a dialog that timed out is CONSENT_TIMEOUT. Both are
// isError results, so a model stops thinking the write succeeded.
func (a *app) confirmMCPErr(tool string, args map[string]any) error {
	ok, timedOut := a.confirmMCPResult(tool, args)
	if ok {
		return nil
	}
	if timedOut {
		return &mcp.ToolError{Code: mcp.CodeConsentTimeout,
			Message: T("确认超时，未执行写操作：") + tool + T("（本次未修改任何文件）")}
	}
	return &mcp.ToolError{Code: mcp.CodeConsentDenied,
		Message: T("已拒绝写操作：") + tool + T("（本次未修改任何文件）")}
}

func (a *app) answerMCPConfirm(ok bool) {
	if a.mcpConfirmCh != nil {
		select {
		case a.mcpConfirmCh <- ok:
		default:
		}
	}
	a.mcpConfirmOpen.Set(false)
	a.mcpConfirmCh = nil
}

// answerMCPConfirmWithScope records the grant the user picked before answering.
// "session" is the old behaviour (this call only); "15m" grants the group for
// mcpGrantTTL; "always" persists the group in settings.
func (a *app) answerMCPConfirmWithScope(ok bool, scope string) {
	if ok && scope != "" && scope != "once" {
		group := a.mcpConfirmGroup
		if group == "" {
			group = a.mcpToolGroup(a.mcpConfirmTool)
		}
		if scope == "always" {
			found := false
			for _, g := range a.prefs.MCPAlwaysGroups {
				if g == group {
					found = true
					break
				}
			}
			if !found {
				a.prefs.MCPAlwaysGroups = append(a.prefs.MCPAlwaysGroups, group)
				a.saveSettings()
			}
		} else if scope == "15m" {
			a.mcpGrantsMu.Lock()
			if a.mcpGrants == nil {
				a.mcpGrants = map[string]time.Time{}
			}
			a.mcpGrants[group] = time.Now().Add(mcpGrantTTL)
			a.mcpGrantsMu.Unlock()
		}
	}
	a.answerMCPConfirm(ok)
}

// mcpReload refreshes the tree after a tool writes files. In a live window the
// reload runs on the UI thread; headless tests reload directly.
func (a *app) mcpReload(c *collection) {
	if a.win != nil {
		// 写工具返回后调用方通常立刻回读（list_docs / list_requests /
		// get_request）。Window.Update 只是把 fn 排进主线程队列、不等待执行，
		// 用它就会出现「刚创建的请求第一次查不到、过一会儿又能查到」。
		// 这里必须同步跑完重载，再请求一次重画；bumpSidebar 也在主线程上
		// 执行，不能落在 MCP 的调用 goroutine 上写信号。
		mygo.RunOnMain(func() { a.reloadCollection(c); a.refreshTabsAfterMCP(c.Dir); a.bumpSidebar() })
		return
	}
	a.reloadCollection(c)
	a.refreshTabsAfterMCP(c.Dir)
}

// refreshTabsAfterMCP puts freshly loaded request and document files back
// into clean tabs. Dirty drafts are left alone so an external write never
// discards local edits.
func (a *app) refreshTabsAfterMCP(dir string) {
	for _, col := range a.collections {
		if col.Dir != dir {
			continue
		}
		for _, tb := range a.tabs {
			if tb == nil {
				continue
			}
			if tb.Req != nil && !tb.Dirty && !tb.isDoc() && tb.Req.ID != "" {
				for _, r := range allRequests(col) {
					if r.ID == tb.Req.ID {
						tb.Req = r
						break
					}
				}
			}
			if tb.isDoc() && tb.Doc != nil && !a.tabDirty(tb) {
				for _, d := range allDocs(col) {
					if d.ID == tb.Doc.ID {
						// applyDocToTab reloads the editor and keeps its mode;
						// a plain pointer swap would leave the old text showing.
						if tb.Md != nil && tb.Md.currentSource() != d.Content {
							a.applyDocToTab(col, tb, d)
						}
						break
					}
				}
			}
		}
		return
	}
}

func (a *app) mcpAuditEntries(limit int) []mcp.AuditEntry {
	if a.mcpSrv != nil {
		return a.mcpSrv.Audit.Recent(limit)
	}
	entries, _ := mcp.ReadAuditFile(a.mcpAuditPath(), limit)
	return entries
}

// mcpClientConfig is the JSON snippet a user can paste into an MCP client.
func (a *app) mcpClientConfig() string {
	addr := strings.TrimSpace(a.prefs.MCPAddr)
	if addr == "" {
		addr = channel.DefaultMCPAddr()
	}
	cfg := map[string]any{
		"mcpServers": map[string]any{
			channel.DefaultMCPConfigKey(): map[string]any{
				"url": "http://" + addr + "/mcp",
				"headers": map[string]string{
					"Authorization": "Bearer " + a.prefs.MCPToken,
				},
			},
		},
	}
	b, _ := json.MarshalIndent(cfg, "", "  ")
	return string(b)
}

func (a *app) mcpAddr() string {
	if a.mcpListener != nil {
		return a.mcpListener.Addr().String()
	}
	return strings.TrimSpace(a.prefs.MCPAddr)
}

func (a *app) mcpStatus() string {
	if a.mcpOn {
		return T("运行中 · ") + a.mcpAddr()
	}
	if a.mcpErr != "" {
		return T("错误：") + a.mcpErr
	}
	return T("未启动")
}

// exportMCPAudit writes the audit log to a timestamped file in the user's home
// directory. A save dialog would be nicer, but the audit is a debugging aid:
// telling the user where the file is beats a modal they have to navigate.
func (a *app) exportMCPAudit() (string, error) {
	if a.mcpSrv == nil {
		return "", errors.New(T("MCP 服务未启动"))
	}
	text := a.mcpSrv.Audit.Export()
	home, err := os.UserHomeDir()
	if err != nil {
		home = os.TempDir()
	}
	name := fmt.Sprintf("%s-mcp-audit-%s.jsonl", channel.AppDir(), time.Now().Format("20060102-150405"))
	path := filepath.Join(home, name)
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		return "", err
	}
	return path, nil
}
