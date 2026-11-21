package logintel

import (
	"bufio"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

type Peer struct {
	IP                string `json:"ip"`
	Transport         string `json:"transport"`
	CertificateSHA256 string `json:"certificate_sha256,omitempty"`
}

type ListenerOptions struct {
	Network         string
	Address         string
	TLSConfig       *tls.Config
	MaxMessageBytes int
	MaxConnections  int
	IdleTimeout     time.Duration
	Framing         string
}

type ListenerStats struct {
	Received           uint64 `json:"received"`
	Accepted           uint64 `json:"accepted"`
	Rejected           uint64 `json:"rejected"`
	Oversized          uint64 `json:"oversized"`
	TransportErrors    uint64 `json:"transport_errors"`
	ConnectionRejected uint64 `json:"connection_rejected"`
	Connections        int    `json:"connections"`
	// Kernel/network UDP loss cannot be measured by the application counters.
	DeliveryGuarantee string `json:"delivery_guarantee"`
}

type Listener struct {
	opts                                                                         ListenerOptions
	ctx                                                                          context.Context
	cancel                                                                       context.CancelFunc
	tcp                                                                          net.Listener
	udp                                                                          *net.UDPConn
	callback                                                                     func(context.Context, []byte, Peer) error
	mu                                                                           sync.Mutex
	connections                                                                  map[net.Conn]struct{}
	closed                                                                       bool
	closeOnce                                                                    sync.Once
	wg                                                                           sync.WaitGroup
	received, accepted, rejected, oversized, transportErrors, connectionRejected atomic.Uint64
}

func StartListener(ctx context.Context, opts ListenerOptions, callback func(context.Context, []byte, Peer) error) (*Listener, error) {
	if callback == nil {
		return nil, errors.New("syslog callback is required")
	}
	if opts.Network == "" {
		opts.Network = "udp"
	}
	if opts.Address == "" {
		opts.Address = "127.0.0.1:1514"
	}
	if opts.MaxMessageBytes == 0 {
		opts.MaxMessageBytes = 65536
	}
	if opts.MaxConnections == 0 {
		opts.MaxConnections = 128
	}
	if opts.IdleTimeout == 0 {
		opts.IdleTimeout = 30 * time.Second
	}
	if opts.Framing == "" {
		opts.Framing = "auto"
	}
	if opts.MaxMessageBytes < 1 || opts.MaxMessageBytes > MaxEventBytes || opts.MaxConnections < 1 || opts.MaxConnections > 4096 || opts.IdleTimeout < time.Second || opts.IdleTimeout > 10*time.Minute {
		return nil, errors.New("invalid syslog resource limits")
	}
	if opts.Framing != "auto" && opts.Framing != "octet-counted" && opts.Framing != "newline" {
		return nil, errors.New("invalid syslog framing mode")
	}
	if opts.Network != "udp" && opts.Network != "tcp" && opts.Network != "tls" && opts.Network != "tls-raw" {
		return nil, errors.New("log network must be udp, tcp, tls or explicit tls-raw")
	}
	if opts.Network == "tls" || opts.Network == "tls-raw" {
		if opts.TLSConfig == nil || (len(opts.TLSConfig.Certificates) == 0 && opts.TLSConfig.GetCertificate == nil) {
			return nil, errors.New("TLS syslog requires server certificates")
		}
		opts.TLSConfig = opts.TLSConfig.Clone()
		if opts.TLSConfig.MinVersion == 0 {
			opts.TLSConfig.MinVersion = tls.VersionTLS12
		}
		if opts.TLSConfig.MinVersion < tls.VersionTLS12 {
			return nil, errors.New("syslog TLS minimum version must be TLS 1.2 or newer")
		}
		if opts.TLSConfig.MaxVersion != 0 && opts.TLSConfig.MaxVersion < opts.TLSConfig.MinVersion {
			return nil, errors.New("invalid syslog TLS version bounds")
		}
		if opts.Network == "tls-raw" {
			if opts.Framing != "newline" || opts.TLSConfig.ClientAuth != tls.RequireAndVerifyClientCert || opts.TLSConfig.ClientCAs == nil {
				return nil, errors.New("raw TLS requires explicit newline framing and verified client certificates")
			}
		} else {
			// RFC5425 remains octet-counted; raw streams require a distinct mode.
			if opts.Framing == "newline" {
				return nil, errors.New("TLS syslog requires octet-counted framing")
			}
			opts.Framing = "octet-counted"
		}
	}
	listenerCtx, cancel := context.WithCancel(ctx)
	l := &Listener{opts: opts, ctx: listenerCtx, cancel: cancel, callback: callback, connections: map[net.Conn]struct{}{}}
	if opts.Network == "udp" {
		address, err := net.ResolveUDPAddr("udp", opts.Address)
		if err != nil {
			cancel()
			return nil, err
		}
		connection, err := net.ListenUDP("udp", address)
		if err != nil {
			cancel()
			return nil, err
		}
		l.udp = connection
		l.wg.Add(1)
		go l.receiveUDP()
	} else {
		lc := net.ListenConfig{}
		connection, err := lc.Listen(ctx, "tcp", opts.Address)
		if err != nil {
			cancel()
			return nil, err
		}
		l.tcp = connection
		l.wg.Add(1)
		go l.receiveTCP()
	}
	go func() { <-listenerCtx.Done(); l.Close() }()
	return l, nil
}

func (l *Listener) Addr() net.Addr {
	if l.udp != nil {
		return l.udp.LocalAddr()
	}
	return l.tcp.Addr()
}

// Close cancels ingestion and closes active transports. Wait can be used when
// the application callback observes its context and shutdown must be joined.
func (l *Listener) Close() error {
	var closeErr error
	l.closeOnce.Do(func() {
		l.cancel()
		l.mu.Lock()
		l.closed = true
		if l.udp != nil {
			closeErr = l.udp.Close()
		}
		if l.tcp != nil {
			closeErr = l.tcp.Close()
		}
		for c := range l.connections {
			_ = c.Close()
		}
		l.mu.Unlock()
	})
	return closeErr
}
func (l *Listener) Wait() { l.wg.Wait() }

func (l *Listener) Stats() ListenerStats {
	l.mu.Lock()
	connections := len(l.connections)
	l.mu.Unlock()
	guarantee := "transport reliable; application acceptance depends on callback; syslog has no per-event acknowledgement"
	if l.opts.Network == "udp" {
		guarantee = "best effort; kernel and network loss cannot be excluded or counted"
	}
	return ListenerStats{Received: l.received.Load(), Accepted: l.accepted.Load(), Rejected: l.rejected.Load(), Oversized: l.oversized.Load(), TransportErrors: l.transportErrors.Load(), ConnectionRejected: l.connectionRejected.Load(), Connections: connections, DeliveryGuarantee: guarantee}
}

func (l *Listener) receiveUDP() {
	defer l.wg.Done()
	// One larger than policy catches oversized datagrams without accepting a
	// truncated prefix. UDP payloads themselves cannot exceed 65535 bytes.
	size := min(l.opts.MaxMessageBytes+1, 65536)
	buffer := make([]byte, size)
	for {
		n, peer, err := l.udp.ReadFromUDP(buffer)
		if err != nil {
			if l.ctx.Err() != nil {
				return
			}
			l.transportErrors.Add(1)
			continue
		}
		l.received.Add(1)
		if n > l.opts.MaxMessageBytes || n == 0 {
			l.rejected.Add(1)
			l.oversized.Add(1)
			continue
		}
		// Callback owns its copy; retaining it cannot observe the next datagram.
		message := append([]byte(nil), buffer[:n]...)
		if err := l.callback(l.ctx, message, Peer{IP: peer.IP.String(), Transport: "udp"}); err != nil {
			l.rejected.Add(1)
		} else {
			l.accepted.Add(1)
		}
	}
}

func (l *Listener) receiveTCP() {
	defer l.wg.Done()
	for {
		c, err := l.tcp.Accept()
		if err != nil {
			if l.ctx.Err() != nil {
				return
			}
			l.transportErrors.Add(1)
			continue
		}
		l.mu.Lock()
		if l.closed || len(l.connections) >= l.opts.MaxConnections {
			l.mu.Unlock()
			l.connectionRejected.Add(1)
			_ = c.Close()
			continue
		}
		l.connections[c] = struct{}{}
		l.wg.Add(1)
		l.mu.Unlock()
		go l.handleTCP(c)
	}
}

func (l *Listener) handleTCP(raw net.Conn) {
	defer l.wg.Done()
	defer func() { _ = raw.Close(); l.mu.Lock(); delete(l.connections, raw); l.mu.Unlock() }()
	c := raw
	host, _, _ := net.SplitHostPort(raw.RemoteAddr().String())
	peer := Peer{IP: host, Transport: l.opts.Network}
	if l.opts.Network == "tls" || l.opts.Network == "tls-raw" {
		connection := tls.Server(raw, l.opts.TLSConfig)
		handshakeCtx, cancel := context.WithTimeout(l.ctx, l.opts.IdleTimeout)
		err := connection.HandshakeContext(handshakeCtx)
		cancel()
		if err != nil {
			l.transportErrors.Add(1)
			return
		}
		c = connection
		certs := connection.ConnectionState().PeerCertificates
		if len(certs) > 0 {
			digest := sha256.Sum256(certs[0].Raw)
			peer.CertificateSHA256 = hex.EncodeToString(digest[:])
		}
	}
	reader := bufio.NewReaderSize(c, min(4096, l.opts.MaxMessageBytes+16))
	for {
		if err := c.SetReadDeadline(time.Now().Add(l.opts.IdleTimeout)); err != nil {
			l.transportErrors.Add(1)
			return
		}
		var message []byte
		var err error
		if l.opts.Network == "tls-raw" {
			message, err = readNewlineLogFrame(reader, l.opts.MaxMessageBytes, true)
		} else {
			message, err = readSyslogFrame(reader, l.opts.Framing, l.opts.MaxMessageBytes)
		}
		if err != nil {
			// Blank lines are separators in raw file streams, not events. Keep
			// the authenticated stream open; RFC syslog keeps its strict error.
			if l.opts.Network == "tls-raw" && errors.Is(err, errSyslogEmpty) {
				continue
			}
			if errors.Is(err, errSyslogOversized) {
				l.oversized.Add(1)
				l.rejected.Add(1)
				if l.opts.Network == "tls-raw" {
					continue
				}
			} else if !errors.Is(err, io.EOF) && l.ctx.Err() == nil {
				l.transportErrors.Add(1)
			}
			return
		}
		l.received.Add(1)
		if err := l.callback(l.ctx, message, peer); err != nil {
			l.rejected.Add(1)
		} else {
			l.accepted.Add(1)
		}
	}
}

var errSyslogOversized = errors.New("syslog frame exceeds message budget")
var errSyslogEmpty = errors.New("empty syslog frame")

func readSyslogFrame(r *bufio.Reader, framing string, limit int) ([]byte, error) {
	first, err := r.Peek(1)
	if err != nil {
		return nil, err
	}
	octet := framing == "octet-counted" || framing == "auto" && first[0] >= '0' && first[0] <= '9'
	if octet {
		var digits strings.Builder
		for {
			c, err := r.ReadByte()
			if err != nil {
				return nil, io.ErrUnexpectedEOF
			}
			if c == ' ' {
				break
			}
			if c < '0' || c > '9' || digits.Len() >= 9 {
				return nil, errors.New("invalid RFC6587 frame length")
			}
			digits.WriteByte(c)
		}
		if digits.Len() == 0 || digits.String()[0] == '0' {
			return nil, errors.New("invalid RFC6587 frame length")
		}
		length, err := strconv.Atoi(digits.String())
		if err != nil || length < 1 {
			return nil, errors.New("invalid RFC6587 frame length")
		}
		if length > limit {
			return nil, errSyslogOversized
		}
		message := make([]byte, length)
		if _, err = io.ReadFull(r, message); err != nil {
			return nil, fmt.Errorf("incomplete syslog frame: %w", err)
		}
		return message, nil
	}
	return readNewlineLogFrame(r, limit, false)
}

// Raw streams can contain blank/oversized lines. Drain an oversized raw line
// under the connection's existing deadline without retaining its payload, so
// the next complete line is not lost. Syslog retains fail-closed framing.
func readNewlineLogFrame(r *bufio.Reader, limit int, drainOversized bool) ([]byte, error) {
	message := make([]byte, 0, min(4096, limit))
	oversized := false
	for {
		part, err := r.ReadSlice('\n')
		if len(message)+len(part) > limit+2 {
			oversized = true
			if !drainOversized {
				return nil, errSyslogOversized
			}
		}
		if !oversized {
			message = append(message, part...)
		}
		if err == bufio.ErrBufferFull {
			continue
		}
		if err != nil {
			if errors.Is(err, io.EOF) && len(message) > 0 {
				return nil, io.ErrUnexpectedEOF
			}
			return nil, err
		}
		if oversized {
			return nil, errSyslogOversized
		}
		message = message[:len(message)-1]
		if len(message) > 0 && message[len(message)-1] == '\r' {
			message = message[:len(message)-1]
		}
		if len(message) == 0 {
			return nil, errSyslogEmpty
		}
		if len(message) > limit {
			return nil, errSyslogOversized
		}
		return message, nil
	}
}
