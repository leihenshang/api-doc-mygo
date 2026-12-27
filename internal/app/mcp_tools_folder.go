package app

// MCP 的分组写工具：创建、重命名、删除分组。

import "api-doc-mygo/internal/mcp"

func (a *app) mcpFolderTools(deps mcpToolDeps) []mcp.Tool {
	return []mcp.Tool{
		deps.write("create_folder", "创建分组（parent 接受分组 uid、路径或名称，留空为集合根）。返回 {path, uid, name, parent}", "write", mcpSchema(map[string]any{"collection": deps.collection, "name": mcpProp("string", "分组名"), "parent": mcpProp("string", "父分组 uid / 路径 / 名称；留空为集合根")}, "name"), func(args map[string]any) (string, error) {
			if err := a.requireWritable(); err != nil {
				return "", err
			}
			c, err := a.mcpCollection(mcpArgString(args, "collection"))
			if err != nil {
				return "", err
			}
			parent, err := a.mcpFolderPath(c, mcpArgString(args, "parent"), false)
			if err != nil {
				return "", err
			}
			rel, err := createFolder(c, parent, mcpArgString(args, "name"))
			if err != nil {
				return "", err
			}
			a.mcpReload(c)
			return mcpJSON(folderResult(c, rel))
		}),
		deps.write("rename_folder", "重命名分组（path 接受分组 uid、路径或名称）。返回 {path, uid, name, parent}", "write", mcpSchema(map[string]any{"collection": deps.collection, "path": mcpProp("string", "分组 uid / 路径 / 名称"), "name": mcpProp("string", "新名称")}, "path", "name"), func(args map[string]any) (string, error) {
			if err := a.requireWritable(); err != nil {
				return "", err
			}
			c, err := a.mcpCollection(mcpArgString(args, "collection"))
			if err != nil {
				return "", err
			}
			f, err := a.mcpFolder(c, mcpArgString(args, "path"))
			if err != nil {
				return "", err
			}
			rel, err := renameFolder(c, f, mcpArgString(args, "name"))
			if err != nil {
				return "", err
			}
			a.mcpReload(c)
			return mcpJSON(folderResult(c, rel))
		}),
		deps.write("delete_folder", "把分组移入回收站（path 接受分组 uid、路径或名称）。非空分组默认只删本地（不传播到服务器）；delete_remote=true 时把子树里接口/文档/子分组一起加入待删。返回 {trashed, path, propagated}", "write", mcpSchema(map[string]any{"collection": deps.collection, "path": mcpProp("string", "分组 uid / 路径 / 名称"), "delete_remote": mcpProp("boolean", "同时删除服务器上的接口/文档/子分组，默认 false 仅删本地")}, "path"), func(args map[string]any) (string, error) {
			if err := a.requireWritable(); err != nil {
				return "", err
			}
			c, err := a.mcpCollection(mcpArgString(args, "collection"))
			if err != nil {
				return "", err
			}
			f, err := a.mcpFolder(c, mcpArgString(args, "path"))
			if err != nil {
				return "", err
			}
			rel, propagated, err := a.deleteFolderForSync(c, f, mcpArgBool(args, "delete_remote"))
			if err != nil {
				return "", err
			}
			a.mcpReload(c)
			return mcpJSON(map[string]any{"trashed": rel, "path": rel, "propagated": propagated})
		}),
	}
}
