package provider

import (
	"fmt"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/resource"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
	"github.com/lfventura/terraform-provider-pritunl/internal/pritunl"
)

func TestAccPritunlServer(t *testing.T) {

	t.Run("creates a server with default configuration", func(t *testing.T) {
		serverName := "tfacc-server1"

		resource.Test(t, resource.TestCase{
			PreCheck:          func() { preCheck(t) },
			ProviderFactories: providerFactories,
			CheckDestroy:      testPritunlServerDestroy,
			Steps: []resource.TestStep{
				{
					Config: testPritunlServerSimpleConfig(serverName),
					Check: resource.ComposeTestCheckFunc(
						resource.TestCheckResourceAttr("pritunl_server.test", "name", serverName),
					),
				},
				// import test
				importStep("pritunl_server.test"),
			},
		})
	})

	t.Run("purge_default_routes deletes the routes Pritunl adds, the DNS Server route included", func(t *testing.T) {
		serverName := "tfacc-server-purge"

		// dns_servers moves Pritunl's DNS Server route off 8.8.8.8/32 onto
		// 10.99.0.53/32; the purge reads the routes back, so it still finds it.
		// The step's own empty-plan check is the regression test.
		resource.Test(t, resource.TestCase{
			PreCheck:          func() { preCheck(t) },
			ProviderFactories: providerFactories,
			CheckDestroy:      testPritunlServerDestroy,
			Steps: []resource.TestStep{
				{
					Config: testPritunlServerConfigWithDnsServerAndRoute(serverName, ""),
					Check: resource.ComposeTestCheckFunc(
						resource.TestCheckResourceAttr("pritunl_server.test", "purge_default_routes", "true"),
						resource.TestCheckResourceAttr("pritunl_server.test", "route.#", "1"),
						resource.TestCheckResourceAttr("pritunl_server.test", "route.0.network", "10.99.1.0/24"),
						testPritunlServerLiveRoutes("pritunl_server.test", []string{"10.99.1.0/24"}),
					),
				},
				importStep("pritunl_server.test"),
			},
		})
	})

	t.Run("purge_default_routes false keeps the routes Pritunl adds", func(t *testing.T) {
		serverName := "tfacc-server-keep"

		resource.Test(t, resource.TestCase{
			PreCheck:          func() { preCheck(t) },
			ProviderFactories: providerFactories,
			CheckDestroy:      testPritunlServerDestroy,
			Steps: []resource.TestStep{
				{
					// The declared 0.0.0.0/0 (no NAT) meets the one Pritunl
					// added (NAT): it is updated in place, not added twice.
					Config: testPritunlServerConfigWithDnsServerAndRoute(serverName, `
			purge_default_routes = false

			route {
				network = "0.0.0.0/0"
				comment = "declared-default"
				nat     = false
			}`),
					Check: resource.ComposeTestCheckFunc(
						resource.TestCheckResourceAttr("pritunl_server.test", "purge_default_routes", "false"),
						testPritunlServerLiveRoutes("pritunl_server.test", []string{"0.0.0.0/0", "10.99.0.53/32", "10.99.1.0/24"}),
						testPritunlServerLiveRouteNat("pritunl_server.test", "0.0.0.0/0", false),
					),
					// The kept routes are not declared, so the next plan deletes them.
					ExpectNonEmptyPlan: true,
				},
			},
		})
	})

	t.Run("purge_default_routes plans no change on a server created before it existed", func(t *testing.T) {
		serverName := "tfacc-server-upgrade"

		resource.Test(t, resource.TestCase{
			PreCheck:     func() { preCheck(t) },
			CheckDestroy: testPritunlServerDestroy,
			Steps: []resource.TestStep{
				{
					// 0.15.0 deletes the DNS Server route only at 8.8.8.8/32,
					// so the server keeps that DNS to come out clean.
					ExternalProviders: map[string]resource.ExternalProvider{
						"pritunl": {Source: "lfventura/pritunl", VersionConstraint: "0.15.0"},
					},
					Config: testPritunlServerConfigWithDnsServer(serverName),
				},
				{
					ProviderFactories: providerFactories,
					Config:            testPritunlServerConfigWithDnsServer(serverName),
					PlanOnly:          true,
				},
			},
		})
	})

	t.Run("route nat and net_gateway left out are held at false against an out-of-band change", func(t *testing.T) {
		serverName := "tfacc-server-route-defaults"

		resource.Test(t, resource.TestCase{
			PreCheck:          func() { preCheck(t) },
			ProviderFactories: providerFactories,
			CheckDestroy:      testPritunlServerDestroy,
			Steps: []resource.TestStep{
				{
					Config: testPritunlServerConfigWithUndeclaredRouteFlags(serverName),
					Check: resource.ComposeTestCheckFunc(
						resource.TestCheckResourceAttr("pritunl_server.test", "route.0.nat", "false"),
						resource.TestCheckResourceAttr("pritunl_server.test", "route.0.net_gateway", "false"),
						testPritunlServerLiveRouteFlags("pritunl_server.test", "10.99.2.0/24", false, false),
					),
				},
				{
					// net_gateway turned on outside of Terraform, as from the
					// web console (Pritunl refuses it together with NAT, so
					// the two flags are changed one at a time): the plan has
					// to show it, and the apply turns it back off
					PreConfig:          testPritunlServerSetLiveRouteFlags(serverName, "10.99.2.0/24", false, true),
					Config:             testPritunlServerConfigWithUndeclaredRouteFlags(serverName),
					PlanOnly:           true,
					ExpectNonEmptyPlan: true,
				},
				{
					Config: testPritunlServerConfigWithUndeclaredRouteFlags(serverName),
					Check:  testPritunlServerLiveRouteFlags("pritunl_server.test", "10.99.2.0/24", false, false),
				},
				{
					PreConfig:          testPritunlServerSetLiveRouteFlags(serverName, "10.99.2.0/24", true, false),
					Config:             testPritunlServerConfigWithUndeclaredRouteFlags(serverName),
					PlanOnly:           true,
					ExpectNonEmptyPlan: true,
				},
				{
					Config: testPritunlServerConfigWithUndeclaredRouteFlags(serverName),
					Check:  testPritunlServerLiveRouteFlags("pritunl_server.test", "10.99.2.0/24", false, false),
				},
			},
		})
	})

	t.Run("route defaults plan no change on a server created before them", func(t *testing.T) {
		serverName := "tfacc-server-route-defaults-upgrade"

		resource.Test(t, resource.TestCase{
			PreCheck:     func() { preCheck(t) },
			CheckDestroy: testPritunlServerDestroy,
			Steps: []resource.TestStep{
				{
					ExternalProviders: map[string]resource.ExternalProvider{
						"pritunl": {Source: "lfventura/pritunl", VersionConstraint: "0.15.1"},
					},
					Config: testPritunlServerConfigWithUndeclaredRouteFlags(serverName),
				},
				{
					ProviderFactories: providerFactories,
					Config:            testPritunlServerConfigWithUndeclaredRouteFlags(serverName),
					PlanOnly:          true,
				},
			},
		})
	})

	t.Run("creates a server with sso_auth attribute", func(t *testing.T) {
		serverName := "tfacc-server1"

		testCase := func(t *testing.T, ssoAuth bool) {
			resource.Test(t, resource.TestCase{
				PreCheck:          func() { preCheck(t) },
				ProviderFactories: providerFactories,
				CheckDestroy:      testPritunlServerDestroy,
				Steps: []resource.TestStep{
					{
						Config: testPritunlServerConfigWithSsoAuth(serverName, ssoAuth),
						Check: resource.ComposeTestCheckFunc(
							resource.TestCheckResourceAttr("pritunl_server.test", "name", serverName),
							resource.TestCheckResourceAttr("pritunl_server.test", "sso_auth", strconv.FormatBool(ssoAuth)),
						),
					},
					// import test
					importStep("pritunl_server.test"),
				},
			})
		}

		t.Run("with enabled option", func(t *testing.T) {
			testCase(t, true)
		})

		t.Run("with disabled option", func(t *testing.T) {
			testCase(t, false)
		})

		t.Run("without an option", func(t *testing.T) {
			resource.Test(t, resource.TestCase{
				PreCheck:          func() { preCheck(t) },
				ProviderFactories: providerFactories,
				CheckDestroy:      testPritunlServerDestroy,
				Steps: []resource.TestStep{
					{
						Config: testPritunlServerSimpleConfig(serverName),
						Check: resource.ComposeTestCheckFunc(
							resource.TestCheckResourceAttr("pritunl_server.test", "name", serverName),
							resource.TestCheckResourceAttr("pritunl_server.test", "sso_auth", "false"),
						),
					},
					// import test
					importStep("pritunl_server.test"),
				},
			})
		})
	})

	t.Run("creates a server with mss_fix and tun_mtu attributes", func(t *testing.T) {
		serverName := "tfacc-server1"
		mssFix := 1280
		tunMtu := 1280

		resource.Test(t, resource.TestCase{
			PreCheck:          func() { preCheck(t) },
			ProviderFactories: providerFactories,
			CheckDestroy:      testPritunlServerDestroy,
			Steps: []resource.TestStep{
				{
					Config: testPritunlServerConfigWithMssFixAndTunMtu(serverName, mssFix, tunMtu),
					Check: resource.ComposeTestCheckFunc(
						resource.TestCheckResourceAttr("pritunl_server.test", "name", serverName),
						resource.TestCheckResourceAttr("pritunl_server.test", "mss_fix", strconv.Itoa(mssFix)),
						resource.TestCheckResourceAttr("pritunl_server.test", "tun_mtu", strconv.Itoa(tunMtu)),
					),
				},
				// import test
				importStep("pritunl_server.test"),
			},
		})
	})

	t.Run("creates a server with device_auth attribute", func(t *testing.T) {
		serverName := "tfacc-server1"

		testCase := func(t *testing.T, deviceAuth bool) {
			resource.Test(t, resource.TestCase{
				PreCheck:          func() { preCheck(t) },
				ProviderFactories: providerFactories,
				CheckDestroy:      testPritunlServerDestroy,
				Steps: []resource.TestStep{
					{
						Config: testPritunlServerConfigWithDeviceAuth(serverName, deviceAuth),
						Check: resource.ComposeTestCheckFunc(
							resource.TestCheckResourceAttr("pritunl_server.test", "name", serverName),
							resource.TestCheckResourceAttr("pritunl_server.test", "device_auth", strconv.FormatBool(deviceAuth)),
						),
					},
					// import test
					importStep("pritunl_server.test"),
				},
			})
		}

		t.Run("with enabled option", func(t *testing.T) {
			testCase(t, true)
		})

		t.Run("with disabled option", func(t *testing.T) {
			testCase(t, false)
		})

		t.Run("without an option", func(t *testing.T) {
			resource.Test(t, resource.TestCase{
				PreCheck:          func() { preCheck(t) },
				ProviderFactories: providerFactories,
				CheckDestroy:      testPritunlServerDestroy,
				Steps: []resource.TestStep{
					{
						Config: testPritunlServerSimpleConfig(serverName),
						Check: resource.ComposeTestCheckFunc(
							resource.TestCheckResourceAttr("pritunl_server.test", "name", serverName),
							resource.TestCheckResourceAttr("pritunl_server.test", "device_auth", "false"),
						),
					},
					// import test
					importStep("pritunl_server.test"),
				},
			})
		})
	})

	t.Run("creates a server with dynamic_firewall attribute", func(t *testing.T) {
		serverName := "tfacc-server1"

		testCase := func(t *testing.T, dynamicFirewall bool) {
			resource.Test(t, resource.TestCase{
				PreCheck:          func() { preCheck(t) },
				ProviderFactories: providerFactories,
				CheckDestroy:      testPritunlServerDestroy,
				Steps: []resource.TestStep{
					{
						Config: testPritunlServerConfigWithDynamicFirewall(serverName, dynamicFirewall),
						Check: resource.ComposeTestCheckFunc(
							resource.TestCheckResourceAttr("pritunl_server.test", "name", serverName),
							resource.TestCheckResourceAttr("pritunl_server.test", "dynamic_firewall", strconv.FormatBool(dynamicFirewall)),
						),
					},
					// import test
					importStep("pritunl_server.test"),
				},
			})
		}

		t.Run("with enabled option", func(t *testing.T) {
			testCase(t, true)
		})

		t.Run("with disabled option", func(t *testing.T) {
			testCase(t, false)
		})

		t.Run("without an option", func(t *testing.T) {
			resource.Test(t, resource.TestCase{
				PreCheck:          func() { preCheck(t) },
				ProviderFactories: providerFactories,
				CheckDestroy:      testPritunlServerDestroy,
				Steps: []resource.TestStep{
					{
						Config: testPritunlServerSimpleConfig(serverName),
						Check: resource.ComposeTestCheckFunc(
							resource.TestCheckResourceAttr("pritunl_server.test", "name", serverName),
							resource.TestCheckResourceAttr("pritunl_server.test", "dynamic_firewall", "false"),
						),
					},
					// import test
					importStep("pritunl_server.test"),
				},
			})
		})
	})

	t.Run("creates a server with geo_sort attribute", func(t *testing.T) {
		serverName := "tfacc-server1"

		testCase := func(t *testing.T, geoSort bool) {
			resource.Test(t, resource.TestCase{
				PreCheck:          func() { preCheck(t) },
				ProviderFactories: providerFactories,
				CheckDestroy:      testPritunlServerDestroy,
				Steps: []resource.TestStep{
					{
						Config: testPritunlServerConfigWithGeoSort(serverName, geoSort),
						Check: resource.ComposeTestCheckFunc(
							resource.TestCheckResourceAttr("pritunl_server.test", "name", serverName),
							resource.TestCheckResourceAttr("pritunl_server.test", "geo_sort", strconv.FormatBool(geoSort)),
						),
					},
					// import test
					importStep("pritunl_server.test"),
				},
			})
		}

		t.Run("with enabled option", func(t *testing.T) {
			testCase(t, true)
		})

		t.Run("with disabled option", func(t *testing.T) {
			testCase(t, false)
		})

		t.Run("without an option", func(t *testing.T) {
			resource.Test(t, resource.TestCase{
				PreCheck:          func() { preCheck(t) },
				ProviderFactories: providerFactories,
				CheckDestroy:      testPritunlServerDestroy,
				Steps: []resource.TestStep{
					{
						Config: testPritunlServerSimpleConfig(serverName),
						Check: resource.ComposeTestCheckFunc(
							resource.TestCheckResourceAttr("pritunl_server.test", "name", serverName),
							resource.TestCheckResourceAttr("pritunl_server.test", "geo_sort", "false"),
						),
					},
					// import test
					importStep("pritunl_server.test"),
				},
			})
		})
	})

	t.Run("ovpn_dco turns on, turns off and needs a cipher", func(t *testing.T) {
		serverName := "tfacc-server-dco"

		if !testPritunlHasOvpnDco(t) {
			// a Pritunl older than the option ignores the key: the apply
			// fails instead of leaving a diff that never converges
			resource.Test(t, resource.TestCase{
				PreCheck:          func() { preCheck(t) },
				ProviderFactories: providerFactories,
				CheckDestroy:      testPritunlServerDestroy,
				Steps: []resource.TestStep{
					{
						Config:      testPritunlServerConfigWithOvpnDco(serverName, true, "aes256"),
						ExpectError: regexp.MustCompile(`Pritunl did not keep ovpn_dco = true`),
					},
				},
			})
			return
		}

		resource.Test(t, resource.TestCase{
			PreCheck:          func() { preCheck(t) },
			ProviderFactories: providerFactories,
			CheckDestroy:      testPritunlServerDestroy,
			Steps: []resource.TestStep{
				{
					Config: testPritunlServerConfigWithOvpnDco(serverName, true, "aes256"),
					Check: resource.ComposeTestCheckFunc(
						resource.TestCheckResourceAttr("pritunl_server.test", "ovpn_dco", "true"),
						testPritunlServerLiveOvpnDco("pritunl_server.test", true),
					),
				},
				importStep("pritunl_server.test"),
				{
					// turned off, checked against the API and not only
					// against the state
					Config: testPritunlServerConfigWithOvpnDco(serverName, false, "aes256"),
					Check: resource.ComposeTestCheckFunc(
						resource.TestCheckResourceAttr("pritunl_server.test", "ovpn_dco", "false"),
						testPritunlServerLiveOvpnDco("pritunl_server.test", false),
					),
				},
				{
					Config:      testPritunlServerConfigWithOvpnDco(serverName, true, "none"),
					ExpectError: regexp.MustCompile(`ovpn_dco = true requires a cipher`),
				},
			},
		})
	})

	t.Run("sso_webauth turns on, survives another update, turns off and needs sso_auth", func(t *testing.T) {
		serverName := "tfacc-server-webauth"

		if !testPritunlHasSsoWebauth(t) {
			// a Pritunl older than the option ignores the key: the apply
			// fails instead of leaving a diff that never converges
			resource.Test(t, resource.TestCase{
				PreCheck:          func() { preCheck(t) },
				ProviderFactories: providerFactories,
				CheckDestroy:      testPritunlServerDestroy,
				Steps: []resource.TestStep{
					{
						Config:      testPritunlServerConfigWithSsoWebauth(serverName, true, true, false),
						ExpectError: regexp.MustCompile(`Pritunl did not keep sso_webauth = true`),
					},
				},
			})
			return
		}

		resource.Test(t, resource.TestCase{
			PreCheck:          func() { preCheck(t) },
			ProviderFactories: providerFactories,
			CheckDestroy:      testPritunlServerDestroy,
			Steps: []resource.TestStep{
				{
					Config: testPritunlServerConfigWithSsoWebauth(serverName, true, true, false),
					Check: resource.ComposeTestCheckFunc(
						resource.TestCheckResourceAttr("pritunl_server.test", "sso_webauth", "true"),
						resource.TestCheckResourceAttr("pritunl_server.test", "debug", "false"),
						testPritunlServerLiveSsoWebauth("pritunl_server.test", true),
					),
				},
				importStep("pritunl_server.test"),
				// an update of another attribute keeps it on
				{
					Config: testPritunlServerConfigWithSsoWebauth(serverName, true, true, true),
					Check: resource.ComposeTestCheckFunc(
						resource.TestCheckResourceAttr("pritunl_server.test", "sso_webauth", "true"),
						resource.TestCheckResourceAttr("pritunl_server.test", "debug", "true"),
						testPritunlServerLiveSsoWebauth("pritunl_server.test", true),
					),
				},
				{
					Config: testPritunlServerConfigWithSsoWebauth(serverName, true, false, true),
					Check: resource.ComposeTestCheckFunc(
						resource.TestCheckResourceAttr("pritunl_server.test", "sso_webauth", "false"),
						resource.TestCheckResourceAttr("pritunl_server.test", "debug", "true"),
						testPritunlServerLiveSsoWebauth("pritunl_server.test", false),
					),
				},
				// turned on by an update, not only by a create
				{
					Config: testPritunlServerConfigWithSsoWebauth(serverName, true, true, true),
					Check: resource.ComposeTestCheckFunc(
						resource.TestCheckResourceAttr("pritunl_server.test", "sso_webauth", "true"),
						resource.TestCheckResourceAttr("pritunl_server.test", "debug", "true"),
						testPritunlServerLiveSsoWebauth("pritunl_server.test", true),
					),
				},
				{
					Config:      testPritunlServerConfigWithSsoWebauth(serverName, false, true, true),
					ExpectError: regexp.MustCompile(`sso_webauth = true requires sso_auth = true`),
				},
			},
		})
	})

	t.Run("an update keeps the options set in the web console that the resource does not manage", func(t *testing.T) {
		serverName := "tfacc-server-unmanaged"

		resource.Test(t, resource.TestCase{
			PreCheck:          func() { preCheck(t) },
			ProviderFactories: providerFactories,
			CheckDestroy:      testPritunlServerDestroy,
			Steps: []resource.TestStep{
				{
					Config: testPritunlServerConfigWithDebug(serverName, false),
					Check:  testPritunlServerSetUnmanagedOptions("pritunl_server.test"),
				},
				{
					Config: testPritunlServerConfigWithDebug(serverName, true),
					Check: resource.ComposeTestCheckFunc(
						resource.TestCheckResourceAttr("pritunl_server.test", "debug", "true"),
						testPritunlServerHasUnmanagedOptions("pritunl_server.test"),
					),
				},
			},
		})
	})

	t.Run("creates a server with an attached organization", func(t *testing.T) {
		serverName := "tfacc-server1"
		orgName := "tfacc-org1"

		resource.Test(t, resource.TestCase{
			PreCheck:          func() { preCheck(t) },
			ProviderFactories: providerFactories,
			CheckDestroy:      testPritunlServerDestroy,
			Steps: []resource.TestStep{
				{
					Config: testPritunlServerConfigWithAttachedOrganization(serverName, orgName),
					Check: resource.ComposeTestCheckFunc(
						resource.TestCheckResourceAttr("pritunl_server.test", "name", serverName),
						resource.TestCheckResourceAttr("pritunl_organization.test", "name", orgName),

						func(s *terraform.State) error {
							attachedOrganizationId := s.RootModule().Resources["pritunl_server.test"].Primary.Attributes["organization_ids.0"]
							organizationId := s.RootModule().Resources["pritunl_organization.test"].Primary.Attributes["id"]
							if attachedOrganizationId != organizationId {
								return fmt.Errorf("organization_id is invalid or empty")
							}
							return nil
						},
					),
				},
				// import test
				importStep("pritunl_server.test"),
			},
		})
	})

	t.Run("creates a server with a few attached organizations", func(t *testing.T) {
		serverName := "tfacc-server1"
		org1Name := "tfacc-org1"
		org2Name := "tfacc-org2"

		expectedOrganizationIds := make(map[string]struct{})

		resource.Test(t, resource.TestCase{
			PreCheck:          func() { preCheck(t) },
			ProviderFactories: providerFactories,
			CheckDestroy:      testPritunlServerDestroy,
			Steps: []resource.TestStep{
				{
					Config: testPritunlServerConfigWithAFewAttachedOrganizations(serverName, org1Name, org2Name),
					Check: resource.ComposeTestCheckFunc(
						resource.TestCheckResourceAttr("pritunl_server.test", "name", serverName),
						resource.TestCheckResourceAttr("pritunl_organization.test", "name", org1Name),
						resource.TestCheckResourceAttr("pritunl_organization.test2", "name", org2Name),

						func(s *terraform.State) error {
							attachedOrganization1Id := s.RootModule().Resources["pritunl_server.test"].Primary.Attributes["organization_ids.0"]
							attachedOrganization2Id := s.RootModule().Resources["pritunl_server.test"].Primary.Attributes["organization_ids.1"]
							organization1Id := s.RootModule().Resources["pritunl_organization.test"].Primary.Attributes["id"]
							organization2Id := s.RootModule().Resources["pritunl_organization.test2"].Primary.Attributes["id"]
							expectedOrganizationIds = map[string]struct{}{
								organization1Id: {},
								organization2Id: {},
							}

							if attachedOrganization1Id == attachedOrganization2Id {
								return fmt.Errorf("first and seconds attached organization_id is the same")
							}

							if _, ok := expectedOrganizationIds[attachedOrganization1Id]; !ok {
								return fmt.Errorf("attached organization_id %s doesn't contain in expected organizations list", attachedOrganization1Id)
							}

							if _, ok := expectedOrganizationIds[attachedOrganization2Id]; !ok {
								return fmt.Errorf("attached organization_id %s doesn't contain in expected organizations list", attachedOrganization2Id)
							}

							return nil
						},
					),
				},
				// import test (custom import that ignores order of organization IDs)
				{
					ResourceName: "pritunl_server.test",
					ImportStateCheck: func(states []*terraform.InstanceState) error {
						importedOrganization1Id := states[0].Attributes["organization_ids.0"]
						importedOrganization2Id := states[0].Attributes["organization_ids.1"]

						if _, ok := expectedOrganizationIds[importedOrganization1Id]; !ok {
							return fmt.Errorf("imported organization_id %s doesn't contain in expected organizations list", importedOrganization1Id)
						}

						if _, ok := expectedOrganizationIds[importedOrganization2Id]; !ok {
							return fmt.Errorf("imported organization_id %s doesn't contain in expected organizations list", importedOrganization2Id)
						}

						return nil
					},
					ImportState:       true,
					ImportStateVerify: false,
				},
			},
		})
	})

	t.Run("creates a server with routes", func(t *testing.T) {
		t.Run("with one attached route", func(t *testing.T) {
			serverName := "tfacc-server1"
			routeNetwork := "10.5.0.0/24"
			routeComment := "tfacc-route"

			resource.Test(t, resource.TestCase{
				PreCheck:          func() { preCheck(t) },
				ProviderFactories: providerFactories,
				CheckDestroy:      testPritunlServerDestroy,
				Steps: []resource.TestStep{
					{
						Config: testPritunlServerConfigWithAttachedRoute(serverName, routeNetwork),
						Check: resource.ComposeTestCheckFunc(
							resource.TestCheckResourceAttr("pritunl_server.test", "name", serverName),

							func(s *terraform.State) error {
								actualRouteNetwork := s.RootModule().Resources["pritunl_server.test"].Primary.Attributes["route.0.network"]
								actualRouteComment := s.RootModule().Resources["pritunl_server.test"].Primary.Attributes["route.0.comment"]
								if actualRouteNetwork != routeNetwork {
									return fmt.Errorf("route network is invalid: expected is %s, but actual is %s", routeNetwork, actualRouteNetwork)
								}
								if actualRouteComment != routeComment {
									return fmt.Errorf("route comment is invalid: expected is %s, but actual is %s", routeComment, actualRouteComment)
								}
								return nil
							},
						),
					},
					// import test
					importStep("pritunl_server.test"),
				},
			})
		})

		t.Run("with a few attached routes", func(t *testing.T) {
			serverName := "tfacc-server1"
			route1Network := "10.2.0.0/24"
			route2Network := "10.3.0.0/24"
			route3Network := "10.4.0.0/32"
			routeComment := "tfacc-route"

			resource.Test(t, resource.TestCase{
				PreCheck:          func() { preCheck(t) },
				ProviderFactories: providerFactories,
				CheckDestroy:      testPritunlServerDestroy,
				Steps: []resource.TestStep{
					{
						Config: testPritunlServerConfigWithAFewAttachedRoutes(serverName, route1Network, route2Network, route3Network),
						Check: resource.ComposeTestCheckFunc(
							resource.TestCheckResourceAttr("pritunl_server.test", "name", serverName),

							func(s *terraform.State) error {
								actualRoute1Network := s.RootModule().Resources["pritunl_server.test"].Primary.Attributes["route.0.network"]
								actualRoute2Network := s.RootModule().Resources["pritunl_server.test"].Primary.Attributes["route.1.network"]
								actualRoute3Network := s.RootModule().Resources["pritunl_server.test"].Primary.Attributes["route.2.network"]
								actualRoute1Comment := s.RootModule().Resources["pritunl_server.test"].Primary.Attributes["route.0.comment"]
								actualRoute2Comment := s.RootModule().Resources["pritunl_server.test"].Primary.Attributes["route.1.comment"]
								actualRoute3Comment := s.RootModule().Resources["pritunl_server.test"].Primary.Attributes["route.2.comment"]
								if actualRoute1Network != route1Network {
									return fmt.Errorf("first route network is invalid: expected is %s, but actual is %s", route1Network, actualRoute1Network)
								}
								if actualRoute2Network != route2Network {
									return fmt.Errorf("second route network is invalid: expected is %s, but actual is %s", route2Network, actualRoute2Network)
								}
								if actualRoute3Network != route3Network {
									return fmt.Errorf("second route network is invalid: expected is %s, but actual is %s", route3Network, actualRoute3Network)
								}
								if actualRoute1Comment != routeComment {
									return fmt.Errorf("first route comment is invalid: expected is %s, but actual is %s", routeComment, actualRoute1Comment)
								}
								if actualRoute2Comment != routeComment {
									return fmt.Errorf("second route comment is invalid: expected is %s, but actual is %s", routeComment, actualRoute2Comment)
								}
								if actualRoute3Comment != routeComment {
									return fmt.Errorf(" route comment is invalid: expected is %s, but actual is %s", routeComment, actualRoute3Comment)
								}
								return nil
							},
						),
					},
					// import test
					importStep("pritunl_server.test"),
				},
			})
		})
	})

	t.Run("creates a server with error", func(t *testing.T) {
		t.Run("due to an invalid network", func(t *testing.T) {
			serverName := "tfacc-server1"
			port := 11111
			missedSubnetNetwork := "10.100.0.2"
			invalidNetwork := "10.100.0"

			resource.Test(t, resource.TestCase{
				PreCheck:          func() { preCheck(t) },
				ProviderFactories: providerFactories,
				CheckDestroy:      testPritunlServerDestroy,
				Steps: []resource.TestStep{
					{
						Config:      testGetServerConfigWithNetworkAndPort(serverName, missedSubnetNetwork, port),
						ExpectError: regexp.MustCompile(fmt.Sprintf("invalid CIDR address: %s", missedSubnetNetwork)),
					},
					{
						Config:      testGetServerConfigWithNetworkAndPort(serverName, invalidNetwork, port),
						ExpectError: regexp.MustCompile(fmt.Sprintf("invalid CIDR address: %s", invalidNetwork)),
					},
				},
			})
		})

		t.Run("due to an unsupported network", func(t *testing.T) {
			serverName := "tfacc-server1"
			port := 11111
			unsupportedNetwork := "172.14.68.0/24"
			supportedNetwork := "172.16.68.0/24"

			resource.Test(t, resource.TestCase{
				PreCheck:          func() { preCheck(t) },
				ProviderFactories: providerFactories,
				CheckDestroy:      testPritunlServerDestroy,
				Steps: []resource.TestStep{
					{
						Config:      testGetServerConfigWithNetworkAndPort(serverName, unsupportedNetwork, port),
						ExpectError: regexp.MustCompile(fmt.Sprintf("provided subnet %s does not belong to expected subnets 10.0.0.0/8, 100.64.0.0/10, 172.16.0.0/12, 192.168.0.0/16", unsupportedNetwork)),
					},
					{
						Config: testGetServerConfigWithNetworkAndPort(serverName, supportedNetwork, port),
						Check: resource.ComposeTestCheckFunc(
							resource.TestCheckResourceAttr("pritunl_server.test", "name", serverName),
							resource.TestCheckResourceAttr("pritunl_server.test", "network", supportedNetwork),
						),
					},
					{
						Config: testGetServerConfigWithNetworkAndPort(serverName, "100.64.0.0/16", port),
						Check: resource.ComposeTestCheckFunc(
							resource.TestCheckResourceAttr("pritunl_server.test", "name", serverName),
							resource.TestCheckResourceAttr("pritunl_server.test", "network", "100.64.0.0/16"),
						),
					},
				},
			})
		})

		t.Run("due to an invalid route", func(t *testing.T) {
			serverName := "tfacc-server1"
			invalidRouteNetwork := "10.100.0.2"

			resource.Test(t, resource.TestCase{
				PreCheck:          func() { preCheck(t) },
				ProviderFactories: providerFactories,
				CheckDestroy:      testPritunlServerDestroy,
				Steps: []resource.TestStep{
					{
						Config:      testPritunlServerConfigWithAttachedRoute(serverName, invalidRouteNetwork),
						ExpectError: regexp.MustCompile(fmt.Sprintf("invalid CIDR address: %s", invalidRouteNetwork)),
					},
				},
			})
		})

		t.Run("due to an invalid bind_address", func(t *testing.T) {
			serverName := "tfacc-server1"
			network := "172.16.68.0/24"
			port := 11111
			invalidBindAddress := "10.100.0.1/24"
			correctBindAddress := "10.100.0.1"

			resource.Test(t, resource.TestCase{
				PreCheck:          func() { preCheck(t) },
				ProviderFactories: providerFactories,
				CheckDestroy:      testPritunlServerDestroy,
				Steps: []resource.TestStep{
					{
						Config:      testGetServerConfigWithBindAddress(serverName, network, invalidBindAddress, port),
						ExpectError: regexp.MustCompile(fmt.Sprintf("expected bind_address to contain a valid IP, got: %s", invalidBindAddress)),
					},
					{
						Config: testGetServerConfigWithBindAddress(serverName, network, correctBindAddress, port),
						Check: resource.ComposeTestCheckFunc(
							resource.TestCheckResourceAttr("pritunl_server.test", "name", serverName),
							resource.TestCheckResourceAttr("pritunl_server.test", "bind_address", correctBindAddress),
						),
					},
				},
			})
		})
	})

	t.Run("creates a server with groups attribute", func(t *testing.T) {
		serverName := "tfacc-server1"

		t.Run("with correct group name", func(t *testing.T) {
			correctGroupName := "Group-Has-No-Spaces"
			resource.Test(t, resource.TestCase{
				PreCheck:          func() { preCheck(t) },
				ProviderFactories: providerFactories,
				CheckDestroy:      testPritunlServerDestroy,
				Steps: []resource.TestStep{
					{
						Config: testPritunlServerConfigWithGroups(serverName, correctGroupName),
						Check: resource.ComposeTestCheckFunc(
							resource.TestCheckResourceAttr("pritunl_server.test", "name", serverName),

							func(s *terraform.State) error {
								groupName := s.RootModule().Resources["pritunl_server.test"].Primary.Attributes["groups.0"]
								if groupName != correctGroupName {
									return fmt.Errorf("group name mismatch")
								}

								return nil
							},
						),
					},
					// import test
					importStep("pritunl_server.test"),
				},
			})
		})

		t.Run("with invalid group name", func(t *testing.T) {
			invalidGroupName := "Group Name With Spaces"
			resource.Test(t, resource.TestCase{
				PreCheck:          func() { preCheck(t) },
				ProviderFactories: providerFactories,
				CheckDestroy:      testPritunlServerDestroy,
				Steps: []resource.TestStep{
					{
						Config:      testPritunlServerConfigWithGroups(serverName, invalidGroupName),
						ExpectError: regexp.MustCompile(fmt.Sprintf("%s contains spaces", invalidGroupName)),
					},
				},
			})
		})
	})
}

