//go:build windows

package config

import (
	"errors"
	"unsafe"

	"golang.org/x/sys/windows"
)

const proxyDPAPIEntropy = "termigo/proxy/dpapi/1"

func makeDataBlob(data []byte) *windows.DataBlob {
	if len(data) == 0 {
		return &windows.DataBlob{}
	}
	return &windows.DataBlob{
		Size: uint32(len(data)),
		Data: &data[0],
	}
}

func protectProxySecret(plain []byte) ([]byte, error) {
	if len(plain) == 0 {
		return nil, nil
	}
	entropy := []byte(proxyDPAPIEntropy)
	var out windows.DataBlob
	err := windows.CryptProtectData(
		makeDataBlob(plain),
		nil,
		makeDataBlob(entropy),
		0,
		nil,
		windows.CRYPTPROTECT_UI_FORBIDDEN,
		&out,
	)
	if err != nil {
		return nil, errors.New("无法使用 Windows 系统保护加密代理密码")
	}
	defer windows.LocalFree(windows.Handle(unsafe.Pointer(out.Data)))
	buf := unsafe.Slice(out.Data, out.Size)
	result := make([]byte, len(buf))
	copy(result, buf)
	return result, nil
}

func unprotectProxySecret(sealed []byte) ([]byte, error) {
	if len(sealed) == 0 {
		return nil, nil
	}
	entropy := []byte(proxyDPAPIEntropy)
	var out windows.DataBlob
	err := windows.CryptUnprotectData(
		makeDataBlob(sealed),
		nil,
		makeDataBlob(entropy),
		0,
		nil,
		windows.CRYPTPROTECT_UI_FORBIDDEN,
		&out,
	)
	if err != nil {
		return nil, errors.New("无法解密已保存的代理密码，请重新输入")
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
