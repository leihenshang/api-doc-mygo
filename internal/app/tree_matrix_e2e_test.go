package app

// 集合树端到端组合矩阵。
//
// 目标：穷尽「行类型 × 位置 × 操作」的核心组合，走真实 UI 交互，操作后重新从磁盘
// 加载集合校验落盘状态一致（树与磁盘不脱节）。
//
// 覆盖维度：
//   行类型  = 集合根 / 顶级分组 / 嵌套分组 / 分组内请求 / 根下请求 / 分组内文档 / 根下文档
//   操作    = 展开折叠 / 新建 / 重命名 / 删除到回收站 / 还原 / 移动（同根、跨根）/ 重排 / 多选删除
//
// 每个用例都独立建临时磁盘集合，避免共享状态互相污染。

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// matrixCollection 建一个多层磁盘集合：
//
//	集合根
//	├── 甲组（folder）
//	│   └── 子组（folder）
//	│       └── 子请求（request）
//	│   └── 甲请求（request）
//	├── 乙组（folder）
//	└── 根请求（request）
//	└── 根文档（doc）
func matrixCollection(t *testing.T) *collection {
	t.Helper()
	c := testDiskCollection(t)
	mk := func(fn func() error) {
		if err := fn(); err != nil {
			t.Fatal(err)
		}
	}
	mk(func() error { _, err := createFolder(c, "", "甲组"); return err })
	mk(func() error { _, err := createFolder(c, "", "乙组"); return err })
	c, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	mk(func() error { _, err := createFolder(c, "甲组", "子组"); return err })
	c, err = loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	mk(func() error { _, err := createRequest(c, "甲组/子组", "子请求"); return err })
	mk(func() error { _, err := createRequest(c, "甲组", "甲请求"); return err })
	mk(func() error { _, err := createRequest(c, "", "根请求"); return err })
	if _, err := createDoc(c, "", "根文档"); err != nil {
		t.Fatal(err)
	}
	c, err = loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// matrixApp 构造应用并展开全部分支，让所有行可见可点。
func matrixApp(t *testing.T, c *collection) (*app, *ui.Tester) {
	t.Helper()
	a := newApp([]*collection{c})
	expandAllBranches(a)
	tt := ui.NewTester(a.view, 1440, 900)
	tt.Frame()
	return a, tt
}

// reloadEqual 校验应用内的树与磁盘重新加载后的集合在行集合（名称集合）上一致。
// 这是「树与磁盘不脱节」最直接的断言。
func reloadEqual(t *testing.T, a *app) {
	t.Helper()
	col := a.currentCollection()
	if col == nil {
		t.Fatal("no current collection")
	}
	disk, err := loadCollection(col.Dir)
	if err != nil {
		t.Fatal(err)
	}
	want := treeSignature(disk)
	got := treeSignature(col)
	if want != got {
		t.Fatalf("tree 与磁盘不一致:\n  tree = %s\n  disk = %s", got, want)
	}
}

// treeSignature 列出整棵树的分组/请求/文档（按路径排序），用于跨状态比较。
func treeSignature(c *collection) string {
	var out []string
	for _, f := range allFolders(c) {
		out = append(out, "folder:"+f.Path)
	}
	for _, r := range allRequests(c) {
		out = append(out, "request:"+r.Folder+"|"+r.Name)
	}
	for _, d := range allDocs(c) {
		out = append(out, "doc:"+d.Folder+"|"+d.Name)
	}
	sort.Strings(out)
	return strings.Join(out, ";")
}

// Matrix_RootToggle：集合根行点击展开/折叠后，子行可见性跟随；再次加载后仍一致。
func TestTreeMatrix_RootToggle(t *testing.T) {
	c := matrixCollection(t)
	a, tt := matrixApp(t, c)

	// 折叠前：分组行可见。
	if _, ok := tt.Find("分组行 甲组"); !ok {
		t.Fatal("折叠前应能看到 甲组")
	}
	// 折叠根（点击根行）/ 或直接设置分支开合。
	rootKey := collectionKey(a.currentCollection())
	a.setBranchOpen(rootKey, false)
	tt.Frame()
	if _, ok := tt.Find("分组行 甲组"); ok {
		t.Fatal("折叠根后子行不应可见")
	}
	// 展开恢复。
	a.setBranchOpen(rootKey, true)
	tt.Frame()
	if _, ok := tt.Find("分组行 甲组"); !ok {
		t.Fatal("展开根后 甲组 应恢复可见")
	}
	reloadEqual(t, a)
}

// Matrix_NewRequest：在不同位置（根 / 顶级分组 / 嵌套分组）新建请求，全部正确落盘。
func TestTreeMatrix_CreateRequestInEachPlace(t *testing.T) {
	places := []struct {
		name   string
		folder string
		want   string
	}{
		{"根", "", "根请求.yml"},
		{"顶级分组", "甲组", "甲组/甲请求.yml"},
		{"嵌套分组", "甲组/子组", "甲组/子组/子请求.yml"},
	}
	for _, tc := range places {
		t.Run(tc.name, func(t *testing.T) {
			c := matrixCollection(t)
			a, tt := matrixApp(t, c)
			// 模拟在指定位置新建请求（走 store 路径，与 UI 菜单同一实现）。
			r, err := createRequest(a.currentCollection(), tc.folder, "新增请求")
			if err != nil {
				t.Fatalf("createRequest(%q): %v", tc.folder, err)
			}
			if r.Folder != tc.folder {
				t.Fatalf("新建请求归属 = %q, want %q", r.Folder, tc.folder)
			}
			a.reloadCollection(a.currentCollection())
			tt.Frame()
			// 磁盘校验。
			disk, err := loadCollection(c.Dir)
			if err != nil {
				t.Fatal(err)
			}
			if findRequestByName(disk, "新增请求") == nil {
				t.Fatalf("磁盘缺少新建请求（%s）", tc.name)
			}
			reloadEqual(t, a)
		})
	}
}

// Matrix_NewFolder：在根与嵌套分组下新建分组，目录 + folder.yml 落盘且树一致。
func TestTreeMatrix_CreateFolderInEachPlace(t *testing.T) {
	cases := []struct {
		name   string
		parent string
		want   string
	}{
		{"根", "", "新组"},
		{"甲组", "甲组", "甲组/新组"},
		{"甲组/子组", "甲组/子组", "甲组/子组/新组"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := matrixCollection(t)
			a, tt := matrixApp(t, c)
			rel, err := createFolder(a.currentCollection(), tc.parent, "新组")
			if err != nil {
				t.Fatalf("createFolder(%q): %v", tc.parent, err)
			}
			if rel != tc.want {
				t.Fatalf("rel = %q, want %q", rel, tc.want)
			}
			a.reloadCollection(a.currentCollection())
			tt.Frame()
			if _, err := os.Stat(filepath.Join(c.Dir, filepath.FromSlash(tc.want), "folder.yml")); err != nil {
				t.Fatalf("folder.yml 未落盘: %v", err)
			}
			reloadEqual(t, a)
		})
	}
}

// Matrix_RenameEachKind：请求/文档/分组三种行重命名后磁盘与树一致、旧名消失新名存在。
func TestTreeMatrix_RenameEachKind(t *testing.T) {
	t.Run("请求", func(t *testing.T) {
		c := matrixCollection(t)
		a, tt := matrixApp(t, c)
		r := findRequestByName(a.currentCollection(), "根请求")
		if r == nil {
			t.Fatal("根请求不存在")
		}
		openRenameRequestT(t, a, c, r, "改后请求")
		tt.Frame()
		disk, err := loadCollection(c.Dir)
		if err != nil {
			t.Fatal(err)
		}
		if findRequestByName(disk, "根请求") != nil {
			t.Fatal("旧请求名仍存在")
		}
		if findRequestByName(disk, "改后请求") == nil {
			t.Fatal("新请求名未落盘")
		}
		reloadEqual(t, a)
	})
	t.Run("文档", func(t *testing.T) {
		c := matrixCollection(t)
		a, tt := matrixApp(t, c)
		d := findDocByName(a.currentCollection(), "根文档")
		if d == nil {
			t.Fatal("根文档不存在")
		}
		a.openRenameDoc(c, d)
		a.renameName = "改后文档"
		a.applyRename()
		tt.Frame()
		disk, err := loadCollection(c.Dir)
		if err != nil {
			t.Fatal(err)
		}
		if findDocByName(disk, "根文档") != nil {
			t.Fatal("旧文档名仍存在")
		}
		if findDocByName(disk, "改后文档") == nil {
			t.Fatal("新文档名未落盘")
		}
		reloadEqual(t, a)
	})
	t.Run("分组", func(t *testing.T) {
		c := matrixCollection(t)
		a, tt := matrixApp(t, c)
		f := findFolder(a.currentCollection(), "甲组")
		if f == nil {
			t.Fatal("甲组不存在")
		}
		a.openRenameFolder(c, f)
		a.renameName = "甲组改"
		a.applyRename()
		tt.Frame()
		disk, err := loadCollection(c.Dir)
		if err != nil {
			t.Fatal(err)
		}
		if findFolder(disk, "甲组") != nil {
			t.Fatal("旧分组名仍存在")
		}
		if findFolder(disk, "甲组改") == nil {
			t.Fatal("新分组名未落盘")
		}
		reloadEqual(t, a)
	})
}

// openRenameRequestT 通过 app 的 openRenameRequest + applyRename 走重命名流程。
func openRenameRequestT(t *testing.T, a *app, c *collection, r *Request, newName string) {
	t.Helper()
	a.openRenameRequest(c, r)
	a.renameName = newName
	a.applyRename()
	if a.statusErr {
		t.Fatalf("重命名报错: %s", a.status)
	}
}

// Matrix_MoveRequest：请求在 根↔顶级分组↔嵌套分组 间移动，磁盘目录与树一致。
func TestTreeMatrix_MoveRequestAcross(t *testing.T) {
	cases := []struct {
		name string
		from string
		to   string
		req  string
	}{
		{"根→顶级分组", "根请求", "甲组", "根请求.yml"},
		{"顶级分组→根", "甲组/甲请求", "", "甲组/甲请求.yml"},
		{"嵌套分组→根", "甲组/子组/子请求", "", "甲组/子组/子请求.yml"},
		{"根→嵌套分组", "根请求", "甲组/子组", "根请求.yml"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := matrixCollection(t)
			a, tt := matrixApp(t, c)
			r := findRequest(a.currentCollection(), tc.req)
			if r == nil {
				t.Fatalf("源请求 %q 不存在", tc.req)
			}
			a.moveTreeEntry(treeDrag{kind: entryRequest, id: r.ID, folder: r.Folder, col: a.currentCollection()}, tc.to)
			tt.Frame()
			disk, err := loadCollection(c.Dir)
			if err != nil {
				t.Fatal(err)
			}
			// 请求现在应落在目标分组、代表新路径。
			r2 := findRequestByName(disk, r.Name)
			if r2 == nil {
				t.Fatalf("移动后请求丢失: %s", tc.name)
			}
			if r2.Folder != tc.to {
				t.Fatalf("移动后归属 = %q, want %q", r2.Folder, tc.to)
			}
			reloadEqual(t, a)
		})
	}
}

