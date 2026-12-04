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

## 3b. 容器级断言（必做，补相对断言的盲区）

相对断言抓不到「整个容器错位」：720 宽和 960 宽都能通过所有相对关系检查。
必须单独锁容器外壳与内容 padding：

```go
// 定位容器不依赖 role 数字（框架可能未导出 Modal/Scroll 的 Role 常量）：
//   弹窗 = 所有可见元素中面积最大的矩形
//   内容区 = 完整包住目标字段、且四边严格更大的最小矩形
func largestRect(tt *ui.Tester) (ui.Rect, bool) { /* 遍历 AccessAll 取最大面积 */ }
func enclosingRect(tt *ui.Tester, target ui.Rect) (ui.Rect, bool) {
    // 内含判断 + 排除 target 自身（b.W>Htarget.W && b.H>target.H）再取最小面积
}

modal, _ := largestRect(tt)
if absF(modal.W-960) > 34 {
    diffs = append(diffs, "弹窗宽 792≠960（appModal 仍是 720）")
}
if ar := modal.W / modal.H; ar < 1.10 || ar > 1.45 {
    diffs = append(diffs, fmt.Sprintf("弹窗宽高比 %.2f 是竖长条", ar))
}
label, _ := accessRect(tt, ui.RoleText, "语言")
content, _ := enclosingRect(tt, label)
if pad := label.X - content.X; pad < 16 || pad > 24 {
    diffs = append(diffs, fmt.Sprintf("内容左 padding %.1f≠20（Scroll 缺 .Padding）", pad))
}
```

要点：
- 设计稿是固定尺寸窗口 → 用固定 DIP，**不要**用「弹窗宽 / 测试窗口宽」比例（不同测试窗口期望值会变）
- `enclosingRect` 必须排除 target 自身，否则字段自己被当成"最小容器"，padding 恒为 0（假阳性）
- **反向验证**：拿旧实现（720 宽 / 无 padding）跑一次，确认这些断言确实会红；
  从未测红过的测试等于没有测试
- 容器断言与相对断言放在同一个 `collectDiffs()`，一键验收才能一并汇总

## 3c. 控件内在高度与高缩放小屏（第三层）

复合控件的子控件最小高不受父级 Height 约束。MyGo 的 `NumberInput` 由 TextInput + 两个 Button 组成，
默认 14 DIP 字号把 ± 撑到约 34 DIP，`.Height(28)` 无效；同排 Select 只有 30.8 DIP。
用「同排控件等高」抓，用 `.FontSize(12)` 修（继承到子节点）：

```go
// 步进输入框没有 accessible name，用 RoleTextField + Value 定位。
var numberBox ui.Rect
for _, ai := range tt.AccessAll() {
    if ai.Role == ui.RoleTextField && ai.Value == "50" && !ai.Offscreen && ai.Bounds.H > 0 {
        numberBox = ai.Bounds
        break
    }
}
sel, ok := accessRect(tt, ui.RolePopUpButton, "界面缩放")
if ok && absF(numberBox.H-sel.H) > 4 {
    diffs = append(diffs, fmt.Sprintf("数字框高 %.1f≠下拉框 %.1f——需 .FontSize(12)", numberBox.H, sel.H))
}
```

高缩放小屏场景（窗口高不足，容器被框架压缩）单独一个测试，不要求一屏可见，只要求不越界 + 可滚动到达：

```go
a := testApp()
a.zoom = 1.25 // 应用 zoom 只补偿容器尺寸：frame(v)=v/zoom；字号/控件高不补偿
tt := ui.NewTester(a.view, 1280, 720)
// ... 打开设置 ...
field, _ := tt.Access("末尾字段")
if field.Offscreen || field.Bounds.H <= 0 {
    tt.Scroll(panel.X+panel.W*0.6, panel.Y+panel.H*0.5, 0, 400) // 正 dy 把内容往上滚
    tt.Frame()
    field, _ = tt.Access("末尾字段")
}
// 断言 field 可见且 insideWindow；底栏按钮也不得越出弹窗
```

