package duckdns

import (
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

// rewriteTransport redirects all requests (to www.duckdns.org) to the
// test server, without making the provider code test-aware.
type rewriteTransport struct {
	host string
	base http.RoundTripper
}

func (t rewriteTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	request.URL.Scheme = "http"
	request.URL.Host = t.host
	return t.base.RoundTrip(request)
}

func Test_Provider_Update(t *testing.T) {
	t.Parallel()

	ipv4 := netip.AddrFrom4([4]byte{1, 2, 3, 4})
	ipv6 := netip.AddrFrom16([16]byte{0x20, 0x01, 15: 1})

	testCases := map[string]struct {
		owner      string
		ip         netip.Addr
		response   string
		query      url.Values
		newIP      netip.Addr
		errMessage string
	}{
		"domain_ipv4": {
			owner:    "@",
			ip:       ipv4,
			response: "OK\n1.2.3.4\n\nUPDATED",
			query: url.Values{
				"verbose": {"true"},
				"domains": {"domain.duckdns.org"},
				"token":   {"token"},
				"ip":      {"1.2.3.4"},
			},
			newIP: ipv4,
		},
		"subdomain_ipv6": {
			owner:    "sub",
			ip:       ipv6,
			response: "OK\n\n2001::1\nUPDATED",
			query: url.Values{
				"verbose": {"true"},
				"domains": {"domain.duckdns.org"},
				"token":   {"token"},
				"ipv6":    {"2001::1"},
			},
			newIP: ipv6,
		},
		"bad_authentication": {
			owner:    "@",
			ip:       ipv4,
			response: "KO",
			query: url.Values{
				"verbose": {"true"},
				"domains": {"domain.duckdns.org"},
				"token":   {"token"},
				"ip":      {"1.2.3.4"},
			},
			errMessage: "bad authentication",
		},
	}

	for name, testCase := range testCases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			var query url.Values
			handler := func(responseWriter http.ResponseWriter, request *http.Request) {
				query = request.URL.Query()
				_, err := responseWriter.Write([]byte(testCase.response))
				assert.NoError(t, err)
			}
			server := httptest.NewServer(http.HandlerFunc(handler))
			t.Cleanup(server.Close)

			client := &http.Client{Transport: rewriteTransport{
				host: strings.TrimPrefix(server.URL, "http://"),
				base: http.DefaultTransport,
			}}
			provider := &Provider{
				domain: "domain.duckdns.org",
				owner:  testCase.owner,
				token:  "token",
			}

			newIP, err := provider.Update(t.Context(), client, testCase.ip)

			if testCase.errMessage == "" {
				assert.NoError(t, err)
			} else {
				assert.ErrorContains(t, err, testCase.errMessage)
			}
			assert.Equal(t, testCase.newIP, newIP)
			assert.Equal(t, testCase.query, query)
		})
	}
}