func testPritunlServerSimpleConfig(name string) string {
	return fmt.Sprintf(`
		resource "pritunl_server" "test" {
			name    = "%[1]s"
		}
	`, name)
}

func testPritunlServerConfigWithSsoAuth(name string, ssoAuth bool) string {
	return fmt.Sprintf(`
		resource "pritunl_server" "test" {
			name     = "%[1]s"
			sso_auth = %[2]v
		}
	`, name, ssoAuth)
}

func testPritunlServerConfigWithMssFixAndTunMtu(name string, mssFix int, tunMtu int) string {
	return fmt.Sprintf(`
		resource "pritunl_server" "test" {
			name    = "%[1]s"
			mss_fix = %[2]d
			tun_mtu = %[3]d
		}
	`, name, mssFix, tunMtu)
}

func testPritunlServerConfigWithDeviceAuth(name string, deviceAuth bool) string {
	return fmt.Sprintf(`
		resource "pritunl_server" "test" {
			name     = "%[1]s"
			device_auth = %[2]v
		}
	`, name, deviceAuth)
}

func testPritunlServerConfigWithDynamicFirewall(name string, dynamicFirewall bool) string {
	return fmt.Sprintf(`
		resource "pritunl_server" "test" {
			name     = "%[1]s"
			dynamic_firewall = %[2]v
		}
	`, name, dynamicFirewall)
}

