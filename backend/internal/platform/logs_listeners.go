package platform

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"net"
	"noc.local/platform/internal/evidence"
	"noc.local/platform/internal/logintel"
	"os"
	"strings"
)

type logListenerBinding struct {
	WorkspaceID       string   `json:"workspace_id"`
	SourceID          string   `json:"source_id"`
	Network           string   `json:"network"`
	Address           string   `json:"address"`
	PeerCIDRs         []string `json:"peer_cidrs"`
	CertificateSHA256 string   `json:"certificate_sha256"`
	CertificateFile   string   `json:"certificate_file"`
	KeyFile           string   `json:"key_file"`
	ClientCAFile      string   `json:"client_ca_file"`
	Framing           string   `json:"framing"`
}

// StartLogServices starts configured syslog listeners and the separately bounded
// indexing/rule worker. No listener is implicitly exposed on port 514.
func (s *Server) StartLogServices(ctx context.Context) error {
	if s.Logs == nil {
		return nil
	}
	listeners := []*logintel.Listener{}
	closeAll := func() {
		for _, listener := range listeners {
			listener.Close()
		}
	}
	if path := os.Getenv("NOC_LOGS_LISTENERS_FILE"); path != "" {
		raw, err := evidence.Read(path)
		if err != nil {
			return fmt.Errorf("cannot read configured log listeners")
		}
		var bindings []logListenerBinding
		if evidence.Strict(raw, &bindings) != nil || len(bindings) > 32 {
			return fmt.Errorf("invalid bounded log listener configuration")
		}
		for _, binding := range bindings {
			if !validID.MatchString(binding.WorkspaceID) || !validID.MatchString(binding.SourceID) || len(binding.PeerCIDRs) == 0 || len(binding.PeerCIDRs) > 64 {
				closeAll()
				return fmt.Errorf("listener must bind an explicit workspace/source and peer networks")
			}
			networks := []*net.IPNet{}
			for _, cidr := range binding.PeerCIDRs {
				_, network, err := net.ParseCIDR(cidr)
				if err != nil {
					closeAll()
					return fmt.Errorf("invalid listener peer CIDR")
				}
				networks = append(networks, network)
			}
			opts := logintel.ListenerOptions{Network: binding.Network, Address: binding.Address, Framing: binding.Framing, MaxMessageBytes: 65536, MaxConnections: 128}
			if binding.Network == "tls" || binding.Network == "tls-raw" {
				if len(binding.CertificateSHA256) != 64 {
					closeAll()
					return fmt.Errorf("mutual TLS listener requires a pinned client certificate identity")
				}
				cert, err := tls.LoadX509KeyPair(binding.CertificateFile, binding.KeyFile)
				if err != nil {
					closeAll()
					return fmt.Errorf("log listener server certificate unavailable")
				}
				ca, err := os.ReadFile(binding.ClientCAFile)
				if err != nil {
					closeAll()
					return fmt.Errorf("log listener client CA unavailable")
				}
				roots := x509.NewCertPool()
				if !roots.AppendCertsFromPEM(ca) {
					closeAll()
					return fmt.Errorf("invalid client CA")
				}
				opts.TLSConfig = &tls.Config{MinVersion: tls.VersionTLS12, Certificates: []tls.Certificate{cert}, ClientCAs: roots, ClientAuth: tls.RequireAndVerifyClientCert}
			}
			listener, err := logintel.StartListener(ctx, opts, func(callbackCtx context.Context, raw []byte, peer logintel.Peer) error {
				permitted := false
				ip := net.ParseIP(peer.IP)
				for _, network := range networks {
					if network.Contains(ip) {
						permitted = true
					}
				}
				if !permitted {
					return ErrNotFound
				}
				if binding.CertificateSHA256 != "" && !strings.EqualFold(binding.CertificateSHA256, peer.CertificateSHA256) {
					return ErrNotFound
				}
				_, err := s.acceptLog(callbackCtx, binding.WorkspaceID, binding.SourceID, "", peer.IP, LogInput{EventID: ID(), RawMessage: string(raw)})
				return err
			})
			if err != nil {
				closeAll()
				return err
			}
			listeners = append(listeners, listener)
		}
	}
	go func() { <-ctx.Done(); closeAll() }()
	go s.RunLogWorker(ctx, func(err error) { s.Logs.Failed.Add(1) })
	return nil
}
