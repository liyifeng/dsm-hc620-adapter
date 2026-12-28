package main

import (
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"syscall"
	"unsafe"
)

// Linux sg_io_hdr_t. Read-only capacity, zone and data requests.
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

func withDiskReader(d Disk, inspect func(geometry, blockReader)) {
	base := filepath.Join("/sys/class/scsi_device", d.Address, "device")
	sg := entries(filepath.Join(base, "scsi_generic"))
	if len(sg) != 1 || !regexp.MustCompile(`^sg[0-9]+$`).MatchString(sg[0].Name()) {
		return
	}
	name := sg[0].Name()
	f, err := os.OpenFile("/dev/"+name, os.O_RDONLY|syscall.O_NONBLOCK|syscall.O_NOFOLLOW, 0)
	if err != nil {
		return
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || st.Mode()&os.ModeCharDevice == 0 || read("/sys/class/scsi_generic/"+name+"/device/wwid") != d.WWID {
		return
	}
	execute := func(cdb [16]byte, length int) []byte {
		data := make([]byte, length)
		var sense [64]byte
		h := sgReadHeader{Interface: 'S', Direction: -3, CmdLen: 16, SenseLen: 64, Length: uint32(length), Data: &data[0], Command: &cdb[0], Sense: &sense[0], Timeout: 5000}
		_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, f.Fd(), 0x2285, uintptr(unsafe.Pointer(&h)))
		runtime.KeepAlive(&h)
		if errno != 0 || h.Status != 0 || h.Host != 0 || h.Driver != 0 || h.Resid < 0 || int(h.Resid) > length {
			return nil
		}
		return data[:length-int(h.Resid)]
	}
	inspectSCSI(d, execute, inspect)
}
