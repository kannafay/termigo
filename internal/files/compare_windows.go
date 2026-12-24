package files

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/pkg/sftp"
)

type FileDiff struct {
	LocalPath  string `json:"localPath"`
	RemotePath string `json:"remotePath"`
	Identical  bool   `json:"identical"`
	Patch      string `json:"patch"`
	LocalSize  int64  `json:"localSize"`
	RemoteSize int64  `json:"remoteSize"`
	Added      int    `json:"added"`
	Removed    int    `json:"removed"`
}

// Compare reads a local and a remote UTF-8 text file (up to 2 MiB each) and
// produces a unified diff compatible with the diff viewer.
func Compare(
	ctx context.Context,
	client *sftp.Client,
	localDir, localName, remoteDir, remoteName string,
	activity func(),
) (FileDiff, error) {
	if !validName(localName) || !validName(remoteName) ||
		!filepath.IsAbs(localDir) || len(filepath.VolumeName(localDir)) != 2 ||
		!path.IsAbs(remoteDir) || strings.ContainsRune(remoteDir, 0) {
		return FileDiff{}, errors.New("无效的文件路径或文件名")
	}
	root, err := os.OpenRoot(filepath.Clean(localDir))
	if err != nil {
		return FileDiff{}, errors.New("无法打开本地目录")
	}
	defer func() { _ = root.Close() }()

	localInfo, err := root.Lstat(localName)
	if err != nil {
		return FileDiff{}, errors.New("本地文件不存在或无法读取")
	}
	if !localInfo.Mode().IsRegular() {
		return FileDiff{}, errors.New("只能对比普通文本文件")
	}
	if localInfo.Size() > maxTextSize {
		return FileDiff{}, errTextTooLarge
	}
	lf, err := root.Open(localName)
	if err != nil {
		return FileDiff{}, errors.New("本地文件不存在或无法读取")
	}
	localRaw, err := io.ReadAll(io.LimitReader(lf, maxTextSize+1))
	_ = lf.Close()
	if err != nil {
		return FileDiff{}, errors.New("本地文件不存在或无法读取")
	}
	if err := validateText(localRaw); err != nil {
		return FileDiff{}, err
	}

	remoteDoc, err := ReadText(ctx, client, remoteDir, remoteName, activity)
	if err != nil {
		return FileDiff{}, err
	}

	localText := strings.TrimPrefix(string(localRaw), bom)
	localText = strings.ReplaceAll(strings.ReplaceAll(localText, "\r\n", "\n"), "\r", "\n")
	remoteText := remoteDoc.Text

	result := FileDiff{
		LocalPath:  filepath.Join(filepath.Clean(localDir), localName),
		RemotePath: path.Join(path.Clean(remoteDir), remoteName),
		LocalSize:  localInfo.Size(),
		RemoteSize: int64(len(remoteText)),
	}
	if localText == remoteText {
		result.Identical = true
		return result, nil
	}
	patch, added, removed := unifiedDiff(splitDiffLines(localText), splitDiffLines(remoteText), 3)
	result.Patch = patch
	result.Added = added
	result.Removed = removed
	return result, nil
}

func splitDiffLines(text string) []string {
	if text == "" {
		return nil
	}
	text = strings.TrimSuffix(text, "\n")
	return strings.Split(text, "\n")
}

type diffOp struct {
	kind byte // ' ', '-', '+'
	line string
}

