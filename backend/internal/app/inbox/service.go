// Package inbox tiene los casos de uso del Inbox (RN-01) y de sus listas de apoyo. Depende solo de domain y ports.
package inbox

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/inbox"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/kanban"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/reading"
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

// Count devuelve cuántos ítems pendientes tiene el usuario. No siembra: no usa segmentos ni contextos.
func (s *Service) Count(ctx context.Context, userID string) (int, error) {
	n, err := s.repo.CountPending(ctx, userID)
	if err != nil {
		return 0, fmt.Errorf("contar pendientes: %w", err)
	}
	return n, nil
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

// Process aplica RN-01: valida la decisión, busca el ítem del usuario, lo pasa a procesado y crea lo que el outcome pide (Acción Siguiente, Proyecto, lectura o nota).
func (s *Service) Process(ctx context.Context, userID, itemID string, cmd inbound.ProcessCommand) (inbox.Item, error) {
	d, err := inbox.NewDecision(cmd.Outcome, cmd.SegmentID, cmd.ContextID, cmd.ProjectStatus, cmd.ReminderAt, cmd.WarnBeforeHours, cmd.URL)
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
	// Los campos de Delegar solo van con Acción Siguiente o recordatorio (RN-37): con otro outcome responden 422 después de buscar el ítem (RN-19) y antes de procesarlo.
	if !d.CreatesNextAction() && (cmd.DelegatedTo != nil || cmd.FollowUpDate != nil) {
		return inbox.Item{}, inbox.ErrDelegationNotAllowed
	}
	next, proj, err := s.creations(ctx, userID, item, d, cmd)
	if err != nil {
		return inbox.Item{}, err
	}
	saved, err := savedItem(item, d)
	if err != nil {
		return inbox.Item{}, err
	}
	processed, err := item.Process(d, s.clock.Now())
	if err != nil {
		return inbox.Item{}, err
	}
	if err := s.repo.Process(ctx, processed, next, proj, saved); err != nil {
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

// creations arma lo que crea el procesamiento: una Acción Siguiente para next_action y reminder, un Proyecto para project. done_now y discarded no crean nada; lectura y nota se arman en savedItem. La delegación (RN-37) se valida después del contexto y del segmento: lo ajeno responde 404 antes que la validación.
func (s *Service) creations(ctx context.Context, userID string, item inbox.Item, d inbox.Decision, cmd inbound.ProcessCommand) (*inbox.NextAction, *inbox.Project, error) {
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
	if !d.CreatesNextAction() && !d.CreatesProject() {
		return nil, nil, nil
	}
	seg, err := s.repo.FindSegment(ctx, userID, d.SegmentID)
	if errors.Is(err, inbox.ErrNotFound) {
		return nil, nil, inbox.ErrSegmentNotFound
	}
	if err != nil {
		return nil, nil, fmt.Errorf("buscar segmento: %w", err)
	}
	// Sin Acción Siguiente, c queda vacío: Process ya rechazó los campos de Delegar de ese outcome.
	delegation, err := s.delegation(ctx, userID, c.Code, d.Outcome == inbox.OutcomeReminder, cmd)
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
	na.Delegation = delegation
	return &na, nil, nil
}

// savedItem arma la lectura o la nota con el título del ítem (RN-01); el enlace se valida con las reglas de las lecturas (RN-69). nil si el outcome no crea ninguna.
func savedItem(item inbox.Item, d inbox.Decision) (*reading.Reading, error) {
	if !d.CreatesSavedItem() {
		return nil, nil
	}
	r, err := reading.Reading{Title: item.Title, URL: d.URL, Status: reading.StatusUnread}.Validate()
	if err != nil {
		return nil, err
	}
	return &r, nil
}

// delegation valida la delegación (RN-37) y cambia su fecha de seguimiento por el inicio de ese día en la zona del usuario (ADR-0014). El parser del dominio la deja a medianoche UTC: ese valor no llega al repo.
func (s *Service) delegation(ctx context.Context, userID, contextCode string, isReminder bool, cmd inbound.ProcessCommand) (*inbox.Delegation, error) {
	d, err := inbox.NewDelegation(contextCode, isReminder, cmd.DelegatedTo, cmd.FollowUpDate)
	if err != nil {
		return nil, err
	}
	if d == nil {
		return nil, nil
	}
	loc, err := s.userLocation(ctx, userID)
	if err != nil {
		return nil, err
	}
	start, err := kanban.StartOfDay(*cmd.FollowUpDate, loc)
	if err != nil {
		return nil, fmt.Errorf("inicio del día de seguimiento: %w", err)
	}
	d.FollowUp = start
	return d, nil
}

// userLocation es la zona de users.timezone, con la misma regla que kanban.Service.userLocation: una zona que no carga es error, no se pasa a UTC. "" y "Local" no son IANA: LoadLocation las da por UTC o por el reloj del servidor, así que se rechazan antes.
func (s *Service) userLocation(ctx context.Context, userID string) (*time.Location, error) {
	tz, err := s.repo.UserTimezone(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("leer zona horaria: %w", err)
	}
	if tz == "" || tz == "Local" {
		return nil, fmt.Errorf("zona horaria %q no es IANA", tz)
	}
	loc, err := time.LoadLocation(tz)
	if err != nil {
		return nil, fmt.Errorf("cargar zona horaria %q: %w", tz, err)
	}
	return loc, nil
}