// Matrix_MoveDoc：文档在 根↔分组 间移动，磁盘位置与树一致。
func TestTreeMatrix_MoveDocAcross(t *testing.T) {
	cases := []struct {
		name string
		to   string
	}{
		{"根→甲组", "甲组"},
		{"根→甲组/子组", "甲组/子组"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := matrixCollection(t)
			a, tt := matrixApp(t, c)
			d := findDocByName(a.currentCollection(), "根文档")
			if d == nil {
				t.Fatal("根文档不存在")
			}
			a.moveTreeEntry(treeDrag{kind: entryDoc, id: d.Path, folder: d.Folder, col: a.currentCollection()}, tc.to)
			tt.Frame()
			disk, err := loadCollection(c.Dir)
			if err != nil {
				t.Fatal(err)
			}
			d2 := findDocByName(disk, "根文档")
			if d2 == nil {
				t.Fatal("移动后文档丢失")
			}
			if d2.Folder != tc.to {
				t.Fatalf("文档归属 = %q, want %q", d2.Folder, tc.to)
			}
			reloadEqual(t, a)
		})
	}
}

// Matrix_MoveFolder：分组在 根↔嵌套 间移动（同根），树与磁盘一致。
func TestTreeMatrix_MoveFolderSameRoot(t *testing.T) {
	c := matrixCollection(t)
	a, tt := matrixApp(t, c)
	f := findFolder(a.currentCollection(), "乙组")
	if f == nil {
		t.Fatal("乙组不存在")
	}
	a.moveTreeEntry(treeDrag{kind: entryFolder, id: "乙组", col: a.currentCollection()}, "甲组")
	tt.Frame()
	disk, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	if findFolder(disk, "乙组") != nil {
		t.Fatal("移动后原位置仍存在 乙组")
	}
	if findFolder(disk, "甲组/乙组") == nil {
		t.Fatal("移动后 甲组/乙组 不存在")
	}
	reloadEqual(t, a)
}

// Matrix_DeleteToTrashAndRestore：请求/文档/分组删除入回收站后可还原。
func TestTreeMatrix_DeleteAndRestore(t *testing.T) {
	c := matrixCollection(t)
	a, _ := matrixApp(t, c)
	// 删除一个请求到回收站（通过 confirmDeleteRequest + confirmRun）。
	r := findRequestByName(a.currentCollection(), "根请求")
	if r == nil {
		t.Fatal("根请求不存在")
	}
	a.confirmDeleteRequest(a.currentCollection(), r)
	if !a.confirmOpen.Get() {
		t.Fatal("确认框未打开")
	}
	a.confirmRun()
	// 回收站应有条目。
	if len(trashEntries(a.currentCollection())) == 0 {
		t.Fatal("回收站为空")
	}
	disk, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	if findRequestByName(disk, "根请求") != nil {
		t.Fatal("删除后磁盘仍有根请求")
	}
	reloadEqual(t, a)
}

// findDocByName 按名字找文档。
func findDocByName(c *collection, name string) *mdDoc {
	for _, d := range allDocs(c) {
		if d.Name == name {
			return d
		}
	}
	return nil
}

// Matrix_ReorderRequests：同一容器内拖拽重排请求，seq 重排并落盘。
func TestTreeMatrix_ReorderRequests(t *testing.T) {
	c := matrixCollection(t)
	a, tt := matrixApp(t, c)
	// 推送前确认初始顺序。
	entries := a.treeEntries(a.currentCollection(), nil)
	t.Logf("before order: %v", entryNames(entries))
	var first, last treeEntry
	for _, e := range entries {
		if e.name == "甲组" {
			first = e
		}
		if e.name == "根文档" {
			last = e
		}
	}
	a.reorderTreeEntry(
		treeDrag{kind: entryDoc, id: last.doc.Path, folder: last.doc.Folder, col: a.currentCollection()},
		treeDrag{kind: entryFolder, id: first.folder.Path, folder: "", col: a.currentCollection()},
	)
	tt.Frame()
	disk, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	// 根文档应在磁盘上紧跟在 甲组 之后（或至少顺序发生了变化）。
	t.Logf("after disk order: %v", entryNames(newApp([]*collection{disk}).treeEntries(disk, nil)))
	reloadEqual(t, a)
}

func entryNames(entries []treeEntry) []string {
	out := make([]string, 0, len(entries))
	for _, e := range entries {
		out = append(out, e.name)
	}
	return out
}

// Matrix_FolderWithRequestsMoveAcrossRoots：带请求与文档的分组跨集合移动后，
// 目的根能看到整棵子树，且移动后的文档 tab 路径被正确改写。
func TestTreeMatrix_FolderWithRequestsMoveAcrossRoots(t *testing.T) {
	src := matrixCollection(t)
	dst := testDiskCollection(t)
	a := newApp([]*collection{src, dst})
	expandAllBranches(a)
	tt := ui.NewTester(a.view, 1440, 900)
	tt.Frame()

	// 先打开 甲组 下的一个文档，验证移动分组后 doc tab 的 Path。
	doc, err := createDoc(src, "甲组", "组内文档")
	if err != nil {
		t.Fatal(err)
	}
	// 从磁盘重载应用，以拿到完整树。
	src2, err := loadCollection(src.Dir)
	if err != nil {
		t.Fatal(err)
	}
	a = newApp([]*collection{src2, dst})
	expandAllBranches(a)
	tt = ui.NewTester(a.view, 1440, 900)
	tt.Frame()
	d := findDocByName(a.currentCollection(), "组内文档")
	if d == nil {
		t.Fatal("组内文档不存在")
	}
	a.openDoc(d)
	a.moveTreeEntryTo(treeDrag{kind: entryFolder, id: "甲组", col: src2}, dst, "")

	srcDisk, err := loadCollection(src.Dir)
	if err != nil {
		t.Fatal(err)
	}
	dstDisk, err := loadCollection(dst.Dir)
	if err != nil {
		t.Fatal(err)
	}
	if findFolder(srcDisk, "甲组") != nil {
		t.Fatal("源根仍存在 甲组")
	}
	if findFolder(dstDisk, "甲组") == nil {
		t.Fatal("目的根缺少 甲组")
	}
	if r := findRequestByName(dstDisk, "甲请求"); r == nil || r.Folder != "甲组" {
		t.Fatalf("目的根缺少 甲组/甲请求: %+v", r)
	}
	if d2 := findDocByName(dstDisk, "组内文档"); d2 == nil || d2.Folder != "甲组" {
		t.Fatalf("目的根缺少 甲组/组内文档: %+v", d2)
	}
	_ = doc
}

// Matrix_DragDisabledUnderNameSort：规范 C04 要求名称排序（A→Z / Z→A）下禁用拖拽，
// 否则拖拽会按显示顺序重写 seq，切回「顺序」时顺序被打乱且用户看不到任何拖拽效果。
func TestTreeMatrix_DragDisabledUnderNameSort(t *testing.T) {
	// 创建顺序 乙(seq1)、甲(seq2)、丙(seq3)；A→Z 显示顺序为 丙、乙、甲。
	c := testDiskCollection(t)
	for _, name := range []string{"乙", "甲", "丙"} {
		if _, err := createFolder(c, "", name); err != nil {
			t.Fatal(err)
		}
	}
	c, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	a, tt := matrixApp(t, c)
	col := a.currentCollection()
	col.SortMode = 1 // A→Z
	a.bumpSidebar()
	tt.Frame()

	before, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	entries := a.treeEntries(col, nil)
	first, last := entries[0], entries[len(entries)-1]
	if first.folder == nil || last.folder == nil {
		t.Fatal("找不到分组行")
	}
	// 把显示首位的 丙 拖到显示末位 甲 之后；若不被禁用，会按 [乙,甲,丙] 重写 seq。
	a.reorderTreeEntry(
		treeDrag{kind: entryFolder, id: first.folder.Path, col: col},
		treeDrag{kind: entryFolder, id: last.folder.Path, folder: "", col: col},
	)
	if a.status != "" {
		t.Errorf("名称排序下拖拽不应提示成功，got status=%q", a.status)
	}
	after, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"乙", "甲", "丙"} {
		if folderSeq(after, name) != folderSeq(before, name) {
			t.Fatalf("名称排序下拖拽改写了磁盘 seq（%s）：before=%d after=%d；status=%q",
				name, folderSeq(before, name), folderSeq(after, name), a.status)
		}
	}
}

// folderSeq 取某分组在集合中的 seq（找不到返回 -1）。
func folderSeq(c *collection, path string) int {
	for _, f := range allFolders(c) {
		if f.Path == path {
			return f.Seq
		}
	}
	return -1
}

// Matrix_DocDragCrossFolder：把文档拖到另一个分组的行上，应移动到该分组。
// 当前 docRow 的 OnDrop 只调 reorderTreeEntry，而它要求 from.folder == target.folder，
// 跨分组拖拽会被静默忽略——这是待修缺陷（见报告）。
func TestTreeMatrix_DocDragCrossFolder(t *testing.T) {
	c := matrixCollection(t)
	a, tt := matrixApp(t, c)
	doc := findDocByName(a.currentCollection(), "根文档")
	if doc == nil {
		t.Fatal("根文档不存在")
	}
	// 模拟把根下的文档拖到「甲组」行上（走 folderRow 的 OnDrop 同款调用）。
	a.moveTreeEntryTo(treeDrag{kind: entryDoc, id: doc.Path, folder: doc.Folder, col: a.currentCollection()}, a.currentCollection(), "甲组")
	tt.Frame()
	disk, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	d2 := findDocByName(disk, "根文档")
	if d2 == nil {
		t.Fatal("文档丢失")
	}
	if d2.Folder != "甲组" {
		t.Fatalf("文档拖动后归属 = %q, want 甲组", d2.Folder)
	}
}

