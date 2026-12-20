package main

import "golang.org/x/sys/windows"

func places(home string) []place {
	out := []place{{tr.homeDir, home}}
	for _, item := range []struct {
		name string
		id   *windows.KNOWNFOLDERID
	}{
		{tr.downloadsDir, windows.FOLDERID_Downloads}, {tr.desktopDir, windows.FOLDERID_Desktop}, {tr.docsDir, windows.FOLDERID_Documents},
	} {
		if dir, err := windows.KnownFolderPath(item.id, 0x4000); err == nil {
			out = append(out, place{item.name, dir})
		}
	}
	drives, _ := windows.GetLogicalDrives()
	for i := 0; i < 26; i++ {
		if drives&(1<<i) != 0 {
			root := string(rune('A'+i)) + ":\\"
			out = append(out, place{root, root})
		}
	}
	return out
}