func testPritunlServerConfigWithGeoSort(name string, geoSort bool) string {
	return fmt.Sprintf(`
		resource "pritunl_server" "test" {
			name     = "%[1]s"
			geo_sort = %[2]v
		}
	`, name, geoSort)
}

func testPritunlServerConfigWithOvpnDco(name string, ovpnDco bool, cipher string) string {
	return fmt.Sprintf(`
		resource "pritunl_server" "test" {
			name     = "%[1]s"
			cipher   = "%[3]s"
			ovpn_dco = %[2]v
		}
	`, name, ovpnDco, cipher)
}

func testPritunlServerConfigWithSsoWebauth(name string, ssoAuth, ssoWebauth, debug bool) string {
	return fmt.Sprintf(`
		resource "pritunl_server" "test" {
			name        = "%[1]s"
			sso_auth    = %[2]v
			sso_webauth = %[3]v
			debug       = %[4]v
		}
	`, name, ssoAuth, ssoWebauth, debug)
}

// testPritunlHasOvpnDco tells whether the instance under test has the Data
// Channel Offload option.
func testPritunlHasOvpnDco(t *testing.T) bool {
	t.Helper()
	return testPritunlHasServerOption(t, "ovpn_dco", "PRITUNL_OVPN_DCO", func(s *pritunl.Server) bool { return s.OvpnDco })
}

