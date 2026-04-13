package task

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/teambition/rrule-go"

	taskdomain "example.com/taskservice/internal/domain/task"
)

type Service struct {
	repo Repository
	now  func() time.Time
}

func NewService(repo Repository) *Service {
	return &Service{
		repo: repo,
		now:  func() time.Time { return time.Now().UTC() },
	}
}

func (s *Service) Create(ctx context.Context, input CreateInput) (*taskdomain.Task, error) {
	normalized, err := s.validateCreateInput(input)
	if err != nil {
		return nil, err
	}

	now := s.now()

	// If no recurrence rule -> simple task
	if normalized.RecurrenceRule == nil || *normalized.RecurrenceRule == "" {
		model := &taskdomain.Task{
			Title:       normalized.Title,
			Description: normalized.Description,
			Status:      normalized.Status,
			CreatedAt:   now,
			UpdatedAt:   now,
		}
		return s.repo.Create(ctx, model)
	}

	// === Recurring task: create parent task (template) and generate children ===
	parentTask := &taskdomain.Task{
		Title:       normalized.Title,
		Description: normalized.Description,
		Status:      normalized.Status,
		CreatedAt:   now,
		UpdatedAt:   now,

		RecurrenceRule:           normalized.RecurrenceRule,
		RecurrenceEndDate:        normalized.RecurrenceEndDate,
		RecurrenceMaxOccurrences: normalized.RecurrenceMaxOccurrences,
		ParentTaskID:             nil, // parent has no parent
	}

	// Save parent first
	createdParent, err := s.repo.Create(ctx, parentTask)
	if err != nil {
		return nil, fmt.Errorf("failed to create recurring parent task: %w", err)
	}

	// Generate child tasks based on recurrence rule
	children, err := s.generateRecurringChildren(createdParent, now)
	if err != nil {
		// If generation fails, we still have the parent. Optionally delete parent?
		// For simplicity, return error and let caller decide.
		return nil, fmt.Errorf("failed to generate recurring instances: %w", err)
	}

	if len(children) > 0 {
		if _, err := s.repo.CreateMany(ctx, children); err != nil {
			return nil, fmt.Errorf("failed to save recurring instances: %w", err)
		}
	}

	return createdParent, nil
}

func (s *Service) generateRecurringChildren(parent *taskdomain.Task, now time.Time) ([]taskdomain.Task, error) {
	if parent.RecurrenceRule == nil || *parent.RecurrenceRule == "" {
		return nil, nil
	}
	ruleObj, err := rrule.StrToRRule(*parent.RecurrenceRule)
	if err != nil {
		return nil, fmt.Errorf("invalid recurrence rule: %w", err)
	}
	ruleObj.DTStart(now)

	var occurrences []time.Time

	if parent.RecurrenceEndDate != nil {
		occurrences = ruleObj.Between(now, *parent.RecurrenceEndDate, true)
	} else if parent.RecurrenceMaxOccurrences != nil {
		limit := *parent.RecurrenceMaxOccurrences
		occurrences = make([]time.Time, 0, limit)
		current := now
		for i := 0; i < limit; i++ {
			next := ruleObj.After(current, false)
			if next.IsZero() {
				break
			}
			occurrences = append(occurrences, next)
			current = next
		}
	} else {
		// default limit 100
		limit := 100
		occurrences = make([]time.Time, 0, limit)
		current := now
		for i := 0; i < limit; i++ {
			next := ruleObj.After(current, false)
			if next.IsZero() {
				break
			}
			occurrences = append(occurrences, next)
			current = next
		}
	}

	children := make([]taskdomain.Task, 0, len(occurrences))
	for _, occ := range occurrences {
		child := taskdomain.Task{
			Title:        parent.Title,
			Description:  parent.Description,
			Status:       taskdomain.StatusNew,
			CreatedAt:    occ,
			UpdatedAt:    occ,
			ParentTaskID: &parent.ID,
		}
		children = append(children, child)
	}
	return children, nil
}

func (s *Service) GetByID(ctx context.Context, id int64) (*taskdomain.Task, error) {
	if id <= 0 {
		return nil, fmt.Errorf("%w: id must be positive", ErrInvalidInput)
	}
	return s.repo.GetByID(ctx, id)
}

