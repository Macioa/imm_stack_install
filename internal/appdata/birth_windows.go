package appdata

import (
	"os"
	"syscall"
)

func birth(info os.FileInfo) int64 {
	if d, ok := info.Sys().(*syscall.Win32FileAttributeData); ok {
		return d.CreationTime.Nanoseconds()
	}
	return info.ModTime().UnixNano()
}
