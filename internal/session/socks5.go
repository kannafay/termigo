package session

import (
	"context"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"strconv"
	"time"
)

const (
	socksVersion5      = 0x05
	socksNoAuth        = 0x00
	socksNoAcceptable  = 0xff
	socksCmdConnect    = 0x01
	socksAddrIPv4      = 0x01
	socksAddrDomain    = 0x03
	socksAddrIPv6      = 0x04
	socksRepSucceeded  = 0x00
	socksRepFailure    = 0x01
	socksRepRefused    = 0x05
	socksRepCmdUnsupp  = 0x07
	socksRepAddrUnsupp = 0x08
)

// serveSOCKS5 handles a single local RFC 1928 SOCKS5 CONNECT request over SSH.
func serveSOCKS5(ctx context.Context, incoming net.Conn, dial forwardDial) {
	serveSOCKS5WithCounters(ctx, incoming, dial, nil)
}

func serveSOCKS5WithCounters(ctx context.Context, incoming net.Conn, dial forwardDial, counters *forwardCounters) {
	defer incoming.Close()
	stop := context.AfterFunc(ctx, func() { _ = incoming.Close() })
	defer stop()

	_ = incoming.SetDeadline(time.Now().Add(10 * time.Second))
	target, replyCode, err := readSOCKS5Target(incoming)
	if err != nil {
		if replyCode != 0 {
			_ = writeSOCKS5Reply(incoming, replyCode)
		}
		return
	}

	timeout, cancel := context.WithTimeout(ctx, 15*time.Second)
	outgoing, err := dial(timeout, "tcp", target)
	cancel()
	// Refresh the reply deadline after the 15s remote dial so replies are never
	// cut off by the earlier 10s handshake deadline.
	_ = incoming.SetDeadline(time.Now().Add(10 * time.Second))
	if err != nil {
		_ = writeSOCKS5Reply(incoming, socksRepRefused)
		return
	}
	defer outgoing.Close()

	if err := writeSOCKS5Reply(incoming, socksRepSucceeded); err != nil {
		return
	}
	_ = incoming.SetDeadline(time.Time{})
	pipeStreams(ctx, incoming, outgoing, counters)
}

func readSOCKS5Target(conn net.Conn) (string, byte, error) {
	var header [2]byte
	if _, err := io.ReadFull(conn, header[:]); err != nil {
		return "", 0, err
	}
	if header[0] != socksVersion5 {
		return "", 0, errors.New("unsupported socks version")
	}
	methods := make([]byte, header[1])
	if _, err := io.ReadFull(conn, methods); err != nil {
		return "", 0, err
	}
	supported := false
	for _, m := range methods {
		if m == socksNoAuth {
			supported = true
			break
		}
	}
	if !supported {
		_, _ = conn.Write([]byte{socksVersion5, socksNoAcceptable})
		return "", 0, errors.New("no acceptable auth method")
	}
	if _, err := conn.Write([]byte{socksVersion5, socksNoAuth}); err != nil {
		return "", 0, err
	}

	var req [4]byte
	if _, err := io.ReadFull(conn, req[:]); err != nil {
		return "", 0, err
	}
	if req[0] != socksVersion5 || req[2] != 0x00 {
		return "", socksRepFailure, errors.New("invalid socks request")
	}

	var host string
	switch req[3] {
	case socksAddrIPv4:
		var ip [4]byte
		if _, err := io.ReadFull(conn, ip[:]); err != nil {
			return "", 0, err
		}
		host = net.IP(ip[:]).String()
	case socksAddrIPv6:
		var ip [16]byte
		if _, err := io.ReadFull(conn, ip[:]); err != nil {
			return "", 0, err
		}
		host = net.IP(ip[:]).String()
	case socksAddrDomain:
		var length [1]byte
		if _, err := io.ReadFull(conn, length[:]); err != nil {
			return "", 0, err
		}
		if length[0] == 0 {
			return "", socksRepAddrUnsupp, errors.New("empty domain")
		}
		domain := make([]byte, length[0])
		if _, err := io.ReadFull(conn, domain); err != nil {
			return "", 0, err
		}
		host = string(domain)
	default:
		return "", socksRepAddrUnsupp, errors.New("unsupported address type")
	}

	var portBuf [2]byte
	if _, err := io.ReadFull(conn, portBuf[:]); err != nil {
		return "", 0, err
	}
	if req[1] != socksCmdConnect {
		return "", socksRepCmdUnsupp, errors.New("unsupported socks command")
	}
	port := int(binary.BigEndian.Uint16(portBuf[:]))
	if port == 0 {
		return "", socksRepFailure, errors.New("invalid port")
	}
	return net.JoinHostPort(host, strconv.Itoa(port)), 0, nil
}

func writeSOCKS5Reply(conn net.Conn, rep byte) error {
	reply := [10]byte{socksVersion5, rep, 0x00, socksAddrIPv4, 0, 0, 0, 0, 0, 0}
	_, err := conn.Write(reply[:])
	return err
}
