package app

import (
	"fmt"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// envFieldValue reads the text of one text field of the environment dialog by
// its accessible name.
func envFieldValue(tt *ui.Tester, name string) (string, bool) {
	for _, ai := range tt.AccessAll() {
		if ai.Role == ui.RoleTextField && ai.Name == name {
			return ai.Value, true
		}
	}
	return "", false
}

// The variable table's rows are keyed by the variable, not by where it sits:
// adding, editing, moving and deleting one keeps the UI rows in step with
// env.Vars, and edits made after the slice grew (a new array, so a pointer
// taken earlier no longer points into it) still land on the variable.
func TestEnvVarTableForKeepsRowsInStepWithData(t *testing.T) {
	a := testApp()
	if a.currentCollection() == nil {
		t.Fatal("testApp should have a collection")
	}
	a.envOpen.Set(true)
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	env := a.currentEnv()
	if env == nil {
		t.Fatal("no selected environment")
	}
	base := len(env.Vars)

	// Two blank rows from 添加变量, each its own variable with a stable id.
	for i := 0; i < 2; i++ {
		if err := tt.Click("添加变量"); err != nil {
			t.Fatalf("add variable %d: %v", i+1, err)
		}
	}
	if len(env.Vars) != base+2 {
		t.Fatalf("after adding two, len=%d want %d", len(env.Vars), base+2)
	}
	for i := base; i < base+2; i++ {
		if env.Vars[i].UID == "" {
			t.Errorf("variable %d has no uid", i)
		}
		if !env.Vars[i].Enabled {
			t.Errorf("variable %d should start enabled", i)
		}
	}

	// Edit the first new row through the dialog.
	nameLabel := fmt.Sprintf(T("环境变量名 %d"), base+1)
	valueLabel := fmt.Sprintf(T("环境变量值 %d"), base+1)
	if err := tt.Click(nameLabel); err != nil {
		t.Fatalf("click %s: %v", nameLabel, err)
	}
	tt.Type("baseUrl")
	if err := tt.Click(valueLabel); err != nil {
		t.Fatalf("click %s: %v", valueLabel, err)
	}
	tt.Type("https://example.test")
	tt.Frame()
	if env.Vars[base].Name != "baseUrl" || env.Vars[base].Value != "https://example.test" {
		t.Fatalf("edit did not reach the variable: %+v", env.Vars[base])
	}
	if got, ok := env.Value("baseUrl"); !ok || got != "https://example.test" {
		t.Errorf("env lookup = %q %v", got, ok)
	}
	if got, ok := envFieldValue(tt, nameLabel); !ok || got != "baseUrl" {
		t.Errorf("row field shows %q %v, want the typed name", got, ok)
	}

	// Add once more so the slice certainly lives somewhere new, then edit an
	// older row: its field must write into env.Vars, not the old array.
	if err := tt.Click("添加变量"); err != nil {
		t.Fatalf("add third: %v", err)
	}
	tt.Frame()
	if len(env.Vars) != base+3 {
		t.Fatalf("after third add len=%d want %d", len(env.Vars), base+3)
	}
	firstNameLabel := fmt.Sprintf(T("环境变量名 %d"), 1)
	before := env.Vars[0].Name
	if err := tt.Click(firstNameLabel); err != nil {
		t.Fatalf("click %s: %v", firstNameLabel, err)
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("host2")
	tt.Frame()
	if before == "host2" {
		t.Fatal("fixture should not already name the first var host2")
	}
	if env.Vars[0].Name != "host2" {
		t.Errorf("edit after append went to the wrong array: vars[0]=%q", env.Vars[0].Name)
	}

	// Move the first variable down one place: the rows follow the data.
	moved := env.Vars[0].Name
	if !rowMoveDown(env.Vars, 0) {
		t.Fatal("rowMoveDown should move the first row")
	}
	a.envTouch()
	tt.Frame()
	if env.Vars[0].Name == moved || env.Vars[1].Name != moved {
		t.Fatalf("move did not reorder the data: %q, %q", env.Vars[0].Name, env.Vars[1].Name)
	}
	if got, ok := envFieldValue(tt, fmt.Sprintf(T("环境变量名 %d"), 2)); !ok || got != moved {
		t.Errorf("row 2 shows %q %v after the move, want %q", got, ok, moved)
	}
	if got, ok := envFieldValue(tt, fmt.Sprintf(T("环境变量名 %d"), 1)); !ok || got != env.Vars[0].Name {
		t.Errorf("row 1 shows %q %v after the move, want %q", got, ok, env.Vars[0].Name)
	}

	// Delete the moved variable; the rows below shift up and keep their text.
	envDeleteVar(env, 1)
	a.envTouch()
	tt.Frame()
	if len(env.Vars) != base+2 {
		t.Fatalf("after delete len=%d want %d", len(env.Vars), base+2)
	}
	if got, ok := envFieldValue(tt, fmt.Sprintf(T("环境变量名 %d"), 1)); !ok || got != env.Vars[0].Name {
		t.Errorf("row 1 shows %q %v after the delete, want %q", got, ok, env.Vars[0].Name)
	}
	// The new last row must still be editable after the delete.
	lastNameLabel := fmt.Sprintf(T("环境变量名 %d"), len(env.Vars))
	if err := tt.Click(lastNameLabel); err != nil {
		t.Fatalf("click %s after delete: %v", lastNameLabel, err)
	}
	tt.Type("tail")
	tt.Frame()
	if got := env.Vars[len(env.Vars)-1].Name; got == "" {
		t.Errorf("typing into the last row did not reach the variable: %+v", env.Vars[len(env.Vars)-1])
	}
}

// The overview's recent list is a ui.For keyed by what names the entry: every
// entry draws its row (hairline between, none above the first) and clicking a
// row runs that entry's open.
func TestOverviewRecentListForRendersAndClicks(t *testing.T) {
	var clicked []string
	now := time.Now()
	items := []overviewRecent{
		{kind: "GET", name: "用户列表", where: "示例集合", at: now, open: func() { clicked = append(clicked, "用户列表") }},
		{kind: "MD", name: "接口说明", where: "示例集合", at: now.Add(-time.Hour), open: func() { clicked = append(clicked, "接口说明") }},
		{kind: "POST", name: "创建用户", where: "示例集合", at: now.Add(-2 * time.Hour), open: func() { clicked = append(clicked, "创建用户") }},
	}
	tt := ui.NewTester(func() { overviewRecentList(items) }, 720, 420)
	tt.Frame()

	for _, it := range items {
		if !tt.HasText(it.name) {
			t.Fatalf("recent row %q not drawn: %q", it.name, tt.Texts())
		}
	}
	// Rows keep the order they are given: the newest first.
	var seen []string
	for _, ai := range tt.AccessAll() {
		for _, it := range items {
			if ai.Name == it.name && ai.Role == ui.RoleButton {
				seen = append(seen, it.name)
			}
		}
	}
	if len(seen) != len(items) {
		t.Fatalf("recent rows as buttons = %v, want %d of them", seen, len(items))
	}
	for i, it := range items {
		if seen[i] != it.name {
			t.Errorf("row %d = %q, want %q", i, seen[i], it.name)
		}
	}
	for _, it := range items {
		if err := tt.Click(it.name); err != nil {
			t.Fatalf("click recent row %q: %v", it.name, err)
		}
		tt.Frame()
	}
	want := []string{"用户列表", "接口说明", "创建用户"}
	if len(clicked) != len(want) {
		t.Fatalf("clicked = %v, want %v", clicked, want)
	}
	for i := range want {
		if clicked[i] != want[i] {
			t.Errorf("click %d opened %q, want %q", i, clicked[i], want[i])
		}
	}
}
