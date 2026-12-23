package app

// ScopeState is the target of a collection/folder scope-settings tab. The
// editor edits a working copy and saves it through save(); the settings are
// local-only, with the on-disk block reserved for a future server sync.

import (
	"errors"
	"path/filepath"
	"strings"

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
		if err := store.SaveFolderScope(dir, v); err != nil {
			return err
		}
		f.Settings = v.Clone()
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
		if err := store.SaveCollectionScope(col.Dir, v); err != nil {
			return err
		}
		col.Settings = v.Clone()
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
	a.kvTable(nil, &s.Settings.Params, kvTableOpts{key: "scope-query", withDesc: true})
	tableHead(T("请求头"), nil)
	a.kvTable(nil, &s.Settings.Headers, kvTableOpts{key: "scope-header", withDesc: true})
	tableHead(T("变量"), nil)
	a.kvTable(nil, &s.Settings.Vars, kvTableOpts{key: "scope-var"})

	ui.Text(T("脚本")).Style(style.FontSize(12), style.FontWeight(style.Bold))
	// TODO(mygo 1.0): ui.TextArea takes a signal in 1.0, not a pointer: keep s.Settings.ScriptPre in a *ui.Signal and pass it
	textAreaField(&s.Settings.ScriptPre).Placeholder("bru.setVar('ts', Date.now())").
		Style(style.Height(88), style.Font("monospace")).Label(T("范围前置脚本"))
	// TODO(mygo 1.0): ui.TextArea takes a signal in 1.0, not a pointer: keep s.Settings.ScriptPost in a *ui.Signal and pass it
	textAreaField(&s.Settings.ScriptPost).Placeholder(T("响应回来后执行的脚本")).
		Style(style.Height(88), style.Font("monospace")).Label(T("范围后置脚本"))

	ui.Text(T("认证")).Style(style.FontSize(12), style.FontWeight(style.Bold))
	auth := s.Settings.Auth
	if auth == nil {
		auth = &AuthDefaults{Type: "none"}
	}
	at := auth.Type
	// TODO(mygo 1.0): ui.Select takes a signal in 1.0, not a pointer: keep at in a *ui.Signal and pass it
	selectField(&at, authTypes).Style(style.Height(appControlHeight), style.Width(200)).Label(T("范围认证方式"))
	if at != auth.Type {
		auth.Type = at
		s.Dirty = true
	}
	// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	switch at {
	case "basic":
		formRow(T("用户名"), func() {
			// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
			singleLineInput(&auth.User).Label(T("范围用户名")).Placeholder(T("用户名")).Style(style.Grow(1), style.MinWidth(120)).OnChange(func() {
				s.Dirty = true

			})
		})
		formRow(T("密码"), func() {
			// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
			singleLineInput(&auth.Pass).Label(T("范围密码")).Placeholder(T("密码")).Style(style.Grow(1), style.MinWidth(120)).OnChange(func() {
				s.Dirty = true

			})
		})
	case "bearer":
		formRow(T("令牌"), func() {
			// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
			singleLineInput(&auth.Token).Label(T("范围令牌")).Placeholder(T("Bearer token")).Style(style.Grow(1), style.MinWidth(120)).OnChange(func() {
				s.Dirty = true

			})
		})
	case "apikey":
		formRow(T("键名"), func() {
			// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
			singleLineInput(&auth.Key).Label(T("范围键名")).Placeholder("X-API-Key").Style(style.Width(200)).OnChange(func() {
				s.Dirty = true

			})
		})
		formRow(T("键值"), func() {
			// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
			singleLineInput(&auth.Value).Label(T("范围键值")).Placeholder(T("键值")).Style(style.Grow(1), style.MinWidth(120)).OnChange(func() {
				s.Dirty = true

			})
		})
		loc := auth.In
		if loc == "" {
			loc = "header"
		}
		formRow(T("位置"), func() {
			// TODO(mygo 1.0): ui.Select takes a signal in 1.0, not a pointer: keep loc in a *ui.Signal and pass it
			selectField(&loc, []string{"header", "query"}).Style(style.Height(appControlHeight), style.Width(120)).Label(T("范围认证位置"))
			if loc != auth.In {
				auth.In = loc
				s.Dirty = true
			}
		})
	}
	s.Settings.Auth = auth

	ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
		// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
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
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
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
