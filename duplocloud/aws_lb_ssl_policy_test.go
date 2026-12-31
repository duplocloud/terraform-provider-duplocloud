package duplocloud

import (
	"strings"
	"testing"

	"github.com/hashicorp/go-cty/cty"
	"github.com/stretchr/testify/assert"
)

const testCertArn = "arn:aws:acm:us-west-2:123456789012:certificate/abc"

func TestValidateAwsLbSslPolicyName(t *testing.T) {
	validate := validateAwsLbSslPolicyName()
	cases := []struct {
		name    string
		value   string
		wantErr bool
	}{
		{"aws policy", "ELBSecurityPolicy-TLS13-1-2-Res-PQ-2025-09", false},
		{"fips policy", "ELBSecurityPolicy-TLS13-1-2-FIPS-2023-04", false},
		{"empty", "", true},
		{"space", "ELBSecurityPolicy TLS13", true},
		{"underscore", "ELBSecurityPolicy_TLS13", true},
		{"max length", strings.Repeat("a", 128), false},
		{"too long", strings.Repeat("a", 129), true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			diags := validate(tc.value, cty.GetAttrPath("ssl_policy"))
			assert.Equal(t, tc.wantErr, diags.HasError())
		})
	}
}

func TestAwsLbConfigSslPolicyError(t *testing.T) {
	cases := []struct {
		name     string
		lbType   int
		protocol string
		cert     string
		wantErr  string
	}{
		{"alb with cert", lbTypeALB, "HTTP", testCertArn, ""},
		{"alb without cert", lbTypeALB, "HTTPS", "", "requires certificate_arn"},
		{"nlb tls with cert", lbTypeNLB, "TLS", testCertArn, ""},
		{"nlb tcp lowercase with cert", lbTypeNLB, "tcp", testCertArn, ""},
		{"nlb udp with cert", lbTypeNLB, "UDP", testCertArn, "requires protocol TCP or TLS"},
		{"nlb without cert", lbTypeNLB, "TLS", "", "requires certificate_arn"},
		{"classic elb", 0, "HTTPS", testCertArn, "supported only for ALB"},
		{"target group only", 7, "HTTPS", testCertArn, "supported only for ALB"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := awsLbConfigSslPolicyError(tc.lbType, tc.protocol, tc.cert)
			if tc.wantErr == "" {
				assert.NoError(t, err)
				return
			}
			assert.ErrorContains(t, err, tc.wantErr)
		})
	}
}

func lbBlock(sslPolicy, certArn cty.Value, lbType int, protocol string) cty.Value {
	return cty.ObjectVal(map[string]cty.Value{
		"ssl_policy":      sslPolicy,
		"lb_type":         cty.NumberIntVal(int64(lbType)),
		"protocol":        cty.StringVal(protocol),
		"certificate_arn": certArn,
	})
}

func lbRawConfig(blocks ...cty.Value) cty.Value {
	return cty.ObjectVal(map[string]cty.Value{"lbconfigs": cty.ListVal(blocks)})
}

func TestValidateRawLbConfigSslPolicies(t *testing.T) {
	policy := cty.StringVal("ELBSecurityPolicy-TLS13-1-2-2021-06")
	cert := cty.StringVal(testCertArn)
	noPolicy := cty.NullVal(cty.String)
	noCert := cty.NullVal(cty.String)

	cases := []struct {
		name    string
		raw     cty.Value
		wantErr string
	}{
		{"alb with policy and cert", lbRawConfig(lbBlock(policy, cert, lbTypeALB, "HTTP")), ""},
		{"policy omitted is never checked", lbRawConfig(lbBlock(noPolicy, noCert, 0, "HTTP")), ""},
		{"alb policy without cert", lbRawConfig(lbBlock(policy, noCert, lbTypeALB, "HTTP")), "lbconfigs.0: ssl_policy requires certificate_arn"},
		{"second block is reported", lbRawConfig(
			lbBlock(noPolicy, noCert, lbTypeALB, "HTTP"),
			lbBlock(policy, cert, lbTypeNLB, "UDP"),
		), "lbconfigs.1: ssl_policy on an NLB"},
		{"unknown cert is skipped", lbRawConfig(lbBlock(policy, cty.UnknownVal(cty.String), lbTypeALB, "HTTP")), ""},
		{"unknown policy is skipped", lbRawConfig(lbBlock(cty.UnknownVal(cty.String), noCert, 0, "HTTP")), ""},
		{"unknown list is skipped", cty.ObjectVal(map[string]cty.Value{
			"lbconfigs": cty.UnknownVal(cty.List(cty.Object(map[string]cty.Type{"ssl_policy": cty.String}))),
		}), ""},
		{"null config", cty.NullVal(cty.Object(map[string]cty.Type{"lbconfigs": cty.List(cty.String)})), ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := validateRawLbConfigSslPolicies(tc.raw, "lbconfigs", nil)
			if tc.wantErr == "" {
				assert.NoError(t, err)
				return
			}
			assert.ErrorContains(t, err, tc.wantErr)
		})
	}
}

