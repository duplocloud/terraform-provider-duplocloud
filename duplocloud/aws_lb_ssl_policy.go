package duplocloud

import (
	"fmt"
	"math/big"
	"regexp"
	"strings"

	"github.com/hashicorp/go-cty/cty"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
)

// awsLbSslPolicyNameRegex matches the backend's accepted shape of an AWS ELB security policy name.
var awsLbSslPolicyNameRegex = regexp.MustCompile(`^[A-Za-z0-9-]{1,128}$`)

const (
	lbTypeALB = 1
	lbTypeNLB = 6
)

// awsLbSslPolicySchema is the ssl_policy attribute shared by the service and ECS load balancer configurations.
func awsLbSslPolicySchema() *schema.Schema {
	return &schema.Schema{
		Description: "The AWS ELB security policy for this configuration's listener, for example `ELBSecurityPolicy-TLS13-1-2-2021-06`. " +
			"Applies only to an ALB (`lb_type = 1`) with `certificate_arn` set, or an NLB (`lb_type = 6`) with `certificate_arn` set and protocol `TCP` or `TLS`. " +
			"When unset, the listener uses the DuploCloud default policy. Once set, the policy can be changed to another policy but not cleared; " +
			"removing it from the configuration keeps the current policy.",
		Type:             schema.TypeString,
		Optional:         true,
		Computed:         true,
		ValidateDiagFunc: validateAwsLbSslPolicyName(),
	}
}

func validateAwsLbSslPolicyName() schema.SchemaValidateDiagFunc {
	return validation.ToDiagFunc(validation.StringMatch(awsLbSslPolicyNameRegex,
		"must be an AWS ELB security policy name (letters, digits and '-', at most 128 characters)"))
}

// awsLbConfigSslPolicyError returns why an LB configuration cannot carry an ssl_policy, or nil when it can.
// It mirrors the backend rule: an ALB with a certificate, or an NLB with a certificate on TCP or TLS.
func awsLbConfigSslPolicyError(lbType int, protocol, certificateArn string) error {
	if lbType != lbTypeALB && lbType != lbTypeNLB {
		return fmt.Errorf("ssl_policy is supported only for ALB (lb_type = %d) and NLB (lb_type = %d), got lb_type = %d", lbTypeALB, lbTypeNLB, lbType)
	}
	if certificateArn == "" {
		return fmt.Errorf("ssl_policy requires certificate_arn (an HTTPS or TLS listener)")
	}
	if lbType == lbTypeNLB && !strings.EqualFold(protocol, "tcp") && !strings.EqualFold(protocol, "tls") {
		return fmt.Errorf("ssl_policy on an NLB (lb_type = %d) requires protocol TCP or TLS, got %q", lbTypeNLB, protocol)
	}
	return nil
}

// awsLbConfigSslPolicyToSend returns the ssl_policy to send for an LB configuration: empty when the
// configuration can no longer carry one (see awsLbConfigSslPolicyError), so a policy kept in state after
// the certificate, protocol or lb_type changes is not re-sent and rejected by the backend, which drops
// the stored policy itself in that case.
func awsLbConfigSslPolicyToSend(lbType int, protocol, certificateArn, sslPolicy string) string {
	if awsLbConfigSslPolicyError(lbType, protocol, certificateArn) != nil {
		return ""
	}
	return sslPolicy
}

// plannedLbString reads a planned string attribute by its flat key (such as "lbconfigs.0.certificate_arn");
// the bool is false when the planned value is not known yet.
type plannedLbString func(key string) (string, bool)

// plannedLbStringFromDiff reads planned values from a resource diff.
func plannedLbStringFromDiff(diff *schema.ResourceDiff) plannedLbString {
	return func(key string) (string, bool) {
		if !diff.NewValueKnown(key) {
			return "", false
		}
		v, _ := diff.Get(key).(string)
		return v, true
	}
}

// validateRawLbConfigSslPolicies checks every block of the list attribute listAttr in the raw configuration.
// A certificate_arn left null in the configuration falls back to its planned value (it is Optional+Computed
// in lbconfigs), so the check sees the certificate the update will send.
// Only an ssl_policy written in the configuration is checked, so a value kept in state after it is removed
// from the configuration never fails the plan. Blocks with unknown values are skipped until apply.
func validateRawLbConfigSslPolicies(raw cty.Value, listAttr string, planned plannedLbString) error {
	if !raw.IsKnown() || raw.IsNull() {
		return nil
	}
	blocks := raw.GetAttr(listAttr)
	if !blocks.IsKnown() || blocks.IsNull() {
		return nil
	}
	for i, block := range blocks.AsValueSlice() {
		if !block.IsKnown() || block.IsNull() {
			continue
		}
		if _, set := knownRawString(block.GetAttr("ssl_policy")); !set {
			continue
		}
		lbType, lbTypeKnown := knownRawInt(block.GetAttr("lb_type"))
		protocol, protocolKnown := knownRawStringOrEmpty(block.GetAttr("protocol"))
		rawCert := block.GetAttr("certificate_arn")
		certificateArn, certKnown := knownRawStringOrEmpty(rawCert)
		if rawCert.IsKnown() && rawCert.IsNull() && planned != nil {
			certificateArn, certKnown = planned(fmt.Sprintf("%s.%d.certificate_arn", listAttr, i))
		}
		if !lbTypeKnown || !protocolKnown || !certKnown {
			continue
		}
		if err := awsLbConfigSslPolicyError(lbType, protocol, certificateArn); err != nil {
			return fmt.Errorf("%s.%d: %w", listAttr, i, err)
		}
	}
	return nil
}

// validateRawListenerSslPolicy checks that an ssl_policy written in the configuration is on an HTTPS or TLS listener.
func validateRawListenerSslPolicy(raw cty.Value) error {
	if !raw.IsKnown() || raw.IsNull() {
		return nil
	}
	if _, set := knownRawString(raw.GetAttr("ssl_policy")); !set {
		return nil
	}
	protocol, known := knownRawString(raw.GetAttr("protocol"))
	if !known {
		return nil
	}
	if !strings.EqualFold(protocol, "https") && !strings.EqualFold(protocol, "tls") {
		return fmt.Errorf("ssl_policy requires protocol HTTPS or TLS, got %q", protocol)
	}
	return nil
}

// knownRawString returns the value and true when v is a known, non-null string.
func knownRawString(v cty.Value) (string, bool) {
	if !v.IsKnown() || v.IsNull() || !v.Type().Equals(cty.String) {
		return "", false
	}
	return v.AsString(), true
}

// knownRawStringOrEmpty treats null as the empty string; the bool is false only when v is unknown.
func knownRawStringOrEmpty(v cty.Value) (string, bool) {
	if !v.IsKnown() {
		return "", false
	}
	if v.IsNull() {
		return "", true
	}
	s, _ := knownRawString(v)
	return s, true
}

// knownRawInt returns the value and true when v is a known, non-null whole number.
func knownRawInt(v cty.Value) (int, bool) {
	if !v.IsKnown() || v.IsNull() || !v.Type().Equals(cty.Number) {
		return 0, false
	}
	n, accuracy := v.AsBigFloat().Int64()
	if accuracy != big.Exact {
		return 0, false
	}
	return int(n), true
}
