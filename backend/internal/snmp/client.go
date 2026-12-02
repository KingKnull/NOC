package snmp

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/netip"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gosnmp/gosnmp"
)

// Config is the finite, explicitly approved acquisition budget (ADR-041).
// Every field is bounded; a zero budget is invalid rather than unlimited.
type Config struct {
	Agents           []string     `json:"agents"`             // 1–4 "host:port" endpoints
	Community        string       `json:"-"`                  // runtime secret, never exported
	Credentials      *Credentials `json:"-"`                  // SNMPv3 authPriv only
	OIDs             []string     `json:"oids"`               // 1–32 allowlisted request OIDs
	TimeoutMS        int          `json:"timeout_ms"`         // 100–5000 per request
	Retries          int          `json:"retries"`            // 0–1
	BudgetSeconds    int          `json:"budget_seconds"`     // 1–60 wall budget
	MaxRows          int          `json:"max_rows"`           // 1–256 rows per walk
	MaxResponseBytes int          `json:"max_response_bytes"` // 512–65535 per datagram
	// Authorize is an internal current-authority check, never exported or
	// persisted. It runs before every datagram, including discovery/retries.
	Authorize func(context.Context) error `json:"-"`
}

// Validate enforces the finite bounds and the read-only credential posture.
func (c Config) Validate() error {
	if len(c.Agents) < 1 || len(c.Agents) > 4 {
		return errors.New("snmp: 1–4 approved agents required")
	}
	seen := map[string]bool{}
	for _, a := range c.Agents {
		host, port, err := net.SplitHostPort(a)
		if err != nil || host == "" || port == "" {
			return errors.New("snmp: agents must be explicit host:port endpoints")
		}
		address, parseErr := netip.ParseAddr(host)
		p, portErr := strconv.Atoi(port)
		if parseErr != nil || address.Zone() != "" || address.Is4In6() || address.IsUnspecified() || address.IsMulticast() || portErr != nil || p < 1 || p > 65535 {
			return errors.New("snmp: agents require literal unicast addresses and valid explicit ports")
		}
		if seen[a] {
			return errors.New("snmp: duplicate agent")
		}
		seen[a] = true
	}
	if (c.Community == "") == (c.Credentials == nil) {
		return errors.New("snmp: exactly one of v2c community or v3 credentials is required")
	}
	if c.Credentials != nil {
		if c.Credentials.UserName == "" || len(c.Credentials.AuthPassphrase) < 8 || len(c.Credentials.PrivPassphrase) < 8 {
			return errors.New("snmp: v3 authPriv requires a user and passphrases of at least 8 characters")
		}
	}
	if len(c.OIDs) < 1 || len(c.OIDs) > 32 {
		return errors.New("snmp: 1–32 allowlisted OIDs required")
	}
	for _, o := range c.OIDs {
		if _, err := ParseOID(o); err != nil {
			return errors.New("snmp: invalid allowlisted OID")
		}
	}
	if c.TimeoutMS < 100 || c.TimeoutMS > 5000 || c.Retries < 0 || c.Retries > 1 ||
		c.BudgetSeconds < 1 || c.BudgetSeconds > 60 || c.MaxRows < 1 || c.MaxRows > 256 ||
		c.MaxResponseBytes < 512 || c.MaxResponseBytes > 65535 {
		return errors.New("snmp: budgets must be finite: 100–5000 ms timeout, 0–1 retries, 1–60 s budget, 1–256 rows, 512–65535 bytes")
	}
	return nil
}

// Observation is one acquired MIB value with explicit provenance.
type Observation struct {
	Agent string `json:"agent"`
	OID   string `json:"oid"`
	Tag   string `json:"tag"`
	Value string `json:"value"`
}

// WalkResult is one bounded subtree acquisition with explicit completion state.
type WalkResult struct {
	Agent     string        `json:"agent"`
	Root      string        `json:"root"`
	Rows      []Observation `json:"rows"`
	Truncated bool          `json:"truncated"` // row or size budget hit
	Complete  bool          `json:"complete"`  // end of subtree reached within budget
}