// testPritunlHasSsoWebauth tells whether the instance under test has the
// Single Sign-On Mobile Support option.
func testPritunlHasSsoWebauth(t *testing.T) bool {
	t.Helper()
	return testPritunlHasServerOption(t, "sso_webauth", "PRITUNL_SSO_WEBAUTH", func(s *pritunl.Server) bool { return s.SsoWebauth })
}

// testPritunlHasServerOption tells whether the instance under test has a
// server option. The environment variable, when set, states it: the probe
// shares CreateServer with the resource, so a CreateServer that drops the
// field would otherwise make an instance with the option look like one
// without it. Unset, the probe answers alone.
func testPritunlHasServerOption(t *testing.T, key, env string, value func(*pritunl.Server) bool) bool {
	t.Helper()
	probed := testPritunlProbeServerOption(t, key, value)
	expected := os.Getenv(env)
	if expected == "" {
		return probed
	}
	want, err := strconv.ParseBool(expected)
	if err != nil {
		t.Fatalf("%s=%q is not a boolean", env, expected)
	}
	if probed != want {
		t.Fatalf("%s=%v, but a server created with %s = true reads back %v", env, want, key, probed)
	}
	return want
}

// testPritunlProbeServerOption creates a server with the option on, reads it
// back and deletes it.
func testPritunlProbeServerOption(t *testing.T, key string, value func(*pritunl.Server) bool) bool {
	t.Helper()
	if os.Getenv(resource.EnvTfAcc) == "" {
		t.Skipf("acceptance tests skipped unless env '%s' set", resource.EnvTfAcc)
	}
	preCheck(t)
	server, err := testClient.CreateServer(map[string]interface{}{
		"name":     "tfacc-option-probe",
		"protocol": "udp",
		"cipher":   "aes256",
		"hash":     "sha1",
		key:        true,
	})
	if err != nil {
		t.Fatalf("probe server: %s", err)
	}
	defer func() {
		if err := testClient.DeleteServer(server.ID); err != nil {
			t.Errorf("probe server cleanup: %s", err)
		}
	}()
	read, err := testClient.GetServer(server.ID)
	if err != nil {
		t.Fatalf("probe server: %s", err)
	}
	return value(read)
}

