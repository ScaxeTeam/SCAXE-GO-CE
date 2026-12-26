package protocol

import "testing"

func TestAdventureSettingsFlagsMatchPE014(t *testing.T) {
	tests := map[string]int32{
		"world immutable": AdventureFlagWorldImmutable,
		"auto jump":       AdventureFlagAutoJump,
		"allow flight":    AdventureFlagAllowFlight,
		"noclip":          AdventureFlagNoClip,
		"flying":          AdventureFlagFlying,
	}
	want := map[string]int32{
		"world immutable": 0x01,
		"auto jump":       0x40,
		"allow flight":    0x80,
		"noclip":          0x100,
		"flying":          0x200,
	}
	for name, got := range tests {
		if got != want[name] {
			t.Fatalf("%s flag = 0x%x, want 0x%x", name, got, want[name])
		}
	}
}
