package main

import (
	"errors"

	"golang.org/x/sys/windows"
)

var errAlreadyRunning = errors.New("another Konnect agent is already running on this PC")

func acquireSingleInstance() (func(), error) {
	name, err := windows.UTF16PtrFromString(`Local\KonnectAgent`)
	if err != nil {
		return nil, err
	}
	handle, err := windows.CreateMutex(nil, false, name)
	if err != nil {
		if errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
			if handle != 0 {
				windows.CloseHandle(handle)
			}
			return nil, errAlreadyRunning
		}
		return nil, err
	}
	return func() { windows.CloseHandle(handle) }, nil
}