## 3d. 视觉像素采样（P2，颜色/底色/分行）

颜色断言的前提：`AccessInfo` 无颜色字段，用 `tt.Image() *image.RGBA`。先验证 Image 与
`Access().Bounds` 同坐标系（MyGo：Image 尺寸=窗口 DIP，可直接用 Bounds 坐标取像素）。

```go
// 采样像素 RGB（坐标用 Access Bounds 的 window DIP）
func colorAt(img *image.RGBA, x, y float32) (uint8, uint8, uint8) {
    ix, iy := int(x), int(y)
    if ix < img.Bounds().Min.X || ix >= img.Bounds().Max.X ||
       iy < img.Bounds().Min.Y || iy >= img.Bounds().Max.Y { return 0, 0, 0 }
    r, g, b, _ := img.At(ix, iy).RGBA()
    return uint8(r >> 8), uint8(g >> 8), uint8(b >> 8)
}

// 区域内接近目标色的占比（pad 吸收 padding，step 加速）
func regionColorRatio(img *image.RGBA, r ui.Rect, pad float32,
    tr, tg, tb, tol uint8) float64 { /* 外扩 pad，步长 2 采样，统计 near(); hit/total */ }

// ① 底色：标题文字矩形外扩 8 DIP，#eef2f8±14 占比 ≥ 0.4
ratio := regionColorRatio(img, titleRect, 8, 0xee, 0xf2, 0xf8, 14)
if ratio < 0.40 { add("[底色] %q 无底条（占比 %.2f）", title, ratio) }
// 反向验证（必做）：无底色样本 ≈0.01、有底色样本 ≈0.73，阈值取中间

// ② 控件白底：用 (role, name) 定位控件本体，不是按名字 Access()
// 坑：控件有 RoleText 标签(H≈18.7) + 控件本体(Select=PopUpButton/TextInput=TextField, H≈30.8) 两节点，
//     按名字会命中标签，采样落空。
r, ok := accessRect(tt, ui.RolePopUpButton, "界面缩放") // AccessByRole + 非 offscreen + H>0
if white := regionColorRatio(img,
        ui.Rect{r.X+4, r.Y+4, r.W-8, r.H-8}, 0, 0xff, 0xff, 0xff, 6); white < 0.50 {
    add("[白底] %q 是灰底 t.Surface（白色占比 %.2f）", "界面缩放", white)
}

// ③ 分行：垂直带不重叠，比锁宽度稳
func verticalOverlap(aY, aH, bY, bH, tol float32) bool {
    return bY < aY+aH-tol && bY+bH > aY+tol
}
if verticalOverlap(num.Y, num.H, chk.Y, chk.H, 2) {
    add("[分行] 勾选 %q 与输入框同一水平带", chkName)
}

// ④ 选择器选中态：轨道必须保留灰底（t.Surface），整条改白会让选中块与轨道同色
// 这是"录入框统一白底"批处理最容易误伤的地方——Segmented 是选择器不是录入框
r, ok := accessRect(tt, ui.RoleRadioGroup, "语言")
if ok {
    track := regionColorRatio(img, inset(r, 4), 0, 0xf4, 0xf4, 0xf5, 8)
    if track < 0.15 {
        add("[选中态] 分段控件 %q 灰轨道占比 %.2f —— 整条被改白底，看不出选中项；"+
            "Segmented 不要加 .Background(t.Background)", "语言", track)
    }
}
```

**两个必记的坑**：

1. **定位本体**：`tt.Access(name)` 命中 RoleText 标签导致白底假阴性；用 `(role, name)`。
2. **别测框架改不动的属性**：实测 NumberInput 内部 `coreTextInput` 强画 `t.Surface`，
   外层 `.Background()` 无效——把它纳入白底门禁会"改对了仍红"。这类在文档标注框架限制、
   要求人工自查，不写断言。同理"宽度≥N"依赖外层 Grow，换行只需判垂直不重叠。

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
