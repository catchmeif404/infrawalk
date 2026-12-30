package serve

import (
	"net/http"
	"sync"

	"github.com/catchmeif404/infrawalk/internal/live"
	"github.com/catchmeif404/infrawalk/internal/validate"
	"github.com/catchmeif404/infrawalk/internal/view"
)

// liveHandler answers GET /api/live with the observations within the TTL.
type liveHandler struct {
	dir   string
	store *live.Store
	mu    sync.Mutex
	print string
}

func newLiveHandler(dir string, store *live.Store) *liveHandler {
	h := &liveHandler{dir: dir, store: store}
	h.refresh()
	return h
}

func (h *liveHandler) ServeHTTP(w http.ResponseWriter, _ *http.Request) {
	h.refresh()
	writeJSON(w, http.StatusOK, h.store.Snapshot())
}

// refresh matches observations against the map again after its files changed.
func (h *liveHandler) refresh() {
	h.mu.Lock()
	defer h.mu.Unlock()
	if now := Fingerprint(h.dir); now != h.print {
		h.print = now
		h.store.SetKnown(LiveNames(h.dir))
	}
}

// LiveNames lists what an observation may call each resource of the current
// map: its key (kind.name) or its id.
func LiveNames(dir string) map[string]string {
	names := map[string]string{}
	scene := view.Build("", validate.Run(dir).Model).Current
	for _, n := range scene.Nodes {
		if n.ID != "" {
			names[n.ID] = n.Key
		}
	}
	// A key wins over another resource's id that happens to look the same.
	for _, n := range scene.Nodes {
		names[n.Key] = n.Key
	}
	return names
}
