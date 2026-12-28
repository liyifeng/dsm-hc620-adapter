package main

import (
	"net"
	"syscall"
)

// Development builds on macOS cannot run the DSM service.
func childCredential(uid, gid uint32) *syscall.SysProcAttr { return nil }
func peerUID(c net.Conn) (uint32, bool)                    { return 0, false }

func detachedProcess() *syscall.SysProcAttr                      { return &syscall.SysProcAttr{Setsid: true} }
func withDiskReader(d Disk, inspect func(geometry, blockReader)) {}
