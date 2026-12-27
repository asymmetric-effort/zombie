package zombied

import (
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"sync"
)

const (
	// DefaultSocketPath is the default Unix socket path for the zombied
	// request server.
	DefaultSocketPath = "/var/run/zombie/zombied.sock"
)

// ServerConfig holds configuration for the request server.
type ServerConfig struct {
	// SocketPath is the Unix socket path to listen on.
	SocketPath []byte

	// Runtime is the zombied runtime for managing replicas.
	Runtime *Runtime

	// CfgReader reads function configuration from zombie-cfg.
	CfgReader CfgReader
}

// Server accepts requests from zombie-edge on a Unix socket, routes them
// to function replicas, and returns responses. Each request arrives as a
// sequence of frames identified by a message ID. The server uses a
// MappingTable to track in-flight requests.
type Server struct {
	mu       sync.Mutex
	cfg      ServerConfig
	listener net.Listener
	mapping  *MappingTable
	stopped  bool
	done     chan struct{}
}

// NewServer creates a request server.
func NewServer(cfg ServerConfig) *Server {
	if len(cfg.SocketPath) == 0 {
		cfg.SocketPath = []byte(DefaultSocketPath)
	}
	return &Server{
		cfg:     cfg,
		mapping: NewMappingTable(),
		done:    make(chan struct{}),
	}
}

// Start begins listening for connections from zombie-edge.
func (s *Server) Start() error {
	socketPath := string(s.cfg.SocketPath)
	_ = os.Remove(socketPath)
	if err := os.MkdirAll(filepath.Dir(socketPath), 0o700); err != nil {
		return fmt.Errorf("zombied server: create socket dir: %w", err)
	}

	ln, err := net.Listen("unix", socketPath)
	if err != nil {
		return fmt.Errorf("zombied server: listen: %w", err)
	}

	s.mu.Lock()
	s.listener = ln
	s.mu.Unlock()

	go s.acceptLoop(ln)
	return nil
}

// Stop shuts down the server. It does nothing if the server did not start.
func (s *Server) Stop() {
	s.mu.Lock()
	if s.stopped {
		s.mu.Unlock()
		return
	}
	s.stopped = true
	listener := s.listener
	s.mu.Unlock()

	// Only a server that started has a loop to wait for.
	if listener != nil {
		_ = listener.Close()
		<-s.done
	}
}

// acceptLoop accepts connections until the listener is closed.
func (s *Server) acceptLoop(ln net.Listener) {
	defer close(s.done)
	for {
		conn, err := ln.Accept()
		if err != nil {
			s.mu.Lock()
			stopped := s.stopped
			s.mu.Unlock()
			if stopped {
				return
			}
			continue
		}
		go s.handleConnection(conn)
	}
}

// handleConnection reads frames from a zombie-edge connection, routes
// them to replicas, and writes response frames back.
func (s *Server) handleConnection(conn net.Conn) {
	defer conn.Close()

	for {
		frame, err := ReadFrame(conn)
		if err != nil {
			if errors.Is(err, io.EOF) {
				return
			}
			return
		}

		s.mapping.Register(frame.MessageID, conn)
		go s.routeRequest(frame)
	}
}

// routeRequest finds or creates a replica for the request and forwards
// the frame to it.
func (s *Server) routeRequest(frame *Frame) {
	rt := s.cfg.Runtime
	if rt == nil {
		s.sendError(frame.MessageID, []byte("zombied: runtime not configured"))
		return
	}

	// Extract the function ID from the payload. The forwarder encodes it
	// as the first 16 bytes of the frame payload.
	var funcID []byte
	if len(frame.Payload) >= 16 {
		funcID = frame.Payload[:16]
	} else {
		s.sendError(frame.MessageID, []byte("zombied: frame payload too short for function ID"))
		return
	}

	// Find an existing replica for this function, or start one.
	rt.mu.Lock()
	var replica *Replica
	for _, rep := range rt.replicas {
		if string(rep.FunctionID()) == string(funcID) && !rep.IsStopped() {
			replica = rep
			break
		}
	}
	rt.mu.Unlock()

	if replica == nil {
		// Read config and start a new replica.
		var cfg FunctionConfig
		if s.cfg.CfgReader != nil {
			var err error
			cfg, err = s.cfg.CfgReader.ReadFunctionConfig(funcID)
			if err != nil {
				s.sendError(frame.MessageID, []byte("zombied: cannot read function config"))
				return
			}
		}

		var err error
		replica, err = rt.StartReplica(funcID, cfg)
		if err != nil {
			s.sendError(frame.MessageID, []byte(fmt.Sprintf("zombied: start replica: %v", err)))
			return
		}
	}

	// Write the request frame to the replica's inbound socket.
	fds := replica.ParentFDs()
	if fds[0] != nil {
		// Use direct FD (process runtime).
		if err := WriteFrame(fds[0], frame); err != nil {
			s.sendError(frame.MessageID, []byte("zombied: write to replica inbound"))
			return
		}
	} else if replica.Sockets() != nil && replica.Sockets().Inbound != nil {
		// Accept a connection on the inbound socket and write.
		inConn, err := replica.Sockets().Inbound.Accept()
		if err != nil {
			s.sendError(frame.MessageID, []byte("zombied: accept on inbound socket"))
			return
		}
		defer inConn.Close()
		if err := WriteFrame(inConn, frame); err != nil {
			s.sendError(frame.MessageID, []byte("zombied: write to replica"))
			return
		}
	}

	// Read the response from the replica's outbound socket.
	if fds[1] != nil {
		respFrame, err := ReadFrame(fds[1])
		if err != nil {
			s.sendError(frame.MessageID, []byte("zombied: read from replica outbound"))
			return
		}
		s.sendResponse(respFrame)
	} else if replica.Sockets() != nil && replica.Sockets().Outbound != nil {
		outConn, err := replica.Sockets().Outbound.Accept()
		if err != nil {
			s.sendError(frame.MessageID, []byte("zombied: accept on outbound socket"))
			return
		}
		defer outConn.Close()
		respFrame, err := ReadFrame(outConn)
		if err != nil {
			s.sendError(frame.MessageID, []byte("zombied: read from replica"))
			return
		}
		s.sendResponse(respFrame)
	}
}

// sendResponse writes a response frame back to the original caller.
func (s *Server) sendResponse(frame *Frame) {
	w, ok := s.mapping.Remove(frame.MessageID)
	if !ok {
		return
	}
	if ww, ok := w.(io.Writer); ok {
		_ = WriteFrame(ww, frame)
	}
}

// sendError sends an error response frame back to the caller.
func (s *Server) sendError(msgID [16]byte, errMsg []byte) {
	w, ok := s.mapping.Remove(msgID)
	if !ok {
		return
	}
	errFrame := &Frame{
		MessageID:  msgID,
		FinalChunk: true,
		ChunkTotal: 1,
		Payload:    errMsg,
	}
	if ww, ok := w.(io.Writer); ok {
		_ = WriteFrame(ww, errFrame)
	}
}
