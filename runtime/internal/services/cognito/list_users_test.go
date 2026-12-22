package cognito

import "testing"

func TestListUsersPaginationToken(t *testing.T) {
	t.Parallel()
	token := encodeListUsersToken(120)
	offset, err := decodeListUsersToken(token)
	if err != nil || offset != 120 {
		t.Fatalf("round trip: offset=%d err=%v", offset, err)
	}
	offset, err = decodeListUsersToken("")
	if err != nil || offset != 0 {
		t.Fatalf("empty token: offset=%d err=%v", offset, err)
	}
}
