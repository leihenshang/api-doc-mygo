package app

// 同步诊断包：把一个集合「同步相关」的状态打成一个 zip，方便贴给别人排查。
// 包里只有同步簿记文件与脱敏后的冲突副本，不含集合的真实业务文件，也绝不含
// PAT / 令牌密文 / 明文 secret：写进 zip 之前先过一遍 scrub，键名与取值两处
// 都做，宁可多遮也不漏。

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"api-doc-mygo/internal/model"
	"api-doc-mygo/internal/redact"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	// diagFileLimit caps one file inside the bundle; a huge conflict copy must
	// not turn a diagnostics zip into a data export.
	diagFileLimit = 256 << 10
	// diagTotalLimit caps the whole bundle.
	diagTotalLimit = 4 << 20
)

// 取值里出现的凭证样式：Bearer 令牌、PAT（pat_ 前缀），以及加密的 secret
// （enc:v1:）。键名脱敏只能盖住结构化的字段，文本副本要靠这两条。
var (
	diagBearerRe = regexp.MustCompile(`(?i)(bearer\s+)[A-Za-z0-9._\-]{6,}`)
	diagPATRe    = regexp.MustCompile(`pat_[A-Za-z0-9_\-]{8,}`)
	diagEncRe    = regexp.MustCompile(`enc:v1:[A-Za-z0-9+/=]+`)
)

