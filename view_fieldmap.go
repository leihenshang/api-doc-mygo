package main

import (
	"errors"
	"fmt"
	"strings"

	"api-doc-mygo/internal/iconbutton"

	"github.com/egoist/mygo/ui"
)

// fieldMapDialog edits the project-level field dictionary. The draft is held in
// app state rather than the collection so Cancel really cancels: a half-typed
// row must not be written to a file that teammates commit.
func (a *app) fieldMapDialog(c *ui.Context) {
	appModal(c, &a.fieldMapOpen, func() {
		t := c.Theme()
		col := a.currentCollection()
		if col == nil {
			ui.Text(c, T("请先打开集合。")).TextColor(t.TextMuted)
			return
		}
		ui.Text(c, T("字段映射")).Bold().FontSize(16)
		ui.Text(c, T("项目级字段字典：字段路径（如 data.list[].id）→ 类型与说明，写入 field_mappings.yml 并随集合同步。")).
			FontSize(11).TextColor(t.TextMuted)

		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Textf(c, T("共 %d 条"), len(a.fieldMapDraft)).FontSize(11).TextColor(t.TextMuted).Grow(1)
			if ui.Button(c, T("+ 新增")).Label(T("新增字段映射")).Clicked() {
				a.fieldMapDraft = append(a.fieldMapDraft, fieldMapping{UID: newPackageUID("field")})
			}
			if ui.Button(c, T("重新读取")).Label(T("重新读取字段映射")).Clicked() {
				items, err := loadFieldMappings(col.Dir)
				if err != nil {
					a.setStatus(err.Error(), true)
					return
				}
				a.fieldMapDraft = append([]fieldMapping(nil), items...)
			}
		})

		ui.Row(c).Gap(8).Padding(0, 2).Children(func() {
			ui.Text(c, T("字段路径")).Width(240).FontSize(10.5).TextColor(t.TextMuted)
			ui.Text(c, T("类型")).Width(100).FontSize(10.5).TextColor(t.TextMuted)
			ui.Text(c, T("说明")).Grow(1).FontSize(10.5).TextColor(t.TextMuted)
		})
		ui.Scroll(c).MinHeight(160).MaxHeight(300).Border(1, t.Border).Padding(6).Children(func() {
			if len(a.fieldMapDraft) == 0 {
				ui.Text(c, T("还没有字段映射。点「+ 新增」添加第一条，或从请求字段一键导入。")).FontSize(11).TextColor(t.TextMuted)
			}
			for i := range a.fieldMapDraft {
				i := i
				row := &a.fieldMapDraft[i]
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					singleLineInput(c, &row.Field).Placeholder("data.list[].id").Width(240).
						Label(fmt.Sprintf(T("字段路径 %d"), i+1))
					singleLineInput(c, &row.Type).Placeholder("string").Width(100).
						Label(fmt.Sprintf(T("字段类型 %d"), i+1))
					singleLineInput(c, &row.Description).Placeholder(T("说明")).Grow(1).
						Label(fmt.Sprintf(T("字段说明 %d"), i+1))
					if iconbutton.Button(c, iconClose, fmt.Sprintf(T("删除字段映射 %d"), i+1)).Clicked() {
						a.fieldMapDraft = deleteFieldMapping(a.fieldMapDraft, row.UID)
					}
				})
			}
		})

		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			if ui.Button(c, T("从当前请求导入")).Label(T("从当前请求字段导入")).Clicked() {
				a.importFieldMappingsFromTab()
			}
			ui.Spacer(c).Grow(1)
			if ui.Button(c, T("取消")).Label(T("取消字段映射")).Clicked() {
				a.fieldMapOpen = false
			}
			if ui.PrimaryButton(c, T("保存")).Label(T("保存字段映射")).Clicked() {
				if err := a.saveFieldMapDraft(); err != nil {
					a.setStatus(err.Error(), true)
				} else {
					a.fieldMapOpen = false
					a.setStatus(fmt.Sprintf(T("已保存 %d 条字段映射"), len(a.fieldMapDraft)), false)
				}
			}
		})
	})
}

// openFieldMap loads the dictionary into the draft and opens the dialog.
func (a *app) openFieldMap() {
	col := a.currentCollection()
	if col == nil {
		a.setStatus(T("请先打开集合"), true)
		return
	}
	items, err := loadFieldMappings(col.Dir)
	if err != nil {
		a.setStatus(err.Error(), true)
		return
	}
	a.fieldMapDraft = append([]fieldMapping(nil), items...)
	a.fieldMapOpen = true
}

// saveFieldMapDraft validates every row before writing: a row that the server
// would reject must not reach the file, or the next push fails with a message
// pointing at a row the user cannot see.
func (a *app) saveFieldMapDraft() error {
	col := a.currentCollection()
	if col == nil {
		return errors.New(T("请先打开集合"))
	}
	seen := map[string]bool{}
	clean := make([]fieldMapping, 0, len(a.fieldMapDraft))
	for i, fm := range a.fieldMapDraft {
		fm.Field = strings.TrimSpace(fm.Field)
		fm.Type = strings.TrimSpace(fm.Type)
		fm.Description = strings.TrimSpace(fm.Description)
		if fm.Field == "" && fm.Type == "" && fm.Description == "" {
			continue // an untouched new row is not an error
		}
		if err := validateFieldMapping(fm); err != nil {
			return fmt.Errorf(T("第 %d 行：%w"), i+1, err)
		}
		if seen[fm.Field] {
			return fmt.Errorf(T("字段路径重复：%s"), fm.Field)
		}
		seen[fm.Field] = true
		if fm.UID == "" {
			fm.UID = newPackageUID("field")
		}
		clean = append(clean, fm)
	}
	if err := saveFieldMappings(col.Dir, clean); err != nil {
		return err
	}
	a.fieldMapDraft = clean
	return nil
}

// importFieldMappingsFromTab seeds the dictionary from the active request's
// field table. Existing paths are left alone: an import must not overwrite a
// description someone wrote by hand.
func (a *app) importFieldMappingsFromTab() {
	tb := a.activeTab()
	if tb == nil || tb.Req == nil {
		a.setStatus(T("当前没有打开的请求"), true)
		return
	}
	existing := map[string]bool{}
	for _, fm := range a.fieldMapDraft {
		existing[fm.Field] = true
	}
	added := 0
	for _, f := range tb.Req.Fields {
		if f.Name == "" || existing[f.Name] {
			continue
		}
		a.fieldMapDraft = append(a.fieldMapDraft, fieldMapping{
			UID: newPackageUID("field"), Field: f.Name, Type: f.Type, Description: f.Description,
		})
		existing[f.Name] = true
		added++
	}
	if added == 0 {
		a.setStatus(T("请求字段已在字典中，或请求没有字段表"), false)
		return
	}
	a.setStatus(fmt.Sprintf(T("已导入 %d 条字段（未保存）"), added), false)
}