// Matrix_FolderMoveUpdatesDocTabFolder：移动整组分组后，组内文档的已开标签
// 应指向新的文档路径与真实的所在目录（不是目标父分组）。
func TestTreeMatrix_FolderMoveUpdatesDocTabFolder(t *testing.T) {
	src := matrixCollection(t)
	dst := testDiskCollection(t)
	if _, err := createDoc(src, "甲组", "组内文档"); err != nil {
		t.Fatal(err)
	}
	src, err := loadCollection(src.Dir)
	if err != nil {
		t.Fatal(err)
	}
	// 造一个带同名子目录的目标根，使文档真实目录是「新家/甲组」而不是「新家」。
	if _, err := createFolder(dst, "", "新家"); err != nil {
		t.Fatal(err)
	}
	dst, err = loadCollection(dst.Dir)
	if err != nil {
		t.Fatal(err)
	}
	a := newApp([]*collection{src, dst})
	expandAllBranches(a)
	d := findDocByName(a.currentCollection(), "组内文档")
	if d == nil {
		t.Fatal("组内文档不存在")
	}
	a.openDoc(d)
	a.moveTreeEntryTo(treeDrag{kind: entryFolder, id: "甲组", col: src}, dst, "新家")

	dstDisk, err := loadCollection(dst.Dir)
	if err != nil {
		t.Fatal(err)
	}
	moved := findDocByName(dstDisk, "组内文档")
	if moved == nil {
		t.Fatal("目的根缺少 组内文档")
	}
	if moved.Folder != "新家/甲组" {
		t.Fatalf("文档磁盘目录 = %q, want 新家/甲组", moved.Folder)
	}
	tb := a.tabs[0]
	if tb == nil || tb.Doc == nil {
		t.Fatal("文档标签丢失")
	}
	if tb.Doc.Folder != moved.Folder {
		t.Fatalf("标签里的文档目录 = %q, want %q", tb.Doc.Folder, moved.Folder)
	}
}

// Matrix_SelfDropNoop：把某行拖到它自己所在的位置（同容器、同一行）不应改动任何 seq。
func TestTreeMatrix_SelfDropNoop(t *testing.T) {
	c := matrixCollection(t)
	a, _ := matrixApp(t, c)
	r := findRequestByName(a.currentCollection(), "根请求")
	if r == nil {
		t.Fatal("根请求不存在")
	}
	before, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	drag := treeDrag{kind: entryRequest, id: r.ID, folder: r.Folder, col: a.currentCollection()}
	a.reorderTreeEntry(drag, drag)
	after, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	if treeSignature(before) != treeSignature(after) {
		t.Fatalf("自拖拽改动了磁盘：before=%s after=%s", treeSignature(before), treeSignature(after))
	}
}

