//go:build unix

package real

import "testing"

// TestGroupTarget confere a guarda sem mandar sinal: um alvo errado derrubaria
// a sessão de quem roda o teste.
func TestGroupTarget(t *testing.T) {
	for _, pid := range []int{-7, -1, 0, 1} {
		if target, ok := groupTarget(pid); ok || target != 0 {
			t.Errorf("groupTarget(%d) = %d, %v; quer recusa", pid, target, ok)
		}
	}
	if target, ok := groupTarget(4242); !ok || target != -4242 {
		t.Errorf("groupTarget(4242) = %d, %v", target, ok)
	}
}