func TestValidateRawListenerSslPolicy(t *testing.T) {
	listener := func(sslPolicy, protocol cty.Value) cty.Value {
		return cty.ObjectVal(map[string]cty.Value{"ssl_policy": sslPolicy, "protocol": protocol})
	}
	policy := cty.StringVal("ELBSecurityPolicy-TLS13-1-2-2021-06")

	cases := []struct {
		name    string
		raw     cty.Value
		wantErr bool
	}{
		{"https", listener(policy, cty.StringVal("HTTPS")), false},
		{"tls lowercase", listener(policy, cty.StringVal("tls")), false},
		{"http", listener(policy, cty.StringVal("HTTP")), true},
		{"tcp", listener(policy, cty.StringVal("TCP")), true},
		{"no policy on http", listener(cty.NullVal(cty.String), cty.StringVal("HTTP")), false},
		{"unknown protocol", listener(policy, cty.UnknownVal(cty.String)), false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := validateRawListenerSslPolicy(tc.raw)
			assert.Equal(t, tc.wantErr, err != nil, "err = %v", err)
		})
	}
}

func TestAwsLbConfigSslPolicyToSend(t *testing.T) {
	const policy = "ELBSecurityPolicy-TLS13-1-2-Res-PQ-2025-09"
	cases := []struct {
		name     string
		lbType   int
		protocol string
		cert     string
		want     string
	}{
		{"alb https keeps policy", lbTypeALB, "HTTPS", testCertArn, policy},
		{"alb http with cert keeps policy", lbTypeALB, "HTTP", testCertArn, policy},
		{"nlb tls keeps policy", lbTypeNLB, "TLS", testCertArn, policy},
		{"nlb tcp lowercase keeps policy", lbTypeNLB, "tcp", testCertArn, policy},
		{"alb certificate removed drops policy", lbTypeALB, "HTTP", "", ""},
		{"nlb udp drops policy", lbTypeNLB, "UDP", testCertArn, ""},
		{"nlb certificate removed drops policy", lbTypeNLB, "TLS", "", ""},
		{"classic lb drops policy", 0, "HTTPS", testCertArn, ""},
		{"k8s cluster ip drops policy", 3, "TCP", testCertArn, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, awsLbConfigSslPolicyToSend(tc.lbType, tc.protocol, tc.cert, policy))
		})
	}
	assert.Equal(t, "", awsLbConfigSslPolicyToSend(lbTypeALB, "HTTPS", testCertArn, ""), "unset policy stays unset")
}

func TestValidateRawLbConfigSslPoliciesPlannedCertificate(t *testing.T) {
	policy := cty.StringVal("ELBSecurityPolicy-TLS13-1-2-2021-06")
	cert := cty.StringVal(testCertArn)
	noCert := cty.NullVal(cty.String)
	plannedCert := func(value string, known bool) plannedLbString {
		return func(key string) (string, bool) {
			if key != "lbconfigs.0.certificate_arn" {
				t.Fatalf("unexpected planned key %q", key)
			}
			return value, known
		}
	}
	cases := []struct {
		name    string
		raw     cty.Value
		planned plannedLbString
		wantErr string
	}{
		{"null cert uses planned cert", lbRawConfig(lbBlock(policy, noCert, lbTypeALB, "HTTPS")), plannedCert(testCertArn, true), ""},
		{"null cert with empty planned cert is rejected", lbRawConfig(lbBlock(policy, noCert, lbTypeALB, "HTTPS")), plannedCert("", true), "lbconfigs.0: ssl_policy requires certificate_arn"},
		{"null cert with unknown planned cert is skipped", lbRawConfig(lbBlock(policy, noCert, lbTypeALB, "HTTPS")), plannedCert("", false), ""},
		{"configured cert wins over planned", lbRawConfig(lbBlock(policy, cert, lbTypeALB, "HTTPS")), func(string) (string, bool) {
			t.Fatal("planned value must not be read when certificate_arn is configured")
			return "", false
		}, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := validateRawLbConfigSslPolicies(tc.raw, "lbconfigs", tc.planned)
			if tc.wantErr == "" {
				assert.NoError(t, err)
				return
			}
			assert.ErrorContains(t, err, tc.wantErr)
		})
	}
}