// testPritunlServerLiveSsoWebauth reads the server from the API, as
// testPritunlServerLiveOvpnDco does.
func testPritunlServerLiveSsoWebauth(name string, want bool) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[name]
		if !ok {
			return fmt.Errorf("%s is not in the state", name)
		}
		server, err := testClient.GetServer(rs.Primary.ID)
		if err != nil {
			return err
		}
		if server.SsoWebauth != want {
			return fmt.Errorf("sso_webauth in Pritunl is %v, want %v", server.SsoWebauth, want)
		}
		return nil
	}
}

// testPritunlServerLiveOvpnDco reads the server from the API, so a value the
// provider stored without Pritunl taking it fails the check.
func testPritunlServerLiveOvpnDco(name string, want bool) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[name]
		if !ok {
			return fmt.Errorf("%s is not in the state", name)
		}
		server, err := testClient.GetServer(rs.Primary.ID)
		if err != nil {
			return err
		}
		if server.OvpnDco != want {
			return fmt.Errorf("ovpn_dco in Pritunl is %v, want %v", server.OvpnDco, want)
		}
		return nil
	}
}

func testPritunlServerConfigWithAttachedOrganization(name, organizationName string) string {
	return fmt.Sprintf(`
		resource "pritunl_organization" "test" {
			name    = "%[2]s"
		}

		resource "pritunl_server" "test" {
			name    = "%[1]s"
			organization_ids = [
				pritunl_organization.test.id
			]
		}
	`, name, organizationName)
}

