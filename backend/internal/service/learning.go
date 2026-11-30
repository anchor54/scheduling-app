package service

import (
	"context"
	"slices"
	"strings"

	d "github.com/anchor54/scheduling-app/backend/internal/domain"
	"github.com/anchor54/scheduling-app/backend/internal/store"
)

// teaches reports whether the teacher has (or had) the student.
func (s *Service) teaches(ctx context.Context, tx store.Store, teacherID, studentID int64) (bool, error) {
	bs, err := tx.ListBookings(ctx, store.BookingFilter{TeacherID: teacherID, StudentID: studentID})
	return len(bs) > 0, err
}

type TaskInput struct {
	StudentID  int64  `json:"student_id"`
	Title      string `json:"title"`
	Details    string `json:"details"`
	DueDate    string `json:"due_date"`
	MaterialID *int64 `json:"material_id"`
}

// AssignTasks is T-AssignTask: one or more practice tasks for a student.
func (s *Service) AssignTasks(ctx context.Context, teacherID int64, in []TaskInput) ([]d.Task, error) {
	out := []d.Task{}
	err := s.tx(ctx, func(tx store.Store) error {
		for _, t := range in {
			if strings.TrimSpace(t.Title) == "" {
				return d.Invalid("every task needs a title")
			}
			if t.DueDate != "" {
				if _, err := s.parseDate(t.DueDate); err != nil {
					return err
				}
			}
			ok, err := s.teaches(ctx, tx, teacherID, t.StudentID)
			if err != nil {
				return err
			}
			if !ok {
				return d.ErrNotFound
			}
			if t.MaterialID != nil {
				m, err := tx.GetMaterial(ctx, *t.MaterialID)
				if err != nil || m.TeacherID != teacherID {
					return d.ErrNotFound
				}
				if !slices.Contains(m.SharedWith, t.StudentID) {
					m.SharedWith = append(m.SharedWith, t.StudentID)
					if err := tx.UpdateMaterial(ctx, m); err != nil {
						return err
					}
				}
			}
			task := d.Task{TeacherID: teacherID, StudentID: t.StudentID, Title: strings.TrimSpace(t.Title), Details: t.Details,
				DueDate: t.DueDate, MaterialID: t.MaterialID, CreatedAt: s.now()}
			if err := tx.CreateTask(ctx, &task); err != nil {
				return err
			}
			out = append(out, task)
		}
		if len(out) > 0 {
			return s.notify(ctx, tx, out[0].StudentID, "tasks", "New practice tasks", out[0].Title)
		}
		return nil
	})
	return out, err
}

func (s *Service) Tasks(ctx context.Context, a Actor, studentID int64) ([]d.Task, error) {
	f := store.TaskFilter{StudentID: studentID}
	switch a.Role {
	case d.RoleStudent:
		f = store.TaskFilter{StudentID: a.ID}
	case d.RoleTeacher:
		f.TeacherID = a.ID
	}
	return s.st.ListTasks(ctx, f)
}

func (s *Service) SetTaskDone(ctx context.Context, studentID, taskID int64, done bool) (d.Task, error) {
	var t d.Task
	err := s.tx(ctx, func(tx store.Store) error {
		var err error
		if t, err = tx.GetTask(ctx, taskID); err != nil || t.StudentID != studentID {
			return d.ErrNotFound
		}
		t.Done = done
		return tx.UpdateTask(ctx, t)
	})
	return t, err
}

type MaterialInput struct {
	Title      string  `json:"title"`
	Kind       string  `json:"kind"`
	URL        string  `json:"url"`
	SharedWith []int64 `json:"shared_with"`
}

// AddMaterial adds to the teacher's library (T-Materials). Files are uploaded elsewhere; this stores the link.
func (s *Service) AddMaterial(ctx context.Context, teacherID int64, in MaterialInput) (d.Material, error) {
	if strings.TrimSpace(in.Title) == "" || strings.TrimSpace(in.URL) == "" {
		return d.Material{}, d.Invalid("title and link are required")
	}
	switch in.Kind {
	case "score", "exercise", "assignment", "link":
	case "":
		in.Kind = "link"
	default:
		return d.Material{}, d.Invalid("kind must be score, exercise, assignment or link")
	}
	m := d.Material{TeacherID: teacherID, Title: strings.TrimSpace(in.Title), Kind: in.Kind, URL: in.URL, SharedWith: []int64{}, CreatedAt: s.now()}
	err := s.tx(ctx, func(tx store.Store) error {
		for _, id := range in.SharedWith {
			ok, err := s.teaches(ctx, tx, teacherID, id)
			if err != nil {
				return err
			}
			if !ok {
				return d.ErrNotFound
			}
			m.SharedWith = append(m.SharedWith, id)
		}
		return tx.CreateMaterial(ctx, &m)
	})
	return m, err
}

// ShareMaterial adds students to a material's audience.
func (s *Service) ShareMaterial(ctx context.Context, teacherID, materialID int64, studentIDs []int64) (d.Material, error) {
	var m d.Material
	err := s.tx(ctx, func(tx store.Store) error {
		var err error
		if m, err = tx.GetMaterial(ctx, materialID); err != nil || m.TeacherID != teacherID {
			return d.ErrNotFound
		}
		for _, id := range studentIDs {
			ok, err := s.teaches(ctx, tx, teacherID, id)
			if err != nil {
				return err
			}
			if !ok {
				return d.ErrNotFound
			}
			if !slices.Contains(m.SharedWith, id) {
				m.SharedWith = append(m.SharedWith, id)
				if err := s.notify(ctx, tx, id, "material", "New study material", m.Title); err != nil {
					return err
				}
			}
		}
		return tx.UpdateMaterial(ctx, m)
	})
	return m, err
}

func (s *Service) Materials(ctx context.Context, a Actor) ([]d.Material, error) {
	if a.Role == d.RoleStudent {
		return s.st.ListMaterials(ctx, store.MaterialFilter{SharedWith: a.ID})
	}
	return s.st.ListMaterials(ctx, store.MaterialFilter{TeacherID: a.ID})
}
