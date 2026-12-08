package app

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// The task list is the single source of progress. This gate keeps the
// per-module tables, the module detail files and the total row consistent, so
// a finished task that forgets the totals fails the build instead of drifting.
const docDir = "../../doc/api-doc-mygo任务清单/api-doc-mygo功能完善计划"

var (
	moduleRowRE = regexp.MustCompile(`^\|\s*([A-Z]+)\s*\|.*\|\s*(\d+)\s*\|\s*(\d+)\s*\|\s*(\d+)\s*\|\s*(\d+)\s*\|\s*(\d+)\s*\|\s*[\d.]+%\s*\|\s*$`)
	totalRowRE  = regexp.MustCompile(`^\|\s*\*\*合计\*\*\s*\|.*\|\s*\*\*(\d+)\*\*\s*\|\s*\*\*(\d+)\*\*\s*\|\s*\*\*(\d+)\*\*\s*\|\s*\*\*(\d+)\*\*\s*\|\s*\*\*(\d+)\*\*\s*\|`)
	moduleHead  = regexp.MustCompile(`^>\s*共\s*(\d+)\s*项：已完成\s*(\d+)\s*｜\s*部分完成\s*(\d+)\s*｜\s*未开始\s*(\d+)`)
	taskRowRE   = regexp.MustCompile(`^\|\s*([A-Z]\d+)\s*\|`)
)

type docCounts struct {
	total, done, partial, todo, blocked int
}

// parseTaskListCounts reads the module table and the total row of the task
// list. Both the consistency gate and the prose gate start from these numbers.
func parseTaskListCounts(t *testing.T) (map[string]docCounts, docCounts) {
	t.Helper()
	list, err := os.ReadFile(filepath.Join(docDir, "01-任务清单.md"))
	if err != nil {
		t.Fatalf("read task list: %v", err)
	}
	perModule := map[string]docCounts{}
	var total docCounts
	var sawTotal bool
	for _, line := range strings.Split(string(list), "\n") {
		if m := totalRowRE.FindStringSubmatch(line); m != nil {
			total = docCounts{atoi(m[1]), atoi(m[2]), atoi(m[3]), atoi(m[4]), atoi(m[5])}
			sawTotal = true
			continue
		}
		if m := moduleRowRE.FindStringSubmatch(line); m != nil {
			perModule[m[1]] = docCounts{atoi(m[2]), atoi(m[3]), atoi(m[4]), atoi(m[5]), atoi(m[6])}
		}
	}
	if len(perModule) == 0 {
		t.Fatal("no module rows parsed from 01-任务清单.md")
	}
	if !sawTotal {
		t.Fatal("no 合计 row parsed from 01-任务清单.md")
	}
	return perModule, total
}

func TestDocsConsistency(t *testing.T) {
	perModule, total := parseTaskListCounts(t)

	var sum docCounts
	for name, want := range perModule {
		sum.total += want.total
		sum.done += want.done
		sum.partial += want.partial
		sum.todo += want.todo
		sum.blocked += want.blocked
		got := countModuleTasks(t, name)
		if got.total != want.total {
			t.Errorf("module %s: %d task rows, table says %d", name, got.total, want.total)
		}
		if got.done != want.done {
			t.Errorf("module %s: %d 已完成 rows, table says %d", name, got.done, want.done)
		}
		if got.partial != want.partial {
			t.Errorf("module %s: %d 部分完成 rows, table says %d", name, got.partial, want.partial)
		}
		if got.todo != want.todo {
			t.Errorf("module %s: %d 未开始 rows, table says %d", name, got.todo, want.todo)
		}
		if got.blocked != want.blocked {
			t.Errorf("module %s: %d 阻塞 rows, table says %d", name, got.blocked, want.blocked)
		}
	}
	if sum != total {
		t.Errorf("合计 row = %+v, module rows sum to %+v", total, sum)
	}
}

