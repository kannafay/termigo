package files

import (
	"context"
	"errors"
	"fmt"
	"path"
	"strconv"

	"github.com/pkg/sftp"
)

// Only the selected entry is changed. SETSTAT follows symlinks, so check
// the directory snapshot with Lstat immediately before the request.
func (d remoteFolder) chmod(ctx context.Context, c Change) error {
	if len(c.Items) != 1 || c.Name != "" {
		return errors.New("请选择一个远程文件或文件夹")
	}
	item := c.Items[0]
	if item.Kind != "file" && item.Kind != "directory" {
		return errors.New("只能修改普通文件和文件夹的权限")
	}
	if item.Permissions == "" {
		return errors.New("服务器未提供文件权限")
	}
	bits, err := strconv.ParseUint(c.Permissions, 8, 12)
	if err != nil || len(c.Permissions) < 3 || len(c.Permissions) > 4 {
		return errors.New("请输入 3 或 4 位八进制权限值")
	}
	current, err := checkItem(d, item)
	if err != nil {
		return err
	}
	if item.Permissions != current.Permissions {
		return errors.New("远程权限已变化，请重新打开权限窗口")
	}
	// Three digits only modify rwx. Clearing special bits requires an
	// explicit leading zero, e.g. 0755 on an existing 2755 directory.
	if len(c.Permissions) == 3 && len(current.Permissions) == 4 {
		bits |= uint64(current.Permissions[0]-'0') << 9
	}
	want := fmt.Sprintf("%03o", bits)
	if want == current.Permissions {
		return nil
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	mode := (&sftp.FileStat{Mode: uint32(bits)}).FileMode()
	if err := d.client.Chmod(path.Join(d.path, item.Name), mode); err != nil {
		return changeError(err)
	}

	// Some servers acknowledge SETSTAT while silently dropping requested bits.
	info, err := d.stat(item.Name)
	if err != nil {
		return fmt.Errorf("无法确认保存后的权限，%w", changeError(err))
	}
	updated := entry(info)
	if updated.Kind != item.Kind || updated.Permissions == "" {
		return errChanged
	}
	if updated.Permissions != want {
		return fmt.Errorf("服务器未应用指定权限，当前权限为 %s", updated.Permissions)
	}
	return nil
}
