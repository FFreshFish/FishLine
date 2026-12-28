package toolbox

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/miekg/dns"
)

// DNSRecord is one resolved DNS answer row.
type DNSRecord struct {
	Name  string `json:"name"`
	Type  string `json:"type"`
	TTL   uint32 `json:"ttl"`
	Value string `json:"value"`
}

// DNSResult is the output of a DNS Query probe.
type DNSResult struct {
	Domain  string        `json:"domain"`
	QType   string        `json:"qtype"`
	Server  string        `json:"server"`
	RCode   string        `json:"rcode"`
	RTT     time.Duration `json:"rtt"`
	Records []DNSRecord   `json:"records"`
}

// RunDNSQuery resolves domain for qtype (A, AAAA, CNAME, TXT, MX, NS, HTTPS)
// via UDP/TCP resolver (e.g. "223.5.5.5:53", "1.1.1.1:53") or DoH URL
// ("https://dns.alidns.com/dns-query").
func RunDNSQuery(ctx context.Context, domain, qtype, server, proxyURL string) (DNSResult, error) {
	domain = strings.TrimSpace(domain)
	if domain == "" {
		return DNSResult{}, fmt.Errorf("empty domain")
	}
	qtype = strings.ToUpper(strings.TrimSpace(qtype))
	if qtype == "" {
		qtype = "A"
	}
	qt, ok := dns.StringToType[qtype]
	if !ok {
		return DNSResult{}, fmt.Errorf("unsupported record type %q", qtype)
	}
	server = strings.TrimSpace(server)
	if server == "" {
		server = "223.5.5.5:53"
	}
	ctx, cancel := withDefaultTimeout(ctx, 8*time.Second)
	defer cancel()

	msg := new(dns.Msg)
	msg.SetQuestion(dns.Fqdn(domain), qt)
	msg.RecursionDesired = true

	start := time.Now()
	var resp *dns.Msg
	var err error
	if strings.HasPrefix(server, "https://") || strings.HasPrefix(server, "http://") {
		resp, err = queryDoH(ctx, server, proxyURL, msg)
	} else {
		addr := server
		if _, _, splitErr := net.SplitHostPort(addr); splitErr != nil {
			addr = net.JoinHostPort(addr, "53")
		}
		client := &dns.Client{Timeout: 6 * time.Second}
		resp, _, err = client.ExchangeContext(ctx, msg, addr)
	}
	rtt := time.Since(start)
	if err != nil {
		return DNSResult{Domain: domain, QType: qtype, Server: server, RTT: rtt}, err
	}
	res := DNSResult{
		Domain: domain,
		QType:  qtype,
		Server: server,
		RCode:  dns.RcodeToString[resp.Rcode],
		RTT:    rtt,
	}
	for _, rr := range resp.Answer {
		hdr := rr.Header()
		val := strings.TrimSpace(strings.TrimPrefix(rr.String(), hdr.String()))
		res.Records = append(res.Records, DNSRecord{
			Name:  strings.TrimSuffix(hdr.Name, "."),
			Type:  dns.TypeToString[hdr.Rrtype],
			TTL:   hdr.Ttl,
			Value: val,
		})
	}
	return res, nil
}

func queryDoH(ctx context.Context, endpoint, proxyURL string, msg *dns.Msg) (*dns.Msg, error) {
	wire, err := msg.Pack()
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(wire))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/dns-message")
	req.Header.Set("Accept", "application/dns-message")
	resp, err := HTTPClient(proxyURL, 8*time.Second).Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("DoH HTTP %s", resp.Status)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	out := new(dns.Msg)
	if err := out.Unpack(body); err != nil {
		return nil, err
	}
	return out, nil
}

// Format returns a human-readable summary of DNSResult.
func (r DNSResult) Format() string {
	var b strings.Builder
	fmt.Fprintf(&b, "Query: %s (%s) @ %s  [%s · %d ms]\n", r.Domain, r.QType, r.Server, r.RCode, r.RTT.Milliseconds())
	if len(r.Records) == 0 {
		b.WriteString("No records returned.\n")
		return b.String()
	}
	for _, rec := range r.Records {
		fmt.Fprintf(&b, "  %-28s %-6s TTL=%-6d %s\n", rec.Name, rec.Type, rec.TTL, rec.Value)
	}
	return b.String()
}
