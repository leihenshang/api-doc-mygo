package app

// ScopeState is the target of a collection/folder scope-settings tab. The
// editor edits a working copy and saves it through save(); the settings are
// local-only, with the on-disk block reserved for a future server sync.

import (
	"errors"
	"path/filepath"
	"strings"

	"api-doc-mygo/internal/model"
	"api-doc-mygo/internal/store"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type ScopeState struct {
	Title string
	// Collection and FolderPath say which tree row this tab belongs to, so
	// activating the tab can select that row. FolderPath is empty for a
	// collection-level scope.
	Collection string
	FolderPath string
	Settings   *ScopeDefaults
	Inherited  *ScopeDefaults // shown as a hint; not edited
	save       func(*ScopeDefaults) error
	// onSaved runs after a successful write, so an inline editor can refresh
	// whatever it summarises without the two views polling each other.
	onSaved func()
	Dirty   bool
	// kvCellSets is the editing state of the inline tables (参数/请求头/
	// 变量), by table key; rowsSig says when a row was added, removed or
	// reordered, so the rows are drawn again over the model.
	kvCellSets map[string]*kvTableCells
	rowsSig    *ui.Signal[int]
	// forms holds this editor's persistent bound form signals: the scripts
	// and the auth fields (see form_cells.go).
	forms *formCells
}

// folderSelection is the synthetic selection a folder row gets while its
// settings tab is active. Like overviewSelection it is not a request or
// document ID, so no other row can match it. key is collectionKey(col).
func folderSelection(key, path string) string {
	return "folder:" + key + ":" + path
}

func (s *ScopeState) title() string { return s.Title }

// openFolderScope opens the folder's local scope settings in a tab. A folder of
// an in-memory collection opens it read-only in effect: the editor is there, and
// save reports that it has no directory to write to instead of doing nothing.
func (a *app) openFolderScope(f *folder) {
	defer a.uiBump()
	col := a.currentCollection()
	if col == nil || f == nil {
		return
	}
	key := "folder:" + collectionKey(col) + ":" + f.Path
	if s := a.scopeStates[key]; s != nil {
		a.openScopeTab(s)
		return
	}
	settings := f.Settings.Clone()
	if settings == nil {
		settings = &ScopeDefaults{}
	}
	dir := filepath.Join(col.Dir, filepath.FromSlash(f.Path))
	s := &ScopeState{Title: f.Name, Collection: collectionKey(col), FolderPath: f.Path,
		Settings: settings, Inherited: col.Settings.Clone()}
	s.save = func(v *ScopeDefaults) error {
		if col.Dir == "" {
			return errors.New(T("内置示例集合没有目录，设置无法落盘"))
		}
		oldVars := []KV(nil)
		if f.Settings != nil {
			oldVars = append([]KV(nil), f.Settings.Vars...)
		}
		if err := store.SaveFolderScope(dir, v); err != nil {
			return err
		}
		f.Settings = v.Clone()
		if _, err := a.recordFolderVarDeletes(col, f, oldVars); err != nil {
			return err
		}
		// SaveFolderScope may have written the folder.yml that was missing, so
		// the in-memory tree has no name/uid for this directory yet: reload the
		// root to pick them up, then re-find the folder (reload replaces it).
		if col.Dir != "" && f.UID == "" {
			a.reloadCollectionQuiet(col)
			if nc := a.currentCollection(); nc != nil {
				if rel := f.Path; rel != "" {
					if again := findFolder(nc, rel); again != nil {
						again.Settings = v.Clone()
					}
				}
			}
		}
		store.ApplyCollectionDefaults(col, &folder{Name: col.Name, Path: "", Children: col.Folders, Requests: col.Requests})
		a.refreshOpenTabDefaults(col)
		return nil
	}
	if a.scopeStates == nil {
		a.scopeStates = map[string]*ScopeState{}
	}
	a.scopeStates[key] = s
	a.openScopeTab(s)
}

// collectionScopeState returns the working copy of the collection's scope
// settings, creating and caching it on first use. It is shared by the settings
// tab and the inline editor on the overview page, so editing in either place
// edits the same buffers and the two cannot drift apart.
func (a *app) collectionScopeState(col *collection) *ScopeState {
	if col == nil {
		return nil
	}
	key := "collection:" + collectionKey(col)
	if s := a.scopeStates[key]; s != nil {
		return s
	}
	settings := col.Settings.Clone()
	if settings == nil {
		settings = &ScopeDefaults{}
	}
	s := &ScopeState{Title: col.Name, Collection: collectionKey(col), Settings: settings}
	// Stats on the overview (and the tree badges) read the collection, so a save
	// has to make the frame rebuild from the fresh values.
	s.onSaved = func() { a.remember() }
	s.save = func(v *ScopeDefaults) error {
		if col.Dir == "" {
			return errors.New(T("内置示例集合没有目录，设置无法落盘"))
		}
		oldVars := []KV(nil)
		if col.Settings != nil {
			oldVars = append([]KV(nil), col.Settings.Vars...)
		}
		if err := store.SaveCollectionScope(col.Dir, v); err != nil {
			return err
		}
		col.Settings = v.Clone()
		if _, err := a.recordCollectionVarDeletes(col, oldVars); err != nil {
			return err
		}
		store.ApplyCollectionDefaults(col, &folder{Name: col.Name, Path: "", Children: col.Folders, Requests: col.Requests})
		a.refreshOpenTabDefaults(col)
		return nil
	}
	if a.scopeStates == nil {
		a.scopeStates = map[string]*ScopeState{}
	}
	a.scopeStates[key] = s
	return s
}

// openCollectionScope opens the collection's local scope settings in a tab. A
// collection with no directory (the in-memory demo) still opens the tab: it has
// settings to look at, they just cannot be saved, and save says so instead of
// the button doing nothing.
func (a *app) openCollectionScope() {
	col := a.currentCollection()
	if col == nil {
		return
	}
	if s := a.collectionScopeState(col); s != nil {
		a.openScopeTab(s)
	}
}

// openScopeTab opens (or focuses) a scope-settings tab.
func (a *app) openScopeTab(s *ScopeState) {
	defer a.uiBump()
	for i, t := range a.tabs {
		if t.Scope == s {
			a.activateTab(i)
			return
		}
	}
	a.seq++
	a.tabs = append(a.tabs, &tab{Scope: s, Seq: a.seq})
	a.activateTab(len(a.tabs) - 1)
}

// scopeSettingsPane renders the four editable groups shared by collection and
// folder settings: params, headers, scripts and auth.
func (a *app) scopeSettingsPane(s *ScopeState) {
	if s.Settings == nil {
		s.Settings = &ScopeDefaults{}
	}
	ui.ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill), style.MinHeight(0), style.Padding(12, 14)).Children(func() {
		ui.Column().Style(style.Gap(14)).Children(func() {
			ui.Textf(T("%s 的公共设置"), s.Title).Style(style.FontSize(14), style.FontWeight(style.Bold))
			ui.Text(T("这些设置作用于该范围内的请求；请求自身的设置优先。改动仅保存在本地。")).
				Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
			a.scopeSettingsBody(s)
		})
	})
}

