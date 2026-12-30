package store

// 原始导出必须把集合目录原样交出去：能重新打开，且不带同步与密钥文件。

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func rawExportFixture(t *testing.T) (*collection, string) {
	t.Helper()
	dir := t.TempDir()
	writeRawFile(t, filepath.Join(dir, "opencollection.yml"), "opencollection: 1.0.0\ninfo:\n  name: shop\nmeta:\n  uid: uid-shop\n")
	writeRawFile(t, filepath.Join(dir, "用户中心", "列表.yml"), "info:\n  type: http\n  name: 列表\nhttp:\n  method: GET\n  url: http://example.test/users\n")
	writeRawFile(t, filepath.Join(dir, "docs", "指南.md"), "# 指南\n\n![图](/doc-assets/abc123)\n")
	writeRawFile(t, filepath.Join(dir, "assets", "abc123"), "png-bytes")
	writeRawFile(t, filepath.Join(dir, "environments", "dev.yml"), "env: dev\n")
	if err := os.MkdirAll(filepath.Join(dir, "空目录"), 0o755); err != nil {
		t.Fatalf("建空目录: %v", err)
	}

	writeRawFile(t, filepath.Join(dir, ".git", "config"), "git")
	writeRawFile(t, filepath.Join(dir, ".trash", "old.yml"), "trash")
	writeRawFile(t, filepath.Join(dir, ".conflicts", "old.yml"), "conflict")
	writeRawFile(t, filepath.Join(dir, "node_modules", "x.js"), "deps")
	writeRawFile(t, filepath.Join(dir, "examples", "x.json"), "resp")
	writeRawFile(t, filepath.Join(dir, ".sync.json"), `{"tokenEnc":"secret"}`)
	writeRawFile(t, filepath.Join(dir, ".sync-deletes.json"), "{}")
	writeRawFile(t, filepath.Join(dir, ".DS_Store"), "meta")
	writeRawFile(t, filepath.Join(dir, "environments", "dev.secrets.yml"), "password: p")
	writeRawFile(t, filepath.Join(dir, "local.local.yml"), "token: t")
	return &collection{Name: "shop", Dir: dir}, dir
}

func writeRawFile(t *testing.T, p, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatalf("建目录 %s: %v", p, err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatalf("写文件 %s: %v", p, err)
	}
}

func assertRawExportFiles(t *testing.T, names map[string]string) {
	t.Helper()
	for _, want := range []string{
		"shop/opencollection.yml", "shop/用户中心/列表.yml", "shop/docs/指南.md",
		"shop/assets/abc123", "shop/environments/dev.yml", "shop/空目录/",
	} {
		if _, ok := names[want]; !ok {
			t.Errorf("导出缺少 %s；现有条目：%v", want, zipNames(names))
		}
	}
	for _, unwanted := range []string{
		"shop/.git/config", "shop/.trash/old.yml", "shop/.conflicts/old.yml",
		"shop/node_modules/x.js", "shop/examples/x.json", "shop/.sync.json",
		"shop/.sync-deletes.json", "shop/.DS_Store",
		"shop/environments/dev.secrets.yml", "shop/local.local.yml",
	} {
		if _, ok := names[unwanted]; ok {
			t.Errorf("导出不应包含 %s", unwanted)
		}
	}
	if !strings.Contains(names["shop/docs/指南.md"], "/doc-assets/abc123") {
		t.Errorf("本地图片引用未原样保留")
	}
}

func TestExportRawZipKeepsDirectoryAndSkipsLocalFiles(t *testing.T) {
	c, dir := rawExportFixture(t)
	var buf bytes.Buffer
	if err := ExportRawZip(c, &buf); err != nil {
		t.Fatalf("ExportRawZip: %v", err)
	}
	if !bytes.HasPrefix(buf.Bytes(), []byte("PK\x03\x04")) {
		t.Fatalf("导出结果不是 zip")
	}
	names := zipFiles(t, buf.Bytes())
	assertRawExportFiles(t, names)

	src, err := os.ReadFile(filepath.Join(dir, "用户中心", "列表.yml"))
	if err != nil {
		t.Fatalf("读源请求: %v", err)
	}
	if names["shop/用户中心/列表.yml"] != string(src) {
		t.Errorf("请求 YAML 未按原文导出")
	}
}