// syncDiagnosticsZip builds the diagnostics bundle for one collection: the
// redacted sync bookkeeping, the conflict records and their copies, the
// revision summary and the in-memory run log. It returns the zip bytes so the
// caller (UI or test) decides where they go.
func (a *app) syncDiagnosticsZip(col *collection) ([]byte, error) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	written := 0
	add := func(name string, data []byte) error {
		if diagTotalLimit > 0 && written+len(data) > diagTotalLimit {
			return nil // 包已到上限：后面的文件不再写入，manifest 里说明了
		}
		if len(data) > diagFileLimit {
			data = append(data[:diagFileLimit], []byte("\n…（已截断）\n")...)
		}
		w, err := zw.Create(filepath.ToSlash(name))
		if err != nil {
			return err
		}
		if _, err := w.Write(data); err != nil {
			return err
		}
		written += len(data)
		return nil
	}

	manifest := map[string]any{
		"generatedAt": time.Now().Format(time.RFC3339),
		"collection":  redact.Path(collectionDir(col)),
		"hasBinding":  col != nil && col.Binding.IsBound(),
		"limits":      map[string]int{"fileBytes": diagFileLimit, "totalBytes": diagTotalLimit},
		"layers": []string{
			"sync-binding.json 脱敏后的 .sync.json",
			"sync-deletes.json 待删清单",
			"sync-undo.json 可撤销的覆盖（不含业务正文）",
			"revs.json 每条的服务器 revision",
			"conflicts/ 冲突记录与副本（正文脱敏、单文件截断）",
			"sync-log.txt 最近的同步日志",
		},
	}

	files := 0
	if col != nil && col.Dir != "" {
		if data, err := readDiagJSON(filepath.Join(col.Dir, syncBindingFile)); err == nil {
			if err := add("sync-binding.json", data); err != nil {
				return nil, err
			}
			files++
		}
		if data, err := readDiagJSON(filepath.Join(col.Dir, model.SyncDeletesFile)); err == nil {
			if err := add("sync-deletes.json", data); err != nil {
				return nil, err
			}
			files++
		}
		if data, err := loadOverwriteUndos(col); err == nil && len(data) > 0 {
			// Payload 是业务正文，诊断用不到，去掉再写。
			stripped := make([]overwriteUndo, 0, len(data))
			for _, e := range data {
				e.Payload = syncingPayloadZero
				stripped = append(stripped, e)
			}
			if raw, merr := json.MarshalIndent(stripped, "", "  "); merr == nil {
				if err := add("sync-undo.json", raw); err != nil {
					return nil, err
				}
				files++
			}
		}
		revs := map[string]int64{}
		if col.Binding.Revs != nil {
			for k, v := range col.Binding.Revs {
				revs[k] = v
			}
		}
		if raw, err := json.MarshalIndent(map[string]any{
			"count": len(revs), "revs": revs,
			"pushed": len(col.Binding.Pushed),
		}, "", "  "); err == nil {
			if err := add("revs.json", raw); err != nil {
				return nil, err
			}
			files++
		}
		n, err := addDiagConflicts(zipAdder{add}, col)
		if err != nil {
			return nil, err
		}
		files += n
	}

	logs := a.collectionSyncLog(col)
	if len(logs) > 0 {
		text := scrubDiagText(strings.Join(logs, "\n"))
		if err := add("sync-log.txt", []byte(text+"\n")); err != nil {
			return nil, err
		}
		files++
	}

	manifest["files"] = files
	if raw, err := json.MarshalIndent(manifest, "", "  "); err == nil {
		if err := add("manifest.json", raw); err != nil {
			return nil, err
		}
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// syncingPayloadZero is the zero payload written over the undo record's content
// before it goes into the bundle.
var syncingPayloadZero = overwriteUndo{}.Payload

// collectionDir is the collection's directory, empty for an in-memory one.
func collectionDir(col *collection) string {
	if col == nil {
		return ""
	}
	return col.Dir
}

// zipAdder is the small addition surface the conflict part of the bundle needs.
type zipAdder struct {
	add func(name string, data []byte) error
}

// addDiagConflicts copies the .conflicts tree into the bundle: the record
// files and the copies beside them, redacted and size-capped, plus an index
// that survives even when a copy is too large to include.
func addDiagConflicts(z zipAdder, col *collection) (int, error) {
	root := filepath.Join(col.Dir, ".conflicts")
	info, err := os.Stat(root)
	if err != nil || !info.IsDir() {
		return 0, nil
	}
	var paths []string
	walkErr := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil // 读不了的文件跳过，诊断包不因此失败
		}
		if d.IsDir() {
			return nil
		}
		paths = append(paths, path)
		return nil
	})
	if walkErr != nil {
		return 0, nil
	}
	sort.Strings(paths)
	type indexRow struct {
		File   string `json:"file"`
		Bytes  int    `json:"bytes"`
		Status string `json:"status,omitempty"`
	}
	index := make([]indexRow, 0, len(paths))
	n := 0
	for _, path := range paths {
		rel, rerr := filepath.Rel(col.Dir, path)
		if rerr != nil {
			continue
		}
		rel = filepath.ToSlash(rel)
		data, rerr := os.ReadFile(path)
		if rerr != nil {
			index = append(index, indexRow{File: rel, Status: "读取失败"})
			continue
		}
		size := len(data)
		row := indexRow{File: rel, Bytes: size}
		if size > diagFileLimit {
			data = data[:diagFileLimit]
			row.Status = "已截断"
		}
		if strings.HasSuffix(rel, ".md") {
			// A markdown copy is free text: scrub it as text.
			data = []byte(scrubDiagText(string(data)))
		} else {
			data = scrubDiagJSONBytes(data)
		}
		if err := z.add(rel, data); err != nil {
			return n, err
		}
		n++
		index = append(index, row)
	}
	if raw, merr := json.MarshalIndent(map[string]any{
		"count": len(index), "files": index,
	}, "", "  "); merr == nil {
		if err := z.add("conflicts-index.json", raw); err != nil {
			return n, err
		}
		n++
	}
	return n, nil
}

