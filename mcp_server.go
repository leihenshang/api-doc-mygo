package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"time"

	"api-doc-mygo/internal/mcp"
)

func (a *app) mcpConfigPath() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "api-doc-mygo", "mcp.json")
}

func (a *app) mcpAuditPath() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "api-doc-mygo", "mcp-audit.jsonl")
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
}

func (a *app) saveMCPConfig() {
	path := a.mcpConfigPath()
	if path == "" {
		return
	}
	_ = mcp.SaveConfig(path, mcp.Config{Roots: a.mcpRoots, Writable: a.mcpWritable})
}

func (a *app) startMCP() error {
	if a.mcpSrv != nil {
		return nil
	}
	addr := strings.TrimSpace(a.prefs.MCPAddr)
	if addr == "" {
		addr = "127.0.0.1:3010"
	}
	if strings.TrimSpace(a.prefs.MCPToken) == "" {
		a.newMCPToken()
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
	srv.SetTools(a.mcpTools(srv))
	ln, httpSrv, err := mcp.Listen(addr, srv.Handler())
	if err != nil {
		a.mcpErr = err.Error()
		return err
	}
	a.mcpSrv, a.mcpHTTP, a.mcpListener = srv, httpSrv, ln
	a.mcpOn = true
	a.mcpErr = ""
	a.setStatus("MCP 服务已启动："+ln.Addr().String(), false)
	return nil
}

func (a *app) stopMCP() {
	if a.mcpHTTP != nil {
		_ = a.mcpHTTP.Close()
	}
	if a.mcpListener != nil {
		_ = a.mcpListener.Close()
	}
	a.mcpSrv, a.mcpHTTP, a.mcpListener = nil, nil, nil
	a.mcpOn = false
	a.setStatus("MCP 服务已停止", false)
}

// restartMCP applies token/permission changes without leaving an old listener.
func (a *app) restartMCP() {
	if a.mcpSrv != nil {
		a.stopMCP()
	}
	if a.prefs.MCPEnabled {
		if err := a.startMCP(); err != nil {
			a.setStatus("MCP 启动失败："+err.Error(), true)
		}
	}
}

func (a *app) newMCPToken() string {
	token := "mcp_" + strings.ReplaceAll(newPackageUID("token"), "token-", "")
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

func (a *app) confirmMCP(tool string, args map[string]any) bool {
	if a.prefs.MCPConsentDisabled {
		return true
	}
	if a.win == nil {
		return false
	}
	raw, _ := json.MarshalIndent(args, "", "  ")
	ch := make(chan bool, 1)
	a.win.Update(func() {
		a.mcpConfirmOpen = true
		a.mcpConfirmTool = tool
		a.mcpConfirmArgs = string(raw)
		a.mcpConfirmCh = ch
		a.mcpConfirmDeadline = time.Now().Add(60 * time.Second)
	})
	select {
	case ok := <-ch:
		return ok
	case <-time.After(60 * time.Second):
		a.win.Update(func() {
			a.mcpConfirmOpen = false
			a.mcpConfirmCh = nil
		})
		return false
	}
}

func (a *app) answerMCPConfirm(ok bool) {
	if a.mcpConfirmCh != nil {
		select {
		case a.mcpConfirmCh <- ok:
		default:
		}
	}
	a.mcpConfirmOpen = false
	a.mcpConfirmCh = nil
}

// mcpReload refreshes the tree after a tool writes files. In a live window the
// reload runs on the UI thread; headless tests reload directly.
func (a *app) mcpReload(c *collection) {
	if a.win != nil {
		a.win.Update(func() { a.reloadCollection(c); a.refreshTabsAfterMCP(c.Dir) })
		return
	}
	a.reloadCollection(c)
	a.refreshTabsAfterMCP(c.Dir)
}

// refreshTabsAfterMCP puts freshly loaded request files back into clean tabs.
// Dirty drafts are left alone so an external write never discards local edits.
func (a *app) refreshTabsAfterMCP(dir string) {
	for _, col := range a.collections {
		if col.Dir != dir {
			continue
		}
		for _, tb := range a.tabs {
			if tb == nil || tb.Req == nil || tb.Dirty || tb.Req.ID == "" {
				continue
			}
			for _, r := range allRequests(col) {
				if r.ID == tb.Req.ID {
					tb.Req = r
					break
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
		addr = "127.0.0.1:3010"
	}
	cfg := map[string]any{
		"mcpServers": map[string]any{
			"api-doc-mygo": map[string]any{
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
		return "运行中 · " + a.mcpAddr()
	}
	if a.mcpErr != "" {
		return "错误：" + a.mcpErr
	}
	return "未启动"
}
