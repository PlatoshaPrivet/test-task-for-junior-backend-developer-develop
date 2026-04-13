package handlers

import (
	"time"

	taskdomain "example.com/taskservice/internal/domain/task"
)

type taskMutationDTO struct {
	Title       string            `json:"title"`
	Description string            `json:"description"`
	Status      taskdomain.Status `json:"status"`

	// recurrence fields (optional)
	RecurrenceRule           *string    `json:"recurrence_rule,omitempty"`
	RecurrenceEndDate        *time.Time `json:"recurrence_end_date,omitempty"`
	RecurrenceMaxOccurrences *int       `json:"recurrence_max_occurrences,omitempty"`
}

type taskDTO struct {
	ID          int64             `json:"id"`
	Title       string            `json:"title"`
	Description string            `json:"description"`
	Status      taskdomain.Status `json:"status"`
	CreatedAt   time.Time         `json:"created_at"`
	UpdatedAt   time.Time         `json:"updated_at"`

	RecurrenceRule           *string    `json:"recurrence_rule,omitempty"`
	RecurrenceEndDate        *time.Time `json:"recurrence_end_date,omitempty"`
	RecurrenceMaxOccurrences *int       `json:"recurrence_max_occurrences,omitempty"`
	ParentTaskID             *int64     `json:"parent_task_id,omitempty"`
}

func newTaskDTO(task *taskdomain.Task) taskDTO {
	return taskDTO{
		ID:          task.ID,
		Title:       task.Title,
		Description: task.Description,
		Status:      task.Status,
		CreatedAt:   task.CreatedAt,
		UpdatedAt:   task.UpdatedAt,

		RecurrenceRule:           task.RecurrenceRule,
		RecurrenceEndDate:        task.RecurrenceEndDate,
		RecurrenceMaxOccurrences: task.RecurrenceMaxOccurrences,
		ParentTaskID:             task.ParentTaskID,
	}
}