// scopeSettingsBody is the editor itself, without the page chrome, so the
// overview page can embed the same controls inline instead of sending the user
// to a second tab. saved is called after a successful write, letting the
// embedding surface refresh whatever it summarises.
func (a *app) scopeSettingsBody(s *ScopeState) {
	if s.Settings == nil {
		s.Settings = &ScopeDefaults{}
	}
	tableHead(T("参数"), nil)
	a.scopeKVTable(s, func() *[]KV { return &s.Settings.Params }, kvTableOpts{key: "scope-query", withDesc: true})
	tableHead(T("请求头"), nil)
	a.scopeKVTable(s, func() *[]KV { return &s.Settings.Headers }, kvTableOpts{key: "scope-header", withDesc: true})
	tableHead(T("变量"), nil)
	a.scopeKVTable(s, func() *[]KV { return &s.Settings.Vars }, kvTableOpts{key: "scope-var"})
	if s.Settings.SecretsErr != "" {
		ui.Text(T("部分敏感变量无法解密（本机密钥不可用），已保留原密文：")+s.Settings.SecretsErr).
			Style(style.FontSize(11), style.TextColor(style.Palette.Danger))
	}

	ui.Text(T("脚本")).Style(style.FontSize(12), style.FontWeight(style.Bold))
	f := s.ensureForms()
	f.textarea("scope-script-pre", s.Settings.ScriptPre, func(v string) {
		s.Settings.ScriptPre = v
	}).Placeholder("bru.setVar('ts', Date.now())").
		Style(style.Height(88), style.Font("monospace")).Label(T("范围前置脚本"))
	f.textarea("scope-script-post", s.Settings.ScriptPost, func(v string) {
		s.Settings.ScriptPost = v
	}).Placeholder(T("响应回来后执行的脚本")).
		Style(style.Height(88), style.Font("monospace")).Label(T("范围后置脚本"))

	ui.Text(T("认证")).Style(style.FontSize(12), style.FontWeight(style.Bold))
	// Every control binds ScopeState's persistent form signals and writes the
	// scope's own model fields through ensureAuth when it changes.
	ensureAuth := func() *AuthDefaults {
		if s.Settings.Auth == nil {
			s.Settings.Auth = &AuthDefaults{Type: "none"}
		}
		return s.Settings.Auth
	}
	auth := ensureAuth()
	at := auth.Type
	if at == "" {
		at = "none"
	}
	f.selectStr("scope-auth-type", at, model.AuthTypes, func(v string) {
		ensureAuth().Type = v
		s.Dirty = true
	}).Style(style.Height(appControlHeight), style.Width(200)).Label(T("范围认证方式"))
	switch at {
	case "basic":
		formRow(T("用户名"), func() {
			f.input("scope-auth-user", auth.User, func(v string) {
				ensureAuth().User = v
				s.Dirty = true
			}).Label(T("范围用户名")).Placeholder(T("用户名")).Style(style.Grow(1), style.MinWidth(120))
		})
		formRow(T("密码"), func() {
			f.input("scope-auth-pass", auth.Pass, func(v string) {
				ensureAuth().Pass = v
				s.Dirty = true
			}).Label(T("范围密码")).Placeholder(T("密码")).Style(style.Grow(1), style.MinWidth(120))
		})
	case "bearer":
		formRow(T("令牌"), func() {
			f.input("scope-auth-token", auth.Token, func(v string) {
				ensureAuth().Token = v
				s.Dirty = true
			}).Label(T("范围令牌")).Placeholder(T("Bearer token")).Style(style.Grow(1), style.MinWidth(120))
		})
	case "apikey":
		formRow(T("键名"), func() {
			f.input("scope-auth-key", auth.Key, func(v string) {
				ensureAuth().Key = v
				s.Dirty = true
			}).Label(T("范围键名")).Placeholder("X-API-Key").Style(style.Width(200))
		})
		formRow(T("键值"), func() {
			f.input("scope-auth-value", auth.Value, func(v string) {
				ensureAuth().Value = v
				s.Dirty = true
			}).Label(T("范围键值")).Placeholder(T("键值")).Style(style.Grow(1), style.MinWidth(120))
		})
		loc := auth.In
		if loc == "" {
			loc = "header"
		}
		formRow(T("位置"), func() {
			f.selectStr("scope-auth-in", loc, model.AuthLocations, func(v string) {
				ensureAuth().In = v
				s.Dirty = true
			}).Style(style.Height(appControlHeight), style.Width(120)).Label(T("范围认证位置"))
		})
	}
	s.Settings.Auth = auth

	ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
		ui.PrimaryButton(T("保存设置")).Label(T("保存范围设置")).OnClick(func() {
			if s.save != nil {
				if strings.TrimSpace(s.Title) != "" {
					if err := s.save(s.Settings); err != nil {
						a.setStatus(err.Error(), true)
					} else {
						s.Dirty = false
						a.setStatus(T("已保存范围设置"), false)
						if s.onSaved != nil {
							s.onSaved()
						}
					}
				}
			}
		})
		if s.Dirty {
			ui.Text(T("有未保存的改动")).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
		}
	})
}

