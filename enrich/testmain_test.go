package enrich

import (
	"os"
	"testing"

	"github.com/spandanison/rootkit/db"
)

func TestMain(m *testing.M) {
	db.SuffixTestDatabase("enrich")
	os.Exit(m.Run())
}
