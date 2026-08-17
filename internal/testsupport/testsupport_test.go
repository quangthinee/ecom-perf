package testsupport

import "testing"

func TestIsForbiddenRedisAddr(t *testing.T) {
	cases := []struct {
		addr string
		want bool
	}{
		{"localhost:6379", true},
		{"127.0.0.1:6379", true},
		{"localhost:16379", false},
	}
	for _, c := range cases {
		if got := isForbiddenRedisAddr(c.addr); got != c.want {
			t.Errorf("isForbiddenRedisAddr(%q) = %v, muốn %v", c.addr, got, c.want)
		}
	}
}
