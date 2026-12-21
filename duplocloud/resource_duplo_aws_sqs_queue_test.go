package duplocloud

import (
	"testing"

	"github.com/duplocloud/terraform-provider-duplocloud/duplosdk"

	"github.com/stretchr/testify/assert"
)

// Tags DuploCloud adds to every queue are dropped so they never show up as a diff.
func TestFlattenAwsSqsQueueTags_DropsDuploDefinedTags(t *testing.T) {
	tags := []duplosdk.DuploKeyStringValue{
		{Key: "team", Value: "platform"},
		{Key: "duplo-project", Value: "myapp"},
		{Key: "TENANT_NAME", Value: "myapp"},
		{Key: "duplo_lifecycle_owner", Value: "duplo"},
	}

	assert.Equal(t, map[string]interface{}{"team": "platform"}, flattenAwsSqsQueueTags(tags))
}