// Client exposes only bounded read-only operations. A private gosnmp instance
// handles the runtime protocol; the connected-UDP boundary enforces authority,
// request/response bindings and evidence limits (ADR-060). One operation at a
// time is admitted per target. The legacy codec remains for guards/fixtures.
type Client struct {
	cfg       Config
	conn      net.Conn
	runtime   *gosnmp.GoSNMP
	mu        sync.Mutex
	closed    atomic.Bool
	closeOnce sync.Once
	closeErr  error
	life      context.Context
	cancel    context.CancelFunc
	request   Request
	expected  wireRequest
	engineID  []byte
	wireErr   error
	sends     int
}

func Open(ctx context.Context, cfg Config, agent string) (*Client, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	found := false
	for _, approved := range cfg.Agents {
		found = found || approved == agent
	}
	if !found {
		return nil, errors.New("snmp: agent is not in the approved list")
	}
	host, port, _ := net.SplitHostPort(agent)
	p, _ := strconv.Atoi(port)
	life, cancel := context.WithCancel(ctx)
	runtime := &gosnmp.GoSNMP{
		Target: host, Port: uint16(p), Transport: "udp", Context: life,
		Version: gosnmp.Version2c, Community: cfg.Community,
		Timeout: time.Duration(cfg.TimeoutMS) * time.Millisecond,
		Retries: 0, MaxOids: maxVarbinds, MaxRepetitions: maxWalkRepetitions,
		Logger: gosnmp.NewLogger(log.New(io.Discard, "", 0)),
	}
	if cfg.Credentials != nil {
		runtime.Version, runtime.Community = gosnmp.Version3, ""
		runtime.MsgFlags, runtime.SecurityModel = gosnmp.AuthPriv, gosnmp.UserSecurityModel
		runtime.SecurityParameters = &gosnmp.UsmSecurityParameters{
			UserName:               cfg.Credentials.UserName,
			AuthenticationProtocol: gosnmp.SHA, PrivacyProtocol: gosnmp.AES,
			AuthenticationPassphrase: cfg.Credentials.AuthPassphrase,
			PrivacyPassphrase:        cfg.Credentials.PrivPassphrase,
		}
	}
	if err := runtime.Connect(); err != nil {
		cancel()
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, ErrProtocol
	}
	// The upstream default seeds request and message IDs with the same value.
	// Preserve independently randomized manager identifiers at our boundary.
	var seed [8]byte
	if _, err := rand.Read(seed[:]); err != nil {
		_ = runtime.Close()
		cancel()
		return nil, ErrProtocol
	}
	runtime.SetRequestID(binary.BigEndian.Uint32(seed[:4]))
	runtime.SetMsgID(binary.BigEndian.Uint32(seed[4:]))
	c := &Client{cfg: cfg, conn: runtime.Conn, runtime: runtime, life: life, cancel: cancel}
	runtime.Conn = &boundedConn{Conn: c.conn, client: c}
	return c, nil
}

// Close interrupts I/O/authorization, waits for the active operation and clears
// owned key buffers/references. Go immutable strings/runtime copies cannot be
// guaranteed overwritten. Close is idempotent and safe during an active read.
func (c *Client) Close() error {
	c.closeOnce.Do(func() {
		c.closed.Store(true)
		c.cancel()
		c.closeErr = c.conn.Close()
		c.mu.Lock()
		defer c.mu.Unlock()
		if credentials, ok := c.runtime.SecurityParameters.(*gosnmp.UsmSecurityParameters); ok {
			zeroBytes(credentials.SecretKey)
			zeroBytes(credentials.PrivacyKey)
			credentials.AuthenticationPassphrase, credentials.PrivacyPassphrase = "", ""
			credentials.SecretKey, credentials.PrivacyKey = nil, nil
		}
		if c.cfg.Credentials != nil {
			c.cfg.Credentials.Zeroize()
		}
		c.cfg.Community, c.runtime.Community = "", ""
		c.runtime.Conn = nil
		c.expected = wireRequest{}
	})
	return c.closeErr
}

