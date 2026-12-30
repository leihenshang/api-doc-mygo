package store

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"api-doc-mygo/internal/explorer"
	"api-doc-mygo/internal/i18n"
	"api-doc-mygo/internal/secretbox"
)

// sealSecrets controls whether SaveEnvironment seals secret values. The
// settings dialog's 「不加密敏感值」 (NoSealSecrets) sets it through
// SetSealSecrets, so the checkbox changes what lands on disk instead of only
// saving a preference. Sealing stays the default; an explicit opt-out writes
// the secret value in the main file (still flagged secret, so the editor still
// masks it) and removes the .secrets.yml.
var sealSecrets = true

// SetSealSecrets flips the sealing policy for SaveEnvironment.
func SetSealSecrets(on bool) { sealSecrets = on }

func ValidEnvName(name string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return errors.New(i18n.T("环境名不能为空"))
	}
	if strings.ContainsAny(name, `/\:*?"<>|`) || strings.ContainsAny(name, "\r\n\t") {
		return errors.New(i18n.T("环境名不能包含路径分隔符或特殊字符"))
	}
	// "." and ".." build environments/...yml (not an escape, but a file nobody
	// can name), and a name ending in ".secrets" would collide with the
	// secrets file the environment writes next to its main file.
	if name == "." || name == ".." {
		return errors.New(i18n.T("环境名不能是 . 或 .."))
	}
	if strings.HasSuffix(strings.ToLower(name), ".secrets") {
		return errors.New(i18n.T("环境名不能以 .secrets 结尾"))
	}
	return nil
}

func EnvPaths(c *collection, name string) (mainPath, secretPath string) {
	dir := filepath.Join(c.Dir, "environments")
	return filepath.Join(dir, name+".yml"), filepath.Join(dir, name+".secrets.yml")
}

