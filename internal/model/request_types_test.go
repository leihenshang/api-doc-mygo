package model

import (
	"slices"
	"testing"
)

// MCPAuthTypes 是有意收窄的子集（basic/apikey 要在界面里填凭据），但它必须
// 落在 AuthTypes 里：否则 MCP 写进来的值写盘校验会拒掉。
func TestMCPAuthTypesIsSubsetOfAuthTypes(t *testing.T) {
	for _, v := range MCPAuthTypes {
		if !slices.Contains(AuthTypes, v) {
			t.Errorf("MCPAuthTypes 里的 %q 不在 AuthTypes 里", v)
		}
	}
}

// 清单本身的两条性质：值不重复；空串不进清单（空串是各使用处单独放行的
// 合法空值，混进清单会让「未填写」也变成下拉里的一个选项）。
func TestTypeListsAreUniqueAndCarryNoEmpty(t *testing.T) {
	lists := map[string][]string{
		"Methods":       Methods,
		"BodyTypes":     BodyTypes,
		"AuthTypes":     AuthTypes,
		"MCPAuthTypes":  MCPAuthTypes,
		"AuthLocations": AuthLocations,
		"Kinds":         Kinds,
	}
	for name, values := range lists {
		if len(values) == 0 {
			t.Errorf("%s 是空清单", name)
		}
		seen := map[string]bool{}
		for _, v := range values {
			if v == "" {
				t.Errorf("%s 里有空串", name)
			}
			if seen[v] {
				t.Errorf("%s 里 %q 重复", name, v)
			}
			seen[v] = true
		}
	}
}
