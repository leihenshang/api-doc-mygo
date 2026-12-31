package app

// MCP 的文档工具：列出、读取、创建、更新、插图与删除。

import (
	"strings"

	"api-doc-mygo/internal/mcp"
)

func (a *app) mcpDocTools(deps mcpToolDeps) []mcp.Tool {
	return []mcp.Tool{
		deps.read("list_docs", "列出集合内 Markdown 文档。返回 [{id, uid, name, folder, path, updatedAt, words, version}]（updatedAt 为文件最后修改时间，words 为非空白字符数，version 为正文校验值，可用于比较内容是否变化）", "read", mcpSchema(map[string]any{"collection": deps.collection}), func(args map[string]any) (string, error) {
			c, err := a.mcpCollection(mcpArgString(args, "collection"))
			if err != nil {
				return "", err
			}
			out := make([]map[string]any, 0)
			for _, d := range allDocs(c) {
				out = append(out, map[string]any{
					"id": d.ID, "uid": d.UID, "name": d.Name, "folder": d.Folder, "path": d.Path,
					"updatedAt": docUpdatedAt(c, d), "words": docWordCount(d.Content), "version": docVersion(d.Content),
				})
			}
			return mcpJSON(out)
		}),
		deps.read("get_doc", "读取文档内容。startLine 从 1 开始、maxLines 限制行数、outline=true 只返标题大纲；返回 {id, uid, name, path, totalLines, startLine, endLine, content, truncated, version, updatedAt, words}；version 用于 update_doc 的 expectedVersion", "read", mcpSchema(map[string]any{
			"collection": deps.collection, "id": deps.id,
			"startLine": mcpProp("number", "起始行，从 1 开始；留空从头读"),
			"maxLines":  mcpProp("number", "最多读取行数；留空读全文"),
			"outline":   mcpProp("boolean", "只返回标题大纲"),
		}, "id"), func(args map[string]any) (string, error) {
			c, err := a.mcpCollection(mcpArgString(args, "collection"))
			if err != nil {
				return "", err
			}
			d, err := a.mcpDoc(c, mcpArgString(args, "id"))
			if err != nil {
				return "", err
			}
			out := docSlice(d, mcpArgInt(args, "startLine"), mcpArgInt(args, "maxLines"), mcpArgBool(args, "outline"))
			out["version"] = docVersion(d.Content)
			out["updatedAt"] = docUpdatedAt(c, d)
			out["words"] = docWordCount(d.Content)
			return mcpJSON(out)
		}),
		deps.write("create_doc", "创建 Markdown 文档。name 必填且不带 .md 扩展名（自动补）；folder 接受分组 uid/路径/名称，不存在时按路径创建；content 为正文。返回 {id, path}", "write", mcpSchema(map[string]any{
			"collection": deps.collection,
			"name":       mcpProp("string", "文档名，不需要扩展名"),
			"folder":     mcpProp("string", "分组路径；留空为集合根"),
			"content":    mcpProp("string", "正文"),
		}, "name"), func(args map[string]any) (string, error) {
			if err := a.requireWritable(); err != nil {
				return "", err
			}
			c, err := a.mcpCollection(mcpArgString(args, "collection"))
			if err != nil {
				return "", err
			}
			// The store's "文档名不能为空" is a plain error, so the code came out
			// FAILED where the schema declared name as required; say it here.
			if mcpArgString(args, "name") == "" {
				return "", errMissingArg(T("缺少 name"))
			}
			// The folder argument accepts a uid, a path or a name, like every
			// other tool that takes one. Passing it straight to createDoc made
			// a folder named after the uid. A folder that does not exist yet is
			// created, so an unresolvable argument is kept as the path.
			docFolder, err := a.mcpFolderPath(c, mcpArgString(args, "folder"), false)
			if err != nil || docFolder == "" {
				docFolder = strings.Trim(mcpArgString(args, "folder"), "/")
			}
			d, err := createDoc(c, docFolder, mcpArgString(args, "name"))
			if err != nil {
				// store 的错误是普通错误（「文档 X 已存在」）：同名文档是状态冲突，
				// 返回 CONFLICT 让客户端能区分「参数错」与「已存在」。
				if strings.Contains(err.Error(), "已存在") {
					return "", errConflict("%s", err.Error())
				}
				return "", err
			}
			content, cerr := mcpContentArg(args, "content")
			if cerr != nil {
				return "", cerr
			}
			if err := a.saveDocContent(c, d, normalizeDocBody(content)); err != nil {
				return "", err
			}
			a.mcpReload(c)
			return mcpJSON(map[string]any{"id": d.ID, "path": d.Path})
		}),
		deps.write("update_doc", "用 content 整篇替换文档正文（不是追加）；请先 get_doc 读全文再改。expectedVersion 可选：传读取时的 version，文档已被修改则返回 CONFLICT 且不写入。返回 {id, updated}", "write", mcpSchema(map[string]any{
			"collection": deps.collection, "id": deps.id, "content": mcpProp("string", "正文"),
			"expectedVersion": mcpProp("string", "读取文档时拿到的 version；提供后若正文已被修改则返回 CONFLICT"),
		}, "id", "content"), func(args map[string]any) (string, error) {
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
			if want := strings.TrimSpace(mcpArgString(args, "expectedVersion")); want != "" && docVersion(d.Content) != want {
				return "", docVersionConflict(d)
			}
			content, cerr := mcpContentArg(args, "content")
			if cerr != nil {
				return "", cerr
			}
			// saveDocContent restores the old body when the write is refused
			// (another program changed the file): a failed write must not leave
			// the in-memory document holding content that never reached disk.
			if err := a.saveDocContent(c, d, normalizeDocBody(content)); err != nil {
				return "", err
			}
			a.mcpReload(c)
			return mcpJSON(map[string]any{"id": d.ID, "path": d.Path, "version": docVersion(d.Content), "updated": true})
		}),
		deps.write("save_doc_image", "把 base64 图片写入集合 assets/ 并按内容哈希去重；data 可带 data:image/...;base64, 前缀，仅接受 PNG/JPEG/GIF/WebP，解码后最大 4 MB；append=true 才会在文末追加 Markdown 引用（默认 false 只保存文件）。返回 {id, link, appended}", "write", mcpSchema(map[string]any{
			"collection": deps.collection, "id": deps.id,
			"data":   mcpProp("string", "图片 base64（可带 data:image/png;base64, 前缀）"),
			"alt":    mcpProp("string", "替代文字"),
			"append": mcpProp("boolean", "追加到文末；false 只保存文件"),
		}, "id", "data"), func(args map[string]any) (string, error) {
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
			data, err := decodeImageArg(mcpArgString(args, "data"))
			if err != nil {
				return "", err
			}
			if len(data) > mcpMaxImageBytes {
				return "", errInvalidArg(T("图片过大：最多 %d MB，本次 %d 字节"), mcpMaxImageBytes>>20, len(data))
			}
			link, err := saveDocImage(c, d, data, mcpArgString(args, "alt"))
			if err != nil {
				return "", err
			}
			if mcpArgBool(args, "append") {
				if !strings.HasSuffix(d.Content, "\n") {
					d.Content += "\n"
				}
				d.Content += "\n" + link + "\n"
				if err := saveDoc(c, d); err != nil {
					return "", err
				}
			}
			a.mcpReload(c)
			return mcpJSON(map[string]any{"id": d.ID, "link": link, "appended": mcpArgBool(args, "append")})
		}),
		deps.write("delete_doc", "把文档移入回收站并加入待删清单，下次同步会从服务器删除该文档（可先用 list_trash 查看，restore_trash 恢复）。返回 {trashed: 原路径}", "write", mcpSchema(map[string]any{"collection": deps.collection, "id": deps.id}, "id"), func(args map[string]any) (string, error) {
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
			if err := a.recordPendingDelete(c, "doc", d.ID, d.Name); err != nil {
				return "", err
			}
			if err := deleteDocFile(c, d); err != nil {
				_ = a.dropPendingDelete(c, d.ID)
				return "", err
			}
			a.mcpReload(c)
			return mcpJSON(map[string]any{"trashed": d.Path})
		}),
	}
}