func testPritunlServerConfigWithAFewAttachedOrganizations(name, organization1Name, organization2Name string) string {
	return fmt.Sprintf(`
		resource "pritunl_organization" "test" {
			name    = "%[2]s"
		}

		resource "pritunl_organization" "test2" {
			name    = "%[3]s"
		}

		resource "pritunl_server" "test" {
			name    = "%[1]s"
			organization_ids = [
				pritunl_organization.test.id,
				pritunl_organization.test2.id
			]
		}
	`, name, organization1Name, organization2Name)
}

func testPritunlServerConfigWithAttachedRoute(name, route string) string {
	return fmt.Sprintf(`
		resource "pritunl_server" "test" {
			name = "%[1]s"

			route {
				network = "%[2]s"
				comment = "tfacc-route"
			}
		}
	`, name, route)
}

func testPritunlServerConfigWithAFewAttachedRoutes(name, route1, route2, route3 string) string {
	return fmt.Sprintf(`
		resource "pritunl_server" "test" {
			name = "%[1]s"

			route {
				network = "%[2]s"
				comment = "tfacc-route"
			}

			route {
				network = "%[3]s"
				comment = "tfacc-route"
			}

			route {
				network = "%[4]s"
				comment = "tfacc-route"
				net_gateway = true
			}
		}
	`, name, route1, route2, route3)
}

