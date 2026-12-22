package compare_test

import (
	"testing"

	"github.com/simulith/simulith/runtime/internal/verify/compare"
)

func TestEqualCloudWatchLogs_ignoresPascalVolatileFields(t *testing.T) {
	t.Parallel()

	aws := []byte(`{"LogGroups":[{"LogGroupName":"/app","Arn":"arn:aws:logs:us-east-1:123456789012:log-group:/app:*","StoredBytes":12,"BearerTokenAuthenticationEnabled":false}],"NextToken":"aws-page"}`)
	sim := []byte(`{"LogGroups":[{"LogGroupName":"/app","Arn":"arn:aws:logs:us-east-1:000000000000:log-group:/app","StoredBytes":0}]}`)
	ok, diff := compare.EqualCloudWatchLogs(aws, sim)
	if !ok {
		t.Fatalf("expected equal after ignore keys, diff:\n%s", diff)
	}
}
