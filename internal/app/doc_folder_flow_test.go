package app

// 在任何分组（含多级嵌套与集合根）新建 MD 文档/请求，必须落在该分组下。
// 这里覆盖「右键分组 → 在此新建 MD 文档 → 弹窗确定」的完整链路：
// 分组菜单把 f.Path 交给弹窗，弹窗把位置显示成 label，提交时再反查回 folder。
// 任何一环用错路径的粒度，文档都会掉进默认的 docs/。

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
)

// nestedFolder 建 root/child/grand 三级分组，返回最里层的完整路径。
func nestedFolder(t *testing.T) (*collection, string) {
	t.Helper()
	c := testDiskCollection(t)
	if _, err := createFolder(c, "", "root"); err != nil {
		t.Fatal(err)
	}
	c, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	child, err := createFolder(c, "root", "child")
	if err != nil {
		t.Fatal(err)
	}
	c, err = loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	return c, child
}

// docLabelsRoundTrip 校验弹窗里的每个分组标签都能反查回它的完整路径。
// 嵌套分组恰恰是回归点：标签曾只用末段名字，完整路径的 newDocFolder 对不上，
// 于是 indexOf 返回 -1，文档落到 docs/。
func TestDocLocationsRoundTrip(t *testing.T) {
	c, nested := nestedFolder(t)
	labels, folders := docLocations(c)
	for i, folder := range folders {
		if folder == "" || folder == "." {
			continue
		}
		want := locLabel(folder)
		if labels[i] != want {
			t.Errorf("分组 %q 的标签 = %q，locLabel = %q；弹窗反查会失败", folder, labels[i], want)
		}
		idx := indexOf(labels, want)
		if idx < 0 {
			t.Errorf("标签 %q 反查不到（应对应分组 %q）", want, folder)
			continue
		}
		if got := folders[idx]; got != folder {
			t.Errorf("标签 %q 反查 = %q，期望 %q", want, got, folder)
		}
	}
	if indexOf(labels, locLabel(nested)) < 0 {
		t.Errorf("嵌套分组 %q 的标签不在弹窗选项里：%v", nested, labels)
	}
}

// 从嵌套分组的右键菜单新建 MD 文档，文件必须落在该分组目录，
// 不能退回集合根下的 docs/。
func TestNewDocFromNestedFolderMenu(t *testing.T) {
	c, nested := nestedFolder(t)
	a := newApp([]*collection{c})
	a.expandAll()
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()

	// 树行的 Label 用末段名字，菜单也挂在末段名上；但传给弹窗的 folder
	// 必须是完整路径 root/child。
	rowName := "分组行 child"
	row, ok := tt.Find(rowName)
	if !ok {
		t.Fatalf("找不到分组行 %q，当前文本：%q", rowName, tt.Texts())
	}
	tt.MoveTo(ui.Point{X: row.X + row.W/2, Y: row.Y + row.H/2})
	tt.Frame()
	if err := tt.Click("分组菜单 child"); err != nil {
		t.Fatalf("打开分组菜单：%v", err)
	}
	if err := chooseMenuItem(tt, "在此新建 MD 文档"); err != nil {
		t.Fatalf("点在此新建 MD 文档：%v", err)
	}
	tt.Frame()
	if !a.newDocOpen.Get() {
		t.Fatal("新建文档弹窗没打开")
	}
	if a.newDocFolder != nested {
		t.Fatalf("弹窗收到的分组 = %q，期望 %q", a.newDocFolder, nested)
	}

	clickInput(t, tt, "文档名称")
	tt.Type("分组内文档")
	tt.Frame()
	if err := tt.Click("确认新建文档"); err != nil {
		t.Fatalf("点确认：%v", err)
	}
	tt.Frame()

	want := filepath.Join(c.Dir, filepath.FromSlash(nested), "分组内文档.md")
	if _, err := os.Stat(want); err != nil {
		t.Errorf("文档没落到分组目录 %s：%v（实际弹窗位置 %q）", want, err, a.newDocLoc)
	}
	if _, err := os.Stat(filepath.Join(c.Dir, "docs", "分组内文档.md")); err == nil {
		t.Error("文档错误地落到了集合根的 docs/ 下")
	}
}

// 集合根是合法的落点（CreateDoc 的 "."），文档要写在集合目录本身。
func TestNewDocAtCollectionRoot(t *testing.T) {
	c := testDiskCollection(t)
	a := newApp([]*collection{c})

	a.openNewDoc(".") // 集合根
	a.newDocName = "根文档"
	a.newDocAt(a.newDocFolder, a.newDocName)

	if _, err := os.Stat(filepath.Join(c.Dir, "根文档.md")); err != nil {
		t.Errorf("文档没落到集合根：%v", err)
	}
	if _, err := os.Stat(filepath.Join(c.Dir, "docs", "根文档.md")); err == nil {
		t.Error("集合根的文档错误地落到了 docs/ 下")
	}
}

// 请求在任何分组（含嵌套）与集合根都能落盘；入口直接传完整路径，
// 不经过 label 往返，所以这里直接验证落点。
func TestNewRequestAtEveryLevel(t *testing.T) {
	c, nested := nestedFolder(t)
	for _, tc := range []struct {
		name, folder, wantDir string
	}{
		{"集合根", "", ""},
		{"一级分组", "root", "root"},
		{"嵌套分组", nested, nested},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := newApp([]*collection{c})
			a.newRequestInFolder(tc.folder)
			tb := a.activeTab()
			if tb == nil || tb.Req == nil || tb.Req.ID == "" {
				t.Fatalf("没建出落盘请求：%+v", tb)
			}
			// newRequestInFolder 用固定名字，落点由 ID 的目录部分决定。
			want := filepath.Join(c.Dir, filepath.FromSlash(tb.Req.ID))
			if _, err := os.Stat(want); err != nil {
				t.Errorf("请求没落到 %q：%v（目录期望 %q）", want, err, tc.wantDir)
			}
			if dir := filepath.ToSlash(filepath.Dir(tb.Req.ID)); dir != "." && dir != tc.wantDir {
				t.Errorf("请求目录 = %q，期望 %q", dir, tc.wantDir)
			}
		})
	}
}

// 分组路径里带 ".." 必须被拒绝，不能跳出集合目录。
// 注意：尚未进内存树的合法分组路径（MCP 场景）仍要允许。
func TestCreateDocRejectsTraversal(t *testing.T) {
	c := testDiskCollection(t)
	for _, folder := range []string{"../escape", "a/../../escape"} {
		if _, err := createDoc(c, folder, "文档"); err == nil {
			t.Errorf("folder %q 应被拒绝，但成功了", folder)
		}
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(c.Dir), "escape")); err == nil {
		t.Error("路径穿越逃出了集合目录")
	}
}

// 弹窗被上一次打开的位置污染时，提交必须回到本次入口的分组，
// 不能沿用残留的 label（防御式反查的回归点）。
func TestNewDocIgnoresStaleLocation(t *testing.T) {
	c, nested := nestedFolder(t)
	a := newApp([]*collection{c})
	a.openNewDoc("docs")       // 上一次从工具栏打开，默认 docs/
	a.newDocLoc = locLabel("") // 残留的 label

	a.openNewDoc(nested) // 本次从分组菜单打开：必须重置 label
	if a.newDocLoc != "" {
		t.Errorf("openNewDoc 没重置位置，仍是 %q", a.newDocLoc)
	}
	if a.newDocFolder != nested {
		t.Errorf("分组 = %q，期望 %q", a.newDocFolder, nested)
	}
}
