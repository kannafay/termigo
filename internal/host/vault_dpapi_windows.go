//go:build windows

package host

import (
	"errors"
	"unsafe"

	"golang.org/x/sys/windows"
)

const vaultVersionDPAPI = "termigo/vault/dpapi/1"

func makeBlob(data []byte) *windows.DataBlob {
	if len(data) == 0 {
		return &windows.DataBlob{}
	}
	return &windows.DataBlob{
		Size: uint32(len(data)),
		Data: &data[0],
	}
}

func dpapiProtect(plain []byte) ([]byte, error) {
	entropy := []byte(vaultVersionDPAPI)
	var out windows.DataBlob
	err := windows.CryptProtectData(
		makeBlob(plain),
		nil,
		makeBlob(entropy),
		0,
		nil,
		windows.CRYPTPROTECT_UI_FORBIDDEN,
		&out,
	)
	if err != nil {
		return nil, errors.New("无法使用 Windows 系统保护加密凭据库")
	}
	defer windows.LocalFree(windows.Handle(unsafe.Pointer(out.Data)))
	buf := unsafe.Slice(out.Data, out.Size)
	result := make([]byte, len(buf))
	copy(result, buf)
	return result, nil
}

func dpapiUnprotect(sealed []byte) ([]byte, error) {
	entropy := []byte(vaultVersionDPAPI)
	var out windows.DataBlob
	err := windows.CryptUnprotectData(
		makeBlob(sealed),
		nil,
		makeBlob(entropy),
		0,
		nil,
		windows.CRYPTPROTECT_UI_FORBIDDEN,
		&out,
	)
	if err != nil {
		return nil, errors.New("无法使用当前 Windows 账户解密凭据库")
	}
	defer func() {
		buf := unsafe.Slice(out.Data, out.Size)
		clear(buf)
		_, _ = windows.LocalFree(windows.Handle(unsafe.Pointer(out.Data)))
	}()
	buf := unsafe.Slice(out.Data, out.Size)
	result := make([]byte, len(buf))
	copy(result, buf)
	return result, nil
}
