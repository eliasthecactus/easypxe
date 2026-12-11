// Package tftpd serves the iPXE loaders over TFTP to PXE firmware.
package tftpd

import (
	"fmt"
	"io"
	"io/fs"
	"net"
	"path"
	"strings"
	"sync"
	"time"

	"github.com/pin/tftp/v3"

	"github.com/eliasthecactus/easypxe/internal/clients"
	"github.com/eliasthecactus/easypxe/internal/events"
	"github.com/eliasthecactus/easypxe/internal/portcheck"
)

type Status struct {
	Running bool   `json:"running"`
	Port    int    `json:"port"`
	Error   string `json:"error,omitempty"`
}

type Server struct {
	// Clients, if set, follows boot clients for the dashboard.
	Clients *clients.Tracker
	files   fs.FS
	hub     *events.Hub
	mu      sync.Mutex
	st      Status
	srv     *tftp.Server
	stopped bool
}

// retryEvery is how often a busy port is tried again.
const retryEvery = 15 * time.Second

func New(files fs.FS, hub *events.Hub) *Server { return &Server{files: files, hub: hub} }

func (s *Server) Status() Status {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.st
}

// clean maps a TFTP file name to a path in files ("" if it escapes).
func clean(name string) string {
	name = strings.ReplaceAll(name, "\\", "/")
	p := path.Clean("/" + name)
	if p == "/" {
		return ""
	}
	return strings.TrimPrefix(p, "/")
}

func (s *Server) read(name string, rf io.ReaderFrom) error {
	ot := rf.(tftp.OutgoingTransfer)
	raddr := ot.RemoteAddr()
	ip := raddr.IP.String()
	p := clean(name)
	f, err := s.files.Open(p)
	if p == "" || err != nil {
		// iPXE probes autoexec.ipxe on every boot; not worth a log line.
		if !strings.HasSuffix(p, "autoexec.ipxe") {
			s.hub.Warn("tftp", "", ip, "%s: not found", name)
		}
		return fmt.Errorf("file not found")
	}
	defer f.Close()
	if st, err := f.Stat(); err == nil {
		if st.IsDir() {
			return fmt.Errorf("file not found")
		}
		ot.SetSize(st.Size())
	}
	start := time.Now()
	n, err := rf.ReadFrom(f)
	if err != nil {
		// UEFI firmware first asks for the size and aborts on purpose.
		if strings.Contains(err.Error(), "aborted") {
			return nil
		}
		s.hub.Warn("tftp", "", ip, "%s: transfer failed after %d bytes: %v", name, n, err)
		return err
	}
	s.hub.Info("tftp", "", ip, "sent %s (%d KB in %s)", name, n/1024, time.Since(start).Round(time.Millisecond))
	s.Clients.Seen(ip, clients.StageLoader, p)
	return nil
}

// Start listens on port (all interfaces) in the background. A busy port is
// tried again every 15 seconds.
func (s *Server) Start(port int) {
	srv := tftp.NewServer(s.read, nil)
	srv.SetTimeout(5 * time.Second)
	srv.SetRetries(5)
	addr := &net.UDPAddr{Port: port}
	conn, err := net.ListenUDP("udp4", addr)
	s.mu.Lock()
	s.srv = srv
	if err != nil {
		msg := portcheck.Explain(err, "udp", port)
		changed := s.st.Error != msg
		s.st = Status{Port: port, Error: msg}
		stopped := s.stopped
		s.mu.Unlock()
		if changed {
			s.hub.Error("tftp", "", "", "TFTP not running: %s", msg)
		}
		if !stopped {
			time.AfterFunc(retryEvery, func() { s.Start(port) })
		}
		return
	}
	recovered := s.st.Error != ""
	s.st = Status{Running: true, Port: port}
	s.mu.Unlock()
	if recovered {
		s.hub.Info("tftp", "", "", "TFTP running on UDP %d", port)
	}
	go func() {
		err := srv.Serve(conn)
		s.mu.Lock()
		s.st.Running = false
		if err != nil {
			s.st.Error = err.Error()
		}
		s.mu.Unlock()
	}()
}

func (s *Server) Stop() {
	s.mu.Lock()
	s.stopped = true
	srv := s.srv
	s.mu.Unlock()
	if srv != nil {
		srv.Shutdown()
	}
}
