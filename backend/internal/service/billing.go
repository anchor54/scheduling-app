package service

import (
	"context"

	d "github.com/anchor54/scheduling-app/backend/internal/domain"
	"github.com/anchor54/scheduling-app/backend/internal/store"
)

type InvoiceInput struct {
	StudentID   int64  `json:"student_id"`
	Amount      int    `json:"amount"`
	Description string `json:"description"`
	DueDate     string `json:"due_date"`
}

// CreateInvoice is used by the admin for monthly fees and registration fees.
func (s *Service) CreateInvoice(ctx context.Context, in InvoiceInput) (d.Invoice, error) {
	if in.Amount <= 0 {
		return d.Invoice{}, d.Invalid("amount must be positive")
	}
	if _, err := s.parseDate(in.DueDate); err != nil {
		return d.Invoice{}, err
	}
	inv := d.Invoice{StudentID: in.StudentID, Amount: in.Amount, Description: in.Description, DueDate: in.DueDate, CreatedAt: s.now()}
	err := s.tx(ctx, func(tx store.Store) error {
		u, err := tx.GetUser(ctx, in.StudentID)
		if err != nil || u.Role != d.RoleStudent {
			return d.ErrNotFound
		}
		if err := tx.CreateInvoice(ctx, &inv); err != nil {
			return err
		}
		return s.notify(ctx, tx, u.ID, "fee", "Fee due "+in.DueDate, in.Description)
	})
	return inv, err
}

func (s *Service) Invoices(ctx context.Context, studentID int64) ([]d.Invoice, error) {
	return s.st.ListInvoices(ctx, store.InvoiceFilter{StudentID: studentID})
}

// PayInvoice marks an invoice paid. Wire a payment gateway in front of this; when the last
// overdue invoice is paid, a paused student is active again.
func (s *Service) PayInvoice(ctx context.Context, a Actor, invoiceID int64) (d.Invoice, error) {
	var inv d.Invoice
	err := s.tx(ctx, func(tx store.Store) error {
		var err error
		if inv, err = tx.GetInvoice(ctx, invoiceID); err != nil {
			return err
		}
		if a.Role == d.RoleStudent && inv.StudentID != a.ID {
			return d.ErrNotFound
		}
		if inv.PaidAt != nil {
			return nil
		}
		inv.PaidAt = ptr(s.now())
		if err := tx.UpdateInvoice(ctx, inv); err != nil {
			return err
		}
		overdue, err := tx.ListInvoices(ctx, store.InvoiceFilter{StudentID: inv.StudentID, Unpaid: true, DueBefore: s.today()})
		if err != nil {
			return err
		}
		u, err := tx.GetUser(ctx, inv.StudentID)
		if err != nil {
			return err
		}
		if len(overdue) == 0 && u.Status == d.StatusPaused {
			u.Status = d.StatusActive
			if err := tx.UpdateUser(ctx, u); err != nil {
				return err
			}
			if err := s.resumePlans(ctx, tx, u.ID); err != nil {
				return err
			}
			return s.notify(ctx, tx, u.ID, "unpaused", "You're all set", "Thanks — booking is open again")
		}
		return nil
	})
	return inv, err
}

// PauseOverdue pauses active students with an unpaid invoice past its due date. Run it daily.
// Classes already booked stay; nothing new can be booked until the fee is paid.
func (s *Service) PauseOverdue(ctx context.Context) (int, error) {
	overdue, err := s.st.ListInvoices(ctx, store.InvoiceFilter{Unpaid: true, DueBefore: s.today()})
	if err != nil {
		return 0, err
	}
	paused := map[int64]bool{}
	for _, inv := range overdue {
		if paused[inv.StudentID] {
			continue
		}
		u, err := s.st.GetUser(ctx, inv.StudentID)
		if err != nil {
			return len(paused), err
		}
		if u.Status != d.StatusActive {
			continue
		}
		if _, err := s.SetPaused(ctx, u.ID, true); err != nil {
			return len(paused), err
		}
		paused[u.ID] = true
	}
	return len(paused), nil
}
