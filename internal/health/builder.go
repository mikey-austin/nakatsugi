package health

import (
	"fmt"
	"net/http"

	"github.com/mikey-austin/nakatsugi/internal/core"
)

func NewChecker(t *core.Table) (Checker, error) {
	if _, ok := t.Check().(core.HttpBasedCheck); ok {
		httpHost, err := newHttpHost(t)
		if err != nil {
			return nil, err
		}
		checker := newHttpChecker(
			http.DefaultClient,
			t.Timeout(),
			uint16(t.Port()),
			httpHost)

		return checker, nil
	}

	return nil, fmt.Errorf("unsupported checker (%T): %v", t.Check(), t.Check())
}
