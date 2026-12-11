# MyGo `ui.Tester` 一致性断言 API（v0.11.1 实证）

> 来源：2026-12-04 设置页一致性测试实践中对 mygo v0.11.1 源码的阅读与真实探测。
> 库路径：`~/.vfox/sdks/golang/packages/pkg/mod/github.com/egoist/mygo@v0.11.1`

## 离屏渲染

```go
tt := ui.NewTester(a.view, 1120, 760) // 无 GUI、无显示器也能画 native UI
_ = tt.Click("设置")                    // 模拟点击打开界面
tt.Frame()                              // 推进一帧，使状态生效
```

`Frame()` 在每次改变状态（Click / SetLocale / SetSize / 直接改字段）后调用。

## 断言能力

| 方法 | 返回 | 用途 |
|---|---|---|
| `tt.Texts()` | `[]string` | 当前界面全部可见文案，用 `strings.Join(..., "\n")` 后做包含匹配 |
| `tt.HasText(s)` | `bool` | 判断某文案是否存在 |
| `tt.Find(s)` | `(Rect, bool)` | 按**精确文本**匹配返回 DIP 坐标矩形 |
| `tt.AccessByRole(role, name)` | `AccessInfo` | 按 role + 名称取元素，含 `Bounds/Role/Name/Value/Checked` |
| `tt.AccessAll()` | `[]AccessInfo` | dump 整个元素树（探测阶段用） |
| `tt.Image()` | `*image.RGBA` | 像素截图（像素基线用） |
| `tt.Click(label)` | `error` | 模拟点击 |
| `tt.SetLocale(...)` | — | 切换语言（双语验证） |
| `tt.SetSize/SetScale/SetZoom/SetDark` | — | 切换尺寸/缩放/主题 |

## 关键数据类型

```go
type Rect struct { X, Y, W, H float32 }  // 单位 DIP，非 px
```

## Role 枚举（探测所得数值）

| 值 | 含义 | 典型控件 |
|---|---|---|
| 3 | `Text` | 字段标签、分组标题、顶栏标题 |
| 4 | `Button` | 普通按钮 |
| 6 | `CheckBox` | 复选框 |
| 7 | `Radio` | 单选项 |
| 11 | `TextField` | 文本输入框 |
| 18 | `PopUpButton` | 下拉选择 |
| 32 | `RadioGroup` | 分段控件 |

几何断言里用 `ui.RoleText` / `ui.RoleCheckBox` 等常量，不要写裸数字。

## 探测实证数据（设置页，1120×760）

- 导航项 X≈186、Y 等距 33
- 字段标签当前全部 X=331.2（单列未实现两列时）——聚类检测据此判失败
- 分组标题 H=19.8 DIP（12px 字），顶栏标题 H=26.4 DIP（16px）
- 定稿要求：分组标题 14px、无背景、蓝竖条；顶栏标题 18px

这些数据只作参考；**写断言时用相对比例，不要把这些绝对值硬编码**（DIP 随 scale 变化）。

## 两个致命坑

1. **`Find` 按精确文本匹配，可能命中同名元素**——优先用 `AccessByRole(role, name)` 定位。
2. **英文模式下 `tt.Click("设置")` 找不到中文按钮**——改用状态字段直接打开界面（如 `a.settingsOpen = true`），不依赖文案。

## 图标 API 更正（跨栈交付时）

MyGo **没有** `ui.SVG(c, ...)` 构造函数。正确写法：

```go
var githubMark = ui.MustParseSVG([]byte(svgContent)) // 包级变量
ui.Icon(c, githubMark)                               // 渲染
```
