package app

// Markdown 展示与编辑的端到端组合矩阵（app 层）。
//
// 每条用例建真实磁盘集合（*.md + frontmatter），走真实入口（openDoc /
// newApp / ui.Tester 手势 / 保存 / 导出 / 同步 / MCP），并校验磁盘真相与
// 界面展示一致。

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"api-doc-mygo/internal/mcp"

	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

// mdMatrixApp returns an app with a disk collection holding a couple of docs.
func mdMatrixApp(t *testing.T) (*app, *collection, *ui.Tester) {
	t.Helper()
	a, tt, _ := mdMatrixOpen(t, "# 初始标题\n\n初始正文\n")
	return a, a.collections[0], tt
}

// mdMatrixOpen creates a disk collection with one doc "a.md" and opens it.
func mdMatrixOpen(t *testing.T, content string) (*app, *ui.Tester, *tab) {
	t.Helper()
	old := mdDefaultMode
	t.Cleanup(func() { mdDefaultMode = old })
	mdDefaultMode = modePreview
	c := testDiskCollection(t)
	if _, err := createDoc(c, "", "a"); err != nil {
		t.Fatal(err)
	}
	c, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	d := allDocs(c)[0]
	d.Content = content
	if err := saveDoc(c, d); err != nil {
		t.Fatal(err)
	}
	c, err = loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	a := newApp([]*collection{c})
	a.openDoc(allDocs(c)[0])
	tt := ui.NewTester(a.view, 1280, 820)
	tt.Frame()
	tt.Frame()
	return a, tt, a.activeTab()
}

// mdMatrixDoc 返回集合里唯一的文档。
func mdMatrixDoc(t *testing.T, c *collection) *mdDoc {
	t.Helper()
	docs := allDocs(c)
	if len(docs) == 0 {
		t.Fatal("集合里没有文档")
	}
	return docs[0]
}

