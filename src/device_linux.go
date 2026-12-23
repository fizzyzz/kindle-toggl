package main

import (
	"encoding/binary"
	"syscall"
	"time"
	"unsafe"
)

func axis(fd, code, def int) int {
	var info [6]int32
	_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, uintptr(fd), uintptr(0x80184540)+uintptr(code), uintptr(unsafe.Pointer(&info)))
	if errno == 0 && info[1] == 0 && info[2] > 10 && info[2] < 100000 {
		return int(info[2])
	}
	return def
}
func openTouch() (int, gesture) {
	fd, err := syscall.Open("/dev/input/event1", syscall.O_RDONLY|syscall.O_NONBLOCK|syscall.O_CLOEXEC, 0)
	if err != nil {
		return -1, gesture{}
	}
	return fd, gesture{x: -1, y: -1, maxX: axis(fd, 53, axis(fd, 0, 757)), maxY: axis(fd, 54, axis(fd, 1, 1023))}
}

// ARM EABI input_event has two 32-bit time fields. Never record raw touch data.
func readTouch(fd int, g *gesture) string {
	var buf [16 * 64]byte
	n, err := syscall.Read(fd, buf[:])
	if err != nil {
		return ""
	}
	u := binary.LittleEndian
	action := ""
	for i := 0; i+16 <= n; i += 16 {
		b := buf[i : i+16]
		ts := time.Duration(u.Uint32(b))*time.Second + time.Duration(u.Uint32(b[4:]))*time.Microsecond
		wasDown := g.down
		a := g.feed(int(u.Uint16(b[8:])), int(u.Uint16(b[10:])), int(int32(u.Uint32(b[12:]))), ts)
		if !wasDown && g.down {
			badgeID.Add(1)
		}
		if a != "" {
			action = a
		}
	}
	return action
}
