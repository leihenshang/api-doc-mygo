package app

import "strings"

// 响应对比：按行的最小编辑，不追求学术意义的 diff。历史里的两条记录通常
// 是同一请求的两次发送，JSON 的键顺序稳定，逐行比对已经能说明变化；
// 中间块用 LCS，超过阈值就退化成「整段删除 + 整段插入」，避免卡住界面。

type diffKind int8

const (
	diffSame diffKind = iota
	diffDel
	diffAdd
)

type diffLine struct {
	Kind diffKind
	Text string
}

// maxDiffCells caps the LCS table. Two 500-line bodies already mean 250k
// cells; beyond this the middle block is reported as wholesale changes.
const maxDiffCells = 250_000

// lineDiff returns the line-level changes from a to b: same lines in order,
// removed lines before the added ones that replace them.
func lineDiff(a, b string) []diffLine {
	al := splitDiffLines(a)
	bl := splitDiffLines(b)
	// Common head and tail are the bulk of an unchanged response; trimming them
	// keeps the LCS table small.
	head := 0
	for head < len(al) && head < len(bl) && al[head] == bl[head] {
		head++
	}
	tail := 0
	for tail < len(al)-head && tail < len(bl)-head && al[len(al)-1-tail] == bl[len(bl)-1-tail] {
		tail++
	}
	out := make([]diffLine, 0, len(al)+len(bl))
	for _, l := range al[:head] {
		out = append(out, diffLine{diffSame, l})
	}
	ma, mb := al[head:len(al)-tail], bl[head:len(bl)-tail]
	if len(ma)*len(mb) > maxDiffCells {
		for _, l := range ma {
			out = append(out, diffLine{diffDel, l})
		}
		for _, l := range mb {
			out = append(out, diffLine{diffAdd, l})
		}
	} else {
		out = append(out, lcsDiff(ma, mb)...)
	}
	for _, l := range al[len(al)-tail:] {
		out = append(out, diffLine{diffSame, l})
	}
	return out
}

func splitDiffLines(s string) []string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	return strings.Split(s, "\n")
}

// lcsDiff is the classic dynamic-programming LCS, then a walk back through the
// table: a match stays, a gap is a removal from a or an addition from b.
func lcsDiff(a, b []string) []diffLine {
	n, m := len(a), len(b)
	dp := make([][]int32, n+1)
	for i := range dp {
		dp[i] = make([]int32, m+1)
	}
	for i := n - 1; i >= 0; i-- {
		for j := m - 1; j >= 0; j-- {
			if a[i] == b[j] {
				dp[i][j] = dp[i+1][j+1] + 1
				continue
			}
			if dp[i+1][j] >= dp[i][j+1] {
				dp[i][j] = dp[i+1][j]
			} else {
				dp[i][j] = dp[i][j+1]
			}
		}
	}
	out := make([]diffLine, 0, n+m)
	i, j := 0, 0
	for i < n && j < m {
		switch {
		case a[i] == b[j]:
			out = append(out, diffLine{diffSame, a[i]})
			i++
			j++
		case dp[i+1][j] >= dp[i][j+1]:
			out = append(out, diffLine{diffDel, a[i]})
			i++
		default:
			out = append(out, diffLine{diffAdd, b[j]})
			j++
		}
	}
	for ; i < n; i++ {
		out = append(out, diffLine{diffDel, a[i]})
	}
	for ; j < m; j++ {
		out = append(out, diffLine{diffAdd, b[j]})
	}
	return out
}

// diffStats counts the changed lines, for the dialog's summary line.
func diffStats(lines []diffLine) (added, removed int) {
	for _, l := range lines {
		switch l.Kind {
		case diffAdd:
			added++
		case diffDel:
			removed++
		}
	}
	return added, removed
}
