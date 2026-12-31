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

## 3c. 单行控件高度与文字居中（第三层）

> **mygo 1.0-beta.20 起口径已变**（下面保留了历史来由，便于看懂旧代码为什么那么写）：
> 内联控件（Button / PrimaryButton / TextInput / Select / Segmented / NumberInput 等 14 个）默认外框**已等高**，
> 显式 `Height` 在外框生效并把整行竖直居中（`ui/control_height_test.go` 的 `#4962` 用例），
> `inputStyle` 去掉了 `MinHeight(28)`。现在的统一口径是一句：**单行录入控件一律
> `Height(appControlHeight)`（TextInput 加 `Padding(0, padX)`）**。
> 对称 padding 撑高的旧写法在 beta.20 实测只有 **26.16 DIP**（beta.19 被 `MinHeight(28)` 兜到 28.00），
> 同行比 Button/Select 矮 1.84 DIP；`Height` 写法外框 28、墨迹中心偏 0.5 DIP。
> 仍靠对称 padding 的只有「不是 TextInput」的那些：自绘 editor（请求 URL 行）、多行 TextArea、紧凑表格行。

（历史）beta.19 及更早，三类录入控件的默认高**各不相同**，同排放一起必然参差：

| 控件 | 默认高来源 | 默认高（beta.19） |
|---|---|---|
| `TextInput` | `Padding(Space(1.5), Space(2.5))`，无 MinHeight（beta.20 前还有 `MinHeight(28)`） | 34.1 |
| `Select` | Button 样式 + chevron | 39.6 |
| `NumberInput` 的 −/+ | `Padding(Space(1), Space(2))` | 30.8 |

`NumberInput` 内部是 `Row(AlignItems:Center)` 包着三个子件，**外部 `.Height()` 只作用在那个 Row，
压不到子控件** —— 这就是"调了 Height 仍不齐"的原因（beta.20 仍要分别给三个子件设样式）。

**不要靠"让它独占一行、避开参照物"绕过**（旧结论，已废弃）。正确解有两条：

1. **自拼复合控件**：`numberStepper` = 自己的 `Row` + 独立 `TextInput` + 两个 `Button`，
   每个子件单独设高（要补回范围钳制、步进、小数格式化、上下键，别丢行为）
2. **抽常量由公式推导**，不要逐个试魔数：

```go
appControlFrame    = 30.8  // Button/Select 设 Height(appControlHeight) 后的实测外框
appTextLineHeight  = 19.8  // FontSize(12) 实测行高
appControlBorder   = 1
appControlPadY     = (appControlFrame - appTextLineHeight - 2*appControlBorder) / 2  // 4.5
```

**beta.20 起 `TextInput`/`Select`/`Button` 都写 `Height(appControlHeight)`**（TextInput 配 `Padding(0, padX)`）。
旧口径「`TextInput` 用对称 padding 撑高、不要用 Height，Height 是内容高语义、墨迹偏 +4.2 DIP」**已作废**：
1.0 的显式 `Height` 设的就是外框，`Height(28)` 画 30.8 是 zoom 1.1 放大；beta.20 里 Height 还会把整行
居中（#4962/#4970）。`appControlPadY` 现在只为自绘 editor 的 Box（请求 URL 行）保留。

### 断言必须分两层：高度 + 墨迹居中

**只测高度会漏**：外框高度对不代表文字在框内居中；旧 padding 写法与 `Height` 写法外框可能都落在 30.8
附近，只有墨迹位置不同（beta.20 实测 `Height` 写法偏 0.5 DIP，旧 padding 写法干脆高度掉到 26.16）。
所以高度与墨迹两条都要断言：

```go
// ① 高度落在统一口径附近
for _, c := range rowCtrls { // 本行所有 TextField / PopUpButton（成对场景再加 Button）
    if d := c.h - appControlFrame; d > 2.5 || d < -2.5 {
        add("[控件] %q 高 %.1f，应约 %.1f —— 没走统一 helper / 写了 Height 字面量", c.name, c.h, appControlFrame)
    }
}

// ② 文字真的居中：扫描框内深色墨迹的上下沿，中心与外框中心比较
func ctrlInkOffset(img *image.RGBA, r ui.Rect) (float32, bool) {
    top, bot := -1, -1
    for y := int(r.Y) + 3; y < int(r.Y+r.H)-2; y++ {
        dark := 0
        for x := int(r.X) + 4; x < int(r.X+r.W)-4; x++ { // 避开边框像素
            cr, cg, cb := visColorAt(img, float32(x), float32(y))
            if int(cr)+int(cg)+int(cb) < 480 { dark++ }  // 深色文字；边框 #d9d9de 不会被算进来
        }
        if dark >= 2 { if top < 0 { top = y }; bot = y }
    }
    if top < 0 { return 0, false } // 空输入框没有墨迹，跳过而不是报错
    return float32(top+bot)/2 - (r.Y + r.H/2), true
}
if off, ok := ctrlInkOffset(img, field.Bounds); ok && (off > 2.5 || off < -2.5) {
    add("[控件] %q 文字没垂直居中（偏移 %+.1f）—— 多是 Height() 硬压、没配对称 padding", name, off)
}
```

