package mihomo

import "testing"

func TestRuntimeNaiveEndpointsFollowNetworkField(t *testing.T) {
	listeners, err := runtimeListeners("listeners:\n- name: naive-both\n  type: naive\n  port: 10823\n  listen: 0.0.0.0\n  network: [tcp, udp]\n- name: naive-default\n  type: naive\n  port: 10824\n  listen: 0.0.0.0\n")
	if err != nil {
		t.Fatal(err)
	}
	both, err := listeners[0].endpoints()
	if err != nil {
		t.Fatal(err)
	}
	if len(both) != 2 || both[0].Network != "tcp" || both[1].Network != "udp" {
		t.Fatalf("naive network [tcp, udp] should yield tcp+udp endpoints: %+v", both)
	}
	def, err := listeners[1].endpoints()
	if err != nil {
		t.Fatal(err)
	}
	if len(def) != 1 || def[0].Network != "tcp" {
		t.Fatalf("naive without network should default to tcp only: %+v", def)
	}
}