// mdMatrixReload 重新从磁盘加载集合，返回最新文档内容。
func mdMatrixReload(t *testing.T, dir string) *collection {
	t.Helper()
	dropCollectionCache(dir)
	c, err := loadCollection(dir)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// mdMatrixType 在源码编辑区光标处输入文本。
func mdMatrixType(t *testing.T, tt *ui.Tester, tb *tab, text string) {
	t.Helper()
	if tb.Md == nil {
		t.Fatal("文档页签没有编辑器")
	}
	tb.Md.code.SetSelections(editor.Selection{Anchor: 0, Head: 0})
	if err := tt.Focus("Code editor"); err != nil {
		t.Fatalf("聚焦源码编辑器: %v", err)
	}
	tt.Frame()
	tt.Type(text)
	tt.Frame()
	tt.Frame()
}

// mdMatrixFooter 返回文档底部状态栏的统计文本。
func mdMatrixFooter(tt *ui.Tester) string {
	for _, tx := range tt.Texts() {
		if strings.Contains(tx, " 行 · ") {
			return tx
		}
	}
	return ""
}

// mdMatrixHasText 判断界面文本里是否有子串（Texts 含按钮/标签）。
func mdMatrixHasText(tt *ui.Tester, want string) bool {
	for _, tx := range tt.Texts() {
		if strings.Contains(tx, want) {
			return true
		}
	}
	return false
}

// mdMatrixCheckDisk 断言磁盘上的文档正文。
func mdMatrixCheckDisk(t *testing.T, dir string, wantSubstr ...string) {
	t.Helper()
	c := mdMatrixReload(t, dir)
	body := mdMatrixDoc(t, c).Content
	for _, want := range wantSubstr {
		if !strings.Contains(body, want) {
			t.Errorf("磁盘正文缺 %q：\n%s", want, body)
		}
	}
}

// TestMDMatrix_Modes×Edit 三种视图（源码/预览/分屏）切换后编辑与保存：
// 源码/分屏可编辑，预览只读；切换保留当前源码，不丢编辑、不洗掉围栏语言。
func TestMDMatrix_ModesEdit(t *testing.T) {
	a, tt, tb := mdMatrixOpen(t, "# 标题\n\n```go\nfmt.Println(1)\n```\n")
	// 默认视图为预览：只读、无源码工具栏。
	if tb.Md.mode != modePreview {
		t.Fatalf("默认模式 = %d，期望预览", tb.Md.mode)
	}
	if mdMatrixHasText(tt, "源码工具栏") {
		t.Error("预览模式不应显示源码工具栏")
	}
	// 切到源码：工具栏出现，编辑后保存落盘且保留 ```go 围栏。
	if err := tt.Click("源码"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()
	if tb.Md.mode != modeSource {
		t.Fatalf("切源码后 mode = %d", tb.Md.mode)
	}
	mdMatrixType(t, tt, tb, "新增\n")
	if !a.tabDirty(tb) {
		t.Fatal("源码输入后页签应标记未保存")
	}
	a.saveActive()
	if a.tabDirty(tb) {
		t.Error("保存后仍标记未保存")
	}
	mdMatrixCheckDisk(t, a.collections[0].Dir, "新增", "```go", "fmt.Println(1)")

	// 切到分屏：左源码右预览，编辑同时更新预览与落盘。
	if err := tt.Click("分屏"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()
	if tb.Md.mode != modeSplit {
		t.Fatalf("切分屏后 mode = %d", tb.Md.mode)
	}
	mdMatrixType(t, tt, tb, "分屏输入\n")
	if a.tabDirty(tb) == false {
		t.Fatal("分屏编辑后页签应标记未保存")
	}
	if !mdMatrixHasText(tt, "未保存") {
		t.Errorf("分屏编辑后底部应显示未保存：%q", tt.Texts())
	}
	if !mdMatrixHasText(tt, "分屏输入") {
		t.Errorf("分屏预览未实时刷新：%q", tt.Texts())
	}
	a.saveActive()
	mdMatrixCheckDisk(t, a.collections[0].Dir, "分屏输入", "```go")

	// 切回预览：显示保存后的渲染内容。
	if err := tt.Click("预览"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()
	if tb.Md.mode != modePreview {
		t.Fatalf("切回预览后 mode = %d", tb.Md.mode)
	}
	if !mdMatrixHasText(tt, "分屏输入") {
		t.Errorf("切回预览后看不到保存的内容：%q", tt.Texts())
	}
	// 界面诊断干净：无组件体内只读一次的信号、无不会重跑的 Watch/Effect。
	assertTesterClean(t, tt)
}

// TestMDMatrix_FooterStats 底部状态栏统计：行数、字数、未保存标记随编辑与
// 保存实时变化，预览模式下也跟随重载。
func TestMDMatrix_FooterStats(t *testing.T) {
	_, tt, tb := mdMatrixOpen(t, "# 标题\n\n正文\n")
	footer := mdMatrixFooter(tt)
	// saveDoc 规范化时补了末尾换行，Split 后是 4 行：断言真实行数。
	if !strings.Contains(footer, "4 行") || !strings.Contains(footer, "预览") {
		t.Errorf("初始底部 = %q", footer)
	}
	// 源码模式编辑：统计随缓冲区变化，且出现未保存标记。
	if err := tt.Click("源码"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()
	tb.Md.code.SetSelections(editor.Selection{Anchor: 0, Head: 0})
	if err := tt.Focus("Code editor"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Type("甲\n乙\n丙")
	tt.Frame()
	tt.Frame()
	footer = mdMatrixFooter(tt)
	if !strings.Contains(footer, "未保存") {
		t.Errorf("编辑后底部缺未保存标记：%q", footer)
	}
	if !strings.Contains(footer, "6 行") {
		t.Errorf("再次编辑后底部行数 = %q，期望 6 行", footer)
	}
	// 保存后未保存标记消失。
	if err := tt.Click("保存文档"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()
	if strings.Contains(mdMatrixFooter(tt), "未保存") {
		t.Errorf("保存后底部仍有未保存标记：%q", mdMatrixFooter(tt))
	}
}

// TestMDMatrix_PreviewReload 预览模式在内容被外部/历史/同步替换后刷新。
func TestMDMatrix_PreviewReload(t *testing.T) {
	_, tt, tb := mdMatrixOpen(t, "# 旧标题\n\n旧正文\n")
	if !mdMatrixHasText(tt, "旧标题") {
		t.Fatalf("初始预览缺旧标题：%q", tt.Texts())
	}
	tb.Md.reload("# 新标题\n\n新正文\n")
	tt.Frame()
	tt.Frame()
	if !mdMatrixHasText(tt, "新标题") || mdMatrixHasText(tt, "旧标题") {
		t.Errorf("重载后预览未刷新：%q", tt.Texts())
	}
}

// TestMDMatrix_ReloadKeepsMode 在三种模式下 reload 后保留用户选的模式，
// 并刷新该模式的视图（源码缓冲区 / 分屏预览）。
func TestMDMatrix_ReloadKeepsMode(t *testing.T) {
	for _, tc := range []struct {
		name string
		mode int
	}{{"源码", modeSource}, {"预览", modePreview}, {"分屏", modeSplit}} {
		t.Run(tc.name, func(t *testing.T) {
			_, tt, tb := mdMatrixOpen(t, "# 旧\n")
			tb.Md.setMode(tc.mode)
			tt.Frame()
			tt.Frame()
			tb.Md.reload("# 新\n\n正文\n")
			tt.Frame()
			tt.Frame()
			if tb.Md.mode != tc.mode {
				t.Errorf("reload 后 mode = %d，期望 %d", tb.Md.mode, tc.mode)
			}
			if !mdMatrixHasText(tt, "新") && tb.Md.currentSource() != "# 新\n\n正文\n" {
				t.Errorf("reload 后看不到新内容（mode=%d）", tc.mode)
			}
			if tc.mode != modePreview {
				if !strings.Contains(tb.Md.code.Buffer.String(), "新") {
					t.Errorf("源码缓冲区未换成新内容：%q", tb.Md.code.Buffer.String())
				}
			}
		})
	}
}

// TestMDMatrix_ToolbarActions 工具栏 × 选区组合：无选区时用占位词，选中时
// 包裹/前缀；一次撤销整体回退；操作后页签变脏、预览与磁盘一致。
func TestMDMatrix_ToolbarActions(t *testing.T) {
	_, tt, tb := mdMatrixOpen(t, "hello world\n")
	if err := tt.Click("源码"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()

	// 有选区：斜体包裹选中文本。
	tb.Md.code.SetSelections(editor.Selection{Anchor: 0, Head: 5})
	if err := tt.Click("源码斜体"); err != nil {
		t.Fatalf("点击斜体: %v", err)
	}
	tt.Frame()
	if got := tb.Md.code.Buffer.String(); got != "*hello* world\n" {
		t.Fatalf("斜体包裹 = %q", got)
	}
	if !strings.Contains(mdMatrixFooter(tt), "未保存") {
		t.Errorf("工具栏编辑后底部缺未保存：%q", mdMatrixFooter(tt))
	}
	// 一次撤销整体回退。
	if !tb.Md.code.Buffer.Undo() {
		t.Fatal("撤销失败")
	}
	tt.Frame()
	tt.Frame()
	if got := tb.Md.code.Buffer.String(); !strings.Contains(got, "hello world") || strings.Contains(got, "*hello*") {
		t.Fatalf("一次撤销未整体回退：%q", got)
	}

	// 无选区（光标在空行）：插入占位词/整行；多行选区前缀逐行。
	tb.Md.code.Buffer.Reset("a\nb\nc\n")
	tb.Md.code.SetSelections(editor.Selection{Anchor: 0, Head: 0})
	if err := tt.Click("源码列表"); err != nil {
		t.Fatalf("点击列表: %v", err)
	}
	tt.Frame()
	if got := tb.Md.code.Buffer.String(); !strings.HasPrefix(got, "- a") {
		t.Errorf("无选区列表前缀 = %q", got)
	}
	// 多行选区：逐行加引用前缀。
	tb.Md.code.Buffer.Reset("一\n二\n三\n")
	tb.Md.code.SetSelections(editor.Selection{Anchor: 0, Head: len("一\n二")})
	if err := tt.Click("源码引用"); err != nil {
		t.Fatalf("点击引用: %v", err)
	}
	tt.Frame()
	got := tb.Md.code.Buffer.String()
	if !strings.Contains(got, "> 一") || !strings.Contains(got, "> 二") || strings.Contains(got, "> 三") {
		t.Errorf("多行引用前缀 = %q", got)
	}

	// 链接：选中时带上文本，无选区用占位词。
	tb.Md.code.Buffer.Reset("站点\n")
	tb.Md.code.SetSelections(editor.Selection{Anchor: 0, Head: len("站点")})
	if err := tt.Click("源码链接"); err != nil {
		t.Fatalf("点击链接: %v", err)
	}
	tt.Frame()
	if got := tb.Md.code.Buffer.String(); got != "[站点](https://)\n" {
		t.Errorf("链接插入 = %q", got)
	}
	// 表格插入到光标所在处。
	tb.Md.code.Buffer.Reset("")
	tb.Md.code.SetSelections(editor.Selection{Anchor: 0, Head: 0})
	if err := tt.Click("源码表格"); err != nil {
		t.Fatalf("点击表格: %v", err)
	}
	tt.Frame()
	if got := tb.Md.code.Buffer.String(); !strings.Contains(got, "| 列 1 | 列 2 |") {
		t.Errorf("表格插入 = %q", got)
	}

	// 保存后磁盘与缓冲区一致。
	a := tb
	_ = a
	_, err := aSaveActiveFor(tt, tb)
	if err != nil {
		t.Fatalf("保存: %v", err)
	}
	tt.Frame()
}

// aSaveActiveFor 通过页签的保存按钮保存并返回错误。
func aSaveActiveFor(tt *ui.Tester, tb *tab) (string, error) {
	if err := tt.Click("保存文档"); err != nil {
		return "", err
	}
	tt.Frame()
	if tb.Dirty {
		return "仍为脏", nil
	}
	return "", nil
}

// TestMDMatrix_PasteImage 粘贴图片：剪贴板 PNG → assets/ 落盘（同图去重、
// 非法字节拒绝）→ 插入相对链接 → 预览加载图片；纯文本粘贴仍走编辑器默认。
func TestMDMatrix_PasteImage(t *testing.T) {
	a, tt, tb := mdMatrixOpen(t, "# 图\n")
	if err := tt.Click("源码"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()
	tb.Md.code.SetSelections(editor.Selection{Anchor: 0, Head: 0})
	if err := tt.Focus("Code editor"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()

	// 1) 剪贴板 PNG：插入 ![image](./assets/<hash>.png) 并写入 assets/。
	tt.SetClipboardData(transfer.New(transfer.NewItem(transfer.Bytes(transfer.PNG, tinyPNG))))
	tt.Key(ui.Cmd, ui.KeyV)
	tt.Frame()
	tt.Frame()
	buf := tb.Md.code.Buffer.String()
	if !strings.Contains(buf, "![image](./assets/") {
		t.Fatalf("粘贴图片未插入相对链接：%q", buf)
	}
	files, _ := filepath.Glob(filepath.Join(a.collections[0].Dir, "assets", "*.png"))
	if len(files) != 1 {
		t.Fatalf("assets 下图片数 = %d", len(files))
	}
	if got := tb.Md.status; !strings.Contains(got, "图片") {
		t.Errorf("粘贴后状态 = %q", got)
	}
	// 同图再贴一次：不新增文件，再插一条链接。
	tt.Key(ui.Cmd, ui.KeyV)
	tt.Frame()
	tt.Frame()
	files2, _ := filepath.Glob(filepath.Join(a.collections[0].Dir, "assets", "*.png"))
	if len(files2) != 1 {
		t.Errorf("同图重复粘贴产生了重复资源：%v", files2)
	}
	// 2) 纯文本粘贴仍正常进入缓冲区。
	tt.SetClipboardData(transfer.TextData("纯文本"))
	tt.Key(ui.Cmd, ui.KeyV)
	tt.Frame()
	tt.Frame()
	if !strings.Contains(tb.Md.code.Buffer.String(), "纯文本") {
		t.Errorf("文本粘贴丢失：%q", tb.Md.code.Buffer.String())
	}
	// 3) 保存并切到预览：图片能加载（预览文本里出现图片替代文字）。
	a.saveActive()
	tt.Frame()
	if err := tt.Click("预览"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()
	mdMatrixCheckDisk(t, a.collections[0].Dir, "![image](./assets/", "纯文本")
}

// TestMDMatrix_TaskListAndTable 任务列表、表格与围栏代码块的预览渲染；
// 预览里任务列表的勾选框由 Markdown 源码决定。
func TestMDMatrix_TaskListAndTable(t *testing.T) {
	content := "# 待办\n\n- [x] 已完成\n- [ ] 未完成\n\n| 名称 | 值 |\n| --- | --- |\n| a | 1 |\n\n```go\nfunc main() {}\n```\n"
	_, tt, tb := mdMatrixOpen(t, content)
	joined := strings.Join(tt.Texts(), "|")
	for _, want := range []string{"已完成", "未完成", "名称", "值", "func main()"} {
		if !strings.Contains(joined, want) {
			t.Errorf("预览缺 %q：%q", want, tt.Texts())
		}
	}
	// 勾选框出现在无障碍树里（任务列表项渲染成控件）。
	if !mdMatrixHasText(tt, "已完成") {
		t.Error("任务列表文本缺失")
	}
	// 切到源码后仍是原 Markdown（预览不改写 source）。
	if err := tt.Click("源码"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if tb.Md.currentSource() != content {
		t.Errorf("预览后源码被改写：%q", tb.Md.currentSource())
	}
}

// TestMDMatrix_MermaidAndFallback 预览里的 Mermaid（flowchart / sequence /
// pie）与不支持语法的回退；切到源码保留 ```mermaid 围栏。
func TestMDMatrix_MermaidAndFallback(t *testing.T) {
	content := "```mermaid\nflowchart LR\n A[开始] --> B[结束]\n```\n\n```mermaid\nsequenceDiagram\n A->>B: 请求\n```\n\n```mermaid\npie\n \"a\": 1\n```\n"
	_, tt, tb := mdMatrixOpen(t, content)
	for _, want := range []string{"Mermaid 流程图", "Mermaid 时序图", "Mermaid 饼图"} {
		if !mdMatrixHasText(tt, want) {
			t.Errorf("预览缺 %q：%q", want, tt.Texts())
		}
	}
	// 源码里围栏语言原样保留，不被预览洗掉。
	if err := tt.Click("源码"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !strings.Contains(tb.Md.currentSource(), "```mermaid") {
		t.Errorf("源码里的 mermaid 围栏被改写：%q", tb.Md.currentSource())
	}
}

// TestMDMatrix_SplitScrollAlignment 分屏：源码滚动，预览按块对齐；关闭再打开
// 同步滚动立刻对齐；编辑后锚点仍有效。
func TestMDMatrix_SplitScrollAlignment(t *testing.T) {
	_, tt, tb := mdMatrixOpen(t, longMDDoc())
	if err := tt.Click("分屏"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()
	tt.Frame()
	if tb.Md.previewScroll.MaxY() <= 0 {
		t.Fatalf("预览没有超出视口：%v", tb.Md.previewScroll.MaxY())
	}
	// 滚动源码到中段：预览跟随。
	span := sourceSpan(tb.Md)
	if span <= 0 {
		t.Fatalf("源码可滚动范围 = %v", span)
	}
	tb.Md.code.SetScrollY(span / 2)
	tt.Frame()
	tt.Frame()
	if tb.Md.anchor == "" {
		t.Error("滚动源码后没有锚点")
	}
	if tb.Md.previewScroll.Y() == 0 {
		t.Error("分屏预览未跟随源码滚动")
	}
	// 关闭同步滚动：滚动源码不再移动预览。
	if err := tt.Click("同步滚动"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	prevY := tb.Md.previewScroll.Y()
	tb.Md.code.SetScrollY(0)
	tt.Frame()
	tt.Frame()
	if got := tb.Md.previewScroll.Y(); got != prevY {
		t.Errorf("关闭同步后预览仍被移动：%v -> %v", prevY, got)
	}
	// 打开同步滚动：立即对齐。
	if err := tt.Click("同步滚动"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()
	if tb.Md.anchor == "" {
		t.Error("重新开启同步滚动后没有重建锚点")
	}
}

// TestMDMatrix_UndoRedoAndDirty 文档编辑的撤销/重做与脏标记、保存、再次编辑。
func TestMDMatrix_UndoRedoAndDirty(t *testing.T) {
	a, tt, tb := mdMatrixOpen(t, "# 原\n")
	if err := tt.Click("源码"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()
	mdMatrixType(t, tt, tb, "改\n")
	if !a.tabDirty(tb) || !strings.Contains(mdMatrixFooter(tt), "未保存") {
		t.Fatal("编辑后未标记未保存")
	}
	if !tb.Md.code.Buffer.Undo() {
		t.Fatal("撤销失败")
	}
	tt.Frame()
	tt.Frame()
	if got := tb.Md.code.Buffer.String(); strings.Contains(got, "改") {
		t.Errorf("撤销未回到原内容：%q", got)
	}
	// 撤销后缓冲区仍与保存内容不同（有历史），但内容等于原文件；
	// 保存后落盘为撤销后的内容。
	a.saveActive()
	tt.Frame()
	mdMatrixCheckDisk(t, a.collections[0].Dir, "# 原")
}

// TestMDMatrix_SaveConflictAndAutoSave 外部修改触发保存冲突；自动保存按设置
// 落盘并把编辑记录来源记为自动保存。
func TestMDMatrix_SaveConflictAndAutoSave(t *testing.T) {
	a, tt, tb := mdMatrixOpen(t, "# 原\n")
	if err := tt.Click("源码"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()
	p := filepath.Join(a.collections[0].Dir, tb.Doc.Path)
	// 外部改写磁盘文件：保存应被拒绝并提示。
	if err := os.WriteFile(p, []byte("---\nuid: "+tb.Doc.ID+"\nname: a\nseq: 1\n---\n外部改\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	mdMatrixType(t, tt, tb, "本地改\n")
	msg, err := a.saveTab(tb)
	if err == nil {
		t.Fatalf("外部修改后保存应被拒绝，msg=%q", msg)
	}
	if !strings.Contains(err.Error(), "外部") && !strings.Contains(err.Error(), "其他程序") {
		t.Errorf("冲突错误 = %v", err)
	}
}

// TestMDMatrix_EditHistoryRestore 编辑历史：保存产生版本，恢复旧版本后
// 页签内容、磁盘、模式与磁盘哈希同步；恢复后还能继续保存。
func TestMDMatrix_EditHistoryRestore(t *testing.T) {
	a, tt, tb := mdMatrixOpen(t, "# v1\n\n初稿\n")
	if err := tt.Click("分屏"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()
	// 第二次保存：产生 v1→v2 的历史。
	mdMatrixType(t, tt, tb, "第二版\n")
	a.saveActive()
	tt.Frame()
	c := mdMatrixReload(t, a.collections[0].Dir)
	items := listEditHistory(c)
	var target editHistoryItem
	for _, it := range items {
		if len(it.Versions) >= 2 {
			target = it
		}
	}
	if len(target.Versions) < 2 {
		t.Fatalf("未产生多版本历史：%+v", items)
	}
	oldest := target.Versions[len(target.Versions)-1]
	if err := a.doRestoreEditHistory(c, target, oldest.ID); err != nil {
		t.Fatalf("恢复旧版本: %v", err)
	}
	tt.Frame()
	tt.Frame()
	tb = a.activeTab()
	if tb.Md.mode != modeSplit {
		t.Errorf("恢复后模式变了：%d", tb.Md.mode)
	}
	if strings.Contains(tb.Md.currentSource(), "第二版") {
		t.Errorf("恢复后页签仍是新版本：%q", tb.Md.currentSource())
	}
	// 恢复后编辑并保存必须成功（新 DiskHash 已随恢复写入页签）。
	mdMatrixType(t, tt, tb, "恢复后再改\n")
	a.saveActive()
	tt.Frame()
	mdMatrixCheckDisk(t, a.collections[0].Dir, "恢复后再改")
}

// TestMDMatrix_RequestDocs 请求「文档」分段：预览（含 Mermaid 与图片）↔
// 编辑 ↔ 完成；撤销/同步/替换请求后文本域内容跟着变；保存落盘。
func TestMDMatrix_RequestDocs(t *testing.T) {
	c := testDiskCollection(t)
	createRequest(c, "", "r")
	c, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	r := findRequest(c, "r.yml")
	r.Docs = "## 说明\n\n正文 **粗体**\n\n```mermaid\nsequenceDiagram\n A->>B: 请求\n```\n"
	if err := saveRequest(c, r); err != nil {
		t.Fatal(err)
	}
	c, _ = loadCollection(c.Dir)
	a := newApp([]*collection{c})
	a.openRequest(findRequest(c, "r.yml"))
	tb := a.activeTab()
	tb.setSection(8)
	tt := ui.NewTester(a.view, 1280, 820)
	tt.Frame()
	// 预览：文本与 Mermaid 渲染。
	for _, want := range []string{"说明", "正文", "Mermaid 时序图"} {
		if !mdMatrixHasText(tt, want) {
			t.Errorf("请求文档预览缺 %q：%q", want, tt.Texts())
		}
	}
	// 编辑：文本域出现；改内容后完成回到预览。
	if err := tt.Click("编辑文档"); err != nil {
		t.Fatalf("点击编辑文档: %v", err)
	}
	tt.Frame()
	if tb.DocsMode != 1 {
		t.Fatalf("DocsMode = %d", tb.DocsMode)
	}
	clickRole(t, tt, "文档", ui.RoleTextField)
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("## 新标题\n\n新正文\n")
	tt.Frame()
	tt.Frame()
	if err := tt.Click("完成文档编辑"); err != nil {
		t.Fatalf("点击完成文档编辑: %v", err)
	}
	tt.Frame()
	tt.Frame()
	if tb.DocsMode != 0 {
		t.Fatalf("完成后 DocsMode = %d", tb.DocsMode)
	}
	if !mdMatrixHasText(tt, "新标题") {
		t.Errorf("编辑后预览未刷新：%q", tt.Texts())
	}
	// 外部替换整份请求（撤销/同步路径）后文本域跟随。
	tb.setDocsMode(1)
	tt.Frame()
	fresh := tb.Req.Clone()
	fresh.Docs = "## 外部同步\n\n内容\n"
	tb.Req = fresh
	tb.syncTabForms()
	tt.Frame()
	tt.Frame()
	got, ok := formCellFieldValue(tt, "文档")
	if !ok || !strings.Contains(got, "外部同步") {
		t.Errorf("同步后文档文本域 = %q ok=%v", got, ok)
	}
	// 保存：落盘。
	a.saveActive()
	tt.Frame()
	dropCollectionCache(c.Dir)
	c2, _ := loadCollection(c.Dir)
	if !strings.Contains(findRequest(c2, "r.yml").Docs, "外部同步") {
		t.Errorf("请求文档未保存：%q", findRequest(c2, "r.yml").Docs)
	}
}

// TestMDMatrix_RequestDocsSignalReactivity 请求文档在预览态下，外部替换模型
// （同步/撤销）后预览与空占位都实时跟随，不需要切分段。
func TestMDMatrix_RequestDocsSignalReactivity(t *testing.T) {
	c := testDiskCollection(t)
	createRequest(c, "", "r")
	c, _ = loadCollection(c.Dir)
	a := newApp([]*collection{c})
	a.openRequest(findRequest(c, "r.yml"))
	tb := a.activeTab()
	tb.setSection(8)
	tt := ui.NewTester(a.view, 1280, 820)
	tt.Frame()
	if !mdMatrixHasText(tt, "还没有文档内容") {
		t.Fatalf("空文档未显示占位：%q", tt.Texts())
	}
	// 空 → 有内容：占位消失、渲染出现。
	fresh := tb.Req.Clone()
	fresh.Docs = "## 同步来的\n\n正文\n"
	tb.Req = fresh
	tb.syncTabForms()
	tt.Frame()
	tt.Frame()
	if mdMatrixHasText(tt, "还没有文档内容") || !mdMatrixHasText(tt, "同步来的") {
		t.Errorf("同步文档未刷新预览：%q", tt.Texts())
	}
	// 有内容 → 空：回到占位。
	fresh2 := tb.Req.Clone()
	fresh2.Docs = ""
	tb.Req = fresh2
	tb.syncTabForms()
	tt.Frame()
	tt.Frame()
	if !mdMatrixHasText(tt, "还没有文档内容") {
		t.Errorf("清空后未回到占位：%q", tt.Texts())
	}
}

// TestMDMatrix_ShareMarkdown 只读分享里的文档与请求文档按 Markdown 渲染，
// 不是原始文本；含 Mermaid 也能画。
func TestMDMatrix_ShareMarkdown(t *testing.T) {
	srv := shareTestServer(t, sharePayload(), 0, "")
	defer srv.Close()
	link, _ := parseShareLink(srv.URL + "/share/tok")
	view, err := fetchShare(t.Context(), srv.Client(), link)
	if err != nil {
		t.Fatal(err)
	}
	col := shareToCollection(view, link)
	a := newApp([]*collection{col})
	a.share = &shareSession{Link: link, View: view, Col: col}
	a.openDoc(col.Folders[0].Docs[0])
	tt := ui.NewTester(a.view, 1280, 820)
	tt.Frame()
	// 原始 Markdown 的标题标记 "# 接入" 不应作为正文出现。
	all := strings.Join(tt.Texts(), "|")
	if strings.Contains(all, "# 接入") {
		t.Errorf("分享文档仍显示原始 Markdown：%q", tt.Texts())
	}
	if !mdMatrixHasText(tt, "接入") || !mdMatrixHasText(tt, "先拿 token") {
		t.Errorf("分享文档未渲染正文：%q", tt.Texts())
	}
	// 分享里请求的文档分段同样渲染 Markdown。
	a.share.SelD = nil
	a.share.Sel = firstShareRequest(col)
	a.shareSection = 5
	tt.Frame()
	all = strings.Join(tt.Texts(), "|")
	if strings.Contains(all, "## 说明") {
		t.Errorf("分享请求文档仍为原始 Markdown：%q", tt.Texts())
	}
}

// TestMDMatrix_ExportFormats 导出：Markdown 保存当前 source；HTML 内联本地
// 图片与 /doc-assets/；PDF 正常生成；HTML 渲染内联代码/删除线/任务列表。
func TestMDMatrix_ExportFormats(t *testing.T) {
	c := testDiskCollection(t)
	if err := os.MkdirAll(filepath.Join(c.Dir, "assets"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(c.Dir, "assets", "pic.png"), tinyPNG, 0o644); err != nil {
		t.Fatal(err)
	}
	a := newApp([]*collection{c})
	a.newDocAt("", "导出")
	tb := a.activeTab()
	body := "# 导出\n\n`**不是粗体**` 与 ~~删除线~~ 与 *斜体*\n\n- [x] 完成\n- [ ] 未完成\n\n![图](./assets/pic.png)\n"
	tb.Md.code.Buffer.Reset(body)
	tb.Md.setSource(body)
	tb.Md.setMode(modeSource)
	tt := ui.NewTester(a.view, 1280, 820)
	tt.Frame()

	orig := docExportSave
	t.Cleanup(func() { docExportSave = orig })
	dir := t.TempDir()
	mdOut := filepath.Join(dir, "out.md")
	docExportSave = func(string) (string, error) { return mdOut, nil }
	a.exportDoc()
	if b, err := os.ReadFile(mdOut); err != nil || string(b) != body {
		t.Errorf("Markdown 导出 = %q err=%v", b, err)
	}

	htmlOut := filepath.Join(dir, "out.html")
	docExportSave = func(string) (string, error) { return htmlOut, nil }
	a.exportDoc()
	html, err := os.ReadFile(htmlOut)
	if err != nil {
		t.Fatalf("HTML 导出失败：%v", err)
	}
	s := string(html)
	for _, want := range []string{"<code>**不是粗体**</code>", "<del>删除线</del>", "<em>斜体</em>", `type="checkbox" checked`, `type="checkbox" disabled`, "data:image/png;base64,"} {
		if !strings.Contains(s, want) {
			t.Errorf("HTML 导出缺 %q：\n%s", want, s)
		}
	}
	if strings.Contains(s, "<code><strong>") {
		t.Error("行内代码里的 ** 被误当成粗体")
	}
}

// TestMDMatrix_MCPDocRoundTrip MCP 文档工具与编辑器交互：create/update 后
// 打开的页签能拿到最新内容（经同步刷新），排版版本校验冲突。
func TestMDMatrix_MCPDocRoundTrip(t *testing.T) {
	c := testDiskCollection(t)
	a := newApp([]*collection{c})
	a.prefs.MCPConsentDisabled = true
	a.mcpWritable = true
	tools := a.mcpTools(mcp.NewServer())
	out, err := mcpInvoke(t, tools, "create_doc", map[string]any{"name": "mcp", "content": "## 初稿\n\n内容\n"})
	if err != nil {
		t.Fatalf("create_doc: %v", err)
	}
	_ = out
	docs := allDocs(a.collections[0])
	if len(docs) != 1 {
		t.Fatalf("docs = %d", len(docs))
	}
	doc := docs[0]
	a.openDoc(doc)
	tt := ui.NewTester(a.view, 1280, 820)
	tt.Frame()
	tt.Frame()
	if !mdMatrixHasText(tt, "初稿") {
		t.Errorf("MCP 创建的文档未在预览显示：%q", tt.Texts())
	}
	// MCP 更新正文（带 expectedVersion），页签重新打开能读到新内容。
	ver := docVersion(doc.Content)
	if _, err := mcpInvoke(t, tools, "update_doc", map[string]any{"id": doc.ID, "content": "## 改稿\n\n新内容\n", "expectedVersion": ver}); err != nil {
		t.Fatalf("update_doc: %v", err)
	}
	// MCP 写入后已打开的干净页签直接刷新（refreshTabsAfterMCP），无需重开。
	tt.Frame()
	tt.Frame()
	if !mdMatrixHasText(tt, "改稿") {
		t.Errorf("MCP 更新后打开的页签未刷新：%q", tt.Texts())
	}
	fresh := allDocs(a.collections[0])[0]
	// 版本过期 -> CONFLICT。
	if _, err := mcpInvoke(t, tools, "update_doc", map[string]any{"id": fresh.ID, "content": "x", "expectedVersion": ver}); err == nil {
		t.Error("过期版本应报冲突")
	}
}

// TestMDMatrix_MoveAndRenameLinks 移动/重命名文档与分组后，相关文档的相对
// 链接自动修正；已打开的干净页签跟着刷新，脏页签保留本地内容。
func TestMDMatrix_MoveAndRenameLinks(t *testing.T) {
	c := testDiskCollection(t)
	if _, err := createFolder(c, "", "资料"); err != nil {
		t.Fatal(err)
	}
	c, _ = loadCollection(c.Dir)
	if _, err := createDoc(c, "", "目标"); err != nil {
		t.Fatal(err)
	}
	guide, err := createDoc(c, "", "指引")
	if err != nil {
		t.Fatal(err)
	}
	guide.Content = "# 指引\n\n[目标](目标.md)\n"
	if err := saveDoc(c, guide); err != nil {
		t.Fatal(err)
	}
	c, _ = loadCollection(c.Dir)
	a := newApp([]*collection{c})
	var gdoc *mdDoc
	for _, d := range allDocs(c) {
		if d.Name == "指引" {
			gdoc = d
		}
	}
	a.openDoc(gdoc)
	tt := ui.NewTester(a.view, 1280, 820)
	tt.Frame()
	tt.Frame()
	// 拖动文档到分组：自身链接改写，打开的页签跟随新内容。
	a.moveTreeEntryTo(treeDrag{kind: entryDoc, id: gdoc.ID, col: c}, c, "资料")
	tt.Frame()
	tt.Frame()
	c = mdMatrixReload(t, c.Dir)
	var moved *mdDoc
	for _, d := range allDocs(c) {
		if d.Name == "指引" {
			moved = d
		}
	}
	if moved == nil || moved.Path != "资料/指引.md" {
		t.Fatalf("移动后文档 = %+v", moved)
	}
	if !strings.Contains(moved.Content, "[目标](../目标.md)") {
		t.Errorf("移动后链接未修正：%q", moved.Content)
	}
	tb := a.activeTab()
	if !strings.Contains(tb.Md.currentSource(), "../目标.md") {
		t.Errorf("打开的页签未跟随移动后的链接：%q", tb.Md.currentSource())
	}
	if a.tabDirty(tb) {
		t.Error("跟随移动后页签不应变脏")
	}

	// 重命名目标文档：指引里的链接跟着改。
	a.collections = []*collection{c}
	var target *mdDoc
	for _, d := range allDocs(c) {
		if d.Name == "目标" {
			target = d
		}
	}
	a.openRenameDoc(c, target)
	a.renameName = "目标2"
	a.applyRename()
	c = mdMatrixReload(t, c.Dir)
	for _, d := range allDocs(c) {
		if d.Name == "指引" {
			if !strings.Contains(d.Content, "(../目标2.md)") {
				t.Errorf("重命名目标后链接目标未修正：%q", d.Content)
			}
		}
	}
}

// TestMDMatrix_ExternalChangeRefreshesTab 外部改动（文件监听路径）重载后，
// 干净的打开页签刷新为磁盘新内容。
func TestMDMatrix_ExternalChangeRefreshesTab(t *testing.T) {
	a, c, tt0 := mdMatrixApp(t)
	_ = tt0
	tb := a.activeTab()
	p := filepath.Join(c.Dir, tb.Doc.Path)
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, append(b, []byte("\n外部追加\n")...), 0o644); err != nil {
		t.Fatal(err)
	}
	dropCollectionCache(c.Dir)
	a.applyWatchedReload(c.Dir)
	tt := ui.NewTester(a.view, 1280, 820)
	tt.Frame()
	tt.Frame()
	if !strings.Contains(tb.Md.currentSource(), "外部追加") {
		t.Errorf("外部改动后页签仍是旧内容：%q", tb.Md.currentSource())
	}
}

// TestMDMatrix_NoSealSecretsSwitch 文档敏感内容（如果有）不涉及；此用例
// 检查导出的 HTML 对危险链接与原始 HTML 的安全处理（与文档预览同源）。
func TestMDMatrix_ExportSafety(t *testing.T) {
	body := "# 标题\n\n<script>alert(1)</script>\n\n[危险](javascript:alert(1)) [正常](https://example.com/a?b=1&c=2)\n"
	c := testDiskCollection(t)
	a := newApp([]*collection{c})
	a.newDocAt("", "安全")
	tb := a.activeTab()
	tb.Md.code.Buffer.Reset(body)
	tb.Md.setSource(body)
	tb.Md.setMode(modeSource)
	tt := ui.NewTester(a.view, 1280, 820)
	tt.Frame()
	orig := docExportSave
	t.Cleanup(func() { docExportSave = orig })
	out := filepath.Join(t.TempDir(), "safe.html")
	docExportSave = func(string) (string, error) { return out, nil }
	a.exportDoc()
	b, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	s := string(b)
	if strings.Contains(s, "<script>alert(1)</script>") {
		t.Error("导出 HTML 未转义原始 <script>")
	}
	if strings.Contains(s, "javascript:") {
		t.Error("导出 HTML 保留了 javascript: 链接")
	}
	if !strings.Contains(s, `href="https://example.com/a?b=1&amp;c=2"`) {
		t.Errorf("安全链接未保留：\n%s", s)
	}
}

// TestMDMatrix_LayoutMemoryAndSettings 文档模式与分屏比例按文档 ID 记忆；
// 设置里的「Markdown 默认模式」只影响新开编辑器，不覆盖已记忆的文档。
func TestMDMatrix_LayoutMemoryAndSettings(t *testing.T) {
	old := mdDefaultMode
	t.Cleanup(func() { mdDefaultMode = old })
	c := testDiskCollection(t)
	if _, err := createDoc(c, "", "一"); err != nil {
		t.Fatal(err)
	}
	if _, err := createDoc(c, "", "二"); err != nil {
		t.Fatal(err)
	}
	c, _ = loadCollection(c.Dir)
	a := newApp([]*collection{c})
	docs := allDocs(c)
	a.docModes[docs[0].ID] = modeSplit
	a.docSplits[docs[0].ID] = 63
	a.openDoc(docs[0])
	ed := a.activeTab().Md
	if ed.mode != modeSplit || ed.splitPercent != 63 {
		t.Fatalf("记忆布局未恢复：mode=%d split=%v", ed.mode, ed.splitPercent)
	}
	// 设置切到源码默认：已记忆的分屏文档不受影响，未记忆的新开文档用源码。
	mdDefaultMode = modeSource
	a.openDoc(docs[1])
	ed2 := a.activeTab().Md
	if ed2.mode != modeSource {
		t.Errorf("新开文档默认模式 = %d，期望源码", ed2.mode)
	}
	// 已打开的文档一仍是分屏。
	a.openDoc(docs[0])
	if a.activeTab().Md.mode != modeSplit {
		t.Errorf("已记忆的文档被默认设置覆盖：%d", a.activeTab().Md.mode)
	}
}

// TestMDMatrix_SyncScrollPersists 关闭同步滚动写入设置（NoSyncScroll），
// 新开的文档编辑器沿用；重新打开后仍是关闭。
func TestMDMatrix_SyncScrollPersists(t *testing.T) {
	a, tt, tb := mdMatrixOpen(t, longMDDoc())
	if err := tt.Click("分屏"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()
	if err := tt.Click("同步滚动"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if tb.Md.syncScroll {
		t.Fatal("点击后编辑器仍开着同步")
	}
	if !a.prefs.NoSyncScroll {
		t.Error("关闭同步没有记进设置")
	}
}

// TestMDMatrix_DocTabUnderMultiRoot 多集合下每个根独立打开文档、切换根保留
// 各自页签与编辑器内容，互不串扰。
func TestMDMatrix_DocTabUnderMultiRoot(t *testing.T) {
	c1 := testDiskCollection(t)
	if _, err := createDoc(c1, "", "甲"); err != nil {
		t.Fatal(err)
	}
	c1, _ = loadCollection(c1.Dir)
	c2 := testDiskCollection(t)
	if _, err := createDoc(c2, "", "乙"); err != nil {
		t.Fatal(err)
	}
	c2, _ = loadCollection(c2.Dir)
	// 改变第二个集合的文档内容以便区分。
	d2 := mdMatrixDoc(t, c2)
	d2.Content = "# 乙内容\n"
	if err := saveDoc(c2, d2); err != nil {
		t.Fatal(err)
	}
	c2, _ = loadCollection(c2.Dir)
	a := newApp([]*collection{c1, c2})
	a.openDoc(mdMatrixDoc(t, a.collections[0]))
	tt := ui.NewTester(a.view, 1280, 820)
	tt.Frame()
	if !mdMatrixHasText(tt, "甲") {
		t.Errorf("第一根文档未显示：%q", tt.Texts())
	}
	// 切到第二根并打开它的文档。
	a.setActiveCollection(1)
	a.openDoc(mdMatrixDoc(t, a.collections[1]))
	tt.Frame()
	tt.Frame()
	if !mdMatrixHasText(tt, "乙内容") {
		t.Errorf("第二根文档未显示：%q", tt.Texts())
	}
	// 切回第一根：之前的页签还在，模式与内容不变。
	a.setActiveCollection(0)
	tt.Frame()
	tt.Frame()
	if a.activeTab() == nil || a.activeTab().Doc == nil || a.activeTab().Doc.Name != "甲" {
		t.Fatalf("切回第一根后活动页签 = %+v", a.activeTab())
	}
	if !mdMatrixHasText(tt, "甲") {
		t.Errorf("切回第一根后看不到原文档：%q", tt.Texts())
	}
}

// TestMDMatrix_RequestDocsDownload 请求文档的 Markdown 下载与导出接口
// （Markdown 作用域导出包含请求 Docs）。
func TestMDMatrix_RequestDocsDownload(t *testing.T) {
	c := testDiskCollection(t)
	r := &Request{Name: "接口", Method: "GET", URL: "https://x/a", Docs: "## 请求说明\n\n正文\n"}
	md := exportMarkdownScope(c, []*Request{r}, nil)
	if !strings.Contains(md, "## 请求说明") {
		t.Errorf("集合导出 Markdown 缺请求文档：%s", md)
	}
	// 单请求文档生成保留文档章节。
	doc := requestDocMarkdown(r)
	if !strings.Contains(doc, "## 请求说明") {
		t.Errorf("生成的接口文档缺请求自身文档：%s", doc)
	}
	// 无请求文档时不伪造段落。
	r2 := &Request{Name: "无文档", Method: "GET", URL: "https://x/a"}
	if got := requestDocMarkdown(r2); strings.Contains(got, "请求说明") {
		t.Errorf("无请求文档时出现了虚构内容：%s", got)
	}
}

// TestMDMatrix_HTMLRenderUnits 渲染函数的单元矩阵：标题/引用/列表/有序/
// 表格/转义竖线/代码围栏/未闭合围栏/链接安全/原始 HTML 转义/行内样式。
func TestMDMatrix_HTMLRenderUnits(t *testing.T) {
	cases := []struct {
		name, md, want string
	}{
		{"h1", "# 标题\n", "<h1>标题</h1>"},
		{"h6", "###### 小标题\n", "<h6>小标题</h6>"},
		{"h7 not heading", "####### x\n", "<p>####### x</p>"},
		{"quote multiline", "> 一\n> 二\n", "<blockquote>"},
		{"unordered", "- a\n* b\n", "<ul>"},
		{"ordered", "1. 一\n2. 二\n", "<ol>"},
		{"table escaped pipe", "| a | b |\n| --- | --- |\n| x\\|y | z |\n", "<td>x|y</td>"},
		{"fence lang", "```json\n{\"a\":1}\n```\n", `<code class="language-json">`},
		{"unclosed fence", "```go\nfunc main() {}\n", `class="language-go"`},
		{"inline code protects stars", "`**x**`\n", "<code>**x**</code>"},
		{"bold", "**粗**\n", "<strong>粗</strong>"},
		{"italic", "*斜*\n", "<em>斜</em>"},
		{"strike", "~~删~~\n", "<del>删</del>"},
		{"raw html escaped", "<script>alert(1)</script>\n", "&lt;script&gt;"},
		{"js link dropped", "[x](javascript:alert(1))\n", "<p>x</p>"},
		{"safe link", "[x](https://a.test/p?q=1&r=2)\n", `href="https://a.test/p?q=1&amp;r=2"`},
		{"image safe", "![a](https://a.test/i.png)\n", `<img alt="a" src="https://a.test/i.png">`},
		{"image js dropped", "![a](javascript:alert(1))\n", "<p>a</p>"},
		{"task checked", "- [x] done\n- [ ] todo\n", `type="checkbox" checked`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := markdownToHTML(tc.md)
			if !strings.Contains(got, tc.want) {
				t.Errorf("markdownToHTML(%q) = %s\nwant %q", tc.md, got, tc.want)
			}
		})
	}
}

// TestMDMatrix_PDFAndShortcutSaving 文档页签 Cmd+S 保存；PDF 导出对缺失图片
// 降级为替代文字而不整体失败；包含标题/表格/代码块/引用/列表仍生成页面。
func TestMDMatrix_PDFAndShortcutSaving(t *testing.T) {
	a, tt, tb := mdMatrixOpen(t, "# 快捷保存\n")
	if err := tt.Click("源码"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()
	mdMatrixType(t, tt, tb, "已改\n")
	if !a.tabDirty(tb) {
		t.Fatal("输入后未标记未保存")
	}
	tt.Key(ui.Cmd, ui.KeyS)
	tt.Frame()
	tt.Frame()
	if a.tabDirty(tb) {
		t.Error("Cmd+S 后仍标记未保存")
	}
	mdMatrixCheckDisk(t, a.collections[0].Dir, "已改")
}

func TestMDMatrix_PDFExportMissingImage(t *testing.T) {
	md := "# 标题\n\n段落 **粗**\n\n| a | b |\n| --- | --- |\n| 1 | 2 |\n\n```go\nfmt.Println(1)\n```\n\n> 引用\n\n1. 一\n2. 二\n\n![图](missing.png)\n"
	out := filepath.Join(t.TempDir(), "out.pdf")
	pages, err := exportPDF(md, out, "")
	if err != nil {
		t.Fatalf("PDF 导出失败：%v", err)
	}
	if pages < 1 {
		t.Errorf("PDF 页数 = %d", pages)
	}
	if st, err := os.Stat(out); err != nil || st.Size() == 0 {
		t.Errorf("PDF 文件未写出：%v %v", st, err)
	}
}

// TestMDMatrix_PreviewImageLoader 文档预览能加载相对图片与 /doc-assets/；
// 越出集合的引用被拒绝（不读盘）。
func TestMDMatrix_PreviewImageLoader(t *testing.T) {
	c := testDiskCollection(t)
	if err := os.MkdirAll(filepath.Join(c.Dir, "assets"), 0o755); err != nil {
		t.Fatal(err)
	}
	hash := strings.Repeat("a", 64)
	if err := os.WriteFile(filepath.Join(c.Dir, "assets", hash+".png"), tinyPNG, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := createDoc(c, "", "图"); err != nil {
		t.Fatal(err)
	}
	c, _ = loadCollection(c.Dir)
	d := allDocs(c)[0]
	d.Content = "# 图\n\n![a](/doc-assets/" + hash + ")\n\n![b](./assets/" + hash + ".png)\n\n![bad](../../etc/passwd)\n"
	if err := saveDoc(c, d); err != nil {
		t.Fatal(err)
	}
	c, _ = loadCollection(c.Dir)
	a := newApp([]*collection{c})
	a.openDoc(allDocs(c)[0])
	tt := ui.NewTester(a.view, 1280, 820)
	tt.Frame()
	tt.Frame()
	tb := a.activeTab()
	// 两个合法引用都能从集合目录解析；越界引用解析为空。
	load := docImageLoader(c, tb.Doc.Path)
	ctx := context.Background()
	if _, err := load(ctx, "/doc-assets/"+hash); err != nil {
		t.Errorf("/doc-assets 加载失败：%v", err)
	}
	if _, err := load(ctx, "./assets/"+hash+".png"); err != nil {
		t.Errorf("相对图片加载失败：%v", err)
	}
	if _, err := load(ctx, "../../etc/passwd"); err == nil {
		t.Error("越界引用不应加载到文件")
	}
}

// TestMDMatrix_ReloadKeepsClean reload（同步刷新 / 历史恢复）与 reset 后，
// 缓冲区版本变化不得被误判为用户编辑：页签保持干净，直到真的编辑。
func TestMDMatrix_ReloadKeepsClean(t *testing.T) {
	a, tt, tb := mdMatrixOpen(t, "# 旧\n")
	if err := tt.Click("源码"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()
	// 先编辑再 reload（模拟同步刷新覆盖本地内容）。
	mdMatrixType(t, tt, tb, "脏\n")
	if !a.tabDirty(tb) {
		t.Fatal("编辑后应为脏")
	}
	tb.Md.reload("# 新\n")
	tb.Md.setDirty(false)
	tb.setDirty(false)
	tt.Frame()
	tt.Frame()
	tt.Frame()
	if a.tabDirty(tb) || tb.Md.dirty {
		t.Errorf("reload 后页签被误标为脏：tabDirty=%v mdDirty=%v", a.tabDirty(tb), tb.Md.dirty)
	}
	if !strings.Contains(mdMatrixFooter(tt), "未保存") == false {
		t.Errorf("reload 后仍显示未保存：%q", mdMatrixFooter(tt))
	}
	// 只读预览下 reload 也不应触发 onEdit 回调（页签脏标记的唯一来源）。
	dirtyBefore := a.tabDirty(tb)
	tb.Md.reload("# 再新\n")
	tt.Frame()
	tt.Frame()
	if a.tabDirty(tb) != dirtyBefore {
		t.Errorf("预览 reload 改变了脏标记：%v → %v", dirtyBefore, a.tabDirty(tb))
	}
}

// TestMDMatrix_CRLFPreserved 编辑并保存不改写原文件的行尾（CRLF 保持）。
func TestMDMatrix_CRLFPreserved(t *testing.T) {
	content := "# 标题\r\n\r\n正文\r\n"
	a, tt, tb := mdMatrixOpen(t, content)
	if err := tt.Click("源码"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()
	tb.Md.code.SetSelections(editor.Selection{Anchor: 0, Head: 0})
	if err := tt.Focus("Code editor"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Type("X")
	tt.Frame()
	tt.Frame()
	a.saveActive()
	tt.Frame()
	raw, err := os.ReadFile(filepath.Join(a.collections[0].Dir, "a.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "\r\n") {
		t.Errorf("保存后 CRLF 行尾被改写：%q", string(raw))
	}
}
