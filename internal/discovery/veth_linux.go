//go:build linux

package discovery

import "golang.org/x/sys/unix"

// isVeth reports whether the interface is one end of a veth pair, the link a
// container bridge network gives each container. The driver name separates it
// from a macvlan or ipvlan interface and from a physical NIC, which look the
// same by address alone. A probe that fails counts as not veth.
func isVeth(name string) bool {
	fd, err := unix.Socket(unix.AF_INET, unix.SOCK_DGRAM|unix.SOCK_CLOEXEC, 0)
	if err != nil {
		return false
	}
	defer func() { _ = unix.Close(fd) }()

	info, err := unix.IoctlGetEthtoolDrvinfo(fd, name)
	if err != nil {
		return false
	}

	return unix.ByteSliceToString(info.Driver[:]) == "veth"
}
