package store

// 同步绑定的加载：model 只把 .sync.json 解析成值；把旧版明文令牌就地封装、
// 读本机密钥这一步是持久化副作用，留在这一层，model 才能保持纯值。

import (
	"api-doc-mygo/internal/model"
	"api-doc-mygo/internal/syncing"
)

// LoadSyncBinding reads a root's .sync.json and seals a legacy plaintext token
// in place. The migration used to live in model, which made a value layer
// import the encryption package; here it is next to the file it writes.
func LoadSyncBinding(dir string) model.SyncBinding {
	b := model.LoadSyncBinding(dir)
	migratePlaintextToken(dir, &b)
	return b
}

// migratePlaintextToken re-seals a legacy plaintext token. Failure leaves the
// binding usable: an unsealed token still authenticates, just less safely.
func migratePlaintextToken(dir string, b *model.SyncBinding) {
	if b == nil || b.TokenEnc == "" || syncing.IsSealedPAT(b.TokenEnc) {
		return
	}
	sealed, err := syncing.SealPAT(b.TokenEnc, "")
	if err != nil {
		return
	}
	b.TokenEnc = sealed
	_ = model.SaveSyncBinding(dir, *b)
}
