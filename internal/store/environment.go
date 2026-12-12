package store

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"api-doc-mygo/internal/explorer"
	"api-doc-mygo/internal/i18n"
	"api-doc-mygo/internal/secretbox"
)

func ValidEnvName(name string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return errors.New(i18n.T("环境名不能为空"))
	}
	if strings.ContainsAny(name, `/\:*?"<>|`) || strings.ContainsAny(name, "\r\n\t") {
		return errors.New(i18n.T("环境名不能包含路径分隔符或特殊字符"))
	}
	return nil
}

func EnvPaths(c *collection, name string) (mainPath, secretPath string) {
	dir := filepath.Join(c.Dir, "environments")
	return filepath.Join(dir, name+".yml"), filepath.Join(dir, name+".secrets.yml")
}

// SaveEnvironment writes the main file plus .secrets.yml. Secret values are
// never written into the main file; unknown top-level fields are preserved.
func SaveEnvironment(c *collection, env *environment) error {
	if c == nil || c.Dir == "" || env == nil {
		return errors.New(i18n.T("临时集合不能保存环境"))
	}
	if err := ValidEnvName(env.Name); err != nil {
		return err
	}
	mainPath, secretPath := EnvPaths(c, env.Name)
	if err := os.MkdirAll(filepath.Dir(mainPath), 0o755); err != nil {
		return err
	}
	secrets := map[string]string{}
	for k, v := range env.Secrets {
		sealed, err := secretbox.Seal(v)
		if err != nil {
			return err
		}
		secrets[k] = sealed
	}
	vars := make([]explorer.EnvVar, 0, len(env.Vars))
	for _, v := range env.Vars {
		if v.Secret && v.Value != "" {
			sealed, err := secretbox.Seal(v.Value)
			if err != nil {
				return err
			}
			secrets[v.Name] = sealed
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
	if len(secrets) > 0 {
		return explorer.WriteSecrets(secretPath, &explorer.SecretsFile{Secrets: secrets})
	}
	_ = os.Remove(secretPath)
	return nil
}

func CreateEnvironment(c *collection, name string) (*environment, error) {
	if c == nil || c.Dir == "" {
		return nil, errors.New(i18n.T("临时集合不能新建环境"))
	}
	name = strings.TrimSpace(name)
	if err := ValidEnvName(name); err != nil {
		return nil, err
	}
	if _, ok := c.Envs[name]; ok {
		return nil, fmt.Errorf(i18n.T("环境 %q 已存在"), name)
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
	if _, ok := c.Envs[newName]; ok {
		return fmt.Errorf(i18n.T("环境 %q 已存在"), newName)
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
