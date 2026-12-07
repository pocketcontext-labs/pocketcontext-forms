package client

import "testing"

func TestValidateHTTPSPublicUIDev(t *testing.T) {
	cases := []struct {
		name string
		args []string
		ok   bool
	}{
		{"public-ui-dev alone", []string{"--public-ui-dev"}, false},
		{"public-ui-dev without ui-dev", []string{"--headless", "--domain", "dev.example.test", "--public-ui-dev"}, false},
		{"ui-dev without public-ui-dev", []string{"--headless", "--domain", "dev.example.test", "--ui-dev", "http://127.0.0.1:5174"}, false},
		{"valid native public-ui-dev", []string{"--headless", "--domain", "dev.example.test", "--ui-dev", "http://127.0.0.1:5174", "--public-ui-dev"}, true},
		{"dev-http-address without hosted", []string{"--headless", "--domain", "dev.example.test", "--ui-dev", "http://127.0.0.1:5174", "--public-ui-dev", "--dev-http-address", "127.0.0.1:18098"}, false},
		{"valid hosted public-ui-dev with dev-http-address", []string{"--headless", "--hosted", "--mcp", "--domain", "dev.example.test", "--ui-dev", "http://127.0.0.1:5174", "--public-ui-dev", "--dev-http-address", "127.0.0.1:18098"}, true},
		{"invalid dev-http-address non-loopback", []string{"--headless", "--hosted", "--mcp", "--domain", "dev.example.test", "--ui-dev", "http://127.0.0.1:5174", "--public-ui-dev", "--dev-http-address", "0.0.0.0:18098"}, false},
		{"hosted without mcp", []string{"--headless", "--hosted", "--domain", "dev.example.test"}, false},
	}
	for _, tc := range cases {
		a, err := parseArgs(
			tc.args,
			[]string{"ui-dev", "port", "domain", "acme-email", "dev-http-address"},
			[]string{"take-over", "tcp-only", "headless", "mcp", "hosted", "hosted-init", "hosted-restore", "public-ui-dev"},
		)
		if err != nil {
			t.Fatalf("%s: parseArgs failed: %v", tc.name, err)
		}
		err = validateHTTPSArgs(a)
		if tc.ok && err != nil {
			t.Errorf("%s: expected ok, got %v", tc.name, err)
		}
		if !tc.ok && err == nil {
			t.Errorf("%s: expected error, got nil", tc.name)
		}
	}
}