func (c *Client) operationContext(parent context.Context) (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithTimeout(parent, time.Duration(c.cfg.BudgetSeconds)*time.Second)
	stop := context.AfterFunc(c.life, cancel)
	if c.life.Err() != nil {
		cancel() // an already-canceled owner must not wait for callback scheduling
	}
	return ctx, func() { stop(); cancel() }
}

func (c *Client) deadline(ctx context.Context) time.Time {
	d := time.Now().Add(time.Duration(c.cfg.TimeoutMS) * time.Millisecond)
	if ctxD, ok := ctx.Deadline(); ok && ctxD.Before(d) {
		d = ctxD
	}
	return d
}

func (c *Client) writePacket(ctx context.Context, packet []byte) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if len(packet) > maxMessageBytes {
		return ErrTooLarge
	}
	if c.cfg.Authorize != nil {
		if err := c.cfg.Authorize(ctx); err != nil {
			return ErrAuthority // never expose an authority backend's error body
		}
	}
	if err := ctx.Err(); err != nil {
		return err // authorization may have consumed the remaining run budget
	}
	if err := c.conn.SetWriteDeadline(c.deadline(ctx)); err != nil {
		return err
	}
	n, err := c.conn.Write(packet)
	if err != nil {
		return err
	}
	if n != len(packet) {
		return ErrUnexpected
	}
	return nil
}

func (c *Client) readPacket(ctx context.Context) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	buf := make([]byte, c.cfg.MaxResponseBytes+1)
	deadline := c.deadline(ctx)
	if !c.expected.deadline.IsZero() && c.expected.deadline.Before(deadline) {
		deadline = c.expected.deadline
	}
	if err := c.conn.SetReadDeadline(deadline); err != nil {
		return nil, err
	}
	// A parent cancellation can precede the already-set socket deadline.
	// Interrupt it and wait for the callback before a later request can set
	// its own deadline; a late callback must not poison the next operation.
	interrupted := make(chan struct{})
	stop := context.AfterFunc(ctx, func() {
		_ = c.conn.SetReadDeadline(time.Now())
		close(interrupted)
	})
	defer func() {
		if !stop() {
			<-interrupted
		}
	}()
	n, err := c.conn.Read(buf)
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if err != nil {
		return nil, err
	}
	if n > c.cfg.MaxResponseBytes {
		return nil, ErrTooLarge
	}
	return buf[:n], nil
}

// exchange keeps transport retries in the existing explicit budget. Library
// retries are disabled; discovery/time-window resends are separately wire-capped.
func (c *Client) exchange(ctx context.Context, req Request) (Response, error) {
	if _, err := req.encodePDU(1); err != nil {
		return Response{}, err
	}
	c.request, c.sends = req, 0
	for attempt := 0; attempt <= c.cfg.Retries; attempt++ {
		response, err := c.exchangeOnce(ctx, req)
		if err == nil {
			return response, nil
		}
		if ctx.Err() != nil {
			return Response{}, ctx.Err()
		}
		var transient net.Error
		if !errors.As(err, &transient) || attempt == c.cfg.Retries {
			return Response{}, err
		}
	}
	return Response{}, ErrProtocol
}

func (c *Client) exchangeOnce(ctx context.Context, req Request) (Response, error) {
	c.runtime.Context, c.wireErr = ctx, nil
	oids := make([]string, len(req.vars))
	for i, variable := range req.vars {
		oids[i] = string(variable.OID)
	}
	var packet *gosnmp.SnmpPacket
	var err error
	switch req.kind {
	case pduGetRequest:
		packet, err = c.runtime.Get(oids)
	case pduGetNextRequest:
		packet, err = c.runtime.GetNext(oids)
	case pduGetBulkRequest:
		packet, err = c.runtime.GetBulk(oids, uint8(req.nonRepeaters), req.maxRepetitions)
	default:
		return Response{}, ErrWritePDU
	}
	if err != nil {
		if c.wireErr != nil {
			return Response{}, c.wireErr
		}
		if ctx.Err() != nil {
			return Response{}, ctx.Err()
		}
		if c.cfg.Credentials != nil {
			return Response{}, ErrAuth
		}
		return Response{}, ErrProtocol // no library packet/secret/panic diagnostics
	}
	return c.boundResponse(packet)
}

