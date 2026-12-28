package mailbox

import (
	"bytes"
	"compress/gzip"
	_ "embed"
	"io"
	"sort"
	"strings"
	"sync"
)

// The list is the npm package disposable-email-domains (MIT). docs/releasing.md says how to refresh it.
//
//go:embed disposable.txt.gz
var disposableList []byte

var disposable = sync.OnceValue(func() []string {
	reader, err := gzip.NewReader(bytes.NewReader(disposableList))
	if err != nil {
		panic(err)
	}
	text, err := io.ReadAll(reader)
	if err != nil {
		panic(err)
	}

	return strings.Split(strings.TrimSpace(string(text)), "\n")
})

// Disposable reports whether the domain hands out addresses that are thrown away after minutes.
func Disposable(domain string) bool {
	list := disposable()
	for {
		at := sort.SearchStrings(list, domain)
		if at < len(list) && list[at] == domain {
			return true
		}
		_, parent, below := strings.Cut(domain, ".")
		if !below || !strings.Contains(parent, ".") {
			return false
		}
		domain = parent
	}
}