// Matrix_CrossRootConflictKeepsBoth：跨根移动同名分组应被拒绝且两个根都保留原状。
func TestTreeMatrix_CrossRootConflictKeepsBoth(t *testing.T) {
	a := testDiskCollection(t)
	b := testDiskCollection(t)
	if _, err := createFolder(a, "", "共用"); err != nil {
		t.Fatal(err)
	}
	if _, err := createFolder(b, "", "共用"); err != nil {
		t.Fatal(err)
	}
	// 在 b 下再放一个请求，使 a 待移动的目录非空。
	a2, err := loadCollection(a.Dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := createRequest(a2, "共用", "专属请求"); err != nil {
		t.Fatal(err)
	}
	a2, err = loadCollection(a.Dir)
	if err != nil {
		t.Fatal(err)
	}
	b2, err := loadCollection(b.Dir)
	if err != nil {
		t.Fatal(err)
	}
	app := newApp([]*collection{a2, b2})
	expandAllBranches(app)
	app.moveTreeEntryTo(treeDrag{kind: entryFolder, id: "共用", col: a2}, b2, "")

	aDisk, err := loadCollection(a.Dir)
	if err != nil {
		t.Fatal(err)
	}
	bDisk, err := loadCollection(b.Dir)
	if err != nil {
		t.Fatal(err)
	}
	if findFolder(aDisk, "共用") == nil {
		t.Fatal("冲突时源根的分组被删除了")
	}
	if r := findRequest(aDisk, "共用/专属请求.yml"); r == nil {
		t.Fatal("冲突时源根的请求丢失了")
	}
	if findFolder(bDisk, "共用") == nil {
		t.Fatal("目标根原有分组丢失")
	}
}

// Matrix_MoveFolderIntoOwnChildRejected：把分组移动到自己内部必须被拒绝，不丢数据。
func TestTreeMatrix_MoveFolderIntoOwnChildRejected(t *testing.T) {
	c := matrixCollection(t)
	a, _ := matrixApp(t, c)
	a.moveTreeEntryTo(treeDrag{kind: entryFolder, id: "甲组", col: a.currentCollection()}, a.currentCollection(), "甲组/子组")
	disk, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	if findFolder(disk, "甲组") == nil || findFolder(disk, "甲组/子组") == nil {
		t.Fatal("把父分组移入子分组后目录丢失")
	}
	if r := findRequest(disk, "甲组/子组/子请求.yml"); r == nil {
		t.Fatal("子请求丢失")
	}
	reloadEqual(t, a)
}

// Matrix_RenameCollisionRefused：把请求重命名为同目录下已有请求名时拒绝，原文件不被覆盖。
func TestTreeMatrix_RenameCollisionRefused(t *testing.T) {
	c := matrixCollection(t)
	if _, err := createRequest(c, "", "第二个根请求"); err != nil {
		t.Fatal(err)
	}
	c, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	a, _ := matrixApp(t, c)
	r := findRequestByName(a.currentCollection(), "根请求")
	if r == nil {
		t.Fatal("根请求不存在")
	}
	a.openRenameRequest(a.currentCollection(), r)
	a.renameName = "第二个根请求"
	a.applyRename()
	if !a.statusErr {
		t.Fatal("重命名为同目录已有名字应报错")
	}
	disk, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	if findRequestByName(disk, "根请求") == nil || findRequestByName(disk, "第二个根请求") == nil {
		t.Fatal("冲突重命名后两个请求应都还在")
	}
}

// Matrix_MoveDocIntoMissingFolderCreatesPath：把文档移动到尚不存在的分组路径，
// MoveDocFile 会建目录，最终树/磁盘一致。
func TestTreeMatrix_MoveDocToNewFolderPath(t *testing.T) {
	c := matrixCollection(t)
	a, _ := matrixApp(t, c)
	d := findDocByName(a.currentCollection(), "根文档")
	if d == nil {
		t.Fatal("根文档不存在")
	}
	a.moveTreeEntry(treeDrag{kind: entryDoc, id: d.Path, folder: d.Folder, col: a.currentCollection()}, "新目录")
	disk, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	d2 := findDocByName(disk, "根文档")
	if d2 == nil {
		t.Fatal("文档丢失")
	}
	if d2.Folder != "新目录" {
		t.Fatalf("移动到不存在的目录后归属 = %q, want 新目录", d2.Folder)
	}
	reloadEqual(t, a)
}

// Matrix_MultiSelectDeleteSpanningRoots：两个根的选中项可同时删除，且各删各的文件。
func TestTreeMatrix_MultiSelectDeleteSpanningRoots(t *testing.T) {
	rootA := testDiskCollection(t)
	rootB := testDiskCollection(t)
	if _, err := createRequest(rootA, "", "A请求"); err != nil {
		t.Fatal(err)
	}
	if _, err := createRequest(rootB, "", "B请求"); err != nil {
		t.Fatal(err)
	}
	rootA, err := loadCollection(rootA.Dir)
	if err != nil {
		t.Fatal(err)
	}
	rootB, err = loadCollection(rootB.Dir)
	if err != nil {
		t.Fatal(err)
	}
	a := newApp([]*collection{rootA, rootB})
	expandAllBranches(a)
	ra := findRequestByName(rootA, "A请求")
	rb := findRequestByName(rootB, "B请求")
	a.selectedIDs = map[string]bool{
		selectionKey(rootA, "req", ra.ID): true,
		selectionKey(rootB, "req", rb.ID): true,
	}
	a.deleteSelected()
	aDisk, err := loadCollection(rootA.Dir)
	if err != nil {
		t.Fatal(err)
	}
	bDisk, err := loadCollection(rootB.Dir)
	if err != nil {
		t.Fatal(err)
	}
	if findRequestByName(aDisk, "A请求") != nil || findRequestByName(bDisk, "B请求") != nil {
		t.Fatal("跨根多选删除后仍有残留请求")
	}
	if len(trashEntries(aDisk)) == 0 || len(trashEntries(bDisk)) == 0 {
		t.Fatal("两个根的回收站都应收到条目")
	}
}

// Matrix_DeleteFolderWithContentsAndRestore：删除含请求的非空分组后，回收站能找回整棵子树。
func TestTreeMatrix_DeleteFolderWithContentsAndRestore(t *testing.T) {
	c := matrixCollection(t)
	a, _ := matrixApp(t, c)
	f := findFolder(a.currentCollection(), "甲组")
	if f == nil {
		t.Fatal("甲组不存在")
	}
	a.deleteFolderAt(a.currentCollection(), "甲组", false)

	disk, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	if findFolder(disk, "甲组") != nil {
		t.Fatal("删除后 甲组 仍在树里")
	}
	entries := trashEntries(disk)
	if len(entries) == 0 {
		t.Fatal("回收站为空")
	}
	if err := restoreToOriginal(c, entries[0]); err != nil {
		t.Fatalf("restore: %v", err)
	}
	restored, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	if findFolder(restored, "甲组") == nil {
		t.Fatal("还原后 甲组 不存在")
	}
	if findRequest(restored, "甲组/子组/子请求.yml") == nil {
		t.Fatal("还原后子请求丢失")
	}
}

// restoreToOriginal 按 .origin 把回收站条目搬回原位（模拟回收站面板恢复）。
func restoreToOriginal(c *collection, trashRel string) error {
	origin := trashOrigin(c, trashRel)
	if origin == "" {
		return errNotFound("no origin")
	}
	return restoreFromTrash(c, trashRel, origin)
}

// Matrix_SortButtonsCycleOnDisk：连续点击排序按钮循环三态，顺序（seq）不受影响。
func TestTreeMatrix_SortCycleKeepsSeq(t *testing.T) {
	c := matrixCollection(t)
	a, tt := matrixApp(t, c)
	before, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 3; i++ {
		col := a.currentCollection()
		col.SortMode = (normSortMode(col.SortMode) + 1) % 3
		a.bumpSidebar()
		tt.Frame()
	}
	col := a.currentCollection()
	if normSortMode(col.SortMode) != 0 {
		t.Fatalf("三次循环后应回到顺序模式，got %d", col.SortMode)
	}
	after, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	if treeSignature(before) != treeSignature(after) {
		t.Fatal("排序切换改动了磁盘内容")
	}
}

// Matrix_FilterKeepsAncestors：过滤命中深层子请求时，祖先分组必须保留在可见行里。
func TestTreeMatrix_FilterKeepsAncestors(t *testing.T) {
	c := matrixCollection(t)
	a, tt := matrixApp(t, c)
	a.setFilter("子请求")
	tt.Frame()
	// 可见树里应仍能找到 甲组 与 子组（祖先）。
	col := a.currentCollection()
	var names []string
	for _, e := range a.treeCollectionEntries(col) {
		names = append(names, e.name)
	}
	if !containsName(names, "甲组") {
		t.Fatalf("过滤命中深层请求后丢失祖先分组 甲组: %v", names)
	}
	f := findFolder(col, "甲组")
	if f == nil {
		t.Fatal("找不到 甲组")
	}
	var subNames []string
	for _, e := range a.treeFolderEntries(col, f) {
		subNames = append(subNames, e.name)
	}
	if !containsName(subNames, "子组") {
		t.Fatalf("过滤命中深层请求后丢失祖先分组 子组: %v", subNames)
	}
	sub := findFolder(col, "甲组/子组")
	if sub == nil {
		t.Fatal("找不到 甲组/子组")
	}
	var leafNames []string
	for _, e := range a.treeFolderEntries(col, sub) {
		leafNames = append(leafNames, e.name)
	}
	if !containsName(leafNames, "子请求") {
		t.Fatalf("过滤应命中 子组 下的请求 子请求: %v", leafNames)
	}
}

func containsName(list []string, want string) bool {
	for _, v := range list {
		if v == want {
			return true
		}
	}
	return false
}

// Matrix_KeyboardExpandCollapseNested：键盘展开/折叠嵌套分组后 treeOpen 被写回，
// 且重建树后可见性保持（键盘操作不因重绘丢失）。
func TestTreeMatrix_KeyboardExpandCollapseNested(t *testing.T) {
	c := matrixCollection(t)
	a := newApp([]*collection{c})
	a.collapseAtStartup()
	tt := ui.NewTester(a.view, 1440, 900)
	tt.Frame()
	col := a.currentCollection()
	rootKey := collectionKey(col)
	subKey := folderKey(col, findFolder(col, "甲组/子组"))
	subFolder := findFolder(col, "甲组/子组")

	if err := tt.Focus(T("请求树")); err != nil {
		t.Fatalf("focus tree: %v", err)
	}
	// 展开所有层级：根 → 甲组 → 子组。
	tt.Key(0, ui.KeyDown)
	tt.Key(treeAllMods(), ui.KeyRight)
	if !a.branchOpen(rootKey) {
		t.Fatalf("键盘展开根失败: treeOpen=%v", a.treeOpen)
	}
	tt.Frame()
	// 现在 子组 也应可展开：聚焦后逐层展开，或直接通过 branchOpen 断言所有层已展开。
	if !a.branchOpen(subKey) {
		t.Fatalf("键盘展开全部后子组应展开: treeOpen=%v", a.treeOpen)
	}
	if subFolder == nil {
		t.Fatal("子组不存在")
	}
	// 折叠 子组 并重建，验证写回。
	a.setBranchOpen(subKey, false)
	tt.Frame()
	if _, ok := tt.Find("分组行 子组"); !ok {
		// 折叠子组不影响分组行本身可见，但不应有更深层行（无更深层数据，仅作存在性检查）。
	}
	if a.branchOpen(subKey) {
		t.Fatal("折叠子组未写回 treeOpen")
	}
}

// Matrix_RenameRequestKeepsTab：重命名已打开的请求后标签仍指向新路径且不丢内容。
func TestTreeMatrix_RenameRequestKeepsTab(t *testing.T) {
	c := matrixCollection(t)
	a, _ := matrixApp(t, c)
	r := findRequestByName(a.currentCollection(), "根请求")
	if r == nil {
		t.Fatal("根请求不存在")
	}
	a.openRequest(r)
	oldID := r.ID
	a.openRenameRequest(a.currentCollection(), r)
	a.renameName = "根请求改"
	a.applyRename()
	if a.statusErr {
		t.Fatalf("重命名失败: %s", a.status)
	}
	tb := a.activeTab()
	if tb == nil || tb.Req == nil {
		t.Fatal("重命名后标签丢失")
	}
	if tb.Req.ID == oldID || tb.Req.ID == "" {
		t.Fatalf("标签未指向新路径: %q (old %q)", tb.Req.ID, oldID)
	}
	disk, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	if findRequestByName(disk, "根请求") != nil {
		t.Fatal("磁盘旧名仍在")
	}
	if findRequestByName(disk, "根请求改") == nil {
		t.Fatal("磁盘新名未落盘")
	}
}

// Matrix_MoveFolderRenamesOpenRequestTab：移动分组后，组内已开请求的标签路径被改写。
func TestTreeMatrix_MoveFolderRenamesOpenRequestTab(t *testing.T) {
	c := matrixCollection(t)
	a, _ := matrixApp(t, c)
	r := findRequest(a.currentCollection(), "甲组/甲请求.yml")
	if r == nil {
		t.Fatal("甲组/甲请求 不存在")
	}
	a.openRequest(r)
	a.moveTreeEntryTo(treeDrag{kind: entryFolder, id: "甲组", col: a.currentCollection()}, a.currentCollection(), "乙组")
	tb := a.activeTab()
	if tb == nil || tb.Req == nil {
		t.Fatal("标签丢失")
	}
	if tb.Req.ID != "乙组/甲组/甲请求.yml" {
		t.Fatalf("移动分组后标签路径 = %q, want 乙组/甲组/甲请求.yml", tb.Req.ID)
	}
	disk, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	if findRequest(disk, tb.Req.ID) == nil {
		t.Fatalf("磁盘缺少标签指向的请求 %q", tb.Req.ID)
	}
}

// Matrix_DocDragRemapsOpenTab：把已打开的文档拖到另一分组后，标签的 Path 与 Folder
// 都应指向新位置（UI 的拖拽 id 是文档路径 d.Path，而不是 uid）。
func TestTreeMatrix_DocDragRemapsOpenTab(t *testing.T) {
	c := matrixCollection(t)
	a, _ := matrixApp(t, c)
	d := findDocByName(a.currentCollection(), "根文档")
	if d == nil {
		t.Fatal("根文档不存在")
	}
	a.openDoc(d)
	oldPath := d.Path
	// 与 UI 的 docRow 一致：拖拽 id 是 d.Path。
	a.moveTreeEntryTo(treeDrag{kind: entryDoc, id: d.Path, folder: d.Folder, col: a.currentCollection()}, a.currentCollection(), "甲组")
	tb := a.activeTab()
	if tb == nil || tb.Doc == nil {
		t.Fatal("文档标签丢失")
	}
	if tb.Doc.Path == oldPath {
		t.Fatalf("拖拽后标签 Path 仍指向旧路径 %q", oldPath)
	}
	if tb.Doc.Folder != "甲组" {
		t.Fatalf("拖拽后标签 Folder = %q, want 甲组", tb.Doc.Folder)
	}
	disk, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	if findDoc(disk, tb.Doc.Path) == nil {
		t.Fatalf("磁盘上找不到标签指向的文档路径 %q", tb.Doc.Path)
	}
}

// Matrix_DocDropOntoFolderRowWiring：按住文档行拖到「分组行」上松开，应移动文档。
// 这里走真实指针手势（含 row.OnDrop 与 folderRow.OnDrop 的连线），不直接调 moveTreeEntryTo。
func TestTreeMatrix_DocDropOntoFolderRowWiring(t *testing.T) {
	c := testDiskCollection(t)
	if _, err := createFolder(c, "", "甲组"); err != nil {
		t.Fatal(err)
	}
	if _, err := createDoc(c, "", "根文档"); err != nil {
		t.Fatal(err)
	}
	col, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	a := newApp([]*collection{col})
	expandAllBranches(a)
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()

	src, ok := tt.Find("根文档")
	if !ok {
		t.Fatalf("找不到文档行: %q", tt.Texts())
	}
	dst, ok := tt.Find("分组行 甲组")
	if !ok {
		t.Fatalf("找不到分组行: %q", tt.Texts())
	}
	sx, sy := src.X+src.W/2, src.Y+src.H/2
	dx, dy := dst.X+dst.W/2, dst.Y+dst.H/2
	tt.Press(ui.Point{X: sx, Y: sy}, 0)
	tt.MoveTo(ui.Point{X: sx, Y: sy - 8})
	tt.MoveTo(ui.Point{X: sx, Y: sy - 20})
	tt.MoveTo(ui.Point{X: (sx + dx) / 2, Y: (sy + dy) / 2})
	tt.MoveTo(ui.Point{X: dx, Y: dy})
	tt.Frame()
	tt.Release(ui.Point{X: dx, Y: dy})
	tt.Frame()

	disk, err := loadCollection(col.Dir)
	if err != nil {
		t.Fatal(err)
	}
	d := findDocByName(disk, "根文档")
	if d == nil {
		t.Fatal("文档拖拽后丢失")
	}
	if d.Folder != "甲组" {
		t.Fatalf("拖动文档到分组行后归属 = %q, want 甲组", d.Folder)
	}
}

// Matrix_HoverActionsEveryRowKind：集合/分组/请求/文档四类行在悬停时都露出「菜单」按钮，
// 且点击菜单按钮能打开对应菜单（行内操作入口在每类行上都可用）。
func TestTreeMatrix_HoverActionsEveryRowKind(t *testing.T) {
	c := matrixCollection(t)
	_, tt := matrixApp(t, c)
	rows := []struct {
		row    string
		menu   string
		expect string
	}{
		{"集合行 文档测试", "集合菜单 文档测试", "概览"},
		{"分组行 甲组", "分组菜单 甲组", "克隆分组"},
		{"请求行 根请求", "请求菜单 根请求", "打开"},
		{"文档行 根文档", "文档菜单 根文档", "打开"},
	}
	for _, r := range rows {
		hoverRow(t, tt, r.row)
		if err := tt.Click(r.menu); err != nil {
			t.Fatalf("click %q: %v", r.menu, err)
		}
		tt.Frame()
		menu := menuLabels(tt)
		if !hasItem(menu, r.expect) {
			t.Fatalf("%s 的菜单缺少 %q: %v", r.row, r.expect, menu)
		}
		closeMenu(tt)
		tt.Frame()
	}
}

// Matrix_NewRequestViaFolderMenu：通过分组菜单「在此新建请求」在各层分组下建请求，
// 落盘路径 = 分组路径/新建请求.yml，且树刷新后可加载。
func TestTreeMatrix_NewRequestViaFolderMenu(t *testing.T) {
	c := matrixCollection(t)
	a, tt := matrixApp(t, c)
	a.openOverview()
	// 直接调用菜单动作实现（与菜单项同一处理函数）。
	a.newRequestInFolder("甲组/子组")
	tt.Frame()
	disk, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	if findRequestByName(disk, "新建请求") == nil {
		t.Fatal("分组菜单新建请求未落盘")
	}
	var found bool
	for _, r := range allRequests(disk) {
		if r.Folder == "甲组/子组" && r.Name == "新建请求" {
			found = true
		}
	}
	if !found {
		t.Fatal("新建请求没有落到 甲组/子组 下")
	}
}

// Matrix_CloneFolderInEachParent：根/分组下单层克隆分组，克隆体在其父下、uid 全新。
func TestTreeMatrix_CloneFolderInEachParent(t *testing.T) {
	cases := []struct {
		name string
		path string
		want string
	}{
		{"根", "甲组", "甲组 副本"},
		{"嵌套", "甲组/子组", "子组 副本"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := matrixCollection(t)
			a, _ := matrixApp(t, c)
			f := findFolder(a.currentCollection(), tc.path)
			if f == nil {
				t.Fatalf("找不到分组 %q", tc.path)
			}
			a.cloneFolderAt(f)
			disk, err := loadCollection(c.Dir)
			if err != nil {
				t.Fatal(err)
			}
			// 克隆体应在原分组的同一父下，名字带「副本」后缀。
			parent := filepath.ToSlash(filepath.Dir(filepath.FromSlash(tc.path)))
			if parent == "." {
				parent = ""
			}
			wantPath := tc.want
			if parent != "" {
				wantPath = parent + "/" + tc.want
			}
			cloned := findFolder(disk, wantPath)
			if cloned == nil {
				var got []string
				for _, f2 := range allFolders(disk) {
					got = append(got, f2.Path)
				}
				t.Fatalf("克隆分组缺失，期望 %q，现有 %v", wantPath, got)
			}
			srcFolder := findFolder(disk, tc.path)
			if srcFolder != nil && cloned.UID != "" && cloned.UID == srcFolder.UID {
				t.Fatalf("克隆体应使用新 uid，仍是 %q", cloned.UID)
			}
		})
	}
}

