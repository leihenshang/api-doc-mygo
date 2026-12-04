# 断言代码模板（数据驱动 + 相对关系 + 三模式）

## 1. 数据驱动的字段契约（P0）

```go
var specFields = map[string][]string{
    "外观": {"语言", "界面缩放", "文档分屏比例", "启动时窗口化", "编辑器行号"},
    "网络": {"默认超时", "代理", "mTLS 证书", "不持久化 Cookie"},
    // ...
}
var specForbidden = []string{"顶栏模式", "左右分栏", "地址栏变量高亮", "设置保存在"}

func collectDiffs(tt *ui.Tester) []string {
    var diffs []string
    for _, sec := range sections {
        tt.Click("设置分区：" + sec); tt.Frame()
        joined := strings.Join(tt.Texts(), "\n")
        for _, f := range specFields[sec] {
            if !strings.Contains(joined, f) {
                diffs = append(diffs, fmt.Sprintf("[%s] 缺少字段 %q", sec, f))
            }
        }
        for _, bad := range specForbidden {
            if strings.Contains(joined, bad) {
                diffs = append(diffs, fmt.Sprintf("[%s] 仍存在已删除项 %q", sec, bad))
            }
        }
    }
    return diffs
}
```

要点：
- 字段清单**逐字取自视觉稿**，用「包含」匹配兼容合法单位补充
- 只列**静态可见标签**；下拉未选项、状态依赖按钮一律不列
- 把收集逻辑抽成 `collectDiffs()` 供一键验收复用，避免两处断言漂移

## 2. 三模式控制（每个契约测试都要有）

```go
report  := os.Getenv("SETTINGS_SPEC_REPORT") != ""
enforce := os.Getenv("SETTINGS_SPEC_ENFORCE") != ""
if !report && !enforce {
    t.Skip("契约测试默认跳过；ENFORCE=1 启用门禁，REPORT=1 查看差距")
}
diffs := collectDiffs(tt)
if len(diffs) == 0 { return }
if report {
    t.Log(strings.Join(diffs, "\n")) // 不失败
    return
}
t.Error(strings.Join(diffs, "\n"))   // ENFORCE 严格失败
```

## 3. 相对几何断言（P1）

```go
// 3a 字段 X 坐标聚类 → 抓单列回退
xs := collectFieldX(tt, specFields["外观"])
clusters := cluster(xs, gap=60) // 间距>60 DIP 视为不同列
if len(clusters) < 2 { diffs = append(diffs, "字段未形成两列布局") }

// 3b 标题/字段高度比 → 抓字号没放大
titleH := accessRect(tt, ui.RoleText, "设置").H
labelH := accessRect(tt, ui.RoleText, "语言").H
if titleH < labelH*1.35 { diffs = append(diffs, "顶栏标题未放大") }

// 3c 导航对齐 + 等距（用相对关系）
nav := accessByRolePrefix(tt, ui.RoleButton, "设置分区：")
if !sameX(nav, tolerance=2) { diffs = append(diffs, "导航项 X 未对齐") }
if !evenY(nav, tolerance=2) { diffs = append(diffs, "导航项 Y 非等距") }

// 3d 无溢出（大窗查可见，小窗只查越界）
if r, ok := accessRect(tt, ui.RoleText, lastField); ok && r.Y+r.H > winH {
    diffs = append(diffs, "末字段超出窗口")
}
```

注意：`sort.Float32s` 不存在 → 用 `sort.Slice(xs, func(i,j int) bool { return xs[i]<xs[j] })`。

## 4. 像素基线（P1，最后做）

```go
// SETTINGS_GOLDEN_UPDATE=1 生成基线；SETTINGS_GOLDEN=1 校验
// 复用项目已有的 goldenSizes / comparePNG / writePNG
// 2% 像素容差吸收字体 hinting 差异；CI 固定 scale/主题/区域
```

基线缺失时只提示生成命令、不失败（避免阻塞首次运行）；有基线时才比对。

## 5. 一键验收脚本骨架

```bash
#!/usr/bin/env bash
set -e
. ~/.vfox-env.sh 2>/dev/null || true
export TMPDIR=/home/zq-deepin/.cache/pwtmp GOTMPDIR=$TMPDIR
cd "$(dirname "$0")/../../../.."   # 按实际目录层级回退到模块根

echo "[1/5] 编译";       GOWORK=off go build ./...
echo "[2/5] 基础测试";   GOWORK=off go test ./... -count=1
echo "[3/5] 语义契约";   GOWORK=off go test . -run '^TestXxxSpec$' -count=1
echo "[4/5] 几何契约";   GOWORK=off go test . -run '^TestXxxGeometry' -count=1
echo "[5/5] 汇总";       GOWORK=off SETTINGS_ACCEPT=1 go test . -run '^TestAcceptance$' -count=1
```

脚本放 `doc/<模块>/modules/<编号>-<名称>/` 时，回退层级要按实际深度算，并用 `test -f "$D/go.mod"` 验证定位正确。

## 6. 误报排查清单

报告模式出现差距时，逐条问：

- 这是下拉未展开的选项吗？（`source/preview/split` 不在 `Texts()`）→ 移出 spec
- 这是状态依赖按钮吗？（「停止 Mock」依赖 mockOn）→ 移出 spec
- 这是英文文案定位失败吗？→ 改用状态字段打开界面
- 这是合法的单位补充吗？（「响应读取上限（MB）」）→ spec 用较短公共子串
- 剩下的是真实差距 → 保留，交给实现方
