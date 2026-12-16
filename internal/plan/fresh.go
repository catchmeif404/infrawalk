package plan

import (
	"fmt"
	"os"

	"github.com/catchmeif404/infrawalk/internal/lang"
	"github.com/catchmeif404/infrawalk/internal/observed"
)

// LoadFresh turns a fresh, in-memory sync into a config for Drift. The files
// go through a temporary directory (and the same secret check as sync), which
// is removed before returning; the config directory is never written.
func LoadFresh(files []observed.File) (*lang.Config, error) {
	tmp, err := os.MkdirTemp("", "infrawalk-plan-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmp)
	if err := observed.Write(tmp, files); err != nil {
		return nil, err
	}
	fresh, diags := lang.LoadObserved(tmp)
	if diags.HasErrors() {
		return nil, fmt.Errorf("reading the fresh sync: %s", diags.Error())
	}
	return fresh, nil
}