func testGetServerConfigWithNetworkAndPort(name, network string, port int) string {
	return fmt.Sprintf(`
		resource "pritunl_server" "test" {
			name    = "%[1]s"
			network  =  "%[2]s"
			port     = %[3]d
			protocol = "tcp"
		}
	`, name, network, port)
}

func testGetServerConfigWithBindAddress(name, network, bindAddress string, port int) string {
	return fmt.Sprintf(`
		resource "pritunl_server" "test" {
			name    		= "%[1]s"
			network  		= "%[2]s"
			bind_address  	= "%[3]s"
			port     		= %[4]d
			protocol 		= "tcp"
		}
	`, name, network, bindAddress, port)
}

func testPritunlServerConfigWithGroups(name string, groupName string) string {
	return fmt.Sprintf(`
		resource "pritunl_server" "test" {
			name    = "%[1]s"
			groups    = ["%[2]s"]
		}
	`, name, groupName)
}

func testPritunlServerConfigWithDnsServer(name string) string {
	return fmt.Sprintf(`
		resource "pritunl_server" "test" {
			name        = "%[1]s"
			dns_servers = ["8.8.8.8"]
		}
	`, name)
}

func testPritunlServerConfigWithDnsServerAndRoute(name, extra string) string {
	return fmt.Sprintf(`
		resource "pritunl_server" "test" {
			name        = "%[1]s"
			dns_servers = ["10.99.0.53"]
			%[2]s

			route {
				network = "10.99.1.0/24"
				comment = "declared"
				nat     = false
			}
		}
	`, name, extra)
}