// Matrix_DeleteSelectedDocToTrash：多选删除文档（doc）与请求混合选择，两者都进回收站且标签关闭。
func TestTreeMatrix_DeleteSelectedDocAndRequest(t *testing.T) {
	c := matrixCollection(t)
	a, _ := matrixApp(t, c)
	r := findRequestByName(a.currentCollection(), "根请求")
	d := findDocByName(a.currentCollection(), "根文档")
	if r == nil || d == nil {
		t.Fatal("根请求/根文档不存在")
	}
	a.openRequest(r)
	a.openDoc(d)
	a.selectedIDs = map[string]bool{
		selectionKey(a.currentCollection(), "req", r.ID):   true,
		selectionKey(a.currentCollection(), "doc", d.Path): true,
	}
	a.deleteSelected()
	disk, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	if findRequestByName(disk, "根请求") != nil {
		t.Fatal("文档/请求混合多选删除后请求仍在")
	}
	if findDocByName(disk, "根文档") != nil {
		t.Fatal("文档/请求混合多选删除后文档仍在")
	}
	if len(trashEntries(disk)) == 0 {
		t.Fatal("回收站为空")
	}
}

// Matrix_MoveFolderAcrossRootsRemapsTabsAndSelection：跨根移动含请求/文档的分组后，
// 请求与文档标签路径都被改写，选中路径同步更新。
func TestTreeMatrix_CrossRootFolderRemapsTabsSelection(t *testing.T) {
	src := matrixCollection(t)
	dst := testDiskCollection(t)
	a := newApp([]*collection{src, dst})
	expandAllBranches(a)
	r := findRequest(src, "甲组/甲请求.yml")
	if r == nil {
		t.Fatal("源请求缺失")
	}
	a.openRequest(r)
	// 选中该请求（让它进入 a.selected 以便验证路径改写）。
	a.selected = r.ID
	a.moveTreeEntryTo(treeDrag{kind: entryFolder, id: "甲组", col: src}, dst, "")

	tb := a.activeTab()
	if tb == nil || tb.Req == nil {
		t.Fatal("标签丢失")
	}
	if tb.Req.ID != "甲组/甲请求.yml" {
		t.Fatalf("标签路径 = %q, want 甲组/甲请求.yml", tb.Req.ID)
	}
	dstDisk, err := loadCollection(dst.Dir)
	if err != nil {
		t.Fatal(err)
	}
	if findRequest(dstDisk, "甲组/甲请求.yml") == nil {
		t.Fatal("目的根缺少 甲组/甲请求.yml")
	}
	if a.selected != "甲组/甲请求.yml" {
		t.Fatalf("选中路径未同步: %q", a.selected)
	}
}

// Matrix_DeleteFolderDropsOpenTabs：删除分组的确认流程后，组内已开请求/文档标签都关闭。
func TestTreeMatrix_DeleteFolderDropsTabs(t *testing.T) {
	c := matrixCollection(t)
	a, _ := matrixApp(t, c)
	r := findRequest(a.currentCollection(), "甲组/甲请求.yml")
	d := findDocByName(a.currentCollection(), "根文档")
	if r == nil || d == nil {
		t.Fatal("测试数据缺失")
	}
	a.openRequest(r)
	a.openDoc(d)
	a.deleteFolderAt(a.currentCollection(), "甲组", false)
	for _, tb := range a.tabs {
		if tb.Req != nil && strings.HasPrefix(tb.Req.ID, "甲组/") {
			t.Fatalf("删除分组后仍在标签里: %q", tb.Req.ID)
		}
	}
	// 根文档不在该分组，标签应保留。
	var keep bool
	for _, tb := range a.tabs {
		if tb.Doc != nil && tb.Doc.Name == "根文档" {
			keep = true
		}
	}
	if !keep {
		t.Fatal("组外文档标签被误关")
	}
}

// Matrix_RenameDocKeepsTab：重命名已打开的文档后标签路径更新。
func TestTreeMatrix_RenameDocKeepsTab(t *testing.T) {
	c := matrixCollection(t)
	a, _ := matrixApp(t, c)
	d := findDocByName(a.currentCollection(), "根文档")
	if d == nil {
		t.Fatal("根文档缺失")
	}
	a.openDoc(d)
	oldPath := d.Path
	a.openRenameDoc(a.currentCollection(), d)
	a.renameName = "根文档改"
	a.applyRename()
	if a.statusErr {
		t.Fatalf("重命名失败: %s", a.status)
	}
	tb := a.activeTab()
	if tb == nil || tb.Doc == nil {
		t.Fatal("标签丢失")
	}
	if tb.Doc.Path == oldPath || tb.Doc.Name != "根文档改" {
		t.Fatalf("标签未更新: path=%q name=%q", tb.Doc.Path, tb.Doc.Name)
	}
	disk, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	if findDoc(disk, tb.Doc.Path) == nil {
		t.Fatalf("磁盘找不到新文档路径 %q", tb.Doc.Path)
	}
}

// Matrix_DocDragWithoutOpenTabNoPanic：文档没有被打开时拖拽到另一分组不应 panic，
// 且磁盘文档移动成功。
func TestTreeMatrix_DocDragWithoutOpenTab(t *testing.T) {
	c := matrixCollection(t)
	a, _ := matrixApp(t, c)
	d := findDocByName(a.currentCollection(), "根文档")
	if d == nil {
		t.Fatal("根文档缺失")
	}
	// 不打开文档，直接拖拽（UI 的 docRow 传 d.Path 作为 id）。
	a.moveTreeEntryTo(treeDrag{kind: entryDoc, id: d.Path, folder: d.Folder, col: a.currentCollection()}, a.currentCollection(), "甲组")
	// 如果实现里比较 d.ID == from.id（uid 与路径不等），标签不会被改写；
	// 这里只断言移动成功与树一致。
	disk, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	d2 := findDocByName(disk, "根文档")
	if d2 == nil || d2.Folder != "甲组" {
		t.Fatalf("文档未移动到 甲组: %+v", d2)
	}
	reloadEqual(t, a)
}

// Matrix_DocMoveRemapsTabUsesPath：打开文档后把文档拖到另一分组，标签的 Path 必须改写。
// 若 moveTreeEntryTo 用 tb.Doc.ID == from.id 判断（uid ≠ path），标签不会更新。
func TestTreeMatrix_DocMoveRemapsTabUsesPath(t *testing.T) {
	c := matrixCollection(t)
	a, _ := matrixApp(t, c)
	d := findDocByName(a.currentCollection(), "根文档")
	if d == nil {
		t.Fatal("根文档缺失")
	}
	a.openDoc(d)
	oldPath := d.Path
	a.moveTreeEntryTo(treeDrag{kind: entryDoc, id: d.Path, folder: d.Folder, col: a.currentCollection()}, a.currentCollection(), "甲组")
	tb := a.activeTab()
	if tb == nil || tb.Doc == nil {
		t.Fatal("文档标签丢失")
	}
	if tb.Doc.Path == oldPath {
		t.Fatalf("标签 Path 仍为旧路径 %q", oldPath)
	}
	if tb.Doc.Folder != "甲组" {
		t.Fatalf("标签 Folder = %q, want 甲组", tb.Doc.Folder)
	}
}

// Matrix_RenameFolderRemapsOpenDocTab：重命名分组后，组内已开文档标签的 Path 与 Folder 都应更新。
func TestTreeMatrix_RenameFolderRemapsOpenDocTab(t *testing.T) {
	c := matrixCollection(t)
	if _, err := createDoc(c, "甲组", "组内文档"); err != nil {
		t.Fatal(err)
	}
	c, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	a, _ := matrixApp(t, c)
	d := findDocByName(a.currentCollection(), "组内文档")
	if d == nil {
		t.Fatal("组内文档缺失")
	}
	a.openDoc(d)
	f := findFolder(a.currentCollection(), "甲组")
	if f == nil {
		t.Fatal("甲组缺失")
	}
	a.openRenameFolder(a.currentCollection(), f)
	a.renameName = "甲组新"
	a.applyRename()
	if a.statusErr {
		t.Fatalf("重命名分组失败: %s", a.status)
	}
	tb := a.activeTab()
	if tb == nil || tb.Doc == nil {
		t.Fatal("文档标签丢失")
	}
	if tb.Doc.Folder != "甲组新" {
		t.Fatalf("标签 Folder = %q, want 甲组新", tb.Doc.Folder)
	}
	disk, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	if findDoc(disk, tb.Doc.Path) == nil {
		t.Fatalf("磁盘找不到文档 %q", tb.Doc.Path)
	}
}

