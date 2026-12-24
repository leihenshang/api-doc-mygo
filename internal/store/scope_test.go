package store

import "testing"

// 停用的下层变量不能顶掉上层同名启用变量（与共享 varx 的「停用=不存在」一致）。
func TestMergeScopeKVsDisabledDoesNotShadow(t *testing.T) {
	inherited := []KV{{Name: "token", Value: "parent", Enabled: true}}
	over := []KV{{Name: "token", Value: "off", Enabled: false}}
	got := mergeScopeKVs(inherited, over)
	if len(got) != 2 {
		t.Fatalf("rows = %+v", got)
	}
	found := false
	for _, v := range got {
		if v.Name == "token" && v.Enabled && v.Value == "parent" {
			found = true
		}
	}
	if !found {
		t.Fatalf("父层启用值被停用行顶掉: %+v", got)
	}
}

// 本机无法解封的敏感值应保留原密文，读写一轮不得覆盖成空串。
func TestScopeSecretUnreadablePreserved(t *testing.T) {
	sealed := "seal:v1:bm90LWEtdmFsaWQtY2lwaGVydGV4dA=="
	model, unreadable := scopeVarsToModel([]scopeVarFile{{Name: "token", Value: sealed, Enabled: true, Secret: true}})
	if len(model) != 1 || model[0].Value != sealed || !model[0].Secret {
		t.Fatalf("解封失败不应丢密文: %+v", model)
	}
	if len(unreadable) != 1 || unreadable[0] != "token" {
		t.Fatalf("应报告无法解密的变量名: %v", unreadable)
	}
	back, err := scopeVarsFromModel(model)
	if err != nil {
		t.Fatal(err)
	}
	if len(back) != 1 || back[0].Value != sealed || !back[0].Secret {
		t.Fatalf("回写应保持密文原样: %+v", back)
	}
}
