package frontend

import (
	"encoding/binary"
	"fmt"
	"net/http"

	"golang.org/x/sys/windows"
)

// Icons references the PNG frames already embedded in the Windows executable.
type Icons map[int][]byte

func resource(id, kind windows.ResourceID) ([]byte, error) {
	info, err := windows.FindResource(0, id, kind)
	if err != nil {
		return nil, err
	}
	return windows.LoadResourceData(0, info)
}

func LoadIcons() (Icons, error) {
	// Wails assigns ID 3 to the application icon group. Its 14-byte entries
	// reference RT_ICON IDs instead of file offsets, so order is irrelevant.
	group, err := resource(3, windows.RT_GROUP_ICON)
	if err != nil {
		return nil, err
	}
	le := binary.LittleEndian
	if len(group) < 6 || le.Uint32(group) != 0x10000 {
		return nil, fmt.Errorf("invalid application icon group")
	}
	count := int(le.Uint16(group[4:]))
	if len(group) < 6+14*count {
		return nil, fmt.Errorf("truncated application icon group")
	}
	icons := make(Icons, count)
	for i := range count {
		entry := group[6+14*i:]
		size := int(entry[0])
		if size == 0 {
			size = 256
		}
		id := windows.ResourceID(le.Uint16(entry[12:]))
		frame, err := resource(id, windows.RT_ICON)
		if err != nil {
			return nil, fmt.Errorf("%d px: %w", size, err)
		}
		icons[size] = frame
	}
	return icons, nil
}

// Middleware serves virtual URLs in both the built app and Wails dev mode.
func (icons Icons) Middleware(next http.Handler) http.Handler {
	paths := make(map[string][]byte, len(icons))
	for size, frame := range icons {
		paths[fmt.Sprintf("/icons/%d/termigo.png", size)] = frame
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		frame, ok := paths[r.URL.Path]
		if !ok {
			next.ServeHTTP(w, r)
			return
		}
		w.Header().Set("Content-Type", "image/png")
		w.Write(frame)
	})
}
