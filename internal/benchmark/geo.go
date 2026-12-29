package benchmark

import (
	"context"
	"fmt"
	"net"
	"net/netip"
	"net/url"
	"strconv"
	"strings"

	"github.com/NtskwK/dns-benchmarkGo/res"
	"github.com/oschwald/geoip2-golang"
)

func InitGeoDB() (*geoip2.Reader, error) {
	return res.GetGeoData()
}

func checkIPGeo(geoDB *geoip2.Reader, ip net.IP) (string, error) {
	record, err := geoDB.Country(ip)
	if err != nil {
		return "CDN", err
	}
	if record.Country.IsoCode == "" {
		return "CDN", nil
	}
	return record.Country.IsoCode, nil
}

type dnsTarget struct {
	host    string
	address string
	useTLS  bool
}

func parseDNSTarget(server string) (dnsTarget, error) {
	server = strings.TrimSpace(server)
	if server == "" {
		return dnsTarget{}, fmt.Errorf("服务器地址为空")
	}
	if strings.Contains(server, "://") {
		endpoint, err := url.Parse(server)
		if err != nil {
			return dnsTarget{}, err
		}
		if strings.Count(endpoint.Host, ":") > 1 && !strings.HasPrefix(endpoint.Host, "[") {
			return dnsTarget{}, fmt.Errorf("URL 中的 IPv6 地址必须用方括号括起")
		}
		host := endpoint.Hostname()
		if host == "" {
			return dnsTarget{}, fmt.Errorf("服务器主机名为空")
		}
		address := host
		if port := endpoint.Port(); port != "" || strings.HasSuffix(endpoint.Host, ":") {
			if err := validatePort(port); err != nil {
				return dnsTarget{}, err
			}
			address = net.JoinHostPort(host, port)
		}
		switch endpoint.Scheme {
		case "http", "https":
			if endpoint.Path == "" {
				endpoint.Path = "/dns-query"
			}
			return dnsTarget{host: host, address: endpoint.String()}, nil
		case "tls", "quic":
			if (endpoint.Path != "" && endpoint.Path != "/") || endpoint.RawQuery != "" || endpoint.ForceQuery || endpoint.Fragment != "" {
				return dnsTarget{}, fmt.Errorf("%s 地址只接受主机和端口", endpoint.Scheme)
			}
			if endpoint.Scheme == "quic" {
				address = "quic://" + address
			}
			return dnsTarget{host: host, address: address, useTLS: endpoint.Scheme == "tls"}, nil
		default:
			return dnsTarget{}, fmt.Errorf("不支持的 DNS 协议 %q", endpoint.Scheme)
		}
	}

	if ip, err := netip.ParseAddr(server); err == nil {
		return dnsTarget{host: server, address: ip.String()}, nil
	}
	if strings.ContainsAny(server, ":[]") {
		host, port, err := net.SplitHostPort(server)
		if err != nil {
			return dnsTarget{}, err
		}
		if host == "" {
			return dnsTarget{}, fmt.Errorf("服务器主机名为空")
		}
		if err := validatePort(port); err != nil {
			return dnsTarget{}, err
		}
		return dnsTarget{host: host, address: net.JoinHostPort(host, port)}, nil
	}
	return dnsTarget{host: server, address: server}, nil
}

func validatePort(port string) error {
	number, err := strconv.ParseUint(port, 10, 16)
	if err != nil || number == 0 {
		return fmt.Errorf("无效的服务器端口 %q", port)
	}
	return nil
}

func CheckGeo(geoDB *geoip2.Reader, server string, preferIPv4 bool) (string, string, error) {
	target, err := parseDNSTarget(server)
	if err != nil {
		return "0.0.0.0", "PRIVATE", err
	}
	return checkHostGeo(context.Background(), geoDB, target.host, preferIPv4)
}

func checkHostGeo(ctx context.Context, geoDB *geoip2.Reader, host string, preferIPv4 bool) (string, string, error) {
	var ip net.IP
	if address, err := netip.ParseAddr(host); err == nil {
		ip = address.AsSlice()
	} else {
		ips, err := net.DefaultResolver.LookupIP(ctx, "ip", host)
		if err != nil {
			return "0.0.0.0", "PRIVATE", fmt.Errorf("无法解析主机 %q: %w", host, err)
		}
		if len(ips) == 0 {
			return "0.0.0.0", "PRIVATE", fmt.Errorf("主机 %q 没有 IP 地址", host)
		}
		ip = ips[0]
		if preferIPv4 {
			for _, candidate := range ips {
				if candidate.To4() != nil {
					ip = candidate
					break
				}
			}
		}
	}
	if ip.IsPrivate() || ip.IsUnspecified() {
		return ip.String(), "PRIVATE", nil
	}
	geoCode, err := checkIPGeo(geoDB, ip)
	return ip.String(), geoCode, err
}
