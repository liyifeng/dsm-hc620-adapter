package main

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"syscall"
	"unsafe"
)

// Linux sg_io_hdr_t. Only READ(16) with a fixed 4096-byte transfer is issued.
type sgReadHeader struct {
	Interface, Direction             int32
	CmdLen, SenseLen                 uint8
	Iovec                            uint16
	Length                           uint32
	Data, Command, Sense             *byte
	Timeout, Flags, Pack             uint32
	User                             uintptr
	Status, Masked, Message, Written uint8
	Host, Driver                     uint16
	Resid                            int32
	Duration, Info                   uint32
}

func deviceLabel(d Disk) (string, bool) {
	base := filepath.Join("/sys/class/scsi_device", d.Address, "device")
	sg := entries(filepath.Join(base, "scsi_generic"))
	if len(sg) != 1 || !regexp.MustCompile(`^sg[0-9]+$`).MatchString(sg[0].Name()) {
		return "", false
	}
	name := sg[0].Name()
	f, err := os.OpenFile("/dev/"+name, os.O_RDONLY|syscall.O_NONBLOCK|syscall.O_NOFOLLOW, 0)
	if err != nil {
		return "", false
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || st.Mode()&os.ModeCharDevice == 0 || read("/sys/class/scsi_generic/"+name+"/device/wwid") != d.WWID {
		return "", false
	}
	return zonedLabel(func(block uint64) []byte {
		var cdb [16]byte
		cdb[0] = 0x88
		binary.BigEndian.PutUint64(cdb[2:], block*8)
		binary.BigEndian.PutUint32(cdb[10:], 8)
		data := make([]byte, 4096)
		var sense [64]byte
		h := sgReadHeader{Interface: 'S', Direction: -3, CmdLen: 16, SenseLen: 64, Length: 4096, Data: &data[0], Command: &cdb[0], Sense: &sense[0], Timeout: 5000}
		_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, f.Fd(), 0x2285, uintptr(unsafe.Pointer(&h)))
		runtime.KeepAlive(&h)
		if errno != 0 || h.Status != 0 || h.Host != 0 || h.Driver != 0 || h.Resid != 0 {
			return nil
		}
		return data
	})
}
