package app

import "api-doc-mygo/internal/mcp"

// mcpDocToolsBatch registers the document tools added for moving, batch
// importing, previewing, link checking and batch recovery.
func (a *app) mcpDocToolsBatch(deps mcpToolDeps) []mcp.Tool {
	docItemProps := map[string]any{
		"uid":             mcpProp("string", "文档编号（文首 uid）；提供时按编号匹配，可跨目录移动已有文档"),
		"folder":          mcpProp("string", "目标分组 uid / 路径 / 名称；留空为集合根；不存在时按路径创建"),
		"name":            mcpProp("string", "文档显示名，不需要 .md 扩展名"),
		"content":         mcpProp("string", "正文；整篇替换"),
		"expectedVersion": mcpProp("string", "读取文档时拿到的 version；提供后若正文已被修改则该项失败"),
	}
	docItemSchema := mcpSchema(docItemProps, "name", "content")
	docsArray := map[string]any{
		"type":        "array",
		"description": "文档对象数组；每项字段见 items，最多 100 篇",
		"items":       docItemSchema,
	}
	importProps := func(withDryRun bool) map[string]any {
		props := map[string]any{
			"collection":    deps.collection,
			"docs":          docsArray,
			"deleteMissing": mcpProp("boolean", "删除 pruneFolder 内未被本批保留的文档（移入回收站），默认 false"),
			"pruneFolder":   mcpProp("string", "deleteMissing 时只检查这个分组（留空为集合根；只删该层文档，不含子分组）"),
			"fixLinks":      mcpProp("boolean", "移动文档后同时改写其他文档里指向它的相对链接，默认 false"),
		}
		if withDryRun {
			props["dryRun"] = mcpProp("boolean", "只校验不写入，逐条返回将要执行的动作")
		}
		return props
	}
	rawContent := func(args map[string]any) (string, error) {
		raw, ok := mcpLookup(args, "content")
		if !ok {
			return "", errMissingArg(T("缺少 content"))
		}
		s, ok := raw.(string)
		if !ok {
			return "", errInvalidArg("%s", T("content 必须是字符串"))
		}
		return s, nil
	}
	return []mcp.Tool{
		deps.write("move_doc", "移动文档到目标分组（folder 接受分组 uid、路径或名称，不存在时按路径创建，留空为集合根）：保留文档编号、正文与编辑记录，并自动修正本文档内的相对链接与图片路径；fixLinks=true 时同时改写其他文档里指向它的相对链接。返回 {id, path, folder, moved, linksFixed}", "write", mcpSchema(map[string]any{
			"collection": deps.collection,
			"id":         deps.id,
			"folder":     mcpProp("string", "目标分组 uid / 路径 / 名称；留空为集合根"),
			"fixLinks":   mcpProp("boolean", "同时改写其他文档里指向本文档的相对链接，默认 false"),
		}, "id"), func(args map[string]any) (string, error) {
			if err := a.requireWritable(); err != nil {
				return "", err
			}
			c, err := a.mcpCollection(mcpArgString(args, "collection"))
			if err != nil {
				return "", err
			}
			d, err := a.mcpDoc(c, mcpArgString(args, "id"))
			if err != nil {
				return "", err
			}
			if err := requireWritableDoc(d); err != nil {
				return "", err
			}
			target, err := a.mcpEnsureFolderPath(c, mcpArgString(args, "folder"))
			if err != nil {
				return "", err
			}
			oldPath := d.Path
			fixed, err := a.moveDocWithLinkFix(c, d, target, mcpArgBool(args, "fixLinks"))
			if err != nil {
				return "", err
			}
			id, newPath, folder := d.ID, d.Path, d.Folder
			a.mcpReload(c)
			return mcpJSON(map[string]any{"id": id, "path": newPath, "folder": folder, "moved": newPath != oldPath, "linksFixed": fixed})
		}),
		deps.write("upsert_doc", "按「目标目录 + 文档显示名」创建或更新文档：0 篇新建、1 篇更新、多篇报 CONFLICT；正文完全相同返回 unchanged 且不写盘。更新只替换正文，不改名称和目录。返回 {action, id, path, dryRun}", "write", mcpSchema(map[string]any{
			"collection":      deps.collection,
			"folder":          mcpProp("string", "目标分组 uid / 路径 / 名称；留空为集合根；不存在时按路径创建"),
			"name":            mcpProp("string", "文档显示名，不需要 .md 扩展名"),
			"content":         mcpProp("string", "正文；整篇替换"),
			"expectedVersion": mcpProp("string", "读取文档时拿到的 version；提供后若正文已被修改则返回 CONFLICT"),
			"dryRun":          mcpProp("boolean", "只校验不写入"),
		}, "name", "content"), func(args map[string]any) (string, error) {
			if err := a.requireWritable(); err != nil {
				return "", err
			}
			c, err := a.mcpCollection(mcpArgString(args, "collection"))
			if err != nil {
				return "", err
			}
			content, err := rawContent(args)
			if err != nil {
				return "", err
			}
			dry := mcpArgBool(args, "dryRun")
			res, err := a.mcpDocUpsertOne(c, mcpArgString(args, "folder"), mcpArgString(args, "name"), content, mcpArgString(args, "expectedVersion"), dry)
			if err != nil {
				return "", err
			}
			if !dry && res.Action != "unchanged" {
				a.mcpReload(c)
			}
			return mcpJSON(map[string]any{"action": res.Action, "id": res.ID, "path": res.Path, "dryRun": dry})
		}),
		deps.write("import_docs", "批量新增或更新文档（规则同 upsert_doc）：docs 必填、最多 100 篇；条目带 uid 时按编号匹配并可在目录间移动；单条失败不中断，逐条返回 {index, action, id, path, error}；deleteMissing=true 时把 pruneFolder 内未被本批保留的文档移入回收站；fixLinks=true 时移动后同时修正其他文档的相对链接。返回 {dryRun, created, updated, unchanged, moved, deleted, failed, items, deletedItems?, batch}", "write", mcpSchema(importProps(true), "docs"), func(args map[string]any) (string, error) {
			if err := a.requireWritable(); err != nil {
				return "", err
			}
			c, err := a.mcpCollection(mcpArgString(args, "collection"))
			if err != nil {
				return "", err
			}
			entries, err := mcpDocImportRows(args)
			if err != nil {
				return "", err
			}
			out, changed, err := a.runDocImport(c, entries, mcpArgBool(args, "deleteMissing"), mcpArgString(args, "pruneFolder"), mcpArgBool(args, "fixLinks"), mcpArgBool(args, "dryRun"))
			if err != nil {
				return "", err
			}
			if changed {
				a.mcpReload(c)
			}
			return mcpJSON(out)
		}),
		deps.read("preview_doc_import", "预览文档导入、移动与删除：与 import_docs 相同的 docs / deleteMissing / pruneFolder / fixLinks 参数，但不写入任何文件，逐条列出 created / updated / unchanged / moved / deleted 清单。返回 {dryRun: true, created, updated, unchanged, moved, deleted, failed, items, deletedItems?}", "read", mcpSchema(importProps(false), "docs"), func(args map[string]any) (string, error) {
			c, err := a.mcpCollection(mcpArgString(args, "collection"))
			if err != nil {
				return "", err
			}
			entries, err := mcpDocImportRows(args)
			if err != nil {
				return "", err
			}
			out, _, err := a.runDocImport(c, entries, mcpArgBool(args, "deleteMissing"), mcpArgString(args, "pruneFolder"), mcpArgBool(args, "fixLinks"), true)
			if err != nil {
				return "", err
			}
			return mcpJSON(out)
		}),
		deps.read("check_doc_links", "检查集合内文档之间的相对链接与图片引用是否存在；跳过代码块、行内代码和外部链接。返回 {broken, issues: [{source, link, target, reason}]}", "read", mcpSchema(map[string]any{"collection": deps.collection}), func(args map[string]any) (string, error) {
			c, err := a.mcpCollection(mcpArgString(args, "collection"))
			if err != nil {
				return "", err
			}
			issues := checkDocLinks(c)
			return mcpJSON(map[string]any{"broken": len(issues), "issues": issues})
		}),
		deps.read("list_doc_batches", "列出集合的文档导入批次记录（新→旧）。返回 [{id, at, created, updated, moved, deleted}]", "read", mcpSchema(map[string]any{"collection": deps.collection}), func(args map[string]any) (string, error) {
			c, err := a.mcpCollection(mcpArgString(args, "collection"))
			if err != nil {
				return "", err
			}
			return mcpJSON(listDocBatches(c))
		}),
		deps.write("restore_doc_batch", "按 import_docs 返回的批次号恢复：撤销本批新建的文档（移入回收站）、恢复本批更新文档的原正文、把本批移动的文档移回原目录、恢复本批删除的文档；批次之后又被改过的文档会跳过并说明原因。dryRun=true 只列出将恢复/跳过的项。返回 {dryRun, restored, skipped, failed, items}", "write", mcpSchema(map[string]any{
			"collection": deps.collection,
			"batch":      mcpProp("string", "批次号（import_docs 返回的 batch 或 list_doc_batches 列出）"),
			"dryRun":     mcpProp("boolean", "只列出将恢复/跳过的项，不写入"),
		}, "batch"), func(args map[string]any) (string, error) {
			if err := a.requireWritable(); err != nil {
				return "", err
			}
			c, err := a.mcpCollection(mcpArgString(args, "collection"))
			if err != nil {
				return "", err
			}
			batchID := mcpArgString(args, "batch")
			if batchID == "" {
				return "", errMissingArg(T("缺少 batch"))
			}
			dry := mcpArgBool(args, "dryRun")
			out, changed, err := a.restoreDocBatch(c, batchID, dry)
			if err != nil {
				return "", err
			}
			if changed {
				a.mcpReload(c)
			}
			return mcpJSON(out)
		}),
	}
}