// refreshOpenTabDefaults re-copies the inherited scope values onto the open
// tabs of col.
//
// Editing the collection or folder 公共设置 only rewrote the requests in the
// collection tree; a request already open in a tab kept the DefaultHeaders it
// was cloned with when the tab opened, so the header just saved was not sent
// until the tab was closed and reopened. The tab's own edits are untouched —
// only the inherited Default* fields are refreshed.
func (a *app) refreshOpenTabDefaults(col *collection) {
	if col == nil || col.Dir == "" {
		return
	}
	byID := map[string]*Request{}
	for _, r := range col.Requests {
		byID[r.ID] = r
	}
	var collect func(list []*folder)
	collect = func(list []*folder) {
		for _, f := range list {
			for _, r := range f.Requests {
				byID[r.ID] = r
			}
			collect(f.Children)
		}
	}
	collect(col.Folders)
	for _, tb := range a.tabs {
		if tb.Req == nil || tb.Req.Root != col.Dir {
			continue
		}
		if tb.Req.ID == "" {
			continue
		}
		fresh := byID[tb.Req.ID]
		if fresh == nil {
			continue
		}
		tb.Req.DefaultParams = append([]KV(nil), fresh.DefaultParams...)
		tb.Req.DefaultHeaders = append([]KV(nil), fresh.DefaultHeaders...)
		tb.Req.DefaultAuth = fresh.DefaultAuth
		tb.Req.DefaultScriptPre = fresh.DefaultScriptPre
		tb.Req.DefaultScriptPost = fresh.DefaultScriptPost
		tb.Req.CollectionVars = append([]KV(nil), fresh.CollectionVars...)
		tb.Req.FolderVars = append([]KV(nil), fresh.FolderVars...)
	}
}
