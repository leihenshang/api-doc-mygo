package store

// Collection- and folder-level scope settings. The data lives under a
// dedicated key in opencollection.yml / folder.yml (through the Extra map
// that preserves unknown fields), so older clients ignore it and a future
// server implementation can take ownership of the same block without
// changing the on-disk layout.

import (
	"path/filepath"
	"strings"

	"api-doc-mygo/internal/explorer"
	"api-doc-mygo/internal/secretbox"
)

const (
	scopeKeyManifest = "mygoDefaults"
	scopeKeyFolder   = "mygoSettings"
)

// scopeFile 的所有已知键都显式输出（空列表/空串/null 也一样）：写盘时
// writePreservingUnknown 会把旧文件里「新文档没有的嵌套键」合并回来，若这里
// 省略空字段，刚删掉的变量/认证会从旧文件复活。全部写出后只有真正未知的
// 子字段会被保留。
type scopeFile struct {
	Params     []kvFile       `yaml:"params"`
	Headers    []kvFile       `yaml:"headers"`
	Vars       []scopeVarFile `yaml:"vars"`
	ScriptPre  string         `yaml:"scriptPre"`
	ScriptPost string         `yaml:"scriptPost"`
	Auth       *scopeAuthFile `yaml:"auth"`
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
	Secret      bool   `yaml:"secret,omitempty"`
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

// scopeVarsToModel 读取范围变量并把本机解封失败的敏感变量名一并返回（用于界面告警）。
// 解封失败时保留磁盘密文原样：scopeVarsFromModel 见 IsSealed 不再二次密封，
// 写盘不会把密文覆盖成空值；syncValueForPush 也会跳过该行，避免把密文当明文再推送。
func scopeVarsToModel(in []scopeVarFile) ([]KV, []string) {
	out := make([]KV, 0, len(in))
	var unreadable []string
	for _, k := range in {
		value := k.Value
		if k.Secret && secretbox.IsSealed(value) {
			if plain, err := secretbox.Unseal(value); err == nil {
				value = plain
			} else {
				unreadable = append(unreadable, k.Name)
			}
		}
		out = append(out, KV{UID: k.UID, Name: k.Name, Value: value, Description: k.Description, Enabled: k.Enabled, Type: k.Type, Secret: k.Secret})
	}
	return out, unreadable
}

func scopeVarsFromModel(in []KV) ([]scopeVarFile, error) {
	out := make([]scopeVarFile, 0, len(in))
	for _, k := range in {
		value := k.Value
		if k.Secret && sealSecrets && value != "" && !secretbox.IsSealed(value) {
			sealed, err := secretbox.Seal(value)
			if err != nil {
				return nil, err
			}
			value = sealed
		}
		out = append(out, scopeVarFile{UID: k.UID, Name: k.Name, Value: value, Description: k.Description, Enabled: k.Enabled, Type: k.Type, Secret: k.Secret})
	}
	return out, nil
}

func scopeToModel(sf scopeFile) *ScopeDefaults {
	vars, unreadable := scopeVarsToModel(sf.Vars)
	s := &ScopeDefaults{
		Params:     ToKVs(sf.Params),
		Headers:    ToKVs(sf.Headers),
		Vars:       vars,
		ScriptPre:  sf.ScriptPre,
		ScriptPost: sf.ScriptPost,
		SecretsErr: strings.Join(unreadable, "、"),
	}
	if sf.Auth != nil {
		s.Auth = &AuthDefaults{Type: sf.Auth.Type, User: sf.Auth.User, Pass: sf.Auth.Pass,
			Token: sf.Auth.Token, Key: sf.Auth.Key, Value: sf.Auth.Value, In: sf.Auth.In}
	}
	return s
}

func scopeToExtra(s *ScopeDefaults) (scopeFile, error) {
	vars, err := scopeVarsFromModel(s.Vars)
	if err != nil {
		return scopeFile{}, err
	}
	sf := scopeFile{Params: FromKVs(s.Params), Headers: FromKVs(s.Headers),
		Vars: vars, ScriptPre: s.ScriptPre, ScriptPost: s.ScriptPost}
	if s.Auth != nil {
		sf.Auth = &scopeAuthFile{Type: s.Auth.Type, User: s.Auth.User, Pass: s.Auth.Pass,
			Token: s.Auth.Token, Key: s.Auth.Key, Value: s.Auth.Value, In: s.Auth.In}
	}
	return sf, nil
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
// server-owned defaults or any other unknown field. One atomic write: the
// scopeFile always emits all its known keys, so cleared fields cannot be
// resurrected by the unknown-field merge.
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
		block, err := scopeToExtra(s)
		if err != nil {
			return err
		}
		mf.Extra[scopeKeyManifest] = block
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
		block, err := scopeToExtra(s)
		if err != nil {
			return err
		}
		ff.Extra[scopeKeyFolder] = block
	}
	return explorer.WriteFolder(path, ff)
}
