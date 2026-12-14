package services

import "testing"

func TestParseProducts(t *testing.T) {
	got := parseProducts("send_monthly=prod_send, engage_yearly = prod_engage_y , invalid,, =missing")
	if len(got) != 2 || got["send_monthly"] != "prod_send" || got["engage_yearly"] != "prod_engage_y" {
		t.Errorf("parseProducts = %v", got)
	}
	if empty := parseProducts(""); len(empty) != 0 {
		t.Errorf("parseProducts('') = %v", empty)
	}
}
