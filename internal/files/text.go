package files

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"path"
	"strings"
	"unicode/utf8"

	"github.com/pkg/sftp"
)

const maxTextSize = 8 << 20
const binarySniffSize = 8 << 10
const bom = "\uFEFF"

var (
	errTextTooLarge = errors.New("编辑器仅支持 8 MiB 以内的文本文件")
	errTextEncoding = errors.New("仅支持 UTF-8 文本，二进制或其他编码的文件请下载后查看")
	errTextConflict = errors.New("远程文件已更改，未覆盖。请先复制草稿或重新加载远程版本")
)

type TextDocument struct {
	Text     string `json:"text"`
	Revision string `json:"revision"`
	BOM      bool   `json:"bom"`
	Ending   string `json:"ending"`
	ReadOnly string `json:"readOnly,omitempty"`
}

type TextEdit struct {
	Path     string `json:"path"`
	Name     string `json:"name"`
	Revision string `json:"revision"`
	Text     string `json:"text"`
}

type textSource struct {
	data []byte
	stat *sftp.FileStat
}

// Include the permissions and owner so an edit cannot quietly revert a
// concurrent chmod or chown. Timestamps alone miss equal-size edits.
func (s textSource) revision() string {
	h := sha256.New()
	fmt.Fprintf(h, "%o:%d:%d:", s.stat.Mode, s.stat.UID, s.stat.GID)
	h.Write(s.data)
	return fmt.Sprintf("%x", h.Sum(nil))
}

func isControlByte(c byte) bool {
	return (c < 32 && c != '\n' && c != '\r' && c != '\t' && c != '\f') || c == 0x7f
}

func looksBinary(sample []byte) bool {
	if len(sample) == 0 {
		return false
	}
	for _, c := range sample {
		if isControlByte(c) {
			return true
		}
	}
	// Trim up to 3 trailing bytes in case the prefix cut through a multi-byte UTF-8 rune.
	trimmed := sample
	for i := 0; i < 3 && len(trimmed) > 0 && !utf8.Valid(trimmed); i++ {
		if (trimmed[len(trimmed)-1] & 0xc0) == 0x80 || trimmed[len(trimmed)-1] >= 0xc0 {
			trimmed = trimmed[:len(trimmed)-1]
			continue
		}
		break
	}
	return !utf8.Valid(trimmed)
}

func validateText(data []byte) error {
	if !utf8.Valid(data) {
		return errTextEncoding
	}
	for _, c := range data {
		if isControlByte(c) {
			return errTextEncoding
		}
	}
	if len(data) > maxTextSize {
		return errTextTooLarge
	}
	return nil
}

func (d remoteFolder) readText(ctx context.Context, name string) (textSource, error) {
	if !d.valid(name) {
		return textSource{}, errInvalidName
	}
	if err := d.checkPath(ctx); err != nil {
		return textSource{}, err
	}
	if err := ctx.Err(); err != nil {
		return textSource{}, err
	}
	info, err := d.stat(name)
	if err != nil {
		return textSource{}, changeError(err)
	}
	if !info.Mode().IsRegular() {
		return textSource{}, errors.New("只能打开普通文件")
	}
	stat, ok := info.Sys().(*sftp.FileStat)
	if !ok {
		return textSource{}, errChanged
	}
	if err := ctx.Err(); err != nil {
		return textSource{}, err
	}
	file, err := d.client.Open(path.Join(d.path, name))
	if err != nil {
		return textSource{}, changeError(err)
	}
	defer func() { _ = file.Close() }()
	reader := readerFunc(func(p []byte) (int, error) {
		if err := ctx.Err(); err != nil {
			return 0, err
		}
		if d.activity != nil {
			d.activity()
		}
		return file.Read(p)
	})
	if info.Size() > maxTextSize {
		sample, err := io.ReadAll(io.LimitReader(reader, binarySniffSize))
		if err == nil && looksBinary(sample) {
			return textSource{}, errTextEncoding
		}
		return textSource{}, errTextTooLarge
	}
	data, err := io.ReadAll(io.LimitReader(reader, maxTextSize+1))
	if err != nil {
		return textSource{}, changeError(err)
	}
	if err := ctx.Err(); err != nil {
		return textSource{}, err
	}
	if err := validateText(data); err != nil {
		return textSource{}, err
	}
	if int64(len(data)) != info.Size() {
		return textSource{}, errTextConflict
	}
	return textSource{data, stat}, nil
}

func ReadText(ctx context.Context, client *sftp.Client, dir, name string, activity func()) (TextDocument, error) {
	d := remoteFolder{client, dir, activity}
	src, err := d.readText(ctx, name)
	if err != nil {
		return TextDocument{}, err
	}
	data := string(src.data)
	doc := TextDocument{Revision: src.revision(), BOM: strings.HasPrefix(data, bom), Ending: "LF"}
	data = strings.TrimPrefix(data, bom)
	pairs := strings.Count(data, "\r\n")
	cr, lf := strings.Count(data, "\r")-pairs, strings.Count(data, "\n")-pairs
	switch {
	case pairs > 0 && cr+lf > 0 || cr > 0 && lf > 0:
		doc.Ending = "混合换行"
	case pairs > 0:
		doc.Ending = "CRLF"
	case cr > 0:
		doc.Ending = "CR"
	}
	doc.Text = strings.ReplaceAll(strings.ReplaceAll(data, "\r\n", "\n"), "\r", "\n")
	if _, ok := client.HasExtension("posix-rename@openssh.com"); !ok {
		doc.ReadOnly = "服务器不支持原子替换，仅可查看"
	} else if src.stat.Mode == 0 {
		doc.ReadOnly = "无法读取文件权限，仅可查看"
	}
	return doc, nil
}

// Textareas use LF. Reuse each original separator in order, including mixed
// files. Extra lines inherit the last separator instead of an OS default.
func (s textSource) encode(text string) ([]byte, error) {
	if len(text) > maxTextSize {
		return nil, errTextTooLarge
	}
	var b bytes.Buffer
	if bytes.HasPrefix(s.data, []byte(bom)) {
		b.WriteString(bom)
	}
	remaining, ending := s.data, "\n"
	for {
		line, rest, found := strings.Cut(text, "\n")
		b.WriteString(line)
		if !found {
			break
		}
		if i := bytes.IndexAny(remaining, "\r\n"); i >= 0 {
			end := i + 1
			if remaining[i] == '\r' && end < len(remaining) && remaining[end] == '\n' {
				end++
			}
			ending = string(remaining[i:end])
			remaining = remaining[end:]
		} else {
			remaining = nil
		}
		b.WriteString(ending)
		text = rest
	}
	return b.Bytes(), validateText(b.Bytes())
}
