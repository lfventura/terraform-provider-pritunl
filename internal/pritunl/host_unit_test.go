package pritunl

import (
	"encoding/json"
	"testing"
)

// The update of a host carries every setting with the value Pritunl reported.
func TestHostSettingsKeepsEverySetting(t *testing.T) {
	want := map[string]interface{}{
		"name":               "gate",
		"public_address":     "vpn.example.com",
		"public_address6":    "2001:db8::1",
		"routed_subnet6":     "2001:db8:1::/64",
		"routed_subnet6_wg":  "2001:db8:2::/64",
		"proxy_ndp":          true,
		"local_address":      "10.0.0.1",
		"local_address6":     "2001:db8::2",
		"link_address":       "10.0.0.2",
		"sync_address":       "sync.example.com",
		"availability_group": "group",
		"priority":           float64(5),
	}
	data, err := json.Marshal(want)
	if err != nil {
		t.Fatal(err)
	}
	var host Host
	if err := json.Unmarshal(data, &host); err != nil {
		t.Fatal(err)
	}
	if data, err = json.Marshal(host.Settings()); err != nil {
		t.Fatal(err)
	}
	var body map[string]interface{}
	if err := json.Unmarshal(data, &body); err != nil {
		t.Fatal(err)
	}
	if len(body) != len(want) {
		t.Errorf("got %d keys, want %d: %s", len(body), len(want), data)
	}
	for key, value := range want {
		if body[key] != value {
			t.Errorf("%s: got %v, want %v", key, body[key], value)
		}
	}
}
