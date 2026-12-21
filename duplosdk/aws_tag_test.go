package duplosdk

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
)

// The manage endpoint iterates Tags and DeletedTags unconditionally, so both must be sent as
// empty arrays rather than null, and the ARN in the path must be triple URL-encoded.
func TestAwsTagsManageByArn_SendsEmptyListsAndEncodedArn(t *testing.T) {
	var uri, body string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		uri = r.RequestURI
		b, _ := io.ReadAll(r.Body)
		body = string(b)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()
	c, err := NewClient(srv.URL, "FAKE")
	assert.NoError(t, err)

	arn := "arn:aws:sqs:us-west-2:123456789012:queue"
	assert.Nil(t, c.AwsTagsManageByArn("tenant", arn, nil, nil))

	assert.Equal(t, "/v3/subscriptions/tenant/aws/tags/arn/arn%25253Aaws%25253Asqs%25253Aus-west-2%25253A123456789012%25253Aqueue/manage", uri)
	assert.JSONEq(t, `{"Arns":["`+arn+`"],"Tags":[],"DeletedTags":[]}`, body)
}
