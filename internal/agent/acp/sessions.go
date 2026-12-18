package acp

import (
	"context"
	"net/http"
	"strconv"
	"sync"

	"github.com/Tencent/WeKnora/internal/agent/operations"
)

// Sessions keeps one Host per signed-in user, workspace, and business session.
// HTTP stays outside this type. Callers use Prompt, Cancel, and Load.
type Sessions struct {
	runtime func(identity) Runtime
	mu      sync.Mutex
	hosts   map[string]*Host
}

// NewNativeSessions binds the WeKnora runtime to the process-local router.
func NewNativeSessions(router http.Handler) *Sessions {
	dispatcher := operations.NewHandlerDispatcher()
	dispatcher.Bind(router)
	native := bridge{router: router, dispatch: dispatcher}
	return &Sessions{
		runtime: func(id identity) Runtime {
			return &weknoraRuntime{native: native, id: id}
		},
		hosts: map[string]*Host{},
	}
}

// NewSessions builds a registry around a runtime factory. Tests use this to avoid native chat.
func NewSessions(runtime func(user string, tenant uint64, language string) Runtime) *Sessions {
	return &Sessions{
		runtime: func(id identity) Runtime {
			return runtime(id.user, id.tenant, id.language)
		},
		hosts: map[string]*Host{},
	}
}

// Prompt runs one turn on the session host.
func (s *Sessions) Prompt(ctx context.Context, user string, tenant uint64, language string, req PromptRequest, emit func(HostEvent)) error {
	return s.host(user, tenant, language, req.SessionID).Prompt(ctx, req, emit)
}

// Cancel asks the session host to stop the active turn.
func (s *Sessions) Cancel(ctx context.Context, user string, tenant uint64, language, sessionID string) error {
	return s.host(user, tenant, language, sessionID).Cancel(ctx, sessionID)
}

// Load reads history through the session host.
func (s *Sessions) Load(ctx context.Context, user string, tenant uint64, language, sessionID, before string) ([]TimelineItem, string, error) {
	return s.host(user, tenant, language, sessionID).Load(ctx, sessionID, before)
}

func (s *Sessions) host(user string, tenant uint64, language, sessionID string) *Host {
	key := user + "\n" + strconv.FormatUint(tenant, 10) + "\n" + sessionID
	s.mu.Lock()
	defer s.mu.Unlock()
	if host := s.hosts[key]; host != nil {
		return host
	}
	host := NewHost(s.runtime(identity{user: user, tenant: tenant, language: language}))
	s.hosts[key] = host
	return host
}
