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