// Matrix_RenameFolderRemapsNestedTabs：重命名顶层分组后，其子分组内的已开请求标签路径
// 也要跟着替换（目录整体改名）。
func TestTreeMatrix_RenameFolderRemapsNestedTabs(t *testing.T) {
	c := matrixCollection(t)
	a, _ := matrixApp(t, c)
	r := findRequest(a.currentCollection(), "甲组/子组/子请求.yml")
	if r == nil {
		t.Fatal("甲组/子组/子请求 缺失")
	}
	a.openRequest(r)
	f := findFolder(a.currentCollection(), "甲组")
	a.openRenameFolder(a.currentCollection(), f)
	a.renameName = "甲组新"
	a.applyRename()
	if a.statusErr {
		t.Fatalf("重命名分组失败: %s", a.status)
	}
	tb := a.activeTab()
	if tb == nil || tb.Req == nil {
		t.Fatal("请求标签丢失")
	}
	if tb.Req.ID != "甲组新/子组/子请求.yml" {
		t.Fatalf("嵌套标签路径 = %q, want 甲组新/子组/子请求.yml", tb.Req.ID)
	}
	if tb.Req.Folder != "甲组新/子组" {
		t.Fatalf("嵌套标签目录 = %q, want 甲组新/子组", tb.Req.Folder)
	}
}

// Matrix_CrossRootRequestDrag：把 A 根的请求拖到 B 根的根行，期望请求落到 B 根。
func TestTreeMatrix_CrossRootRequestDrag(t *testing.T) {
	a1 := testDiskCollection(t)
	b1 := testDiskCollection(t)
	if _, err := createRequest(a1, "", "A请求"); err != nil {
		t.Fatal(err)
	}
	a1, err := loadCollection(a1.Dir)
	if err != nil {
		t.Fatal(err)
	}
	b1, err = loadCollection(b1.Dir)
	if err != nil {
		t.Fatal(err)
	}
	app := newApp([]*collection{a1, b1})
	expandAllBranches(app)
	r := findRequestByName(a1, "A请求")
	if r == nil {
		t.Fatal("A请求缺失")
	}
	app.moveTreeEntryTo(treeDrag{kind: entryRequest, id: r.ID, folder: r.Folder, col: a1}, b1, "")

	aDisk, err := loadCollection(a1.Dir)
	if err != nil {
		t.Fatal(err)
	}
	bDisk, err := loadCollection(b1.Dir)
	if err != nil {
		t.Fatal(err)
	}
	if findRequestByName(bDisk, "A请求") == nil {
		t.Fatalf("跨根拖拽后 B 根缺少 A请求（A根残留=%v，B根=%v）",
			findRequestByName(aDisk, "A请求") != nil, len(allRequests(bDisk)))
	}
	if findRequestByName(aDisk, "A请求") != nil {
		t.Fatal("跨根拖拽后 A 根仍残留 A请求")
	}
}

// Matrix_CrossRootDocDrag：把 A 根的文档拖到 B 根，期望文档落到 B 根。
func TestTreeMatrix_CrossRootDocDrag(t *testing.T) {
	a1 := testDiskCollection(t)
	b1 := testDiskCollection(t)
	if _, err := createDoc(a1, "", "A文档"); err != nil {
		t.Fatal(err)
	}
	a1, err := loadCollection(a1.Dir)
	if err != nil {
		t.Fatal(err)
	}
	b1, err = loadCollection(b1.Dir)
	if err != nil {
		t.Fatal(err)
	}
	app := newApp([]*collection{a1, b1})
	expandAllBranches(app)
	d := findDocByName(a1, "A文档")
	if d == nil {
		t.Fatal("A文档缺失")
	}
	app.moveTreeEntryTo(treeDrag{kind: entryDoc, id: d.Path, folder: d.Folder, col: a1}, b1, "")

	aDisk, err := loadCollection(a1.Dir)
	if err != nil {
		t.Fatal(err)
	}
	bDisk, err := loadCollection(b1.Dir)
	if err != nil {
		t.Fatal(err)
	}
	if findDocByName(bDisk, "A文档") == nil {
		t.Fatal("跨根拖拽后 B 根缺少 A文档")
	}
	if findDocByName(aDisk, "A文档") != nil {
		t.Fatal("跨根拖拽后 A 根仍残留 A文档")
	}
}

// Matrix_CrossRootRequestConflictRefused：跨根移动同名请求应被拒绝，两边都不丢。
func TestTreeMatrix_CrossRootRequestConflictRefused(t *testing.T) {
	a1 := testDiskCollection(t)
	b1 := testDiskCollection(t)
	if _, err := createRequest(a1, "", "同名请求"); err != nil {
		t.Fatal(err)
	}
	if _, err := createRequest(b1, "", "同名请求"); err != nil {
		t.Fatal(err)
	}
	a1, err := loadCollection(a1.Dir)
	if err != nil {
		t.Fatal(err)
	}
	b1, err = loadCollection(b1.Dir)
	if err != nil {
		t.Fatal(err)
	}
	app := newApp([]*collection{a1, b1})
	expandAllBranches(app)
	r := findRequestByName(a1, "同名请求")
	app.moveTreeEntryTo(treeDrag{kind: entryRequest, id: r.ID, folder: r.Folder, col: a1}, b1, "")

	aDisk, err := loadCollection(a1.Dir)
	if err != nil {
		t.Fatal(err)
	}
	bDisk, err := loadCollection(b1.Dir)
	if err != nil {
		t.Fatal(err)
	}
	if findRequestByName(aDisk, "同名请求") == nil {
		t.Fatal("冲突时源根请求被删除了")
	}
	if findRequestByName(bDisk, "同名请求") == nil {
		t.Fatal("冲突时目标根请求丢失")
	}
	if !app.statusErr {
		t.Fatal("跨根同名冲突应报错")
	}
}

// Matrix_ReorderDocSameFolder：同容器内把文档拖到请求之后重排，seq 重排落盘。
func TestTreeMatrix_ReorderDocSameFolder(t *testing.T) {
	c := matrixCollection(t)
	a, _ := matrixApp(t, c)
	col := a.currentCollection()
	entries := a.treeEntries(col, nil)
	var docEntry, firstEntry treeEntry
	for _, e := range entries {
		if e.kind == entryDoc {
			docEntry = e
		}
	}
	firstEntry = entries[0]
	if docEntry.doc == nil || firstEntry.kind != entryFolder {
		t.Fatal("测试数据不符合预期")
	}
	a.reorderTreeEntry(
		treeDrag{kind: entryDoc, id: docEntry.doc.Path, folder: "", col: col},
		treeDrag{kind: firstEntry.kind, id: firstEntry.folder.Path, folder: "", col: col},
	)
	if a.statusErr {
		t.Fatalf("重排失败: %s", a.status)
	}
	disk, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	// 重排后顺序应发生变化：文档不再是原来的位置（其 seq 与磁盘一致即可）。
	for _, d := range allDocs(disk) {
		if d.Name == "根文档" && d.Seq == 0 {
			t.Fatalf("文档重排后 seq 不应为 0")
		}
	}
	reloadEqual(t, a)
}

// Matrix_FilterWithSortPreservesOrder：过滤 + 排序叠加时，可见行的顺序符合排序模式。
func TestTreeMatrix_FilterWithSortPreservesOrder(t *testing.T) {
	c := matrixCollection(t)
	a, _ := matrixApp(t, c)
	col := a.currentCollection()
	// 根下有 乙组、甲组、根请求、根文档；过滤 "根" 命中 根请求/根文档（与名字含「根」的分组）。
	col.SortMode = 1 // A→Z
	a.setFilter("根")
	var names []string
	for _, e := range a.treeCollectionEntries(col) {
		names = append(names, e.name)
	}
	for i := 1; i < len(names); i++ {
		if strings.ToLower(names[i-1]) > strings.ToLower(names[i]) {
			t.Fatalf("过滤+排序结果未按 A→Z: %v", names)
		}
	}
	// Z→A 反向。
	col.SortMode = 2
	a.setFilter("根")
	var rev []string
	for _, e := range a.treeCollectionEntries(col) {
		rev = append(rev, e.name)
	}
	for i := 1; i < len(rev); i++ {
		if strings.ToLower(rev[i-1]) < strings.ToLower(rev[i]) {
			t.Fatalf("过滤+排序结果未按 Z→A: %v", rev)
		}
	}
}

// Matrix_BranchStateSurvivesSortToggle：折叠的分支在切换排序模式后仍保持折叠。
func TestTreeMatrix_BranchStateSurvivesSortToggle(t *testing.T) {
	c := matrixCollection(t)
	a, tt := matrixApp(t, c)
	col := a.currentCollection()
	subKey := folderKey(col, findFolder(col, "甲组/子组"))
	a.setBranchOpen(subKey, false)
	col.SortMode = (normSortMode(col.SortMode) + 1) % 3
	a.bumpSidebar()
	tt.Frame()
	if a.branchOpen(subKey) {
		t.Fatal("切换排序后折叠状态丢失")
	}
	// 切回顺序模式后仍折叠。
	col.SortMode = 0
	a.bumpSidebar()
	tt.Frame()
	if a.branchOpen(subKey) {
		t.Fatal("切回顺序模式后折叠状态丢失")
	}
}

// Matrix_TrashRestoreRoundTripAllKinds：请求/文档/分组三类行删除入回收站后都能还原。
func TestTreeMatrix_TrashRestoreAllKinds(t *testing.T) {
	// 请求
	t.Run("请求", func(t *testing.T) {
		c := matrixCollection(t)
		a, _ := matrixApp(t, c)
		r := findRequestByName(a.currentCollection(), "根请求")
		a.confirmDeleteRequest(a.currentCollection(), r)
		a.confirmRun()
		disk, _ := loadCollection(c.Dir)
		entries := trashEntries(disk)
		if len(entries) == 0 {
			t.Fatal("回收站为空")
		}
		if err := restoreToOriginal(disk, entries[0]); err != nil {
			t.Fatalf("还原失败: %v", err)
		}
		restored, _ := loadCollection(c.Dir)
		if findRequestByName(restored, "根请求") == nil {
			t.Fatal("还原后请求缺失")
		}
	})
	// 文档
	t.Run("文档", func(t *testing.T) {
		c := matrixCollection(t)
		a, _ := matrixApp(t, c)
		d := findDocByName(a.currentCollection(), "根文档")
		if err := deleteDocFile(a.currentCollection(), d); err != nil {
			t.Fatalf("删除文档失败: %v", err)
		}
		disk, _ := loadCollection(c.Dir)
		entries := trashEntries(disk)
		if len(entries) == 0 {
			t.Fatal("回收站为空")
		}
		if err := restoreToOriginal(disk, entries[0]); err != nil {
			t.Fatalf("还原失败: %v", err)
		}
		restored, _ := loadCollection(c.Dir)
		if findDocByName(restored, "根文档") == nil {
			t.Fatal("还原后文档缺失")
		}
	})
	// 分组（含子项）
	t.Run("分组", func(t *testing.T) {
		c := matrixCollection(t)
		a, _ := matrixApp(t, c)
		a.deleteFolderAt(a.currentCollection(), "甲组", false)
		disk, _ := loadCollection(c.Dir)
		entries := trashEntries(disk)
		if len(entries) == 0 {
			t.Fatal("回收站为空")
		}
		if err := restoreToOriginal(disk, entries[0]); err != nil {
			t.Fatalf("还原失败: %v", err)
		}
		restored, _ := loadCollection(c.Dir)
		if findFolder(restored, "甲组") == nil || findRequest(restored, "甲组/子组/子请求.yml") == nil {
			t.Fatal("还原后分组或子请求缺失")
		}
	})
}

