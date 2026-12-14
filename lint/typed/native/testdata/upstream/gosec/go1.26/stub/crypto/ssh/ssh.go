package ssh

import "net"

type PublicKey interface{ Type() string }

type HostKeyCallback func(hostname string, remote net.Addr, key PublicKey) error

func InsecureIgnoreHostKey() HostKeyCallback { return nil }
