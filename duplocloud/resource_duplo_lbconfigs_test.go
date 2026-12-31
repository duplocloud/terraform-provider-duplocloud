package duplocloud

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/stretchr/testify/assert"
)

// lbConfigSslPolicyFromRaw builds the lbconfigs resource data from a single
// lbconfigs block and returns the SslPolicy lbConfigFromState sends for it.
func lbConfigSslPolicyFromRaw(t *testing.T, lbc map[string]interface{}) string {
	t.Helper()
	d := schema.TestResourceDataRaw(t, duploServiceLbConfigsSchema(), map[string]interface{}{
		"tenant_id":                   "tenant",
		"replication_controller_name": "svc",
		"lbconfigs":                   []interface{}{lbc},
	})
	blocks := d.Get("lbconfigs").([]interface{})
	if !assert.Len(t, blocks, 1) {
		return ""
	}
	item, diags := lbConfigFromState("tenant", "svc", blocks[0].(map[string]interface{}))
	assert.Empty(t, diags)
	return item.SslPolicy
}

// A policy kept in state must not be sent once the block can no longer carry
// one, for example after certificate_arn is cleared or the NLB moves to UDP.
func TestLbConfigFromStateSslPolicy(t *testing.T) {
	const policy = "ELBSecurityPolicy-TLS13-1-2-Res-PQ-2025-09"
	cases := []struct {
		name     string
		lbType   int
		protocol string
		cert     string
		want     string
	}{
		{"alb https with certificate sends policy", lbTypeALB, "HTTPS", testCertArn, policy},
		{"alb certificate cleared drops stored policy", lbTypeALB, "HTTP", "", ""},
		{"nlb tcp with certificate sends policy", lbTypeNLB, "TCP", testCertArn, policy},
		{"nlb certificate cleared drops stored policy", lbTypeNLB, "TCP", "", ""},
		{"nlb udp drops stored policy", lbTypeNLB, "UDP", testCertArn, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := lbConfigSslPolicyFromRaw(t, map[string]interface{}{
				"lb_type":         tc.lbType,
				"port":            "8080",
				"external_port":   443,
				"protocol":        tc.protocol,
				"certificate_arn": tc.cert,
				"ssl_policy":      policy,
			})
			assert.Equal(t, tc.want, got)
		})
	}
}
