package pritunl

type Host struct {
	ID                string `json:"id,omitempty"`
	Name              string `json:"name"`
	Hostname          string `json:"hostname"`
	PublicAddr        string `json:"public_addr"`
	PublicAddress     string `json:"public_address"`
	PublicAddr6       string `json:"public_addr6"`
	RoutedSubnet6     string `json:"routed_subnet6"`
	RoutedSubnet6WG   string `json:"routed_subnet6_wg"`
	LocalAddr         string `json:"local_addr"`
	LocalAddr6        string `json:"local_addr6"`
	AvailabilityGroup string `json:"availability_group"`
	LinkAddr          string `json:"link_addr"`
	SyncAddress       string `json:"sync_address"`
	Status            string `json:"status"`
	// The addresses set in the web console. The *_addr fields above are the
	// addresses in effect: these, or the detected ones when these are empty.
	PublicAddress6 string `json:"public_address6"`
	LocalAddress   string `json:"local_address"`
	LocalAddress6  string `json:"local_address6"`
	LinkAddress    string `json:"link_address"`
	ProxyNdp       bool   `json:"proxy_ndp"`
	Priority       int    `json:"priority"`
}

// HostUpdate is the payload PUT /host/{id} takes: every setting of the host,
// always sent together. pritunl-web turns a key the request leaves out into a
// zero value, so an update without one would reset it.
type HostUpdate struct {
	Name              string `json:"name"`
	PublicAddress     string `json:"public_address"`
	PublicAddress6    string `json:"public_address6"`
	RoutedSubnet6     string `json:"routed_subnet6"`
	RoutedSubnet6WG   string `json:"routed_subnet6_wg"`
	ProxyNdp          bool   `json:"proxy_ndp"`
	LocalAddress      string `json:"local_address"`
	LocalAddress6     string `json:"local_address6"`
	LinkAddress       string `json:"link_address"`
	SyncAddress       string `json:"sync_address"`
	AvailabilityGroup string `json:"availability_group"`
	Priority          int    `json:"priority"`
}

// Settings returns the update that leaves the host as it is.
func (h Host) Settings() HostUpdate {
	return HostUpdate{
		Name:              h.Name,
		PublicAddress:     h.PublicAddress,
		PublicAddress6:    h.PublicAddress6,
		RoutedSubnet6:     h.RoutedSubnet6,
		RoutedSubnet6WG:   h.RoutedSubnet6WG,
		ProxyNdp:          h.ProxyNdp,
		LocalAddress:      h.LocalAddress,
		LocalAddress6:     h.LocalAddress6,
		LinkAddress:       h.LinkAddress,
		SyncAddress:       h.SyncAddress,
		AvailabilityGroup: h.AvailabilityGroup,
		Priority:          h.Priority,
	}
}
