package pritunl

import (
	"encoding/json"
	"testing"
)

// The request body states these options for both values, false included.
func TestServerMarshalJSONWritesFalseOptions(t *testing.T) {
	for _, want := range []bool{true, false} {
		data, err := (&Server{Name: "s", OvpnDco: want, SsoWebauth: want}).MarshalJSON()
		if err != nil {
			t.Fatal(err)
		}
		var body map[string]interface{}
		if err := json.Unmarshal(data, &body); err != nil {
			t.Fatal(err)
		}
		for _, key := range []string{"ovpn_dco", "sso_webauth"} {
			got, ok := body[key]
			if !ok {
				t.Fatalf("%s=%v: the key is missing from %s", key, want, data)
			}
			if got != want {
				t.Errorf("%s: got %v, want %v", key, got, want)
			}
		}
	}
}

// An update sends the server as it was read, so an option the resource does
// not manage has to be in the request with the value Pritunl reported.
func TestServerKeepsTheOptionsItDoesNotManage(t *testing.T) {
	want := map[string]interface{}{
		"hide_ovpn":        true,
		"bypass_sso_auth":  true,
		"force_connect":    true,
		"route_dns":        true,
		"multihome":        true,
		"ping_interval_wg": float64(45),
		"ping_timeout_wg":  float64(200),
		"fragment":         float64(1300),
	}
	data, err := json.Marshal(want)
	if err != nil {
		t.Fatal(err)
	}
	var server Server
	if err := json.Unmarshal(data, &server); err != nil {
		t.Fatal(err)
	}

	server.Debug = true
	if data, err = server.MarshalJSON(); err != nil {
		t.Fatal(err)
	}
	var body map[string]interface{}
	if err := json.Unmarshal(data, &body); err != nil {
		t.Fatal(err)
	}
	for key, value := range want {
		if body[key] != value {
			t.Errorf("%s: got %v, want %v", key, body[key], value)
		}
	}

	// Pritunl reports an unset fragment as null
	if err := json.Unmarshal([]byte(`{"fragment": null}`), &server); err != nil {
		t.Fatal(err)
	}
}