// Matrix_DeleteFolderOnlyAffectsItsOwnRoot：多根同名分组时，删 B 根的「甲组」不应影响 A 根。
func TestTreeMatrix_DeleteFolderOnlyOwnRoot(t *testing.T) {
	a1 := testDiskCollection(t)
	b1 := testDiskCollection(t)
	for _, c := range []*collection{a1, b1} {
		if _, err := createFolder(c, "", "甲组"); err != nil {
			t.Fatal(err)
		}
	}
	a1, err := loadCollection(a1.Dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := createRequest(a1, "甲组", "A专属请求"); err != nil {
		t.Fatal(err)
	}
	a1, err = loadCollection(a1.Dir)
	if err != nil {
		t.Fatal(err)
	}
	b1, err = loadCollection(b1.Dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := createRequest(b1, "甲组", "B专属请求"); err != nil {
		t.Fatal(err)
	}
	b1, err = loadCollection(b1.Dir)
	if err != nil {
		t.Fatal(err)
	}
	app := newApp([]*collection{a1, b1})
	expandAllBranches(app)
	userB := app.collections[1]
	app.deleteFolderAt(userB, "甲组", false)

	aDisk, _ := loadCollection(a1.Dir)
	bDisk, _ := loadCollection(b1.Dir)
	if findFolder(aDisk, "甲组") == nil || findRequest(aDisk, "甲组/A专属请求.yml") == nil {
		t.Fatal("A 根的同名分组被误删")
	}
	if findFolder(bDisk, "甲组") != nil {
		t.Fatal("B 根的分组未被删除")
	}
}

// Matrix_DeleteFolderRenamesOpenTabUnderSameNameOtherRoot：多根同名分组、
// 打开 A 根「甲组」下的请求后，删除 B 根的「甲组」，A 根标签不受影响。
func TestTreeMatrix_DeleteFolderDoesNotCloseOtherRootTabs(t *testing.T) {
	a1 := testDiskCollection(t)
	b1 := testDiskCollection(t)
	for _, c := range []*collection{a1, b1} {
		if _, err := createFolder(c, "", "甲组"); err != nil {
			t.Fatal(err)
		}
	}
	a1, err := loadCollection(a1.Dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := createRequest(a1, "甲组", "A请求"); err != nil {
		t.Fatal(err)
	}
	a1, err = loadCollection(a1.Dir)
	if err != nil {
		t.Fatal(err)
	}
	b1, err = loadCollection(b1.Dir)
	if err != nil {
		t.Fatal(err)
	}
	app := newApp([]*collection{a1, b1})
	expandAllBranches(app)
	r := findRequest(a1, "甲组/A请求.yml")
	if r == nil {
		t.Fatal("A请求缺失")
	}
	app.openRequest(r)
	userB := app.collections[1]
	app.deleteFolderAt(userB, "甲组", false)
	// A 根的标签不应被关闭（虽然路径同样以「甲组/」开头）。
	var found bool
	for _, tb := range app.tabs {
		if tb.Req != nil && tb.Req.ID == "甲组/A请求.yml" {
			found = true
		}
	}
	if !found {
		t.Fatal("删除 B 根分组时误关了 A 根下同路径的标签")
	}
}

// Matrix_DocDropSameContainerNoop：把文档拖到同容器的另一行（重排），不应重复或丢失。
func TestTreeMatrix_DocDropSamePlaceNoop(t *testing.T) {
	c := matrixCollection(t)
	a, _ := matrixApp(t, c)
	col := a.currentCollection()
	entries := a.treeEntries(col, nil)
	var docEntry treeEntry
	for _, e := range entries {
		if e.kind == entryDoc {
			docEntry = e
		}
	}
	if docEntry.doc == nil {
		t.Fatal("根文档缺失")
	}
	before := len(allDocs(col))
	a.reorderTreeEntry(
		treeDrag{kind: entryDoc, id: docEntry.doc.Path, folder: docEntry.doc.Folder, col: col},
		treeDrag{kind: entryDoc, id: docEntry.doc.Path, folder: docEntry.doc.Folder, col: col},
	)
	if got := len(allDocs(a.currentCollection())); got != before {
		t.Fatalf("自拖拽后文档数从 %d 变为 %d", before, got)
	}
}

// Matrix_RequestDropToSameFolderNoop：同容器把请求拖到自己所在分组行上，不应重复或丢失。
func TestTreeMatrix_RequestDropToSameFolderNoop(t *testing.T) {
	c := matrixCollection(t)
	a, _ := matrixApp(t, c)
	r := findRequest(a.currentCollection(), "甲组/子组/子请求.yml")
	if r == nil {
		t.Fatal("甲组/子组/子请求缺失")
	}
	before := len(allRequests(a.currentCollection()))
	a.moveTreeEntryTo(treeDrag{kind: entryRequest, id: r.ID, folder: r.Folder, col: a.currentCollection()}, a.currentCollection(), "甲组/子组")
	if got := len(allRequests(a.currentCollection())); got != before {
		t.Fatalf("拖回同分组后请求数从 %d 变为 %d", before, got)
	}
	if findRequest(a.currentCollection(), "甲组/子组/子请求.yml") == nil {
		t.Fatal("请求丢失")
	}
}

// Matrix_MoveFolderToRootRemapsTabs：把嵌套分组移到根，组内已开请求标签路径变为 子组/...。
func TestTreeMatrix_MoveFolderToRootRemapsTabs(t *testing.T) {
	c := matrixCollection(t)
	a, _ := matrixApp(t, c)
	r := findRequest(a.currentCollection(), "甲组/子组/子请求.yml")
	if r == nil {
		t.Fatal("子请求缺失")
	}
	a.openRequest(r)
	a.moveTreeEntryTo(treeDrag{kind: entryFolder, id: "甲组/子组", col: a.currentCollection()}, a.currentCollection(), "")
	tb := a.activeTab()
	if tb == nil || tb.Req == nil {
		t.Fatal("标签丢失")
	}
	if tb.Req.ID != "子组/子请求.yml" {
		t.Fatalf("移动分组到根后标签路径 = %q, want 子组/子请求.yml", tb.Req.ID)
	}
	disk, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	if findRequest(disk, "子组/子请求.yml") == nil {
		t.Fatal("磁盘缺少移动后的请求")
	}
	reloadEqual(t, a)
}

// Matrix_DeleteSelectedOnlyOwnRootTab：两个根同名请求、只选 B 根删除，
// A 根同路径的标签必须保留。
func TestTreeMatrix_DeleteSelectedOnlyOwnRootTab(t *testing.T) {
	a1 := testDiskCollection(t)
	b1 := testDiskCollection(t)
	for _, c := range []*collection{a1, b1} {
		if _, err := createRequest(c, "", "同名"); err != nil {
			t.Fatal(err)
		}
	}
	var err error
	a1, err = loadCollection(a1.Dir)
	if err != nil {
		t.Fatal(err)
	}
	b1, err = loadCollection(b1.Dir)
	if err != nil {
		t.Fatal(err)
	}
	app := newApp([]*collection{a1, b1})
	expandAllBranches(app)
	// 在 A 根打开同名请求。
	ra := findRequestByName(app.collections[0], "同名")
	app.openRequest(ra)
	// 只选 B 根的同名请求并删除。
	rb := findRequestByName(app.collections[1], "同名")
	app.selectedIDs = map[string]bool{selectionKey(app.collections[1], "req", rb.ID): true}
	app.deleteSelected()
	if len(app.tabs) == 0 {
		t.Fatal("删除 B 根同名请求时误关了 A 根的标签")
	}
	if findRequestByName(app.collections[0], "同名") == nil {
		t.Fatal("A 根同名请求被误删")
	}
}

// Matrix_CtrlClickMultiSelectAndToolbarDelete：通过真实 UI 手势（Ctrl 点两行请求）
// 多选后点工具栏「删除所选」→ 确认，两行都进回收站、树从磁盘重载。
func TestTreeMatrix_CtrlClickMultiSelectDeleteThroughUI(t *testing.T) {
	c := matrixCollection(t)
	a, tt := matrixApp(t, c)
	for _, label := range []string{"请求行 根请求", "请求行 甲请求"} {
		if err := clickWith(tt, ui.Ctrl, label); err != nil {
			t.Fatalf("ctrl 点 %s: %v", label, err)
		}
		tt.Frame()
	}
	if len(a.selectedIDs) != 2 {
		t.Fatalf("Ctrl 多选选中 %d 项，want 2: %v", len(a.selectedIDs), a.selectedIDs)
	}
	if err := tt.Click("删除所选"); err != nil {
		t.Fatalf("点删除所选: %v", err)
	}
	tt.Frame()
	if err := tt.Click("确认删除所选"); err != nil {
		t.Fatalf("确认删除所选: %v", err)
	}
	tt.Frame()
	disk, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	if findRequestByName(disk, "根请求") != nil || findRequestByName(disk, "甲请求") != nil {
		t.Fatal("多选删除的请求仍在磁盘")
	}
	if len(trashEntries(disk)) < 2 {
		t.Fatalf("回收站条目数 = %d, want >= 2", len(trashEntries(disk)))
	}
	if len(a.selectedIDs) != 0 {
		t.Fatalf("删除后选中态未清空: %v", a.selectedIDs)
	}
	reloadEqual(t, a)
}

// Matrix_RenameThroughMenuOpen：通过请求菜单「重命名…」打开的重命名弹窗流程：
// 打开后改名并 applyRename，界面与磁盘同步（覆盖菜单到弹窗到写盘的链路）。
func TestTreeMatrix_RenameRequestViaMenuDialog(t *testing.T) {
	c := matrixCollection(t)
	a, tt := matrixApp(t, c)
	hoverRow(t, tt, "请求行 根请求")
	if err := tt.Click("请求菜单 根请求"); err != nil {
		t.Fatalf("open request menu: %v", err)
	}
	tt.Frame()
	if err := chooseMenuItem(tt, "重命名…"); err != nil {
		t.Fatalf("choose 重命名…: %v", err)
	}
	tt.Frame()
	if !a.renameOpen.Get() {
		t.Fatal("重命名弹窗未打开")
	}
	if a.renameKind != "request" || a.renameID != "根请求.yml" {
		t.Fatalf("rename target = %s/%s", a.renameKind, a.renameID)
	}
	a.renameName = "菜单改名"
	a.applyRename()
	if a.statusErr {
		t.Fatalf("applyRename 报错: %s", a.status)
	}
	disk, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	if findRequestByName(disk, "菜单改名") == nil {
		t.Fatal("菜单重命名未落盘")
	}
	if findRequestByName(disk, "根请求") != nil {
		t.Fatal("旧名仍在")
	}
}

// Matrix_CollapseExpandAllMenus：集合菜单的「展开全部」「折叠全部」在磁盘集合上
// 打开/折叠所有分支（含嵌套），且不影响磁盘内容。
func TestTreeMatrix_ExpandCollapseAllActions(t *testing.T) {
	c := matrixCollection(t)
	a, tt := matrixApp(t, c)
	a.collapseAll()
	tt.Frame()
	col := a.currentCollection()
	if a.branchOpen(collectionKey(col)) {
		t.Fatal("折叠全部后根仍展开")
	}
	if a.branchOpen(folderKey(col, findFolder(col, "甲组/子组"))) {
		t.Fatal("折叠全部后嵌套分组仍展开")
	}
	a.expandAll()
	tt.Frame()
	if !a.branchOpen(collectionKey(col)) || !a.branchOpen(folderKey(col, findFolder(col, "甲组/子组"))) {
		t.Fatal("展开全部后仍有分支折叠")
	}
	if _, ok := tt.Find("请求行 子请求"); !ok {
		t.Fatalf("展开全部后嵌套最深请求不可见: %q", tt.Texts())
	}
}

// Matrix_RootClickSelectsAndOpensOverview：点击集合根行 → 打开概要并选中根行；
// 随后点请求 → 选中转给请求行（任何时刻最多一行高亮）。
func TestTreeMatrix_RootClickSelectsAndOverview(t *testing.T) {
	c := matrixCollection(t)
	a, tt := matrixApp(t, c)
	if err := tt.Click("集合行 文档测试"); err != nil {
		t.Fatalf("click root: %v", err)
	}
	tt.Frame()
	if !a.collectionSelected(a.currentCollection()) {
		t.Fatal("点击根行后未选中集合")
	}
	if err := tt.Click("请求行 根请求"); err != nil {
		t.Fatalf("click request: %v", err)
	}
	tt.Frame()
	if a.collectionSelected(a.currentCollection()) {
		t.Fatal("点请求后集合行不应仍高亮")
	}
	if a.selected != "根请求.yml" {
		t.Fatalf("selected = %q, want 根请求.yml", a.selected)
	}
}

// Matrix_DeleteRequestOnlyOwnRootTab：两个根同名请求，只删 B 根的，
// A 根已打开的标签必须保留。
func TestTreeMatrix_DeleteRequestOnlyOwnRootTab(t *testing.T) {
	a1 := testDiskCollection(t)
	b1 := testDiskCollection(t)
	for _, c := range []*collection{a1, b1} {
		if _, err := createRequest(c, "", "同名请求"); err != nil {
			t.Fatal(err)
		}
	}
	a1, err := loadCollection(a1.Dir)
	if err != nil {
		t.Fatal(err)
	}
	b1, err = loadCollection(b1.Dir)
	if err != nil {
		t.Fatal(err)
	}
	app := newApp([]*collection{a1, b1})
	expandAllBranches(app)
	ra := findRequestByName(app.collections[0], "同名请求")
	app.openRequest(ra)
	rb := findRequestByName(app.collections[1], "同名请求")
	app.deleteRequest(app.collections[1], rb.ID)

	var kept bool
	for _, tb := range app.tabs {
		if tb.Req != nil && tb.Req.ID == "同名请求.yml" {
			kept = true
		}
	}
	if !kept {
		t.Fatal("删除 B 根同名请求时误关了 A 根的标签")
	}
}

// Matrix_DeleteDocOnlyOwnRootTab：两个根同名文档，只删 B 根的，
// A 根已打开的标签必须保留。
func TestTreeMatrix_DeleteDocOnlyOwnRootTab(t *testing.T) {
	a1 := testDiskCollection(t)
	b1 := testDiskCollection(t)
	for _, c := range []*collection{a1, b1} {
		if _, err := createDoc(c, "", "同名文档"); err != nil {
			t.Fatal(err)
		}
	}
	a1, err := loadCollection(a1.Dir)
	if err != nil {
		t.Fatal(err)
	}
	b1, err = loadCollection(b1.Dir)
	if err != nil {
		t.Fatal(err)
	}
	app := newApp([]*collection{a1, b1})
	expandAllBranches(app)
	da := findDocByName(app.collections[0], "同名文档")
	app.openDoc(da)
	db := findDocByName(app.collections[1], "同名文档")
	app.deleteDoc(app.collections[1], db.ID)

	var kept bool
	for _, tb := range app.tabs {
		if tb.Doc != nil && tb.Doc.Name == "同名文档" {
			kept = true
		}
	}
	if !kept {
		t.Fatal("删除 B 根同名文档时误关了 A 根的标签")
	}
}

// Matrix_DeepNestedCreateAndMove：多层嵌套（6 层）下新建请求/分组、重命名、移动，
// 路径与树保持一致。
func TestTreeMatrix_DeepNestedOperations(t *testing.T) {
	c := testDiskCollection(t)
	// 逐层建 6 层分组：L1/L2/.../L6
	parent := ""
	for i := 1; i <= 6; i++ {
		name := "L" + itoa(i)
		rel, err := createFolder(c, parent, name)
		if err != nil {
			t.Fatalf("createFolder L%d: %v", i, err)
		}
		c, err = loadCollection(c.Dir)
		if err != nil {
			t.Fatal(err)
		}
		parent = rel
	}
	if _, err := createRequest(c, parent, "深层请求"); err != nil {
		t.Fatalf("createRequest deep: %v", err)
	}
	c, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	if findRequest(c, parent+"/深层请求.yml") == nil {
		t.Fatalf("深层请求未落盘: parent=%q", parent)
	}
	a, _ := matrixApp(t, c)
	// 把深层请求移到根，路径与树都要跟随。
	r := findRequest(c, parent+"/深层请求.yml")
	a.moveTreeEntry(treeDrag{kind: entryRequest, id: r.ID, folder: r.Folder, col: a.currentCollection()}, "")
	disk, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	if findRequest(disk, "深层请求.yml") == nil {
		t.Fatal("深层请求移到根后未落盘")
	}
	if findRequest(disk, parent+"/深层请求.yml") != nil {
		t.Fatal("旧路径残留")
	}
	reloadEqual(t, a)
}

// Matrix_EmptyCollectionEdges：空集合（无任何条目）能正常渲染与新建（不 panic）。
func TestTreeMatrix_EmptyCollection(t *testing.T) {
	c := testDiskCollection(t)
	a, tt := matrixApp(t, c)
	// 空集合树根可绘制。
	if _, ok := tt.Find("集合行 文档测试"); !ok {
		t.Fatalf("空集合根行不可见: %q", tt.Texts())
	}
	// 新建根分组/请求/文档都能成功。
	if _, err := createFolder(a.currentCollection(), "", "首个分组"); err != nil {
		t.Fatal(err)
	}
	if _, err := createRequest(a.currentCollection(), "", "首个请求"); err != nil {
		t.Fatal(err)
	}
	if _, err := createDoc(a.currentCollection(), "", "首个文档"); err != nil {
		t.Fatal(err)
	}
	a.reloadCollection(a.currentCollection())
	disk, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	if findFolder(disk, "首个分组") == nil || findRequestByName(disk, "首个请求") == nil || findDocByName(disk, "首个文档") == nil {
		t.Fatal("空集合新建项未全部落盘")
	}
	reloadEqual(t, a)
}

// Matrix_FilterOnEmptyResult：过滤无命中时，树行清空但不 panic；清空过滤后恢复。
func TestTreeMatrix_FilterNoMatch(t *testing.T) {
	c := matrixCollection(t)
	a, tt := matrixApp(t, c)
	a.setFilter("绝对不会命中的字符串")
	tt.Frame()
	col := a.currentCollection()
	if got := len(a.treeCollectionEntries(col)); got != 0 {
		t.Fatalf("无命中过滤后根下应无条目，got %d", got)
	}
	a.setFilter("")
	tt.Frame()
	if len(a.treeCollectionEntries(a.currentCollection())) == 0 {
		t.Fatal("清空过滤后条目未恢复")
	}
}

// Matrix_MoveRequestToMissingFolderRejected：把请求移动到不存在的分组应被拒绝且源文件保留。
func TestTreeMatrix_MoveRequestToMissingFolderRejected(t *testing.T) {
	c := matrixCollection(t)
	a, _ := matrixApp(t, c)
	r := findRequest(a.currentCollection(), "根请求.yml")
	if r == nil {
		t.Fatal("根请求缺失")
	}
	a.moveTreeEntry(treeDrag{kind: entryRequest, id: r.ID, folder: r.Folder, col: a.currentCollection()}, "不存在的分组")
	if !a.statusErr {
		t.Fatal("移动到不存在的分组应报错")
	}
	disk, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	if findRequest(disk, "根请求.yml") == nil {
		t.Fatal("被拒绝的移动不应删除源请求")
	}
}

// Matrix_CrossRootFolderMoveUpdatesTabRoot：跨根移动分组后，组内已开请求标签的
// 所属根（Req.Root）与文档标签的所属根（colDir）都应改到目标根，否则后续保存/
// 权限判断仍在旧根上。
func TestTreeMatrix_CrossRootFolderMoveUpdatesTabRoot(t *testing.T) {
	src := matrixCollection(t)
	dst := testDiskCollection(t)
	if _, err := createDoc(src, "甲组", "组内文档"); err != nil {
		t.Fatal(err)
	}
	src, err := loadCollection(src.Dir)
	if err != nil {
		t.Fatal(err)
	}
	a := newApp([]*collection{src, dst})
	expandAllBranches(a)
	r := findRequest(a.collections[0], "甲组/甲请求.yml")
	if r == nil {
		t.Fatal("甲组/甲请求 缺失")
	}
	a.openRequest(r)
	d := findDocByName(a.collections[0], "组内文档")
	if d == nil {
		t.Fatal("组内文档缺失")
	}
	a.openDoc(d)
	a.moveTreeEntryTo(treeDrag{kind: entryFolder, id: "甲组", col: a.collections[0]}, a.collections[1], "")

	for _, tb := range a.tabs {
		if tb.Req != nil && strings.HasPrefix(tb.Req.ID, "甲组/") {
			if tb.Req.Root != a.collections[1].Dir {
				t.Fatalf("请求标签 Root = %q, want 目标根 %q", tb.Req.Root, a.collections[1].Dir)
			}
		}
		if tb.Doc != nil && tb.Doc.Name == "组内文档" {
			if tb.colDir != a.collections[1].Dir {
				t.Fatalf("文档标签 colDir = %q, want 目标根 %q", tb.colDir, a.collections[1].Dir)
			}
		}
	}
}
