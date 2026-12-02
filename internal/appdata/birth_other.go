//go:build !windows

package appdata

import "os"

// Birth time is not portable outside Windows; modification time keeps the same order for app dirs.
func birth(info os.FileInfo) int64 { return info.ModTime().UnixNano() }
