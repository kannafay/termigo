package files

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"path"

	"github.com/pkg/sftp"
)

// SaveText never truncates the user's file or falls back to delete-and-rename.
func SaveText(ctx context.Context, client *sftp.Client, edit TextEdit, activity func()) (string, error) {
	if _, ok := client.HasExtension("posix-rename@openssh.com"); !ok {
		return "", errors.New("服务器不支持原子替换，无法保存")
	}
	d := remoteFolder{client, edit.Path, activity}
	src, err := d.readText(ctx, edit.Name)
	if err != nil {
		return "", err
	}
	if src.revision() != edit.Revision {
		return "", errTextConflict
	}
	if src.stat.Mode == 0 {
		return "", errors.New("无法读取原文件权限")
	}
	data, err := src.encode(edit.Text)
	if err != nil {
		return "", err
	}
	next := textSource{data, src.stat}
	revision := next.revision()
	if revision == edit.Revision {
		return revision, nil
	}

	tmp := path.Join(edit.Path, ".termigo-"+rand.Text()+".part")
	file, err := client.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL)
	if err != nil {
		return "", changeError(err)
	}
	published := false
	defer func() {
		if !published {
			_ = client.Remove(tmp)
		}
	}()
	err = writeDraft(ctx, client, file, tmp, data)
	if err = errors.Join(err, file.Close()); err != nil {
		return "", changeError(err)
	}
	if err := verifyDraft(client, tmp, next); err != nil {
		return "", err
	}

	// Uploading may take time. Recheck both the path and the actual content
	// immediately before the atomic rename, even on a one-second timestamp.
	current, err := d.readText(ctx, edit.Name)
	if err != nil {
		return "", err
	}
	if current.revision() != edit.Revision {
		return "", errTextConflict
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if err := client.PosixRename(tmp, path.Join(edit.Path, edit.Name)); err != nil {
		return "", fmt.Errorf("无法替换远程文件，%w", err)
	}
	published = true
	return revision, nil
}

func writeDraft(ctx context.Context, client *sftp.Client, file *sftp.File, tmp string, data []byte) error {
	// Apply a private mode before sending text. A server may ignore chmod.
	if err := client.Chmod(tmp, 0600); err != nil {
		return err
	}
	info, err := client.Lstat(tmp)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || info.Mode().Perm() != 0600 {
		return errors.New("无法限制临时文件权限")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	_, err = file.Write(data)
	return err
}

func verifyDraft(client *sftp.Client, tmp string, next textSource) error {
	original := next.stat
	info, err := client.Lstat(tmp)
	if err != nil {
		return changeError(err)
	}
	stat, ok := info.Sys().(*sftp.FileStat)
	if !ok || !info.Mode().IsRegular() || info.Size() != int64(len(next.data)) {
		return errors.New("临时文件校验失败")
	}
	if stat.UID != original.UID || stat.GID != original.GID {
		if err := client.Chown(tmp, int(original.UID), int(original.GID)); err != nil {
			return fmt.Errorf("无法保留文件所有者和所属组，%w", err)
		}
	}
	if err := client.Chmod(tmp, original.FileMode()); err != nil {
		return fmt.Errorf("无法保留文件权限，%w", err)
	}
	info, err = client.Lstat(tmp)
	if err != nil {
		return changeError(err)
	}
	stat, ok = info.Sys().(*sftp.FileStat)
	if !ok || stat.Mode != original.Mode || stat.UID != original.UID || stat.GID != original.GID {
		return errors.New("无法保留原文件的权限或归属，未替换原文件")
	}
	return nil
}