// Get acquires allowlisted OIDs with one read-only GET.
func (c *Client) Get(ctx context.Context, oids ...OID) (Response, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed.Load() {
		return Response{}, net.ErrClosed
	}
	ctx, cancel := c.operationContext(ctx)
	defer cancel()
	if len(oids) < 1 || len(oids) > maxVarbinds {
		return Response{}, ErrBudget
	}
	allowed := map[string]bool{}
	for _, o := range c.cfg.OIDs {
		allowed[o] = true
	}
	for _, o := range oids {
		if !allowed[string(o)] {
			return Response{}, fmt.Errorf("snmp: %w: %s is outside the approved OID allowlist", ErrBudget, o)
		}
	}
	req := Request{kind: pduGetRequest}
	for _, o := range oids {
		req.vars = append(req.vars, Varbind{OID: o, Tag: tagNull})
	}
	return c.exchange(ctx, req)
}

// Walk acquires a bounded subtree under an allowlisted root using GETBULK.
// Roots must be allowlisted entries or their descendants; parents of
// allowlisted entries are not walkable.
func (c *Client) Walk(ctx context.Context, root OID) (WalkResult, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed.Load() {
		return WalkResult{}, net.ErrClosed
	}
	ctx, stop := c.operationContext(ctx)
	defer stop()
	res := WalkResult{Agent: c.conn.RemoteAddr().String(), Root: string(root)}
	allowed := false
	for _, o := range c.cfg.OIDs {
		if string(root) == o || strings.HasPrefix(string(root), o+".") {
			allowed = true
			break
		}
	}
	if !allowed {
		return res, fmt.Errorf("snmp: %w: root %s is outside the approved OID allowlist", ErrBudget, root)
	}
	budget, cancel := context.WithTimeout(ctx, time.Duration(c.cfg.BudgetSeconds)*time.Second)
	defer cancel()
	cursor := root
	for {
		if len(res.Rows) >= c.cfg.MaxRows {
			res.Truncated = true
			return res, nil
		}
		req := GetBulk(0, maxWalkRepetitions, cursor)
		resp, err := c.exchange(budget, req)
		if err != nil {
			return res, err
		}
		if resp.ErrorStatus != 0 {
			return res, fmt.Errorf("%w: error-status %d at %s", ErrProtocol, resp.ErrorStatus, cursor)
		}
		progressed := false
		for _, vb := range resp.Varbinds {
			switch vb.Tag {
			case tagExceptionNoSuchObject, tagExceptionNoSuchInstance, tagExceptionEndOfMibView:
				res.Complete = true
				return res, nil
			}
			if !oidAfter(vb.OID, cursor) {
				return res, ErrProtocol
			}
			if !strings.HasPrefix(string(vb.OID), string(root)+".") {
				res.Complete = true
				return res, nil
			}
			if len(res.Rows) >= c.cfg.MaxRows {
				res.Truncated = true
				return res, nil
			}
			res.Rows = append(res.Rows, Observation{
				Agent: res.Agent,
				OID:   string(vb.OID),
				Tag:   fmt.Sprintf("0x%02x", vb.Tag),
				Value: vb.String(),
			})
			cursor = vb.OID
			progressed = true
		}
		if !progressed {
			res.Complete = true
			return res, nil
		}
	}
}

func mustOID(s string) OID {
	o, err := ParseOID(s)
	if err != nil {
		panic(err)
	}
	return o
}
