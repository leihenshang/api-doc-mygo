package store

// Collection- and folder-level scope settings. The data lives under a
// dedicated key in opencollection.yml / folder.yml (through the Extra map
// that preserves unknown fields), so older clients ignore it and a future
// server implementation can take ownership of the same block without
// changing the on-disk layout.

import (
	"path/filepath"

	"api-doc-mygo/internal/explorer"
)

const (
	scopeKeyManifest = "mygoDefaults"
	scopeKeyFolder   = "mygoSettings"
)

type scopeFile struct {
	Params     []kvFile       `yaml:"params,omitempty"`
	Headers    []kvFile       `yaml:"headers,omitempty"`
	Vars       []scopeVarFile `yaml:"vars,omitempty"`
	ScriptPre  string         `yaml:"scriptPre,omitempty"`
	ScriptPost string         `yaml:"scriptPost,omitempty"`
	Auth       *scopeAuthFile `yaml:"auth,omitempty"`
}

// scopeVarFile 是范围设置里的一行变量。与普通 kvFile 的区别是多了可选的
// uid：分组变量会同步到服务端，拉取/推送时要按服务端的 ext_uid 对齐（Web 建的
// 变量 ext_uid 是随机 UUID），删除也要用它；本地新建的变量留空，推送时用
// <分组UID>:<变量名> 作为标识。旧文件没有 uid 字段，照常读取。
type scopeVarFile struct {
	UID         string `yaml:"uid,omitempty"`
	Name        string `yaml:"name"`
	Value       string `yaml:"value"`
	Description string `yaml:"description,omitempty"`
	Enabled     bool   `yaml:"enabled"`
	Type        string `yaml:"type,omitempty"`
}

type scopeAuthFile struct {
	Type  string `yaml:"type,omitempty"`
	User  string `yaml:"user,omitempty"`
	Pass  string `yaml:"pass,omitempty"`
	Token string `yaml:"token,omitempty"`
	Key   string `yaml:"key,omitempty"`
	Value string `yaml:"value,omitempty"`
	In    string `yaml:"in,omitempty"`
}

func scopeVarsToModel(in []scopeVarFile) []KV {
	out := make([]KV, 0, len(in))
	for _, k := range in {
		out = append(out, KV{UID: k.UID, Name: k.Name, Value: k.Value, Description: k.Description, Enabled: k.Enabled, Type: k.Type})
	}
	return out
}

func scopeVarsFromModel(in []KV) []scopeVarFile {
	out := make([]scopeVarFile, 0, len(in))
	for _, k := range in {
		out = append(out, scopeVarFile{UID: k.UID, Name: k.Name, Value: k.Value, Description: k.Description, Enabled: k.Enabled, Type: k.Type})
	}
	return out
}

func scopeToModel(sf scopeFile) *ScopeDefaults {
	s := &ScopeDefaults{
		Params:     ToKVs(sf.Params),
		Headers:    ToKVs(sf.Headers),
		Vars:       scopeVarsToModel(sf.Vars),
		ScriptPre:  sf.ScriptPre,
		ScriptPost: sf.ScriptPost,
	}
	if sf.Auth != nil {
		s.Auth = &AuthDefaults{Type: sf.Auth.Type, User: sf.Auth.User, Pass: sf.Auth.Pass,
			Token: sf.Auth.Token, Key: sf.Auth.Key, Value: sf.Auth.Value, In: sf.Auth.In}
	}
	return s
}

func scopeToExtra(s *ScopeDefaults) scopeFile {
	sf := scopeFile{Params: FromKVs(s.Params), Headers: FromKVs(s.Headers),
		Vars: scopeVarsFromModel(s.Vars), ScriptPre: s.ScriptPre, ScriptPost: s.ScriptPost}
	if s.Auth != nil {
		sf.Auth = &scopeAuthFile{Type: s.Auth.Type, User: s.Auth.User, Pass: s.Auth.Pass,
			Token: s.Auth.Token, Key: s.Auth.Key, Value: s.Auth.Value, In: s.Auth.In}
	}
	return sf
}

func scopeFromExtra(extra map[string]any, key string) *ScopeDefaults {
	if extra == nil {
		return nil
	}
	var sf scopeFile
	if !ExtraYAML(extra, key, &sf) {
		return nil
	}
	return scopeToModel(sf)
}

// LoadCollectionScope reads the local scope block from opencollection.yml.
func LoadCollectionScope(dir string) *ScopeDefaults {
	mf, err := explorer.ReadManifest(filepath.Join(dir, "opencollection.yml"))
	if err != nil {
		return nil
	}
	return scopeFromExtra(mf.Extra, scopeKeyManifest)
}

// SaveCollectionScope writes the local scope block without dropping the
// server-owned defaults or any other unknown field.
func SaveCollectionScope(dir string, s *ScopeDefaults) error {
	path := filepath.Join(dir, "opencollection.yml")
	mf, err := explorer.ReadManifest(path)
	if err != nil {
		return err
	}
	if mf.Extra == nil {
		mf.Extra = map[string]any{}
	}
	if s == nil {
		delete(mf.Extra, scopeKeyManifest)
	} else {
		// writePreservingUnknown merges nested keys back from the old document;
		// a field cleared in s (e.g. all variables removed) is absent from the
		// encoded block and would be copied back. Drop the old block first.
		if _, ok := mf.Extra[scopeKeyManifest]; ok {
			delete(mf.Extra, scopeKeyManifest)
			if err := explorer.WriteManifest(path, mf, mf.OpenCollection); err != nil {
				return err
			}
		}
		mf.Extra[scopeKeyManifest] = scopeToExtra(s)
	}
	return explorer.WriteManifest(path, mf, mf.OpenCollection)
}

// LoadFolderScope reads a folder's local scope block.
func LoadFolderScope(folderDir string) *ScopeDefaults {
	ff, err := explorer.ReadFolder(filepath.Join(folderDir, "folder.yml"))
	if err != nil {
		return nil
	}
	return scopeFromExtra(ff.Extra, scopeKeyFolder)
}

// SaveFolderScope writes a folder's local scope block. A directory that has no
// folder.yml yet (hand-made, dragged in, or materialized from requests alone)
// gets one first: the settings live inside that file, so refusing to save
// because it is missing would make the folder unconfigurable. EnsureFolderMeta
// keeps the name, type and a stable uid, so the file is the same one a folder
// created by the app would have.
func SaveFolderScope(folderDir string, s *ScopeDefaults) error {
	name := filepath.Base(folderDir)
	if err := EnsureFolderMeta(folderDir, name, 0); err != nil {
		return err
	}
	path := filepath.Join(folderDir, "folder.yml")
	ff, err := explorer.ReadFolder(path)
	if err != nil {
		return err
	}
	if ff.Extra == nil {
		ff.Extra = map[string]any{}
	}
	if s == nil {
		delete(ff.Extra, scopeKeyFolder)
	} else {
		// Same as SaveCollectionScope: drop the old block first so cleared
		// nested fields (removed variables/params) are not resurrected by the
		// unknown-field merge.
		if _, ok := ff.Extra[scopeKeyFolder]; ok {
			delete(ff.Extra, scopeKeyFolder)
			if err := explorer.WriteFolder(path, ff); err != nil {
				return err
			}
		}
		ff.Extra[scopeKeyFolder] = scopeToExtra(s)
	}
	return explorer.WriteFolder(path, ff)
}