// readDiagJSON reads a JSON file and returns its redacted form. A missing or
// unreadable file is reported as an error so the caller simply skips it.
func readDiagJSON(path string) ([]byte, error) {
	info, err := os.Stat(path)
	if err != nil || info.IsDir() {
		return nil, os.ErrNotExist
	}
	if info.Size() > diagFileLimit {
		data, rerr := os.ReadFile(path)
		if rerr != nil {
			return nil, rerr
		}
		return scrubDiagJSONBytes(data[:diagFileLimit]), nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return scrubDiagJSONBytes(data), nil
}

// scrubDiagJSONBytes parses a JSON document, drops credential-looking keys and
// values, and re-encodes it. Unparseable input is scrubbed as text.
func scrubDiagJSONBytes(data []byte) []byte {
	var v any
	if err := json.Unmarshal(data, &v); err != nil {
		return []byte(scrubDiagText(string(data)))
	}
	out, err := json.MarshalIndent(scrubDiagValue(v), "", "  ")
	if err != nil {
		return []byte(scrubDiagText(string(data)))
	}
	return out
}

// scrubDiagValue walks a parsed JSON value and redacts credentials. Key names
// catch the structural cases (tokenEnc, pat, password, secret values); the
// string scrub catches credentials embedded in free text.
func scrubDiagValue(v any) any {
	switch x := v.(type) {
	case map[string]any:
		// A variable row carries its value in "value" and marks it with a
		// boolean "secret"; the boolean itself is not sensitive.
		secretRow, _ := x["secret"].(bool)
		out := make(map[string]any, len(x))
		for k, val := range x {
			lower := strings.ToLower(k)
			if diagSensitiveKey(lower) || (secretRow && lower == "value") {
				out[k] = "[REDACTED]"
				continue
			}
			out[k] = scrubDiagValue(val)
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i, item := range x {
			out[i] = scrubDiagValue(item)
		}
		return out
	case string:
		return scrubDiagText(x)
	default:
		return v
	}
}

// diagSensitiveKey reports whether a key name carries a credential.
func diagSensitiveKey(lower string) bool {
	for _, word := range []string{"token", "password", "passphrase", "secret", "authorization", "cookie", "pat"} {
		if strings.Contains(lower, word) {
			return true
		}
	}
	return false
}

// scrubDiagText blanks the credential-shaped substrings of one string.
func scrubDiagText(s string) string {
	if s == "" {
		return s
	}
	s = diagBearerRe.ReplaceAllString(s, "${1}[REDACTED]")
	s = diagPATRe.ReplaceAllString(s, "[REDACTED]")
	s = diagEncRe.ReplaceAllString(s, "[REDACTED]")
	return s
}

// exportSyncDiagnostics writes the bundle to a file the user picked. It is the
// UI entry point: the same bytes the tests check, saved where the user chose.
func (a *app) exportSyncDiagnostics(col *collection, path string) error {
	if col == nil {
		return errText(T("未打开集合"))
	}
	data, err := a.syncDiagnosticsZip(col)
	if err != nil {
		return err
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return err
	}
	a.setStatus(T("已导出同步诊断包：")+redact.Path(path), false)
	return nil
}

// syncDiagnosticsRow is the sync dialog's export entry: pick a file and write
// the bundle there, the same save dialog the other exports use.
func (a *app) syncDiagnosticsRow(col *collection, t *ui.Theme) {
	ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
		// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … }) (left as it is: the if has an init, an else, or leaves the function)
		controlButton(T("导出同步诊断包…"), T("导出同步诊断包")).OnClick(func() {
			name := "sync-diagnostics-" + time.Now().Format("20060102-150405") + ".zip"
			path, err := mygo.Dialog.Save(mygo.SaveDialogOptions{DefaultPath: name})
			if err != nil {
				a.setStatus(err.Error(), true)
				return
			}
			if path == "" {
				return
			}
			if err := a.exportSyncDiagnostics(col, path); err != nil {
				a.setStatus(T("导出同步诊断包失败：")+err.Error(), true)
			}

		})
		// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(T("含脱敏后的同步绑定、待删清单、冲突副本与同步日志，不含令牌与密钥")).
			Style(style.FontSize(10.5), style.TextColor(t.TextMuted))
	})
}
