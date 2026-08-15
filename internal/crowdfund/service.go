package crowdfund

import (
	"errors"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

var (
	ErrInvalidInput        = errors.New("invalid input")
	ErrProjectNotFound     = errors.New("project not found")
	ErrAlreadyExists       = errors.New("project already exists")
	ErrDeadlinePassed      = errors.New("deadline passed")
	ErrDeadlineNotReached  = errors.New("deadline not reached")
	ErrProjectSettled      = errors.New("project settled")
	ErrInsufficientPledge  = errors.New("insufficient pledge")
	ErrIdempotencyConflict = errors.New("idempotency conflict")
)

type Clock interface{ Now() time.Time }

type realClock struct{}

func (realClock) Now() time.Time { return time.Now().UTC() }

type operationRecord struct {
	fingerprint string
	pledge      Pledge
}

type projectState struct {
	project Project
	pledges map[string]Pledge
	replays map[string]operationRecord
}

type Service struct {
	mu       sync.RWMutex
	clock    Clock
	projects map[string]*projectState
}

func NewService(clock Clock) *Service {
	if clock == nil {
		clock = realClock{}
	}
	return &Service{clock: clock, projects: make(map[string]*projectState)}
}

func (s *Service) CreateProject(projectID string, targetCents int64, deadline time.Time) (Project, error) {
	projectID = strings.TrimSpace(projectID)
	now := s.clock.Now().UTC()
	deadline = deadline.UTC()
	if projectID == "" || targetCents <= 0 || !deadline.After(now) {
		return Project{}, ErrInvalidInput
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.projects[projectID]; exists {
		return Project{}, ErrAlreadyExists
	}
	state := &projectState{
		project: Project{ProjectID: projectID, TargetCents: targetCents, Deadline: deadline, Status: StatusOpen},
		pledges: make(map[string]Pledge),
		replays: make(map[string]operationRecord),
	}
	s.projects[projectID] = state
	return snapshot(state), nil
}

func (s *Service) AdjustPledge(projectID, userID, requestID string, deltaCents int64) (Pledge, error) {
	projectID, userID, requestID = strings.TrimSpace(projectID), strings.TrimSpace(userID), strings.TrimSpace(requestID)
	if projectID == "" || userID == "" || requestID == "" || deltaCents == 0 {
		return Pledge{}, ErrInvalidInput
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	state, err := s.mutableProject(projectID)
	if err != nil {
		return Pledge{}, err
	}
	key := "adjust\x00" + userID + "\x00" + requestID
	fingerprint := stringInt64(deltaCents)
	if prior, ok := state.replays[key]; ok {
		if prior.fingerprint != fingerprint {
			return Pledge{}, ErrIdempotencyConflict
		}
		return prior.pledge, nil
	}
	now := s.clock.Now().UTC()
	if !now.Before(state.project.Deadline) {
		return Pledge{}, ErrDeadlinePassed
	}
	current := state.pledges[userID]
	if deltaCents > 0 && current.AmountCents > int64(^uint64(0)>>1)-deltaCents {
		return Pledge{}, ErrInvalidInput
	}
	if deltaCents > 0 && totalPledged(state.pledges) > int64(^uint64(0)>>1)-deltaCents {
		return Pledge{}, ErrInvalidInput
	}
	next := current.AmountCents + deltaCents
	if next <= 0 {
		return Pledge{}, ErrInsufficientPledge
	}
	pledge := Pledge{UserID: userID, AmountCents: next, UpdatedAt: now}
	state.pledges[userID] = pledge
	state.replays[key] = operationRecord{fingerprint: fingerprint, pledge: pledge}
	return pledge, nil
}

func (s *Service) Withdraw(projectID, userID, requestID string) (Pledge, error) {
	projectID, userID, requestID = strings.TrimSpace(projectID), strings.TrimSpace(userID), strings.TrimSpace(requestID)
	if projectID == "" || userID == "" || requestID == "" {
		return Pledge{}, ErrInvalidInput
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	state, err := s.mutableProject(projectID)
	if err != nil {
		return Pledge{}, err
	}
	key := "withdraw\x00" + userID + "\x00" + requestID
	if prior, ok := state.replays[key]; ok {
		return prior.pledge, nil
	}
	now := s.clock.Now().UTC()
	if !now.Before(state.project.Deadline) {
		return Pledge{}, ErrDeadlinePassed
	}
	current, ok := state.pledges[userID]
	if !ok {
		return Pledge{}, ErrInsufficientPledge
	}
	result := Pledge{UserID: userID, AmountCents: 0, UpdatedAt: now}
	delete(state.pledges, userID)
	state.replays[key] = operationRecord{fingerprint: stringInt64(current.AmountCents), pledge: result}
	return result, nil
}

func (s *Service) Settle(projectID, requestID string) (Settlement, error) {
	projectID, requestID = strings.TrimSpace(projectID), strings.TrimSpace(requestID)
	if projectID == "" || requestID == "" {
		return Settlement{}, ErrInvalidInput
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	state, ok := s.projects[projectID]
	if !ok {
		return Settlement{}, ErrProjectNotFound
	}
	if state.project.Settlement != nil {
		return cloneSettlement(*state.project.Settlement), nil
	}
	now := s.clock.Now().UTC()
	if now.Before(state.project.Deadline) {
		return Settlement{}, ErrDeadlineNotReached
	}
	items := sortedCollection(state.pledges)
	var total int64
	for _, item := range items {
		if total > int64(^uint64(0)>>1)-item.AmountCents {
			return Settlement{}, ErrInvalidInput
		}
		total += item.AmountCents
	}
	settlement := Settlement{ProjectID: projectID, Status: StatusFailed, SettledAt: now}
	if total >= state.project.TargetCents {
		settlement.Status = StatusSucceeded
		settlement.TotalCents = total
		settlement.CollectionList = items
	}
	state.project.Status = settlement.Status
	state.project.TotalCents = total
	state.project.Settlement = &settlement
	return cloneSettlement(settlement), nil
}

func (s *Service) GetProject(projectID string) (Project, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	state, ok := s.projects[strings.TrimSpace(projectID)]
	if !ok {
		return Project{}, ErrProjectNotFound
	}
	return snapshot(state), nil
}

func (s *Service) mutableProject(projectID string) (*projectState, error) {
	state, ok := s.projects[projectID]
	if !ok {
		return nil, ErrProjectNotFound
	}
	if state.project.Status != StatusOpen {
		return nil, ErrProjectSettled
	}
	return state, nil
}

func snapshot(state *projectState) Project {
	result := state.project
	result.TotalCents = 0
	result.Pledges = make([]Pledge, 0, len(state.pledges))
	for _, pledge := range state.pledges {
		result.Pledges = append(result.Pledges, pledge)
		result.TotalCents += pledge.AmountCents
	}
	sort.Slice(result.Pledges, func(i, j int) bool { return result.Pledges[i].UserID < result.Pledges[j].UserID })
	if state.project.Settlement != nil {
		settlement := cloneSettlement(*state.project.Settlement)
		result.Settlement = &settlement
	}
	return result
}

func sortedCollection(pledges map[string]Pledge) []CollectionItem {
	items := make([]CollectionItem, 0, len(pledges))
	for _, pledge := range pledges {
		items = append(items, CollectionItem{UserID: pledge.UserID, AmountCents: pledge.AmountCents})
	}
	sort.Slice(items, func(i, j int) bool { return items[i].UserID < items[j].UserID })
	return items
}

func totalPledged(pledges map[string]Pledge) int64 {
	var total int64
	for _, pledge := range pledges {
		total += pledge.AmountCents
	}
	return total
}

func cloneSettlement(value Settlement) Settlement {
	value.CollectionList = append([]CollectionItem(nil), value.CollectionList...)
	return value
}

func stringInt64(value int64) string {
	return strconv.FormatInt(value, 10)
}
