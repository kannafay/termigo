// Package session manages terminal and SFTP connections.
package session

import (
	"context"
	"net"

	"github.com/kannafay/termigo/internal/config"
	"github.com/kannafay/termigo/internal/files"
	"github.com/kannafay/termigo/internal/host"
)

// Service keeps one Wails binding while each group of operations has its own
// dependencies. Only terminals and SFTP can establish new connections.
type Service struct {
	*connections
	terminalService
	fileService
}

func New(book *host.Service, directory string) *Service {
	c := &connections{
		sshConnector: sshConnector{book: book, directory: directory},
		tabs:         make(map[string]connection),
		refs:         make(map[string]int),
		pending:      make(map[string]context.CancelFunc),
	}
	return &Service{
		connections:     c,
		terminalService: terminalService{sessions: c},
		fileService: fileService{
			sessions:     c,
			localWatcher: files.NewLocalFileWatcher(),
		},
	}
}

//wails:ignore
func (s *Service) SetLocalFileChanged(fn func(watchID, dir, name string)) {
	s.fileService.onLocalFileChanged = fn
}

//wails:ignore
func (s *Service) Shutdown() {
	s.fileService.closeWatcher()
	s.connections.Shutdown()
}

//wails:ignore
func (s *Service) SetLogPicker(picker LogPicker) {
	s.terminalService.pickLog = picker
}

//wails:ignore
func (s *Service) SetProxyResolver(resolver func(targetHost string) (config.ResolvedProxy, bool, error)) {
	s.connections.proxyResolver = resolver
}

//wails:ignore
func (s *Service) SetProxyNodeDialer(dialer func(ctx context.Context, nodeID, network, addr string) (net.Conn, error)) {
	s.connections.nodeDialer = dialer
}