// ValidVarName enforces the name grammar the shared placeholder resolver
// understands: a leading letter or underscore followed by letters, digits,
// underscore, dot or dash. A name outside this grammar can be stored, shown
// resolved by the editor, and then never substituted at send time, because the
// resolver leaves a placeholder it cannot parse as literal text. Empty names
// are left to the caller (a blank draft row in the variable table).
var varNameRe = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_.\-]*$`)

func ValidVarName(name string) error {
	if name == "" {
		return nil
	}
	if !varNameRe.MatchString(name) {
		return fmt.Errorf(i18n.T("变量名 %q 不合法：需以字母或下划线开头，仅含字母、数字、下划线、点和连字符"), name)
	}
	return nil
}

// SaveEnvironment writes the main file plus .secrets.yml. Secret values are
// never written into the main file; unknown top-level fields are preserved.
func SaveEnvironment(c *collection, env *environment) error {
	if c == nil || c.Dir == "" || env == nil {
		return errors.New(i18n.T("临时集合不能保存环境"))
	}
	// Trim before building the path. ValidEnvName trims to validate but does
	// not rewrite, so a name typed with spaces saved as "  spaced  .yml".
	env.Name = strings.TrimSpace(env.Name)
	if err := ValidEnvName(env.Name); err != nil {
		return err
	}
	for _, v := range env.Vars {
		if err := ValidVarName(strings.TrimSpace(v.Name)); err != nil {
			return err
		}
	}
	mainPath, secretPath := EnvPaths(c, env.Name)
	if err := os.MkdirAll(filepath.Dir(mainPath), 0o755); err != nil {
		return err
	}
	// Rebuild the secrets file from the variables, not by copying the map.
	// Copying carried the ciphertext of deleted variables forward (they were
	// gone from Vars but still in Secrets, so the file kept them), and a secret
	// whose plaintext was empty — because the value lives only in Secrets and
	// was never re-sealed — silently disappeared. Only a variable that is
	// secret now gets an entry, and its plaintext comes from the variable or,
	// when the value was loaded from the secrets file, from Secrets.
	secrets := map[string]string{}
	vars := make([]explorer.EnvVar, 0, len(env.Vars))
	for _, v := range env.Vars {
		if v.Secret {
			plain := v.Value
			if plain == "" {
				plain = env.Secrets[v.Name]
			}
			if sealSecrets {
				if plain != "" {
					sealed, err := secretbox.Seal(plain)
					if err != nil {
						return err
					}
					secrets[v.Name] = sealed
				} else if raw, ok := env.UnreadableSecrets[v.Name]; ok {
					// Ciphertext this machine could not open: write it back as-is,
					// so saving other edits never deletes another machine's secret.
					secrets[v.Name] = raw
				}
			} else {
				// NoSealSecrets: the secret value goes to the main file as-is
				// (flagged secret), and any stale .secrets.yml entry is dropped
				// so the old ciphertext cannot override it on the next load.
				vars = append(vars, explorer.EnvVar{UID: v.UID, Name: v.Name, Value: plain, Enabled: v.Enabled, Secret: true})
				continue
			}
		}
		vars = append(vars, explorer.EnvVar{UID: v.UID, Name: v.Name, Value: map[bool]string{true: "", false: v.Value}[v.Secret], Enabled: v.Enabled, Secret: v.Secret})
	}
	f := &explorer.EnvFile{UID: env.UID, Vars: vars, Extra: env.Extra}
	f.Info.Name = env.Name
	if err := explorer.WriteEnv(mainPath, f); err != nil {
		return err
	}
	// 内容改写不改目录 mtime：打破集合级短路，否则 reload 拿回旧树。
	DropCollectionCache(c.Dir)
	if len(secrets) == 0 {
		_ = os.Remove(secretPath)
		return nil
	}
	// Remove the old file first. WriteSecrets merges the previous file's keys
	// back in (that is how unknown fields survive a save), and a secret that was
	// just deleted is still a key in that file — so without this the ciphertext
	// of a deleted variable came straight back, and the next load re-created
	// the variable from it. The secrets file is entirely ours, so there is
	// nothing to preserve.
	_ = os.Remove(secretPath)
	return explorer.WriteSecrets(secretPath, &explorer.SecretsFile{Secrets: secrets})
}

// EnvironmentVarNamesOnDisk reads the saved variable names of one
// environment (main rows plus secret keys), used to detect deletions before a
// save turns them into pending deletes.
func EnvironmentVarNamesOnDisk(c *collection, name string) (map[string]bool, error) {
	names := map[string]bool{}
	if c == nil || c.Dir == "" || name == "" {
		return names, nil
	}
	mainPath, secretPath := EnvPaths(c, name)
	if ef, err := explorer.ReadEnv(mainPath); err == nil {
		for _, v := range ef.Vars {
			if v.Name != "" {
				names[v.Name] = true
			}
		}
	} else if !os.IsNotExist(err) {
		return nil, err
	}
	if sf, err := explorer.ReadSecrets(secretPath); err == nil {
		for k := range sf.Secrets {
			if k != "" {
				names[k] = true
			}
		}
	}
	return names, nil
}

func CreateEnvironment(c *collection, name string) (*environment, error) {
	if c == nil || c.Dir == "" {
		return nil, errors.New(i18n.T("临时集合不能新建环境"))
	}
	name = strings.TrimSpace(name)
	if err := ValidEnvName(name); err != nil {
		return nil, err
	}
	// Case-insensitive on purpose: on Windows and macOS "DEV.yml" and "dev.yml"
	// are the same file, so a second create silently overwrote the first while
	// EnvOrder kept two names.
	for existing := range c.Envs {
		if strings.EqualFold(existing, name) {
			return nil, fmt.Errorf(i18n.T("环境 %q 已存在"), existing)
		}
	}
	env := &environment{Name: name, Secrets: map[string]string{}}
	if err := SaveEnvironment(c, env); err != nil {
		return nil, err
	}
	c.Envs[name] = env
	c.EnvOrder = append(c.EnvOrder, name)
	return env, nil
}

func RenameEnvironment(c *collection, oldName, newName string) error {
	if c == nil || c.Dir == "" {
		return errors.New(i18n.T("临时集合不能重命名环境"))
	}
	newName = strings.TrimSpace(newName)
	if err := ValidEnvName(newName); err != nil {
		return err
	}
	if oldName == newName {
		return nil
	}
	env := c.Envs[oldName]
	if env == nil {
		return fmt.Errorf(i18n.T("环境 %q 不存在"), oldName)
	}
	// Same case-insensitive rule as create: renaming "dev" to "DEV" on a
	// case-insensitive filesystem would otherwise be a no-op file rename while
	// the map gained a second key.
	for existing := range c.Envs {
		if existing != oldName && strings.EqualFold(existing, newName) {
			return fmt.Errorf(i18n.T("环境 %q 已存在"), existing)
		}
	}
	oldMain, oldSecret := EnvPaths(c, oldName)
	newMain, newSecret := EnvPaths(c, newName)
	if err := os.Rename(oldMain, newMain); err != nil {
		return err
	}
	if _, err := os.Stat(oldSecret); err == nil {
		if err := os.Rename(oldSecret, newSecret); err != nil {
			_ = os.Rename(newMain, oldMain)
			return err
		}
	}
	env.Name = newName
	delete(c.Envs, oldName)
	c.Envs[newName] = env
	for i, n := range c.EnvOrder {
		if n == oldName {
			c.EnvOrder[i] = newName
		}
	}
	return nil
}

func DeleteEnvironment(c *collection, name string) error {
	if c == nil || c.Dir == "" {
		return errors.New(i18n.T("临时集合不能删除环境"))
	}
	if _, ok := c.Envs[name]; !ok {
		return fmt.Errorf(i18n.T("环境 %q 不存在"), name)
	}
	mainPath, secretPath := EnvPaths(c, name)
	if err := os.Remove(mainPath); err != nil {
		return err
	}
	_ = os.Remove(secretPath)
	delete(c.Envs, name)
	for i, n := range c.EnvOrder {
		if n == name {
			c.EnvOrder = append(c.EnvOrder[:i], c.EnvOrder[i+1:]...)
			break
		}
	}
	return nil
}
