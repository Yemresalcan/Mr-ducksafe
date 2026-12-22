package cmd

import "golang.org/x/sys/windows"

// shellOpen shows a file in the program the user has chosen for its type.
func shellOpen(path string) error {
	file, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	return windows.ShellExecute(0, nil, file, nil, nil, windows.SW_SHOWNORMAL)
}