func (s *Service) Update(ctx context.Context, id int64, input UpdateInput) (*taskdomain.Task, error) {
	if id <= 0 {
		return nil, fmt.Errorf("%w: id must be positive", ErrInvalidInput)
	}

	existing, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}

	// If the task is a child (has parent) – allow update but ignore recurrence fields changes
	// If the task is a parent (has recurrence_rule) – allow update only if recurrence fields unchanged? Simpler: forbid updating recurrence fields for parents.
	if existing.ParentTaskID != nil {
		// child: ignore recurrence input, just update basic fields
		input.RecurrenceRule = nil
		input.RecurrenceEndDate = nil
		input.RecurrenceMaxOccurrences = nil
	} else if existing.RecurrenceRule != nil && *existing.RecurrenceRule != "" {
		// parent with recurrence: disallow changing recurrence settings (to keep consistency)
		if input.RecurrenceRule != nil && *input.RecurrenceRule != *existing.RecurrenceRule {
			return nil, fmt.Errorf("%w: cannot change recurrence rule of an existing recurring task", ErrInvalidInput)
		}
		if input.RecurrenceEndDate != nil && existing.RecurrenceEndDate != nil && !input.RecurrenceEndDate.Equal(*existing.RecurrenceEndDate) {
			return nil, fmt.Errorf("%w: cannot change recurrence end date of an existing recurring task", ErrInvalidInput)
		}
		if input.RecurrenceMaxOccurrences != nil && existing.RecurrenceMaxOccurrences != nil && *input.RecurrenceMaxOccurrences != *existing.RecurrenceMaxOccurrences {
			return nil, fmt.Errorf("%w: cannot change recurrence max occurrences of an existing recurring task", ErrInvalidInput)
		}
	}

	normalized, err := s.validateUpdateInput(input)
	if err != nil {
		return nil, err
	}

	model := &taskdomain.Task{
		ID:          id,
		Title:       normalized.Title,
		Description: normalized.Description,
		Status:      normalized.Status,
		UpdatedAt:   s.now(),

		RecurrenceRule:           normalized.RecurrenceRule,
		RecurrenceEndDate:        normalized.RecurrenceEndDate,
		RecurrenceMaxOccurrences: normalized.RecurrenceMaxOccurrences,
		ParentTaskID:             existing.ParentTaskID, // preserve parent link
	}
	return s.repo.Update(ctx, model)
}

func (s *Service) Delete(ctx context.Context, id int64) error {
	if id <= 0 {
		return fmt.Errorf("%w: id must be positive", ErrInvalidInput)
	}
	return s.repo.Delete(ctx, id)
}

func (s *Service) DeleteAll(ctx context.Context) error {
	return s.repo.DeleteAll(ctx)
}

func (s *Service) List(ctx context.Context) ([]taskdomain.Task, error) {
	return s.repo.List(ctx)
}

// Validation helpers
func (s *Service) validateCreateInput(input CreateInput) (CreateInput, error) {
	input.Title = strings.TrimSpace(input.Title)
	input.Description = strings.TrimSpace(input.Description)

	if input.Title == "" {
		return CreateInput{}, fmt.Errorf("%w: title is required", ErrInvalidInput)
	}
	if input.Status == "" {
		input.Status = taskdomain.StatusNew
	}
	if !input.Status.Valid() {
		return CreateInput{}, fmt.Errorf("%w: invalid status", ErrInvalidInput)
	}
	// recurrence rule: if present, must be parseable
	if input.RecurrenceRule != nil && *input.RecurrenceRule != "" {
		if _, err := rrule.StrToRRule(*input.RecurrenceRule); err != nil {
			return CreateInput{}, fmt.Errorf("%w: invalid recurrence_rule: %v", ErrInvalidInput, err)
		}
	}
	// if recurrence rule given, ensure that either end_date or max_occurrences is set (or both)
	if input.RecurrenceRule != nil && *input.RecurrenceRule != "" {
		if input.RecurrenceEndDate == nil && input.RecurrenceMaxOccurrences == nil {
			return CreateInput{}, fmt.Errorf("%w: for recurring task you must set recurrence_end_date or recurrence_max_occurrences", ErrInvalidInput)
		}
	}
	return input, nil
}

func (s *Service) validateUpdateInput(input UpdateInput) (UpdateInput, error) {
	input.Title = strings.TrimSpace(input.Title)
	input.Description = strings.TrimSpace(input.Description)

	if input.Title == "" {
		return UpdateInput{}, fmt.Errorf("%w: title is required", ErrInvalidInput)
	}
	if !input.Status.Valid() {
		return UpdateInput{}, fmt.Errorf("%w: invalid status", ErrInvalidInput)
	}
	if input.RecurrenceRule != nil && *input.RecurrenceRule != "" {
		if _, err := rrule.StrToRRule(*input.RecurrenceRule); err != nil {
			return UpdateInput{}, fmt.Errorf("%w: invalid recurrence_rule", ErrInvalidInput)
		}
	}
	return input, nil
}
