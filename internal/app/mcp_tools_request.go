package app

// MCP 的请求写工具：新增、更新、批量导入、删除、移动与请求级变量。

import (
	"strings"

	"api-doc-mygo/internal/mcp"
)

func (a *app) mcpRequestTools(deps mcpToolDeps) []mcp.Tool {
	return []mcp.Tool{
		deps.write("create_request", "新建请求并写入集合。name 必填；同名不覆盖，自动加 -2、-3 后缀；按目录+方法+URL 的幂等导入请用 upsert_request。返回 {id, name}", "write", deps.reqCreateSchema, func(args map[string]any) (string, error) {
			if err := a.requireWritable(); err != nil {
				return "", err
			}
			c, err := a.mcpCollection(mcpArgString(args, "collection"))
			if err != nil {
				return "", err
			}
			// The schema names name as required; an empty argument used to create
			// a request called "MCP Request" with an empty URL.
			if mcpArgString(args, "name") == "" {
				return "", errMissingArg(T("缺少 name"))
			}
			// newRequest 预置的空行是编辑器的草稿行；直接落盘就是垃圾数据，
			// 回读时还会变成一条「没有名字的请求头」。MCP 只写调用方给的字段。
			r := newRequest()
			r.Params, r.Headers, r.Vars = nil, nil, nil
			// 与 CreateRequest 一致：没有 uid 的请求在同步里是二等公民。
			r.UID = newPackageUID("request")
			r.Name = "MCP Request"
			// A uid or name in folder becomes a real path, or the request lands
			// in a directory named after the uid.
			if args, err = a.resolveArgsFolder(c, args); err != nil {
				return "", err
			}
			if err := applyRequestArgs(r, args); err != nil {
				return "", err
			}
			if r.Folder != "" {
				if _, err := ensureFolderPath(c, r.Folder); err != nil {
					return "", err
				}
			}
			if err := writeImportedRequest(c, r); err != nil {
				return "", err
			}
			a.mcpReload(c)
			return mcpJSON(map[string]any{"id": r.ID, "name": r.Name})
		}),
		deps.write("upsert_request", "按「目录 + 大写方法(默认 GET) + URL(含查询串，params 会合入 URL 比较)」定位同一个请求：0 个匹配新建、1 个更新、多个返回 CONFLICT；dryRun=true 只校验不写入。返回 {action, id, dryRun}", "write",
			mcpSchema(deps.upsertProps, "url"), func(args map[string]any) (string, error) {
				c, err := a.mcpCollection(mcpArgString(args, "collection"))
				if err != nil {
					return "", err
				}
				dry := mcpArgBool(args, "dryRun")
				res, err := a.mcpUpsertOne(c, args, dry)
				if err != nil {
					return "", err
				}
				if !dry && res.Action != "unchanged" {
					a.mcpReload(c)
				}
				return mcpJSON(map[string]any{"action": res.Action, "id": res.ID, "dryRun": dry})
			}),
		deps.write("import_requests", "批量 upsert 请求（规则同 upsert_request）。requests 必填、每次最多 200 条；单条失败不中断整批，逐条返回 {index, action, id, error}；返回 {dryRun, created, updated, unchanged, failed, items}", "write",
			mcpSchema(map[string]any{
				"collection": deps.collection,
				"requests": map[string]any{"type": "array", "description": "请求对象数组；每项字段同 upsert_request，url 必填，最多 200 条",
					"items": deps.importItemSchema},
				"dryRun": mcpProp("boolean", "只校验不写入"),
			}, "requests"), func(args map[string]any) (string, error) {
				c, err := a.mcpCollection(mcpArgString(args, "collection"))
				if err != nil {
					return "", err
				}
				rows := mcpRows(args["requests"])
				if len(rows) == 0 {
					return "", errMissingArg(T("缺少 requests：至少要有一条"))
				}
				if len(rows) > mcpImportLimit {
					return "", errInvalidArg(T("一次最多导入 %d 条，本次 %d 条"), mcpImportLimit, len(rows))
				}
				dry := mcpArgBool(args, "dryRun")
				items := make([]map[string]any, 0, len(rows))
				created, updated, unchanged, failed := 0, 0, 0, 0
				for i, row := range rows {
					res, uerr := a.mcpUpsertOne(c, row, dry)
					item := map[string]any{"index": i, "action": res.Action, "id": res.ID}
					switch {
					case uerr != nil:
						// 一条失败不该中断整批：把错误带回给调用方，其余继续。
						item["error"] = uerr.Error()
						failed++
					case res.Action == "created":
						created++
					case res.Action == "updated":
						updated++
					default:
						unchanged++
					}
					items = append(items, item)
				}
				if !dry && created+updated > 0 {
					a.mcpReload(c)
				}
				return mcpJSON(map[string]any{
					"dryRun": dry, "created": created, "updated": updated,
					"unchanged": unchanged, "failed": failed, "items": items,
				})
			}),
		deps.read("preview_request_import", "只读预览批量请求导入（参数同 import_requests，不写入任何文件、不弹确认框）：逐条列出将要执行的动作与错误。返回 {dryRun: true, created, updated, unchanged, failed, items}", "read",
			mcpSchema(map[string]any{
				"collection": deps.collection,
				"requests": map[string]any{"type": "array", "description": "请求对象数组；每项字段同 upsert_request，url 必填，最多 200 条",
					"items": deps.importItemSchema},
			}, "requests"), func(args map[string]any) (string, error) {
				c, err := a.mcpCollection(mcpArgString(args, "collection"))
				if err != nil {
					return "", err
				}
				rows := mcpRows(args["requests"])
				if len(rows) == 0 {
					return "", errMissingArg(T("缺少 requests：至少要有一条"))
				}
				if len(rows) > mcpImportLimit {
					return "", errInvalidArg(T("一次最多导入 %d 条，本次 %d 条"), mcpImportLimit, len(rows))
				}
				items := make([]map[string]any, 0, len(rows))
				created, updated, unchanged, failed := 0, 0, 0, 0
				for i, row := range rows {
					res, uerr := a.mcpUpsertOne(c, row, true)
					item := map[string]any{"index": i, "action": res.Action, "id": res.ID}
					switch {
					case uerr != nil:
						item["error"] = uerr.Error()
						failed++
					case res.Action == "created":
						created++
					case res.Action == "updated":
						updated++
					default:
						unchanged++
					}
					items = append(items, item)
				}
				return mcpJSON(map[string]any{
					"dryRun": true, "created": created, "updated": updated,
					"unchanged": unchanged, "failed": failed, "items": items,
				})
			}),
		deps.write("update_request", "按 id 修改已有请求：只覆盖传入的字段，数组字段传了就整体替换；传 folder 会移动文件；id/uid 不可改。返回 {id, updated}", "write", deps.reqUpdateSchema, func(args map[string]any) (string, error) {
			if err := a.requireWritable(); err != nil {
				return "", err
			}
			c, err := a.mcpCollection(mcpArgString(args, "collection"))
			if err != nil {
				return "", err
			}
			r, err := a.mcpRequest(c, mcpArgString(args, "id"))
			if err != nil {
				return "", err
			}
			if err := requireWritableRequest(r); err != nil {
				return "", err
			}
			oldFolder := strings.Trim(r.Folder, "/")
			// Work on a clone: a failed saveRequest (another program changed the
			// file) or a validation error halfway through applyRequestArgs must
			// not leave the shared in-memory request half-modified.
			draft := r.Clone()
			if err := applyRequestArgs(draft, args); err != nil {
				return "", err
			}
			// 传 folder 是移动文件，不只是改内存字段：先把 folder 参数还原成旧值，
			// 写完其余字段再调用 moveRequestFile 落盘并更新 id。
			targetFolder := strings.Trim(draft.Folder, "/")
			moved := targetFolder != oldFolder
			if moved {
				resolved, ferr := a.mcpEnsureFolderPath(c, targetFolder)
				if ferr != nil {
					return "", ferr
				}
				targetFolder = resolved
				draft.Folder = oldFolder
			}
			if err := saveRequest(c, draft); err != nil {
				return "", mapSaveErr(err)
			}
			if moved {
				if _, err := moveRequestFile(c, draft, targetFolder); err != nil {
					// 字段已落盘但移动失败：返回明确错误，磁盘上的字段变更已生效，
					// 调用方可重试移动；内存对象仍以磁盘为准（mcpReload 会重读）。
					a.mcpReload(c)
					return "", err
				}
			}
			a.mcpReload(c)
			return mcpJSON(map[string]any{"id": draft.ID, "updated": true})
		}),
		deps.write("delete_request", "把请求移入回收站并加入待删清单，下次同步会从服务器删除该接口（可先用 list_trash 查看，restore_trash 恢复）。返回 {trashed: 原路径}", "write", mcpSchema(map[string]any{"collection": deps.collection, "id": deps.reqID}, "id"), func(args map[string]any) (string, error) {
			if err := a.requireWritable(); err != nil {
				return "", err
			}
			c, err := a.mcpCollection(mcpArgString(args, "collection"))
			if err != nil {
				return "", err
			}
			r, err := a.mcpRequest(c, mcpArgString(args, "id"))
			if err != nil {
				return "", err
			}
			if err := requireWritableRequest(r); err != nil {
				return "", err
			}
			if err := a.recordPendingDelete(c, "api", r.UID, r.Name); err != nil {
				return "", err
			}
			a.removeRequestExamplesForDelete(c, r)
			if err := deleteRequestFile(c, r); err != nil {
				_ = a.dropPendingDelete(c, r.UID)
				return "", err
			}
			a.mcpReload(c)
			return mcpJSON(map[string]any{"trashed": r.ID})
		}),
		deps.write("move_request", "移动请求到分组（folder 接受分组 uid、路径或名称，不存在时按路径创建；留空为集合根）。返回 {id, uid, folder}", "write", mcpSchema(map[string]any{"collection": deps.collection, "id": deps.id, "folder": mcpProp("string", "目标分组 uid / 路径 / 名称；留空为集合根")}, "id"), func(args map[string]any) (string, error) {
			if err := a.requireWritable(); err != nil {
				return "", err
			}
			c, err := a.mcpCollection(mcpArgString(args, "collection"))
			if err != nil {
				return "", err
			}
			r, err := a.mcpRequest(c, mcpArgString(args, "id"))
			if err != nil {
				return "", err
			}
			if err := requireWritableRequest(r); err != nil {
				return "", err
			}
			folder, err := a.mcpEnsureFolderPath(c, mcpArgString(args, "folder"))
			if err != nil {
				return "", err
			}
			id, err := moveRequestFile(c, r, folder)
			if err != nil {
				return "", err
			}
			a.mcpReload(c)
			return mcpJSON(map[string]any{"id": id, "uid": r.UID, "folder": folder})
		}),
		deps.write("set_request_vars", "用 vars 整体替换请求级变量。返回 {count}", "write", mcpSchema(map[string]any{"collection": deps.collection, "id": deps.id, "vars": deps.kvList("变量行；传数组即整体替换")}, "id", "vars"), func(args map[string]any) (string, error) {
			if err := a.requireWritable(); err != nil {
				return "", err
			}
			c, err := a.mcpCollection(mcpArgString(args, "collection"))
			if err != nil {
				return "", err
			}
			r, err := a.mcpRequest(c, mcpArgString(args, "id"))
			if err != nil {
				return "", err
			}
			if err := requireWritableRequest(r); err != nil {
				return "", err
			}
			// schema 里 vars 是必填：漏传时不能当成「清空」静默执行。
			if _, ok := args["vars"]; !ok {
				return "", errMissingArg(T("缺少 vars"))
			}
			draft := r.Clone()
			draft.Vars = mcpKVs(args["vars"])
			if err := saveRequest(c, draft); err != nil {
				return "", mapSaveErr(err)
			}
			a.mcpReload(c)
			return mcpJSON(map[string]any{"count": len(draft.Vars)})
		}),
	}
}
