package integration

import (
	"os"
	"testing"

	"todolist/internal/testenv"
)

func TestMain(m *testing.M) {
	os.Exit(testenv.Run(m))
}