**扫描带别写死绝对 Y**。标题区从一行改两行、内容整体下移 28 DIP，写死的 `Y=150..215`
就把控件排除在外，产生假红（本项目实测栽过）。用**锚点控件**定位：

```go
type scene struct{ anchor string; above, below float32 }
// 运行时先找锚点的 Y，再解算 [y-above, y+below]
```

### 三类控件之外的三个坑（实测，会让人以为"改对了"）

1. **`Height()` 设的是外框，入参按 zoom 1.1 放大**（旧文档记作「内容高语义」，是误记）：传 34 画 37.4、
   传 28 画 30.8。写死 34 的行高会溢出 3.4，而且溢出部分还会盖住下一行。**断言比实测外框，代码传设计值**，
   并像 `appControlHeight/appControlFrame` 那样把两个数都命名为常量。
2. **同一种视觉别用两个控件**：本项目请求页的分段（自绘 `ButtonBase`，37.4）与响应面板（`ui.Tabs`）画的是
   同一种下划线标签。beta.19 时 `ui.Tabs` 钉在 41.8（38 × 1.1）压不下来，所以响应面板也换成自绘（37.4）；
   beta.20 起 `ui.Tabs` 支持 `s.Height(...)` 定栏高、`s.Wrap(true)`、`Choice(i).Children` 与 `Choice(i).Draw(nil)`，
   可以迁回原生（未迁）。断言要跨组件统一，先统一实现。
3. **给自绘 tab 加状态会破坏它**：`.Selected(true)` 让选中项变成实心 accent 块（文字被盖住）；
   `.Selectable()` 让 MyGo 当成列表项，点击报 `is not the input target`、永不触发。选中态只靠下划线。

**例外要显式豁免**：表格内紧凑单元格（`Height(26)` + `FontSize(11.5)`）、轻量文本行、
多行 `TextArea`、代码高亮编辑器（其 a11y bounds 是**内部文本区**，不是外框，不能拿统一高度要求它）。
豁免写在场景定义的 `skip` 列表里，别用"高度小于某值就跳过"这种隐式规则。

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
2. **先问"是框架改不动，还是我们没绕开"**：实测 `NumberInput` 内部 `coreTextInput` 强画
   `t.Surface`，外层 `.Background()` 无效——但**换掉这个复合控件、自己拼 Row 就绕开了**，
   不必写进"框架限制免测清单"。真正该免测的是框架内部不可替换的东西（如依赖外层 Grow 的宽度）。
   判定顺序：① 能否换成自拼 → ② 不能才标框架限制 + 人工自查。
   本项目已按此把 `NumberInput` 全部换成 `numberStepper`，白底与高度都能测了。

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

echo "[1/5] 编译";       go build ./...
echo "[2/5] 基础测试";   go test ./... -count=1
echo "[3/5] 语义契约";   go test . -run '^TestXxxSpec$' -count=1
echo "[4/5] 几何契约";   go test . -run '^TestXxxGeometry' -count=1
echo "[5/5] 汇总";       SETTINGS_ACCEPT=1 go test . -run '^TestAcceptance$' -count=1
```

脚本放 `doc/<模块>/modules/<编号>-<名称>/` 时，回退层级要按实际深度算，并用 `test -f "$D/go.mod"` 验证定位正确。

## 6. 误报排查清单

报告模式出现差距时，逐条问：

- 这是下拉未展开的选项吗？（`source/preview/split` 不在 `Texts()`）→ 移出 spec
- 这是状态依赖按钮吗？（「停止 Mock」依赖 mockOn）→ 移出 spec
- 这是英文文案定位失败吗？→ 改用状态字段打开界面
- 这是合法的单位补充吗？（「响应读取上限（MB）」）→ spec 用较短公共子串
- 剩下的是真实差距 → 保留，交给实现方