func TestExportRawZipSkipsSymlink(t *testing.T) {
	c, dir := rawExportFixture(t)
	link := filepath.Join(dir, "link.yml")
	if err := os.Symlink(filepath.Join(dir, "opencollection.yml"), link); err != nil {
		t.Skipf("当前平台不支持符号链接: %v", err)
	}
	var buf bytes.Buffer
	if err := ExportRawZip(c, &buf); err != nil {
		t.Fatalf("ExportRawZip: %v", err)
	}
	if _, ok := zipFiles(t, buf.Bytes())["shop/link.yml"]; ok {
		t.Errorf("符号链接不应进导出包")
	}
}

func TestExportRawDirCopiesUsableCollection(t *testing.T) {
	c, _ := rawExportFixture(t)
	parent := t.TempDir()
	target, err := ExportRawDir(c, parent)
	if err != nil {
		t.Fatalf("ExportRawDir: %v", err)
	}
	if target != filepath.Join(parent, "shop") {
		t.Fatalf("导出位置异常: %s", target)
	}
	for _, name := range []string{
		"opencollection.yml", filepath.Join("用户中心", "列表.yml"),
		filepath.Join("docs", "指南.md"), filepath.Join("assets", "abc123"),
		"空目录",
	} {
		if _, err := os.Stat(filepath.Join(target, name)); err != nil {
			t.Errorf("导出目录缺少 %s: %v", name, err)
		}
	}
	for _, name := range []string{
		".sync.json", ".sync-deletes.json", ".DS_Store",
		filepath.Join("environments", "dev.secrets.yml"), "local.local.yml",
	} {
		if _, err := os.Stat(filepath.Join(target, name)); !os.IsNotExist(err) {
			t.Errorf("导出目录不该有 %s", name)
		}
	}
	reopened, err := LoadCollection(target)
	if err != nil {
		t.Fatalf("导出的目录打不开: %v", err)
	}
	if reopened.Name != "shop" {
		t.Errorf("集合名异常: %q", reopened.Name)
	}
}

func TestExportRawDirGuards(t *testing.T) {
	c, dir := rawExportFixture(t)
	parent := t.TempDir()
	if _, err := ExportRawDir(c, parent); err != nil {
		t.Fatalf("首次导出: %v", err)
	}
	if _, err := ExportRawDir(c, parent); err == nil {
		t.Errorf("目标已存在时应报错")
	}
	if _, err := ExportRawDir(c, dir); err == nil {
		t.Errorf("导出到集合内部时应报错")
	}

	var buf bytes.Buffer
	if err := ExportRawZip(&collection{Name: "bad/../name", Dir: dir}, &buf); err != nil {
		t.Fatalf("集合名会被清洗，不应报错: %v", err)
	}
	zr, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	if err != nil {
		t.Fatalf("zip 无效: %v", err)
	}
	for _, f := range zr.File {
		if strings.HasPrefix(f.Name, "/") {
			t.Errorf("zip 条目是绝对路径: %s", f.Name)
		}
		for _, part := range strings.Split(f.Name, "/") {
			if part == ".." {
				t.Errorf("zip 条目含越界路径: %s", f.Name)
			}
		}
	}
}

// A collection without a directory (the built-in demo) cannot be exported raw:
// it must return an error instead of dereferencing a nil pointer.
func TestExportRawRejectsCollectionWithoutDir(t *testing.T) {
	var buf bytes.Buffer
	if err := ExportRawZip(nil, &buf); err == nil {
		t.Error("nil collection should fail")
	}
	if err := ExportRawZip(&collection{Name: "demo"}, &buf); err == nil {
		t.Error("collection without a directory should fail")
	}
	if _, err := ExportRawDir(nil, t.TempDir()); err == nil {
		t.Error("ExportRawDir(nil) should fail")
	}
	if _, err := ExportRawDir(&collection{Name: "demo"}, t.TempDir()); err == nil {
		t.Error("ExportRawDir without a directory should fail")
	}
}
