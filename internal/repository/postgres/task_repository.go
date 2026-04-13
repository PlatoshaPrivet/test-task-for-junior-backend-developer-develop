package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	taskdomain "example.com/taskservice/internal/domain/task"
)

type Repository struct {
	pool *pgxpool.Pool
}

func New(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

// Create inserts a single task (used for both parent and child tasks)
func (r *Repository) Create(ctx context.Context, task *taskdomain.Task) (*taskdomain.Task, error) {
	const query = `
		INSERT INTO tasks (
			title, description, status, created_at, updated_at,
			recurrence_rule, recurrence_end_date, recurrence_max_occurrences, parent_task_id
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		RETURNING id, title, description, status, created_at, updated_at,
			recurrence_rule, recurrence_end_date, recurrence_max_occurrences, parent_task_id
	`

	row := r.pool.QueryRow(ctx, query,
		task.Title, task.Description, task.Status, task.CreatedAt, task.UpdatedAt,
		task.RecurrenceRule, task.RecurrenceEndDate, task.RecurrenceMaxOccurrences, task.ParentTaskID,
	)
	return scanTask(row)
}

// CreateMany inserts multiple tasks in a single transaction
func (r *Repository) CreateMany(ctx context.Context, tasks []taskdomain.Task) ([]taskdomain.Task, error) {
	if len(tasks) == 0 {
		return []taskdomain.Task{}, nil
	}

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	const query = `
		INSERT INTO tasks (
			title, description, status, created_at, updated_at,
			recurrence_rule, recurrence_end_date, recurrence_max_occurrences, parent_task_id
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		RETURNING id, title, description, status, created_at, updated_at,
			recurrence_rule, recurrence_end_date, recurrence_max_occurrences, parent_task_id
	`

	created := make([]taskdomain.Task, 0, len(tasks))
	for _, t := range tasks {
		row := tx.QueryRow(ctx, query,
			t.Title, t.Description, t.Status, t.CreatedAt, t.UpdatedAt,
			t.RecurrenceRule, t.RecurrenceEndDate, t.RecurrenceMaxOccurrences, t.ParentTaskID,
		)
		createdTask, err := scanTask(row)
		if err != nil {
			return nil, err
		}
		created = append(created, *createdTask)
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return created, nil
}

func (r *Repository) GetByID(ctx context.Context, id int64) (*taskdomain.Task, error) {
	const query = `
		SELECT id, title, description, status, created_at, updated_at,
			recurrence_rule, recurrence_end_date, recurrence_max_occurrences, parent_task_id
		FROM tasks
		WHERE id = $1
	`
	row := r.pool.QueryRow(ctx, query, id)
	task, err := scanTask(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, taskdomain.ErrNotFound
		}
		return nil, err
	}
	return task, nil
}

func (r *Repository) Update(ctx context.Context, task *taskdomain.Task) (*taskdomain.Task, error) {
	const query = `
		UPDATE tasks
		SET title = $1,
			description = $2,
			status = $3,
			updated_at = $4,
			recurrence_rule = $5,
			recurrence_end_date = $6,
			recurrence_max_occurrences = $7,
			parent_task_id = $8
		WHERE id = $9
		RETURNING id, title, description, status, created_at, updated_at,
			recurrence_rule, recurrence_end_date, recurrence_max_occurrences, parent_task_id
	`
	row := r.pool.QueryRow(ctx, query,
		task.Title, task.Description, task.Status, task.UpdatedAt,
		task.RecurrenceRule, task.RecurrenceEndDate, task.RecurrenceMaxOccurrences, task.ParentTaskID,
		task.ID,
	)
	updated, err := scanTask(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, taskdomain.ErrNotFound
		}
		return nil, err
	}
	return updated, nil
}

func (r *Repository) Delete(ctx context.Context, id int64) error {
	const query = `DELETE FROM tasks WHERE id = $1`
	result, err := r.pool.Exec(ctx, query, id)
	if err != nil {
		return err
	}
	if result.RowsAffected() == 0 {
		return taskdomain.ErrNotFound
	}
	return nil
}

func (r *Repository) DeleteAll(ctx context.Context) error {
	const query = `TRUNCATE TABLE tasks RESTART IDENTITY`
	_, err := r.pool.Exec(ctx, query)
	return err
}

// List returns all tasks (including children) – we may later filter parent only.
func (r *Repository) List(ctx context.Context) ([]taskdomain.Task, error) {
	const query = `
		SELECT id, title, description, status, created_at, updated_at,
			recurrence_rule, recurrence_end_date, recurrence_max_occurrences, parent_task_id
		FROM tasks
		ORDER BY id DESC
	`
	rows, err := r.pool.Query(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	tasks := make([]taskdomain.Task, 0)
	for rows.Next() {
		task, err := scanTask(rows)
		if err != nil {
			return nil, err
		}
		tasks = append(tasks, *task)
	}
	return tasks, rows.Err()
}

type taskScanner interface {
	Scan(dest ...any) error
}

func scanTask(scanner taskScanner) (*taskdomain.Task, error) {
	var (
		task   taskdomain.Task
		status string

		recurrenceRule           *string
		recurrenceEndDate        *time.Time
		recurrenceMaxOccurrences *int
		parentTaskID             *int64
	)

	err := scanner.Scan(
		&task.ID,
		&task.Title,
		&task.Description,
		&status,
		&task.CreatedAt,
		&task.UpdatedAt,
		&recurrenceRule,
		&recurrenceEndDate,
		&recurrenceMaxOccurrences,
		&parentTaskID,
	)
	if err != nil {
		return nil, err
	}

	task.Status = taskdomain.Status(status)
	task.RecurrenceRule = recurrenceRule
	task.RecurrenceEndDate = recurrenceEndDate
	task.RecurrenceMaxOccurrences = recurrenceMaxOccurrences
	task.ParentTaskID = parentTaskID

	return &task, nil
}
