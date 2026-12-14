package app

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode/utf8"

	"gopkg.in/yaml.v3"
)

// fieldMappingsFile is the project-level field dictionary. One file per
// collection, committed to the repository, shared with the desktop client and
// the server's field_mapping table.
const fieldMappingsFile = "field_mappings.yml"

// Server column widths: exceeding them is rejected at push time, so the UI
// refuses the edit instead of letting a user type something that cannot sync.
//
// All three are 100, including the description. That is the value the client
// enforces, not a number confirmed against the server's field_mapping table;
// if a description longer than 100 characters is being rejected by the server
// rather than here, the limit to change is this one. Worth checking against the
// server schema before anyone tunes it.
const (
	fieldMapFieldMax = 100
	fieldMapTypeMax  = 100
	fieldMapDescMax  = 100
)

// fieldMapping is one row: a dotted path (data.list[].id) mapped to a type and
// a human description. The same shape the desktop client writes.
type fieldMapping struct {
	UID         string `yaml:"uid"`
	Field       string `yaml:"field"`
	Type        string `yaml:"type"`
	Description string `yaml:"description,omitempty"`
}

type fieldMappingDoc struct {
	Mappings []fieldMapping `yaml:"mappings"`
}

// fieldMappingPath resolves the dictionary file for a collection.
func fieldMappingPath(dir string) string {
	return filepath.Join(dir, fieldMappingsFile)
}

// loadFieldMappings reads the dictionary. A missing file is an empty
// dictionary, not an error: most collections have none until someone adds one.
func loadFieldMappings(dir string) ([]fieldMapping, error) {
	b, err := os.ReadFile(fieldMappingPath(dir))
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var doc fieldMappingDoc
	if err := yaml.Unmarshal(b, &doc); err != nil {
		return nil, fmt.Errorf(T("解析 %s: %w"), fieldMappingsFile, err)
	}
	return doc.Mappings, nil
}

// saveFieldMappings writes the dictionary sorted by field path. An empty
// dictionary removes the file: a stale empty file would show up as a diff in
// every commit and look like data loss to a reviewer.
func saveFieldMappings(dir string, items []fieldMapping) error {
	if dir == "" {
		return errors.New(T("临时集合不能保存字段映射"))
	}
	path := fieldMappingPath(dir)
	if len(items) == 0 {
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	}
	sorted := append([]fieldMapping(nil), items...)
	sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].Field < sorted[j].Field })
	b, err := yaml.Marshal(fieldMappingDoc{Mappings: sorted})
	if err != nil {
		return err
	}
	return os.WriteFile(path, b, 0o644)
}

// validateFieldMapping enforces the server's column widths and the one-field-
// per-path rule. Returning the reason here means the dialog can point at the
// offending row instead of failing on push.
func validateFieldMapping(fm fieldMapping) error {
	if strings.TrimSpace(fm.Field) == "" {
		return errors.New(T("字段路径不能为空"))
	}
	if utf8.RuneCountInString(fm.Field) > fieldMapFieldMax {
		return fmt.Errorf(T("字段路径不能超过 %d 个字符"), fieldMapFieldMax)
	}
	if utf8.RuneCountInString(fm.Type) > fieldMapTypeMax {
		return fmt.Errorf(T("类型不能超过 %d 个字符"), fieldMapTypeMax)
	}
	if utf8.RuneCountInString(fm.Description) > fieldMapDescMax {
		return fmt.Errorf(T("说明不能超过 %d 个字符"), fieldMapDescMax)
	}
	return nil
}

// upsertFieldMapping adds or replaces a row by field path. Editing the path
// itself is modelled as delete+add by the dialog, so this only matches exact
// paths and never silently renames a row.
func upsertFieldMapping(items []fieldMapping, fm fieldMapping) ([]fieldMapping, error) {
	fm.Field = strings.TrimSpace(fm.Field)
	fm.Type = strings.TrimSpace(fm.Type)
	fm.Description = strings.TrimSpace(fm.Description)
	if err := validateFieldMapping(fm); err != nil {
		return nil, err
	}
	if fm.UID == "" {
		fm.UID = newPackageUID("field")
	}
	out := append([]fieldMapping(nil), items...)
	for i := range out {
		if out[i].Field == fm.Field {
			out[i] = fm
			return out, nil
		}
	}
	return append(out, fm), nil
}

// deleteFieldMapping removes one row by uid.
func deleteFieldMapping(items []fieldMapping, uid string) []fieldMapping {
	out := make([]fieldMapping, 0, len(items))
	for _, fm := range items {
		if fm.UID != uid {
			out = append(out, fm)
		}
	}
	return out
}

// fieldMappingCount is used by the overview card; it never fails the page for
// a broken file, it just reports zero.
func fieldMappingCount(dir string) int {
	items, err := loadFieldMappings(dir)
	if err != nil {
		return 0
	}
	return len(items)
}