// TestSuggestionSectionMatchesCounts keeps the prose honest. The tables can be
// perfect while "当前建议" still says a finished task is pending — and that
// paragraph is what a reader uses to decide whether to start work. The gate
// only checks the claims the tables can contradict, not every sentence.
func TestSuggestionSectionMatchesCounts(t *testing.T) {
	perModule, total := parseTaskListCounts(t)
	for _, name := range []string{"README.md", "01-任务清单.md"} {
		section := suggestionSection(t, filepath.Join(docDir, name))

		// "待做" and "部分完成" claim work is left; the tables must agree.
		if strings.Contains(section, "待做") || strings.Contains(section, "部分完成") {
			if total.partial+total.todo == 0 {
				t.Errorf("%s 当前建议 says work is pending (待做/部分完成), but the tables have 0 部分完成 and 0 未开始",
					name)
			}
		}
		// "未做" and "阻塞" can also mean a blocked item, so blocked counts here.
		if strings.Contains(section, "未做") || strings.Contains(section, "阻塞") {
			if total.partial+total.todo+total.blocked == 0 {
				t.Errorf("%s 当前建议 mentions 未做/阻塞, but the tables have nothing pending or blocked", name)
			}
		}
		// "A–R 全部完成" is a claim about those modules only; W is excluded on
		// purpose, which is why the sentence spells out the range.
		if strings.Contains(section, "A–R 全部完成") || strings.Contains(section, "A-R 全部完成") {
			var left docCounts
			for _, mod := range []string{"A", "B", "C", "D", "E", "F", "G", "H", "I", "J", "K", "L", "M", "N", "O", "P", "Q", "R"} {
				c, ok := perModule[mod]
				if !ok {
					t.Errorf("%s: module %s is missing from the table", name, mod)
					continue
				}
				left.partial += c.partial
				left.todo += c.todo
				left.blocked += c.blocked
			}
			if left.partial+left.todo+left.blocked > 0 {
				t.Errorf("%s 当前建议 says A–R 全部完成, but those modules still have %d 部分完成 / %d 未开始 / %d 阻塞",
					name, left.partial, left.todo, left.blocked)
			}
		}
	}
}

// suggestionSection returns the body under the "当前建议" heading.
func suggestionSection(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	var b strings.Builder
	in := false
	for _, line := range strings.Split(string(data), "\n") {
		if strings.HasPrefix(line, "## 当前建议") {
			in = true
			continue
		}
		if in && strings.HasPrefix(line, "## ") {
			break
		}
		if in {
			b.WriteString(line)
			b.WriteByte('\n')
		}
	}
	if b.Len() == 0 {
		t.Fatalf("%s: no 当前建议 section", path)
	}
	return b.String()
}

// countModuleTasks counts the task table rows of one module file and their
// statuses, and cross-checks the "共 N 项" header at the top of the file.
func countModuleTasks(t *testing.T, name string) docCounts {
	t.Helper()
	path, err := findModuleDoc(name)
	if err != nil {
		t.Errorf("module %s: %v", name, err)
		return docCounts{}
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	var got docCounts
	headerChecked := false
	for _, line := range strings.Split(string(data), "\n") {
		if m := moduleHead.FindStringSubmatch(line); m != nil {
			head := docCounts{total: atoi(m[1]), done: atoi(m[2]), partial: atoi(m[3]), todo: atoi(m[4])}
			if head.total != 0 {
				if headerChecked {
					t.Errorf("%s: duplicate 共 N 项 header", name)
				}
				headerChecked = true
				// Statuses the header does not break out (进行中/阻塞) are
				// allowed, so only the total is compared here.
				if head.total < head.done+head.partial+head.todo {
					t.Errorf("%s: header total %d < done+partial+todo %d", name, head.total, head.done+head.partial+head.todo)
				}
				// 阻塞 is a real state, not an omission: it must be counted in
				// the header too, or a blocked task would look like a missing one.
				if got.blocked > 0 && !strings.Contains(line, "阻塞") {
					t.Errorf("%s: %d blocked tasks but the header does not mention 阻塞", name, got.blocked)
				}
			}
			continue
		}
		if m := taskRowRE.FindStringSubmatch(line); m == nil {
			continue
		}
		got.total++
		cols := strings.Split(line, "|")
		if len(cols) < 4 {
			continue
		}
		switch strings.TrimSpace(cols[3]) {
		case "已完成":
			got.done++
		case "部分完成":
			got.partial++
		case "未开始":
			got.todo++
		case "阻塞":
			got.blocked++
		}
	}
	if !headerChecked && got.total > 0 {
		t.Errorf("%s: missing 共 N 项 header", name)
	}
	return got
}

// findModuleDoc resolves "P" to modules/P-*.md: the suffix is Chinese prose
// that is free to change, the prefix is the contract.
func findModuleDoc(name string) (string, error) {
	matches, err := filepath.Glob(filepath.Join(docDir, "modules", name+"-*.md"))
	if err != nil {
		return "", err
	}
	if len(matches) != 1 {
		return "", &os.PathError{Op: "glob", Path: docDir + "/modules/" + name + "-*.md", Err: os.ErrNotExist}
	}
	return matches[0], nil
}

func atoi(s string) int {
	n, _ := strconv.Atoi(strings.TrimSpace(s))
	return n
}
