package security

import (
	"strings"
	"testing"
)

func TestArgon2(t *testing.T) {
	var h Argon2
	hash, err := h.Hash("maple-river-tunnel-quiet")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(hash, "$argon2id$v=19$m=7168,t=5,p=1$") {
		t.Errorf("hash %q: not argon2id with OWASP's 7 MiB profile", hash)
	}
	if again, _ := h.Hash("maple-river-tunnel-quiet"); again == hash {
		t.Error("two hashes of one password are the same: no salt")
	}
	if !h.Verify(hash, "maple-river-tunnel-quiet") {
		t.Error("the right password doesn't verify")
	}
	for _, bad := range []string{"", "maple-river-tunnel-quie", "Maple-river-tunnel-quiet"} {
		if h.Verify(hash, bad) {
			t.Errorf("%q verifies", bad)
		}
	}
	for _, broken := range []string{"", "$argon2id$v=19$m=7168,t=5,p=1$", "$argon2i$v=19$m=7168,t=5,p=1$c2FsdA$a2V5", hash[:len(hash)-4] + "!!!!",
		"$argon2id$v=19$m=x,t=5,p=1$c2FsdA$a2V5", "$argon2id$v=19$m=7168,t=5,p=1$!!$a2V5"} {
		if h.Verify(broken, "maple-river-tunnel-quiet") {
			t.Errorf("broken hash %q verifies", broken)
		}
	}
}
