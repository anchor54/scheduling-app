// Package seed creates the first admin and optional demo data for local development.
package seed

import (
	"context"
	"errors"
	"fmt"
	"time"

	d "github.com/anchor54/scheduling-app/backend/internal/domain"
	"github.com/anchor54/scheduling-app/backend/internal/service"
	"github.com/anchor54/scheduling-app/backend/internal/store"
)

func EnsureAdmin(ctx context.Context, st store.Store, svc *service.Service, email, password string) error {
	if _, err := st.GetUserByLogin(ctx, email); err == nil {
		return nil
	} else if !errors.Is(err, d.ErrNotFound) {
		return err
	}
	_, err := svc.CreateAdmin(ctx, "Studio Admin", email, password)
	return err
}

// DemoPassword is the password of every demo account.
const DemoPassword = "password123"

// Demo loads two teachers with four weeks of slots, an enrolled student, and a new student.
// It does nothing if any teacher already exists.
//
//	admin@studio.test   meera@studio.test (Piano, Vocals)   arjun@studio.test (Guitar)
//	aarav@studio.test (enrolled with Meera)   neel@studio.test (new, no trial yet)
func Demo(ctx context.Context, st store.Store, svc *service.Service) error {
	teachers, err := st.ListUsers(ctx, store.UserFilter{Role: d.RoleTeacher})
	if err != nil || len(teachers) > 0 {
		return err
	}
	if err := EnsureAdmin(ctx, st, svc, "admin@studio.test", DemoPassword); err != nil {
		return err
	}
	adminSession, err := svc.Login(ctx, "admin@studio.test", DemoPassword)
	if err != nil {
		return err
	}
	_ = adminSession

	mkTeacher := func(name, email string, instruments, styles []string, bio string, years int) (int64, error) {
		sess, err := svc.Register(ctx, service.RegisterInput{Role: d.RoleTeacher, Name: name, Email: email, Password: DemoPassword,
			Instruments: instruments, Styles: styles, Bio: bio, YearsTeaching: years, Qualifications: "Trinity Grade 8"})
		if err != nil {
			return 0, err
		}
		apps, err := st.ListApplications(ctx, store.ApplicationFilter{UserID: sess.Me.User.ID})
		if err != nil || len(apps) == 0 {
			return 0, fmt.Errorf("teacher application missing: %w", err)
		}
		if _, err := svc.DecideApplication(ctx, apps[0].ID, "approve", ""); err != nil {
			return 0, err
		}
		return sess.Me.User.ID, nil
	}
	meera, err := mkTeacher("Meera Iyer", "meera@studio.test", []string{"Piano", "Vocals"}, []string{"Classical", "Pop"},
		"Concert pianist who loves teaching beginners. Lessons mix technique with pieces you choose.", 9)
	if err != nil {
		return err
	}
	arjun, err := mkTeacher("Arjun Rao", "arjun@studio.test", []string{"Guitar"}, []string{"Acoustic", "Rock"},
		"Session guitarist; teaches chords, rhythm and songwriting.", 6)
	if err != nil {
		return err
	}

	loc := svc.Location()
	today := svc.Now().In(loc)
	from := today.AddDate(0, 0, 1).Format("2006-01-02")
	until := today.AddDate(0, 0, 35).Format("2006-01-02")
	if _, err := svc.CreateSlots(ctx, meera, service.SlotRunInput{Weekdays: []int{1, 3, 6}, StartTime: "16:00", EndTime: "19:00", From: from, Until: until}); err != nil {
		return err
	}
	if _, err := svc.CreateSlots(ctx, arjun, service.SlotRunInput{Weekdays: []int{2, 4, 6}, StartTime: "10:00", EndTime: "13:00", From: from, Until: until}); err != nil {
		return err
	}

	// Aarav took a trial with Meera last week and is enrolled for two classes a week.
	aarav, err := svc.Register(ctx, service.RegisterInput{Role: d.RoleStudent, Name: "Aarav Shah", Email: "aarav@studio.test",
		Phone: "+919800000001", Password: DemoPassword, Instrument: "Piano", Experience: "Beginner",
		GuardianName: "Priya Shah", GuardianPhone: "+919800000002"})
	if err != nil {
		return err
	}
	past := time.Date(today.Year(), today.Month(), today.Day(), 16, 0, 0, 0, loc).AddDate(0, 0, -7)
	trialSlot := d.Slot{TeacherID: meera, StartsAt: past, EndsAt: past.Add(45 * time.Minute), Seats: 2, Status: d.SlotOpen}
	if err := st.CreateSlot(ctx, &trialSlot); err != nil {
		return err
	}
	if err := st.CreateBooking(ctx, &d.Booking{SlotID: trialSlot.ID, StudentID: aarav.Me.User.ID, TeacherID: meera,
		StartsAt: trialSlot.StartsAt, EndsAt: trialSlot.EndsAt, Kind: d.KindDemo, Status: d.BookingAttended, CreatedAt: past}); err != nil {
		return err
	}
	app, err := svc.SubmitEnrollment(ctx, aarav.Me.User.ID, service.EnrollInput{TeacherID: meera,
		Pattern: []d.PlanSlot{{Weekday: 1, Time: "16:00"}, {Weekday: 3, Time: "16:00"}}, ClassesPerMonth: 8, AgreeFee: true, AgreePolicy: true})
	if err != nil {
		return err
	}
	if _, err := svc.DecideApplication(ctx, app.ID, "approve", ""); err != nil {
		return err
	}
	if _, err := svc.AssignTasks(ctx, meera, []service.TaskInput{
		{StudentID: aarav.Me.User.ID, Title: "C major scale, hands together", Details: "10 minutes a day at 80 bpm", DueDate: today.AddDate(0, 0, 6).Format("2006-01-02")},
		{StudentID: aarav.Me.User.ID, Title: "Minuet in G — bars 1–8", DueDate: today.AddDate(0, 0, 6).Format("2006-01-02")},
	}); err != nil {
		return err
	}

	_, err = svc.Register(ctx, service.RegisterInput{Role: d.RoleStudent, Name: "Neel Kapoor", Email: "neel@studio.test",
		Password: DemoPassword, Instrument: "Guitar", Experience: "Some self-taught chords"})
	return err
}
