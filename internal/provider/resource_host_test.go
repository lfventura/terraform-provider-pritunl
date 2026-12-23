package provider

import (
	"fmt"
	"os"
	"testing"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/resource"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
	"github.com/lfventura/terraform-provider-pritunl/internal/pritunl"
)

func TestAccPritunlHost(t *testing.T) {
	t.Run("adopting and updating the host keeps the settings the resource does not manage", func(t *testing.T) {
		if os.Getenv("TF_ACC") == "" {
			t.Skip("TF_ACC is not set: acceptance tests are skipped")
		}
		preCheck(t)

		hosts, err := testClient.GetHosts()
		if err != nil {
			t.Fatal(err)
		}
		if len(hosts) != 1 {
			t.Fatalf("the instance has %d hosts, want 1", len(hosts))
		}
		id, before := hosts[0].ID, hosts[0].Settings()
		t.Cleanup(func() {
			if _, err := testClient.UpdateHost(id, before); err != nil {
				t.Errorf("restoring the host: %s", err)
			}
		})

		want := before
		want.PublicAddress6 = "2001:db8::1"
		want.RoutedSubnet6 = "2001:db8:1::/64"
		want.RoutedSubnet6WG = "2001:db8:2::/64"
		want.ProxyNdp = true
		want.LocalAddress = "10.9.9.9"
		want.LocalAddress6 = "2001:db8::2"
		want.LinkAddress = "10.8.8.8"
		want.SyncAddress = "sync.example.com"
		want.AvailabilityGroup = "tfacc"
		want.Priority = 5
		stored, err := testClient.UpdateHost(id, want)
		if err != nil {
			t.Fatal(err)
		}
		// Pritunl may write an address in another form than it was given
		want = stored.Settings()
		if want.PublicAddress6 == "" || want.RoutedSubnet6 == "" || want.RoutedSubnet6WG == "" || !want.ProxyNdp ||
			want.LocalAddress == "" || want.LocalAddress6 == "" || want.LinkAddress == "" || want.SyncAddress == "" ||
			want.AvailabilityGroup != "tfacc" || want.Priority != 5 {
			t.Fatalf("Pritunl did not take the settings of the test: %+v", want)
		}

		step := func(address string) resource.TestStep {
			return resource.TestStep{
				Config: fmt.Sprintf(`
					resource "pritunl_host" "test" {
						public_address = "%s"
					}
				`, address),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("pritunl_host.test", "public_address", address),
					testPritunlHostSettings(id, want, address),
				),
			}
		}
		resource.Test(t, resource.TestCase{
			PreCheck:          func() { preCheck(t) },
			ProviderFactories: providerFactories,
			Steps:             []resource.TestStep{step("vpn1.example.com"), step("vpn2.example.com")},
		})
	})
}

// testPritunlHostSettings reads the host from the API: only its public
// address differs from want.
func testPritunlHostSettings(id string, want pritunl.HostUpdate, address string) resource.TestCheckFunc {
	return func(_ *terraform.State) error {
		host, err := testClient.GetHost(id)
		if err != nil {
			return err
		}
		if host == nil {
			return fmt.Errorf("host %s is gone", id)
		}
		want.PublicAddress = address
		if got := host.Settings(); got != want {
			return fmt.Errorf("the settings of the host are\n%+v\nwant\n%+v", got, want)
		}
		return nil
	}
}
