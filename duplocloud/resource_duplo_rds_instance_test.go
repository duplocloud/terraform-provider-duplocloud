package duplocloud

import (
	"reflect"
	"testing"

	"github.com/duplocloud/terraform-provider-duplocloud/duplosdk"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

// Duplo can be configured to keep the RDS master password only in AWS Secrets Manager, in which case the
// API returns it empty. rdsInstanceToState must then leave master_password out of the map entirely rather
// than writing "": keys absent from the map are never passed to d.Set, so state keeps the real password and
// plan stays clean. Setting it unconditionally would clear state and show a diff on every plan.
func TestRdsInstanceToState_MasterPassword(t *testing.T) {
	cases := []struct {
		name          string
		given         string
		expectPresent bool
	}{
		{
			name:          "empty password is omitted so existing state survives",
			given:         "",
			expectPresent: false,
		},
		{
			name:          "a real password is written through",
			given:         "s3cret-passw0rd",
			expectPresent: true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			d := schema.TestResourceDataRaw(t, rdsInstanceSchema(), map[string]interface{}{})

			jo := rdsInstanceToState(&duplosdk.DuploRdsInstance{
				TenantID:       "tenant-1",
				Name:           "db1",
				Identifier:     "duplodb1",
				MasterUsername: "duploadmin",
				MasterPassword: tc.given,
			}, d)

			got, present := jo["master_password"]

			if present != tc.expectPresent {
				t.Fatalf("master_password present = %v, want %v", present, tc.expectPresent)
			}

			if tc.expectPresent && got != tc.given {
				t.Fatalf("master_password = %q, want %q", got, tc.given)
			}
		})
	}
}

func TestExpandV2ScalingConfiguration(t *testing.T) {
	cases := []struct {
		name     string
		given    []interface{}
		expected *duplosdk.V2ScalingConfiguration
	}{
		{
			// Auto-pause: min_capacity 0 is valid and must be preserved (not
			// treated as "unset"), along with seconds_until_auto_pause.
			name: "auto-pause with min_capacity 0",
			given: []interface{}{
				map[string]interface{}{
					"min_capacity":             float64(0),
					"max_capacity":             float64(4),
					"seconds_until_auto_pause": 3600,
				},
			},
			expected: &duplosdk.V2ScalingConfiguration{
				MinCapacity:           0,
				MaxCapacity:           4,
				SecondsUntilAutoPause: 3600,
			},
		},
		{
			// Standard config: positive min capacity, no auto-pause.
			name: "standard min/max without auto-pause",
			given: []interface{}{
				map[string]interface{}{
					"min_capacity":             float64(0.5),
					"max_capacity":             float64(2),
					"seconds_until_auto_pause": 0,
				},
			},
			expected: &duplosdk.V2ScalingConfiguration{
				MinCapacity: 0.5,
				MaxCapacity: 2,
			},
		},
		{
			// seconds_until_auto_pause is Computed, so a prior state value is
			// carried forward when the attribute is omitted. Auto-pause only
			// applies at min_capacity 0, so the leftover must not reach the API.
			name: "carried-forward auto-pause dropped when min_capacity is nonzero",
			given: []interface{}{
				map[string]interface{}{
					"min_capacity":             float64(2),
					"max_capacity":             float64(8),
					"seconds_until_auto_pause": 3600,
				},
			},
			expected: &duplosdk.V2ScalingConfiguration{
				MinCapacity: 2,
				MaxCapacity: 8,
			},
		},
		{
			// Empty block -> nil.
			name:     "empty config",
			given:    []interface{}{},
			expected: nil,
		},
		{
			// max_capacity 0 means the block was not populated -> nil.
			name: "unpopulated block (max_capacity 0)",
			given: []interface{}{
				map[string]interface{}{
					"min_capacity": float64(0),
					"max_capacity": float64(0),
				},
			},
			expected: nil,
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := expandV2ScalingConfiguration(c.given)
			if !reflect.DeepEqual(got, c.expected) {
				t.Fatalf("Error matching output and expected: %#v vs %#v", got, c.expected)
			}
		})
	}
}
