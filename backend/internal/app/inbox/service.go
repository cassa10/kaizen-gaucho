// Package inbox tiene los casos de uso del Inbox (RN-01) y de sus listas de apoyo. Depende solo de domain y ports.
package inbox

import (
	"context"
	"errors"
	"fmt"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/inbox"
	"github.com/cassa10/kaizen-gaucho/backend/internal/ports/inbound"
	"github.com/cassa10/kaizen-gaucho/backend/internal/ports/outbound"
)

// Service implementa inbound.Inbox.
type Service struct {
	repo  outbound.InboxRepository
	ids   outbound.IDGenerator
	clock outbound.Clock
}

var _ inbound.Inbox = (*Service)(nil)

func NewService(repo outbound.InboxRepository, ids outbound.IDGenerator, clock outbound.Clock) *Service {
	return &Service{repo: repo, ids: ids, clock: clock}
}

func (s *Service) List(ctx context.Context, userID string) ([]inbox.Item, error) {
	if err := s.seed(ctx, userID); err != nil {
		return nil, err
	}
	items, err := s.repo.ListPending(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("listar pendientes: %w", err)
	}
	return items, nil
}

func (s *Service) Capture(ctx context.Context, userID, rawTitle string) (inbox.Item, error) {
	title, err := inbox.NormalizeTitle(rawTitle)
	if err != nil {
		return inbox.Item{}, err
	}
	if err := s.seed(ctx, userID); err != nil {
		return inbox.Item{}, err
	}
	id, err := s.ids.New()
	if err != nil {
		return inbox.Item{}, fmt.Errorf("generar id: %w", err)
	}
	item := inbox.Item{ID: id, UserID: userID, Title: title, Status: inbox.StatusPending, CreatedAt: s.clock.Now()}
	if err := s.repo.InsertItem(ctx, item); err != nil {
		return inbox.Item{}, fmt.Errorf("guardar ítem: %w", err)
	}
	return item, nil
}

// Process aplica RN-01: valida la decisión, busca el ítem del usuario, lo pasa a procesado y crea lo que el outcome pide (Acción Siguiente o Proyecto).
func (s *Service) Process(ctx context.Context, userID, itemID string, cmd inbound.ProcessCommand) (inbox.Item, error) {
	d, err := inbox.NewDecision(cmd.Outcome, cmd.ContextID, cmd.ProjectStatus, cmd.ReminderAt)
	if err != nil {
		return inbox.Item{}, err
	}
	if err := s.seed(ctx, userID); err != nil {
		return inbox.Item{}, err
	}
	item, err := s.repo.FindItem(ctx, userID, itemID)
	if err != nil {
		return inbox.Item{}, fmt.Errorf("buscar ítem: %w", err)
	}
	processed, err := item.Process(d, s.clock.Now())
	if err != nil {
		return inbox.Item{}, err
	}
	next, proj, err := s.creations(ctx, userID, item, d)
	if err != nil {
		return inbox.Item{}, err
	}
	if err := s.repo.Process(ctx, processed, next, proj); err != nil {
		return inbox.Item{}, fmt.Errorf("guardar procesamiento: %w", err)
	}
	return processed, nil
}

func (s *Service) Contexts(ctx context.Context, userID string) ([]inbox.Context, error) {
	if err := s.seed(ctx, userID); err != nil {
		return nil, err
	}
	cs, err := s.repo.ListContexts(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("listar contextos: %w", err)
	}
	return cs, nil
}

// seed siembra segmentos y contextos por defecto. Se llama antes de usar el Inbox o los contextos.
func (s *Service) seed(ctx context.Context, userID string) error {
	if err := s.repo.EnsureDefaults(ctx, userID); err != nil {
		return fmt.Errorf("sembrar defaults: %w", err)
	}
	return nil
}

// creations arma lo que crea el procesamiento: una Acción Siguiente para next_action y reminder, un Proyecto para project. done_now y discarded no crean nada.
func (s *Service) creations(ctx context.Context, userID string, item inbox.Item, d inbox.Decision) (*inbox.NextAction, *inbox.Project, error) {
	if !d.CreatesNextAction() && !d.CreatesProject() {
		return nil, nil, nil
	}
	var c inbox.Context
	if d.CreatesNextAction() {
		found, err := s.repo.FindContext(ctx, userID, d.ContextID)
		if errors.Is(err, inbox.ErrNotFound) {
			return nil, nil, inbox.ErrContextNotFound
		}
		if err != nil {
			return nil, nil, fmt.Errorf("buscar contexto: %w", err)
		}
		c = found
	}
	seg, err := s.defaultSegment(ctx, userID)
	if err != nil {
		return nil, nil, err
	}
	id, err := s.ids.New()
	if err != nil {
		return nil, nil, fmt.Errorf("generar id: %w", err)
	}
	if d.CreatesProject() {
		p := d.Project(id, item, seg)
		return nil, &p, nil
	}
	na := d.NextAction(id, item, seg, c)
	return &na, nil, nil
}

// defaultSegment elige el segmento de user_settings.default_segment_id o, si no hay, el de menor sort_order.
func (s *Service) defaultSegment(ctx context.Context, userID string) (inbox.Segment, error) {
	segs, err := s.repo.ListSegments(ctx, userID)
	if err != nil {
		return inbox.Segment{}, fmt.Errorf("listar segmentos: %w", err)
	}
	defaultID, err := s.repo.DefaultSegmentID(ctx, userID)
	if err != nil {
		return inbox.Segment{}, fmt.Errorf("leer segmento por defecto: %w", err)
	}
	seg, ok := inbox.PickDefaultSegment(segs, defaultID)
	if !ok {
		return inbox.Segment{}, errors.New("el usuario no tiene segmentos")
	}
	return seg, nil
}
