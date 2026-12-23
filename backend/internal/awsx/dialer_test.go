package awsx

import "testing"

func TestShouldResolve(t *testing.T) {
	cases := map[string]bool{
		"iot.ap-northeast-1.amazonaws.com":      true,
		"data.iot.ap-northeast-1.amazonaws.com": true,
		"sqs.ap-northeast-1.amazonaws.com":      true,
		"iot.ap-northeast-1.api.aws":            true,
		"example.com":                           false,
		"dns.alidns.com":                        false,
		"amazonaws.com":                         false,
	}
	for host, want := range cases {
		if got := shouldResolve(host); got != want {
			t.Errorf("shouldResolve(%q) = %v, want %v", host, got, want)
		}
	}
}
