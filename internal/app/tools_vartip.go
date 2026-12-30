package app

import (
	"strings"

	"github.com/egoist/mygo/ui"
)

// varTooltipText builds the hover hint for an input field: every {{name}}
// reference in its text, resolved to the value and the scope that actually
// won (request > folder > collection > environment > built-in > default).
// Empty text or text without references returns "" so no tooltip is attached.
func (a *app) varTooltipText(tab *tab, text string) string {
	if text == "" {
		return ""
	}
	seen := map[string]bool{}
	var parts []string
	for _, m := range varPattern.FindAllStringSubmatch(text, -1) {
		name, _, _ := parseVarExpression(m[1])
		if name == "" || seen[name] {
			continue
		}
		seen[name] = true
		parts = append(parts, a.varTooltipLine(tab, m[1]))
	}
	return strings.Join(parts, "\n")
}

// varTooltipLine renders one variable reference from its raw expression
// (allowing `name:default`). Built-ins are named rather than valued because
// each send draws a fresh value; undefined references are called out instead
// of silently showing the placeholder text.
func (a *app) varTooltipLine(tab *tab, expr string) string {
	name, fallback, hasFallback := parseVarExpression(expr)
	if hasFallback {
		if base, ok, source := a.varValueWithSource(tab, name); ok {
			return Tf("%s 来自 %s：%s", name, source, base)
		}
		return Tf("%s 来自 %s：%s", name, T("默认值"), fallback)
	}
	if name != "" && (strings.HasPrefix(name, "$") || name == "timestamp" || name == "isoTimestamp" || name == "randomInt" || name == "uuid") {
		return Tf("%s：内置变量", name)
	}
	value, ok, source := a.varValueWithSource(tab, name)
	if !ok {
		return Tf("%s：未匹配到变量", name)
	}
	return Tf("%s 来自 %s：%s", name, source, value)
}

// attachVarTooltip hangs the hover hint on a single-line input. The hint is
// computed from the field's current text, so editing a variable name updates
// what the tooltip says on the next frame.
func (a *app) attachVarTooltip(tab *tab, in ui.Element, text string) ui.Element {
	if tip := a.varTooltipText(tab, text); tip != "" {
		return in.Tooltip(tip)
	}
	return in
}