// unifiedDiff computes a compact Myers/LCS line diff (falling back to whole-hunk
// diff when files exceed 4000 lines to keep memory and latency bounded).
func unifiedDiff(a, b []string, context int) (string, int, int) {
	ops := diffLines(a, b)
	added, removed := 0, 0
	for _, op := range ops {
		switch op.kind {
		case '+':
			added++
		case '-':
			removed++
		}
	}
	type indexedOp struct {
		op   diffOp
		oldL int
		newL int
	}
	seq := make([]indexedOp, len(ops))
	oi, ni := 1, 1
	for i, op := range ops {
		seq[i] = indexedOp{op: op, oldL: oi, newL: ni}
		if op.kind != '+' {
			oi++
		}
		if op.kind != '-' {
			ni++
		}
	}

	var out strings.Builder
	i := 0
	for i < len(seq) {
		for i < len(seq) && seq[i].op.kind == ' ' {
			i++
		}
		if i >= len(seq) {
			break
		}
		start := max(0, i-context)
		end := i
		for end < len(seq) {
			if seq[end].op.kind != ' ' {
				end++
				continue
			}
			run := 0
			for end+run < len(seq) && seq[end+run].op.kind == ' ' {
				run++
			}
			if end+run >= len(seq) || run > context*2 {
				end = min(len(seq), end+context)
				break
			}
			end += run
		}
		oldStart, newStart := seq[start].oldL, seq[start].newL
		oldCount, newCount := 0, 0
		for j := start; j < end; j++ {
			if seq[j].op.kind != '+' {
				oldCount++
			}
			if seq[j].op.kind != '-' {
				newCount++
			}
		}
		fmt.Fprintf(&out, "@@ -%d,%d +%d,%d @@\n", oldStart, oldCount, newStart, newCount)
		for j := start; j < end; j++ {
			out.WriteByte(seq[j].op.kind)
			out.WriteString(seq[j].op.line)
			out.WriteByte('\n')
		}
		i = end
	}
	return out.String(), added, removed
}

func diffLines(a, b []string) []diffOp {
	// Trim common prefix and suffix first for fast edits on large files.
	prefix := 0
	for prefix < len(a) && prefix < len(b) && a[prefix] == b[prefix] {
		prefix++
	}
	suffix := 0
	for suffix < len(a)-prefix && suffix < len(b)-prefix && a[len(a)-1-suffix] == b[len(b)-1-suffix] {
		suffix++
	}
	midA := a[prefix : len(a)-suffix]
	midB := b[prefix : len(b)-suffix]

	ops := make([]diffOp, 0, len(a)+len(b))
	for i := range prefix {
		ops = append(ops, diffOp{' ', a[i]})
	}
	if len(midA)*len(midB) > 4_000_000 {
		for _, line := range midA {
			ops = append(ops, diffOp{'-', line})
		}
		for _, line := range midB {
			ops = append(ops, diffOp{'+', line})
		}
	} else {
		ops = append(ops, lcsDiff(midA, midB)...)
	}
	for i := len(a) - suffix; i < len(a); i++ {
		ops = append(ops, diffOp{' ', a[i]})
	}
	return ops
}

func lcsDiff(a, b []string) []diffOp {
	m, n := len(a), len(b)
	dp := make([]int, (m+1)*(n+1))
	stride := n + 1
	for i := m - 1; i >= 0; i-- {
		row := i * stride
		next := (i + 1) * stride
		for j := n - 1; j >= 0; j-- {
			if a[i] == b[j] {
				dp[row+j] = dp[next+j+1] + 1
			} else if dp[next+j] >= dp[row+j+1] {
				dp[row+j] = dp[next+j]
			} else {
				dp[row+j] = dp[row+j+1]
			}
		}
	}
	ops := make([]diffOp, 0, m+n)
	i, j := 0, 0
	for i < m && j < n {
		switch {
		case a[i] == b[j]:
			ops = append(ops, diffOp{' ', a[i]})
			i++
			j++
		case dp[(i+1)*stride+j] >= dp[i*stride+j+1]:
			ops = append(ops, diffOp{'-', a[i]})
			i++
		default:
			ops = append(ops, diffOp{'+', b[j]})
			j++
		}
	}
	for i < m {
		ops = append(ops, diffOp{'-', a[i]})
		i++
	}
	for j < n {
		ops = append(ops, diffOp{'+', b[j]})
		j++
	}
	return ops
}
