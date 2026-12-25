package main

import (
	"net"
	"syscall"
)

func childCredential(uid, gid uint32) *syscall.SysProcAttr {
	return &syscall.SysProcAttr{Credential: &syscall.Credential{Uid: uid, Gid: gid, Groups: []uint32{}}}
}
func peerUID(c net.Conn) (uint32, bool) {
	u, ok := c.(*net.UnixConn)
	if !ok {
		return 0, false
	}
	raw, err := u.SyscallConn()
	if err != nil {
		return 0, false
	}
	var cred *syscall.Ucred
	var e error
	err = raw.Control(func(fd uintptr) { cred, e = syscall.GetsockoptUcred(int(fd), syscall.SOL_SOCKET, syscall.SO_PEERCRED) })
	if err != nil || e != nil || cred == nil {
		return 0, false
	}
	return cred.Uid, true
}

func detachedProcess() *syscall.SysProcAttr { return &syscall.SysProcAttr{Setsid: true} }
