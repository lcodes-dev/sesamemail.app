package feature_test

import (
	"os"
	"strings"
	"testing"
)

// The README and the guide show the Compose file inline for people to copy, so they must match the released file.
func TestSelfHostingDocsShowTheReleasedComposeFile(t *testing.T) {
	compose, err := os.ReadFile("../../deploy/compose.yml")
	if err != nil {
		t.Fatal(err)
	}
	block := "```yaml\n" + string(compose) + "```"

	for _, doc := range []string{"../../README.md", "../../docs/self-hosting.md"} {
		content, err := os.ReadFile(doc)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(content), block) {
			t.Errorf("%s does not show deploy/compose.yml as it is; copy the file into its yaml block", doc)
		}
	}
}
