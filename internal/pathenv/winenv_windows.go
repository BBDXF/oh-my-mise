//go:build windows

package pathenv

import (
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows/registry"
)

// ApplyWindows edits the per-user environment: PATH entries and variables (empty value = delete).
func ApplyWindows(install bool, dirs []string, vars map[string]string) error {
	k, err := registry.OpenKey(registry.CURRENT_USER, `Environment`, registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	cur, typ, err := k.GetStringValue("Path")
	if err != nil && err != registry.ErrNotExist {
		return err
	}
	var next string
	if install {
		next = PathAdd(cur, dirs...)
	} else {
		next = PathRemove(cur, dirs...)
	}
	if next != cur {
		if typ == registry.SZ {
			err = k.SetStringValue("Path", next)
		} else {
			err = k.SetExpandStringValue("Path", next)
		}
		if err != nil {
			return err
		}
	}
	for name, v := range vars {
		if install {
			err = k.SetStringValue(name, v)
		} else {
			err = k.DeleteValue(name)
			if err == registry.ErrNotExist {
				err = nil
			}
		}
		if err != nil {
			return err
		}
	}
	broadcast()
	return nil
}

// broadcast tells running programs (Explorer, new terminals) that the environment changed.
func broadcast() {
	u32 := syscall.NewLazyDLL("user32.dll")
	p := u32.NewProc("SendMessageTimeoutW")
	env, _ := syscall.UTF16PtrFromString("Environment")
	var res uintptr
	p.Call(0xffff, 0x001A, 0, uintptr(unsafe.Pointer(env)), 2, 5000, uintptr(unsafe.Pointer(&res)))
}
