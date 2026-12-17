package web

import (
	"testing"

	"github.com/lihuanyu0w0/collie/internal/nodetest"
)

func TestTopicDrawerPaging(t *testing.T) {
	t.Parallel()
	if out, err := nodetest.RunFile(t, "", "testdata/topic-paging.cjs"); err != nil {
		t.Fatalf("topic paging: %v\n%s", err, out)
	}
}
