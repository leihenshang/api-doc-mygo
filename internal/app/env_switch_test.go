package app

// 顶栏环境切换：下拉选中的环境要真正切过去——顶栏胶囊标题、URL 栏变量颜色
// 与悬停提示都跟着更新，而不是停留在旧环境。用户实测路径：
// dev10.0.0.29 → dev，顶栏标题仍写 dev10.0.0.29，URL 变量没变色、悬停也没值。

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

// envSwapCollection builds a collection with two environments that share a
// variable name but give it different values — the shape of the user's report
// ("nacBaseUrl" in dev vs dev10.0.0.29) — plus a request whose URL uses the
// variable.
func envSwapCollection(t *testing.T) (*app, *ui.Tester, *collection, *Request) {
	t.Helper()
	c := demoCollection()
	c.Name = "西南油气田文档"
	c.Envs["dev"] = &environment{Name: "dev", Vars: []KV{
		{Name: "baseUrl", Value: "https://10.0.0.70", Enabled: true},
		{Name: "nacBaseUrl", Value: "https://10.0.0.70", Enabled: true},
	}}
	c.Envs["dev10.0.0.29"] = &environment{Name: "dev10.0.0.29", Vars: []KV{
		{Name: "nacBaseUrl", Value: "https://10.0.0.29", Enabled: true},
	}}
	c.EnvOrder = []string{"dev", "dev10.0.0.29"}
	// A URL that resolves only in dev: before the switch it shows the
	// missing-variable color, after it the accent color and a value on hover.
	r := c.Requests[0]
	r.URL = "{{baseUrl}}/echo"
	a := newApp([]*collection{c})
	a.envNames[envKey(c)] = "dev10.0.0.29"
	a.openRequest(r)
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()
	return a, tt, c, r
}

// switchEnvFromChip opens the top bar's environment menu and picks name, as
// the user does.
func switchEnvFromChip(t *testing.T, tt *ui.Tester, name string) {
	t.Helper()
	if err := tt.Click("环境设置"); err != nil {
		t.Fatalf("open environment menu: %v", err)
	}
	if err := chooseMenuItem(tt, name); err != nil {
		t.Fatalf("pick environment %q: %v", name, err)
	}
	tt.Frame()
}

// 1. The model changes, and the top bar chip's text follows it.
func TestTopbarEnvSwitchUpdatesChipText(t *testing.T) {
	a, tt, c, _ := envSwapCollection(t)

	if got := a.currentEnv().Name; got != "dev10.0.0.29" {
		t.Fatalf("initial env = %q, want dev10.0.0.29", got)
	}
	if !tt.HasText("dev10.0.0.29") {
		t.Fatalf("top bar should show the initial env: %q", tt.Texts())
	}

	switchEnvFromChip(t, tt, "dev")

	if a.envNames[envKey(c)] != "dev" {
		t.Fatalf("selection = %q, want dev", a.envNames[envKey(c)])
	}
	if got := a.currentEnv().Name; got != "dev" {
		t.Fatalf("currentEnv = %q, want dev", got)
	}
	if !tt.HasText("dev") {
		t.Errorf("top bar chip did not follow the pick: %q", tt.Texts())
	}
}

// 2. The URL field's variable color follows the new environment: a variable
// only dev defines goes from the invalid color to the accent one.
func TestTopbarEnvSwitchRecolorsURLVariable(t *testing.T) {
	a, tt, _, _ := envSwapCollection(t)
	tb := a.activeTab()

	// The editor's background ranges are what the view paints: the App's
	// theme decides the colors, so they are read from the state, not
	// recomputed here (urlVarBackgrounds needs a live window context).
	before := tb.URLHL.state.TextBackgrounds
	if len(before) == 0 {
		t.Fatal("URL has no variable background before the switch")
	}
	if before[0].Color != ui.LightTheme().Danger.Alpha(0.18) {
		t.Errorf("before switch the unresolved variable should be danger-colored: %+v", before[0])
	}

	switchEnvFromChip(t, tt, "dev")
	tt.Frame()

	after := tb.URLHL.state.TextBackgrounds
	if len(after) == 0 {
		t.Fatal("URL has no variable background after the switch")
	}
	if after[0].Color != appAccent.Alpha(0.18) {
		t.Errorf("after switch the resolved variable should be accent-colored: %+v", after[0])
	}
}

