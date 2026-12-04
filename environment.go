package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"api-doc-mygo/internal/explorer"
	"api-doc-mygo/internal/secretbox"
)

func validEnvName(name string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return errors.New(T("环境名不能为空"))
	}
	if strings.ContainsAny(name, `/\:*?"<>|`) || strings.ContainsAny(name, "\r\n\t") {
		return errors.New(T("环境名不能包含路径分隔符或特殊字符"))
	}
	return nil
}

func envPaths(c *collection, name string) (mainPath, secretPath string) {
	dir := filepath.Join(c.Dir, "environments")
	return filepath.Join(dir, name+".yml"), filepath.Join(dir, name+".secrets.yml")
}

// saveEnvironment writes the main file plus .secrets.yml. Secret values are
// never written into the main file; unknown top-level fields are preserved.
func saveEnvironment(c *collection, env *environment) error {
	if c == nil || c.Dir == "" || env == nil {
		return errors.New(T("临时集合不能保存环境"))
	}
	if err := validEnvName(env.Name); err != nil {
		return err
	}
	mainPath, secretPath := envPaths(c, env.Name)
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
	if len(secrets) > 0 {
		return explorer.WriteSecrets(secretPath, &explorer.SecretsFile{Secrets: secrets})
	}
	_ = os.Remove(secretPath)
	return nil
}

func createEnvironment(c *collection, name string) (*environment, error) {
	if c == nil || c.Dir == "" {
		return nil, errors.New(T("临时集合不能新建环境"))
	}
	name = strings.TrimSpace(name)
	if err := validEnvName(name); err != nil {
		return nil, err
	}
	if _, ok := c.Envs[name]; ok {
		return nil, fmt.Errorf(T("环境 %q 已存在"), name)
	}
	env := &environment{Name: name, Secrets: map[string]string{}}
	if err := saveEnvironment(c, env); err != nil {
		return nil, err
	}
	c.Envs[name] = env
	c.EnvOrder = append(c.EnvOrder, name)
	return env, nil
}

func renameEnvironment(c *collection, oldName, newName string) error {
	if c == nil || c.Dir == "" {
		return errors.New(T("临时集合不能重命名环境"))
	}
	newName = strings.TrimSpace(newName)
	if err := validEnvName(newName); err != nil {
		return err
	}
	if oldName == newName {
		return nil
	}
	env := c.Envs[oldName]
	if env == nil {
		return fmt.Errorf(T("环境 %q 不存在"), oldName)
	}
	if _, ok := c.Envs[newName]; ok {
		return fmt.Errorf(T("环境 %q 已存在"), newName)
	}
	oldMain, oldSecret := envPaths(c, oldName)
	newMain, newSecret := envPaths(c, newName)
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

func deleteEnvironment(c *collection, name string) error {
	if c == nil || c.Dir == "" {
		return errors.New(T("临时集合不能删除环境"))
	}
	if _, ok := c.Envs[name]; !ok {
		return fmt.Errorf(T("环境 %q 不存在"), name)
	}
	mainPath, secretPath := envPaths(c, name)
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