// testPritunlServerLiveRoutes checks the server's routes as Pritunl holds
// them, virtual network routes aside, against the expected networks.
func testPritunlServerLiveRoutes(name string, want []string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[name]
		if !ok {
			return fmt.Errorf("%s not found in the state", name)
		}
		routes, err := testClient.GetRoutesByServer(rs.Primary.ID)
		if err != nil {
			return err
		}
		got := make([]string, 0, len(routes))
		for _, route := range routes {
			if !route.VirtualNetwork {
				got = append(got, route.Network)
			}
		}
		sort.Strings(got)
		expected := append([]string(nil), want...)
		sort.Strings(expected)
		if strings.Join(got, ",") != strings.Join(expected, ",") {
			return fmt.Errorf("live routes %v, expected %v", got, expected)
		}
		return nil
	}
}

// testPritunlServerLiveRouteNat checks the NAT flag Pritunl holds for one
// route of the server.
func testPritunlServerLiveRouteNat(name, network string, nat bool) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[name]
		if !ok {
			return fmt.Errorf("%s not found in the state", name)
		}
		routes, err := testClient.GetRoutesByServer(rs.Primary.ID)
		if err != nil {
			return err
		}
		for _, route := range routes {
			if route.Network == network {
				if route.Nat != nat {
					return fmt.Errorf("route %s has nat %v, expected %v", network, route.Nat, nat)
				}
				return nil
			}
		}
		return fmt.Errorf("route %s not found", network)
	}
}

func testPritunlServerConfigWithUndeclaredRouteFlags(name string) string {
	return fmt.Sprintf(`
		resource "pritunl_server" "test" {
			name = "%[1]s"

			route {
				network = "10.99.2.0/24"
				comment = "flags-left-out"
			}
		}
	`, name)
}

// testPritunlServerSetLiveRouteFlags changes one route of the named server on
// the instance directly, the way the web console would.
func testPritunlServerSetLiveRouteFlags(serverName, network string, nat, netGateway bool) func() {
	return func() {
		servers, err := testClient.GetServers()
		if err != nil {
			panic(err)
		}
		for _, server := range servers {
			if server.Name != serverName {
				continue
			}
			routes, err := testClient.GetRoutesByServer(server.ID)
			if err != nil {
				panic(err)
			}
			for _, route := range routes {
				if route.Network == network {
					route.Nat = nat
					route.NetGateway = netGateway
					if err := testClient.UpdateRouteOnServer(server.ID, route); err != nil {
						panic(err)
					}
					return
				}
			}
		}
		panic(fmt.Sprintf("route %s of server %s not found", network, serverName))
	}
}

// testPritunlServerLiveRouteFlags checks the NAT and Net Gateway flags Pritunl
// holds for one route of the server.
func testPritunlServerLiveRouteFlags(name, network string, nat, netGateway bool) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[name]
		if !ok {
			return fmt.Errorf("%s not found in the state", name)
		}
		routes, err := testClient.GetRoutesByServer(rs.Primary.ID)
		if err != nil {
			return err
		}
		for _, route := range routes {
			if route.Network == network {
				if route.Nat != nat || route.NetGateway != netGateway {
					return fmt.Errorf("route %s has nat %v net_gateway %v, expected %v %v", network, route.Nat, route.NetGateway, nat, netGateway)
				}
				return nil
			}
		}
		return fmt.Errorf("route %s not found", network)
	}
}

func testPritunlServerDestroy(s *terraform.State) error {
	// When the step under test fails before the server reaches the state (e.g.
	// a dependency's API call errors), the resource is absent here — there is
	// no id to check, and dereferencing the missing entry would panic.
	rs, ok := s.RootModule().Resources["pritunl_server.test"]
	if !ok || rs.Primary == nil {
		return nil
	}
	serverId := rs.Primary.Attributes["id"]

	servers, err := testClient.GetServers()
	if err != nil {
		return err
	}
	for _, server := range servers {
		if server.ID == serverId {
			return fmt.Errorf("a server is not destroyed")
		}
	}
	return nil
}

// testPritunlServerConfigWithDebug declares a server with device
// authentication, which Pritunl requires to bypass the single sign-on.
func testPritunlServerConfigWithDebug(name string, debug bool) string {
	return fmt.Sprintf(`
		resource "pritunl_server" "test" {
			name        = "%[1]s"
			device_auth = true
			debug       = %[2]v
		}
	`, name, debug)
}

// testPritunlServerSetUnmanagedOptions sets, outside Terraform, the options
// the resource has no attribute for.
func testPritunlServerSetUnmanagedOptions(name string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[name]
		if !ok {
			return fmt.Errorf("%s is not in the state", name)
		}
		server, err := testClient.GetServer(rs.Primary.ID)
		if err != nil {
			return err
		}
		server.HideOvpn = true
		server.BypassSsoAuth = true
		server.ForceConnect = true
		server.RouteDns = true
		server.Multihome = true
		server.PingIntervalWG = 45
		server.PingTimeoutWG = 200
		server.Fragment = 1300
		if err := testClient.UpdateServer(rs.Primary.ID, server); err != nil {
			return err
		}
		return testPritunlServerHasUnmanagedOptions(name)(s)
	}
}

// testPritunlServerHasUnmanagedOptions reads the server from the API and
// checks the values testPritunlServerSetUnmanagedOptions sets.
func testPritunlServerHasUnmanagedOptions(name string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[name]
		if !ok {
			return fmt.Errorf("%s is not in the state", name)
		}
		server, err := testClient.GetServer(rs.Primary.ID)
		if err != nil {
			return err
		}
		if !server.HideOvpn || !server.BypassSsoAuth || !server.ForceConnect || !server.RouteDns || !server.Multihome ||
			server.PingIntervalWG != 45 || server.PingTimeoutWG != 200 || server.Fragment != 1300 {
			return fmt.Errorf("Pritunl did not keep the options the resource does not manage: hide_ovpn=%v bypass_sso_auth=%v force_connect=%v route_dns=%v multihome=%v ping_interval_wg=%d ping_timeout_wg=%d fragment=%d",
				server.HideOvpn, server.BypassSsoAuth, server.ForceConnect, server.RouteDns, server.Multihome,
				server.PingIntervalWG, server.PingTimeoutWG, server.Fragment)
		}
		return nil
	}
}