// 3. Hovering the variable reports the new environment's value.
func TestTopbarEnvSwitchHoverShowsNewValue(t *testing.T) {
	a, tt, _, _ := envSwapCollection(t)
	tb := a.activeTab()
	ai, ok := tt.AccessNamed("请求地址")
	if !ok {
		t.Fatal("URL field not found")
	}
	pt := ui.Point{X: ai.Bounds.X + 12, Y: ai.Bounds.Y + ai.Bounds.H/2}

	tt.MoveTo(pt)
	tt.Advance(700 * time.Millisecond)
	if tb.URLHL.hoverText != T("未匹配到变量") {
		t.Fatalf("before switch hover = %q, want the missing-variable text", tb.URLHL.hoverText)
	}

	switchEnvFromChip(t, tt, "dev")
	// Leave and come back: a real pointer moves off the token when the menu
	// opens and rests on it again afterwards.
	tt.MoveTo(ui.Point{X: 20, Y: 300})
	tt.Advance(400 * time.Millisecond)
	tt.MoveTo(pt)
	tt.Advance(700 * time.Millisecond)

	want := Tf("来自 %s：%s", T("环境 dev"), "https://10.0.0.70")
	if tb.URLHL.hoverText != want {
		t.Errorf("after switch hover = %q, want %q", tb.URLHL.hoverText, want)
	}
}

// 4. The tokenizer kind of a variable that only dev defines goes from invalid
// to variable on the next frame, without rebuilding the workspace.
func TestTopbarEnvSwitchUpdatesTokenKind(t *testing.T) {
	a, tt, _, _ := envSwapCollection(t)
	tb := a.activeTab()

	kind := func() editor.TokenKind {
		tokens, _ := a.urlVarLanguageFor(tb).Tokenizer.Tokenize(tb.Req.URL, 0, nil)
		if len(tokens) == 0 {
			t.Fatal("no tokens for the URL")
		}
		return tokens[0].Kind
	}
	if g := kind(); g != editor.TokenInvalid {
		t.Errorf("before switch token kind = %v, want invalid", g)
	}

	switchEnvFromChip(t, tt, "dev")
	tt.Frame()

	if g := kind(); g != editor.TokenVariable {
		t.Errorf("after switch token kind = %v, want variable", g)
	}
	// The live editor's language must have been rebuilt for the new scopes.
	if tb.URLHL.langSig == "" || tb.URLHL.langSig != a.varSignature(tb) {
		t.Errorf("editor language was not rebuilt: langSig=%q varSig=%q", tb.URLHL.langSig, a.varSignature(tb))
	}
}

// 5. The environment manager's row click goes through the same refresh: the
// chip and the URL follow a pick made in the dialog as well.
func TestEnvManagerPickUpdatesTopbarAndURL(t *testing.T) {
	a, tt, c, _ := envSwapCollection(t)

	// Open the manager from the chip menu, pick dev in the left list, close.
	if err := tt.Click("环境设置"); err != nil {
		t.Fatal(err)
	}
	if err := chooseMenuItem(tt, "管理环境…"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("环境：dev"); err != nil {
		t.Fatalf("pick dev row: %v", err)
	}
	tt.Frame()
	if got := a.envNames[envKey(c)]; got != "dev" {
		t.Fatalf("dialog pick selection = %q, want dev", got)
	}
	if !tt.HasText("dev") {
		t.Error("top bar should follow the dialog pick")
	}
	a.envOpen.Set(false)
	tt.Frame()
	tb := a.activeTab()
	if bgs := tb.URLHL.state.TextBackgrounds; len(bgs) == 0 || bgs[0].Color != appAccent.Alpha(0.18) {
		t.Errorf("URL backgrounds did not follow the dialog pick: %+v", bgs)
	}
}

// The environment chip marks its selection with the same accent dot as the
// collection chip, without a check-box gutter.
func TestEnvChipSelectionUsesDotNotCheckGutter(t *testing.T) {
	_, tt, _, _ := envSwapCollection(t)
	if err := tt.Click("环境设置"); err != nil {
		t.Fatal(err)
	}
	if _, ok := accessRole(tt, "dev10.0.0.29", ui.RoleMenuItemCheckBox); ok {
		t.Error("selected environment should not reserve a check-box gutter")
	}
	if _, ok := accessRole(tt, "dev10.0.0.29", ui.RoleMenuItem); !ok {
		t.Error("selected environment item missing")
	}
}
