package resume

import "testing"

func TestSpecificationExample(t *testing.T) {
	got := sequence("pid=74877:time=1795543200:clear=1", "dummy-token-replace-me")
	want := "\x1b]7577;pid=74877:time=1795543200:clear=1" +
		":mac=c30603369f98fef581a4098be889175b0c74f0641e49f8b25f4326cb38f97c93\x1b\\"

	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}
