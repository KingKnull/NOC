package snmp

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/binary"
	"errors"
	"fmt"
	"net"
	"strings"
	"sync"
	"time"
)

// Config is the finite, explicitly approved acquisition budget (ADR-041).
// Every field is bounded; a zero budget is invalid rather than unlimited.
type Config struct {
	Agents           []string     `json:"agents"`             // 1–4 "host:port" endpoints
	Community        string       `json:"community"`          // SNMPv2c (mutually exclusive with Credentials)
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

// Client performs bounded read-only acquisitions over real UDP. State is
// guarded for reuse; one Client serves one agent of one approved Config.
type Client struct {
	cfg  Config
	conn net.Conn

	mu       sync.Mutex
	msgID    int32
	reqID    int32
	engineID []byte
	boots    int64
	engTime  int64
	engKnown bool
}

// Open validates the config and dials one approved agent.
func Open(ctx context.Context, cfg Config, agent string) (*Client, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	found := false
	for _, a := range cfg.Agents {
		if a == agent {
			found = true
			break
		}
	}
	if !found {
		return nil, errors.New("snmp: agent is not in the approved list")
	}
	var d net.Dialer
	conn, err := d.DialContext(ctx, "udp", agent)
	if err != nil {
		return nil, err
	}
	seed := make([]byte, 8)
	if _, err := rand.Read(seed); err != nil {
		conn.Close()
		return nil, err
	}
	c := &Client{cfg: cfg, conn: conn, msgID: int32(binary.BigEndian.Uint32(seed[:4]) | 1), reqID: int32(binary.BigEndian.Uint32(seed[4:]) | 1)}
	return c, nil
}

// Close zeroizes credentials and closes the socket.
func (c *Client) Close() error {
	if c.cfg.Credentials != nil {
		c.cfg.Credentials.Zeroize()
	}
	return c.conn.Close()
}

func (c *Client) nextIDs() (int64, int64) {
	c.msgID++
	c.reqID++
	if c.msgID <= 0 {
		c.msgID = 1
	}
	if c.reqID <= 0 {
		c.reqID = 1
	}
	return int64(c.msgID), int64(c.reqID)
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
	buf := make([]byte, c.cfg.MaxResponseBytes)
	if err := c.conn.SetReadDeadline(c.deadline(ctx)); err != nil {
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
	return buf[:n], nil
}

// exchange sends one read-only request and decodes its response within the
// per-request timeout, transport retry and report-retry budgets.
// Authentication failures are never retried.
func (c *Client) exchange(ctx context.Context, req Request) (Response, error) {
	var lastErr error
	transports, reports := c.cfg.Retries, 2
	for {
		resp, err := c.exchangeOnce(ctx, req)
		if err == nil {
			return resp, nil
		}
		lastErr = err
		switch {
		case errors.Is(err, errReportRetry) && reports > 0:
			reports--
		case isTransient(err) && transports > 0:
			transports--
		default:
			return Response{}, lastErr
		}
		if ctx.Err() != nil {
			return Response{}, lastErr
		}
	}
}

var errReportRetry = errors.New("snmp: engine time drift report; retrying with refreshed time")

func isTransient(err error) bool {
	var ne net.Error
	return errors.As(err, &ne)
}

func (c *Client) exchangeOnce(ctx context.Context, req Request) (Response, error) {
	if c.cfg.Credentials != nil {
		if err := c.discoverEngine(ctx); err != nil {
			return Response{}, err
		}
	}
	msgID, reqID := c.nextIDs()
	pdu, err := req.encodePDU(int32(reqID))
	if err != nil {
		return Response{}, err
	}
	var packet []byte
	if c.cfg.Credentials == nil {
		packet = encodeV2c(c.cfg.Community, pdu)
	} else {
		packet, err = c.sealV3(msgID, pdu)
		if err != nil {
			return Response{}, err
		}
	}
	if err := c.writePacket(ctx, packet); err != nil {
		return Response{}, err
	}
	data, err := c.readPacket(ctx)
	if err != nil {
		return Response{}, err
	}
	resp, err := c.decodeResponse(ctx, data, msgID, reqID)
	if err != nil {
		return Response{}, err
	}
	if resp.Report {
		if retry := c.absorbReport(resp); retry {
			return Response{}, errReportRetry
		}
		return Response{}, ErrUnexpected
	}
	return resp, nil
}

// sealV3 wraps a request PDU in an authenticated, encrypted v3 message using
// the discovered authoritative engine identity (authPriv only).
func (c *Client) sealV3(msgID int64, pdu []byte) ([]byte, error) {
	creds := c.cfg.Credentials
	c.mu.Lock()
	engineID, boots, engTime := c.engineID, c.boots, c.engTime
	c.mu.Unlock()

	authKey := localizeKey(passphraseToKey(creds.AuthPassphrase), engineID)
	privKey := localizeKey(passphraseToKey(creds.PrivPassphrase), engineID)
	defer zeroBytes(authKey)
	defer zeroBytes(privKey)

	salt := make([]byte, privSaltLen)
	if _, err := rand.Read(salt); err != nil {
		return nil, err
	}
	scoped := encodeScoped(engineID, nil, pdu)
	crypted, err := privEncryptAES128(privKey, boots, engTime, salt, scoped)
	if err != nil {
		return nil, err
	}
	usm := encodeUSM(usmFields{
		engineID:  engineID,
		boots:     boots,
		time:      engTime,
		userName:  []byte(creds.UserName),
		authParam: make([]byte, authParamLen),
		privParam: salt,
	})
	packet := encodeV3(msgID, msgFlagAuth|msgFlagPriv|msgFlagReportable, usm, appendTLV(nil, tagOctetString, crypted))
	digest := authDigest(authKey, packet)
	off := findAuthField(packet)
	if off < 0 {
		return nil, ErrProtocol
	}
	copy(packet[off:off+authParamLen], digest)
	return packet, nil
}

// decodeResponse authenticates before trusting any v3 fields, then decodes.
// The v2c path compares the community in constant time.
func (c *Client) decodeResponse(ctx context.Context, data []byte, msgID, reqID int64) (Response, error) {
	version, community, v3, pduPayload, err := decodeMessage(data)
	if err != nil {
		return Response{}, err
	}
	switch version {
	case versionV2c:
		if subtle.ConstantTimeCompare([]byte(community), []byte(c.cfg.Community)) != 1 {
			return Response{}, ErrAuth
		}
		_, resp, err := parsePDU(pduPayload)
		if err != nil {
			return Response{}, err
		}
		if resp.RequestID != reqID {
			return Response{}, ErrUnexpected
		}
		return resp, nil
	case versionV3:
		creds := c.cfg.Credentials
		if creds == nil {
			return Response{}, ErrAuth
		}
		if v3.flags&msgFlagAuth == 0 || len(v3.authParam) != authParamLen {
			return Response{}, ErrAuth // unauthenticated v3 is refused
		}
		authKey := localizeKey(passphraseToKey(creds.AuthPassphrase), v3.engineID)
		defer zeroBytes(authKey)
		zeroed := zeroAuthParams(data)
		if !authVerify(authKey, zeroed, v3.authParam) {
			return Response{}, ErrAuth
		}
		privKey := localizeKey(passphraseToKey(creds.PrivPassphrase), v3.engineID)
		defer zeroBytes(privKey)
		payload := v3.scoped
		if v3.flags&msgFlagPriv != 0 {
			if v3.crypted == nil {
				return Response{}, ErrProtocol
			}
			plain, err := privDecryptAES128(privKey, v3.boots, v3.time, v3.privParam, v3.crypted)
			if err != nil {
				return Response{}, err
			}
			payload = plain
		}
		pduTLV, err := parseScoped(payload)
		if err != nil {
			return Response{}, err
		}
		_, resp, err := parsePDU(pduTLV)
		if err != nil {
			return Response{}, err
		}
		if resp.Report {
			return resp, nil // caller handles reports
		}
		if resp.RequestID != reqID {
			return Response{}, ErrUnexpected
		}
		c.mu.Lock()
		if v3.boots != c.boots || v3.time != c.engTime {
			c.boots, c.engTime = v3.boots, v3.time
		}
		c.mu.Unlock()
		return resp, nil
	default:
		return Response{}, ErrProtocol
	}
}

// absorbReport handles a v3 REPORT after successful authentication. Engine
// time drift reports trigger one caller retry; everything else fails closed.
func (c *Client) absorbReport(resp Response) bool {
	if !resp.Report || len(resp.Varbinds) == 0 {
		return false
	}
	oid := string(resp.Varbinds[0].OID)
	if oid == "1.3.6.1.6.3.15.1.1.4.0" { // usmStatsNotInTimeWindows.0
		return true
	}
	return false
}

// discoverEngine performs the bounded authoritative-engine handshake once.
func (c *Client) discoverEngine(ctx context.Context) error {
	c.mu.Lock()
	known := c.engKnown
	c.mu.Unlock()
	if known {
		return nil
	}
	msgID, reqID := c.nextIDs()
	pdu, err := (&Request{kind: pduGetRequest, vars: []Varbind{{OID: mustOID("1.3.6.1.2.1.1.1.0"), Tag: tagNull}}}).encodePDU(int32(reqID))
	if err != nil {
		return err
	}
	packet := encodeV3(msgID, msgFlagReportable, encodeUSM(usmFields{userName: []byte(c.cfg.Credentials.UserName)}), encodeScoped(nil, nil, pdu))
	if err := c.writePacket(ctx, packet); err != nil {
		return err
	}
	data, err := c.readPacket(ctx)
	if err != nil {
		return err
	}
	_, _, v3, _, err := decodeMessage(data)
	if err != nil {
		return err
	}
	if len(v3.engineID) == 0 {
		return ErrProtocol
	}
	c.mu.Lock()
	c.engineID = append([]byte(nil), v3.engineID...)
	c.boots = v3.boots
	c.engTime = v3.time
	c.engKnown = true
	c.mu.Unlock()
	return nil
}

// Get acquires allowlisted OIDs with one read-only GET.
func (c *Client) Get(ctx context.Context, oids ...OID) (Response, error) {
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
