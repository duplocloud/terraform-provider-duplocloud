package duplocloud

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/stretchr/testify/assert"
)

// ecsLoadBalancerFromRaw builds the ECS service resource data from a single
// load_balancer block and returns what ecsLoadBalancerFromState sends for it.
func ecsLoadBalancerFromRaw(t *testing.T, lb map[string]interface{}) string {
	t.Helper()
	d := schema.TestResourceDataRaw(t, ecsServiceSchema(), map[string]interface{}{
		"tenant_id":       "tenant",
		"name":            "svc",
		"task_definition": "arn:aws:ecs:us-west-2:123456789012:task-definition/svc:1",
		"replicas":        1,
		"load_balancer":   []interface{}{lb},
	})
	blocks := d.Get("load_balancer").([]interface{})
	if !assert.Len(t, blocks, 1) {
		return ""
	}
	return ecsLoadBalancerFromState(d, blocks[0].(map[string]interface{})).SslPolicy
}

// A policy kept in state must not be sent once the block can no longer carry
// one, for example after certificate_arn is cleared and the listener is HTTP.
func TestEcsLoadBalancerFromStateSslPolicy(t *testing.T) {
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
		{"nlb tls with certificate sends policy", lbTypeNLB, "TLS", testCertArn, policy},
		{"nlb certificate cleared drops stored policy", lbTypeNLB, "TLS", "", ""},
		{"nlb udp drops stored policy", lbTypeNLB, "UDP", testCertArn, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := ecsLoadBalancerFromRaw(t, map[string]interface{}{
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
