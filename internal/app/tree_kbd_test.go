package app

import "testing"

// The tree framework's Left/Right (and assistive technology) set the *bool
// passed to tree.Item directly; it never calls back into the app. The frame
// reads that value from treeOpen at the top and the next rebuild overwrote the
// framework's change, so a keyboard collapse did not stick.
//
// The headless tester cannot put focus on a tree row (confirmed: Tab never
// reaches it), so the keyboard path itself cannot be driven here. What is
// testable — and what the fix consists of — is the commit step: whatever the
// framework decided gets written back after the build.

func TestCommitBranchOpenWritesBack(t *testing.T) {
	a := newApp(nil)
	a.treeOpen = map[string]bool{}

	// Framework closed an open branch.
	a.setBranchOpen("k", true)
	a.commitBranchOpen("k", false)
	if a.branchOpen("k") {
		t.Error("框架折叠没有写回")
	}

	// Framework opened a closed branch.
	a.setBranchOpen("k", false)
	a.commitBranchOpen("k", true)
	if !a.branchOpen("k") {
		t.Error("框架展开没有写回")
	}

	// No change means no write: branchOpen defaults to open for an absent key,
	// and touching it would leave an entry for every row ever drawn.
	a.treeOpen = map[string]bool{}
	a.commitBranchOpen("fresh", true)
	if _, ok := a.treeOpen["fresh"]; ok {
		t.Error("状态没变时不该写入 treeOpen")
	}
}

// A search auto-expands branches for the frame only. That expansion must not be
// committed, or filtering the tree would rewrite the user's collapse state.
func TestCommitBranchOpenIgnoresFilter(t *testing.T) {
	a := newApp(nil)
	a.treeOpen = map[string]bool{"k": false}
	a.setFilter("alpha")
	a.commitBranchOpen("k", true)
	if a.branchOpen("k") {
		t.Error("搜索期间的临时展开被写进了用户的折叠状态")
	}
}
