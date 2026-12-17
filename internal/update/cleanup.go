package update

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/wailsapp/wails/v3/pkg/updater"
)

const swapEnv = "TERMIGO_UPDATE_RECEIPT"

// The Windows helper runs from the old executable. It can still be mapped
// when Wails tries to remove it. Only clean files from this specific swap.
type swapReceipt struct {
	Start          int64
	Previous, Next string
	Stage, Version string
}

func fileDigest(path string) string {
	file, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer file.Close()
	return hex.EncodeToString(binaryDigest(file))
}

func recordSwap(staged string, release *updater.Release) {
	exe, err := os.Executable()
	if err != nil {
		return
	}
	data, err := json.Marshal(swapReceipt{
		Start:    time.Now().UnixNano(),
		Previous: fileDigest(exe),
		Next:     hex.EncodeToString(release.Verification.Digest),
		Stage:    filepath.Base(filepath.Dir(staged)),
		Version:  release.Version,
	})
	if err == nil {
		_ = os.Setenv(swapEnv, string(data))
	}
}

// FinishSwap consumes the one-shot handoff before starting any child processes.
func FinishSwap(exe string) {
	data := os.Getenv(swapEnv)
	if data == "" {
		return
	}
	os.Unsetenv(swapEnv)
	var receipt swapReceipt
	if json.Unmarshal([]byte(data), &receipt) == nil {
		time.AfterFunc(2*time.Second, func() { receipt.clean(exe) })
	}
}

func (r swapReceipt) clean(exe string) {
	now := time.Now()
	if r.Start <= now.Add(-2*time.Minute).UnixNano() || r.Start > now.UnixNano() ||
		len(r.Previous) != 2*sha256.Size || len(r.Next) != 2*sha256.Size || r.Previous == r.Next {
		return
	}
	dir := filepath.Dir(exe)
	switch fileDigest(exe) {
	case r.Next:
		// Only a timestamped copy made after this handoff, with the exact
		// previous binary's digest, can be the mapped helper.
		files, _ := os.ReadDir(dir)
		for _, file := range files {
			stamp, ok := strings.CutPrefix(file.Name(), filepath.Base(exe)+".old.")
			if !ok || !file.Type().IsRegular() {
				continue
			}
			n, err := strconv.ParseInt(stamp, 10, 64)
			path := filepath.Join(dir, file.Name())
			if err == nil && n >= r.Start && n <= now.UnixNano() && fileDigest(path) == r.Previous {
				_ = os.Remove(path)
				return
			}
		}
	case r.Previous:
		// A failed replacement relaunched the original. Never sweep other
		// staging directories or remove a directory recursively.
		suffix, ok := strings.CutPrefix(r.Stage, "wails-update-")
		if _, err := strconv.ParseUint(suffix, 10, 64); !ok || err != nil {
			return
		}
		if _, ok := version(r.Version); !ok {
			return
		}
		stage := filepath.Join(dir, r.Stage)
		info, err := os.Lstat(stage)
		if err != nil || !info.IsDir() {
			return
		}
		path := filepath.Join(stage, updateFilename(r.Version))
		info, err = os.Lstat(path)
		if err == nil && info.Mode().IsRegular() && fileDigest(path) == r.Next {
			_ = os.Remove(path)
			_ = os.Remove(stage)
		}
	}
}
