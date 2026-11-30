// Parses JSON captured from the real Go API (backend with SEED_DEMO=1) to keep the
// app's models in step with the server. Regenerate fixtures when the API changes.
import 'dart:convert';
import 'dart:io';

import 'package:flutter_test/flutter_test.dart';
import 'package:studio_scheduler/api/models.dart';

dynamic fixture(String name) => jsonDecode(File('test/fixtures/$name.json').readAsStringSync());

List<T> listOf<T>(String name, T Function(Map<String, dynamic>) f) =>
    (fixture(name) as List).map((e) => f(e as Map<String, dynamic>)).toList();

void main() {
  test('login and me', () {
    final login = fixture('login') as Map<String, dynamic>;
    expect(login['token'], isA<String>());
    final me = Me.fromJson(login['me'] as Map<String, dynamic>);
    expect(me.user.role, 'student');
    expect(me.student!.monthlyBudget, 8);
    final prospect = Me.fromJson(fixture('me_prospect') as Map<String, dynamic>);
    expect(prospect.user.status, 'prospect');
  });

  test('student home, history, bookings', () {
    final h = StudentHome.fromJson(fixture('student_home') as Map<String, dynamic>);
    expect(h.budget.total, 8);
    expect(h.nextClass, isNotNull);
    expect(h.tasks, isNotEmpty);
    final history = fixture('history') as Map<String, dynamic>;
    expect(history['makeupable'], isA<List>());
    final bookings = listOf('bookings', Booking.fromJson);
    expect(bookings.first.teacherName, isNotEmpty);
    expect(bookings.first.minutes, 45);
    final one = Booking.fromJson(fixture('booking') as Map<String, dynamic>);
    expect(one.kind, 'weekly');
  });

  test('catalog', () {
    final teachers = listOf('teachers', TeacherCard.fromJson);
    expect(teachers.map((t) => t.name), contains('Meera Iyer'));
    expect(teachers.first.profile.instruments, isNotEmpty);
    final slots = listOf('slots', Slot.fromJson);
    expect(slots.first.seatsLeft, greaterThan(0));
    expect(slots.first.bookings, isEmpty);
    expect((fixture('instruments') as List).length, 5);
  });

  test('plans, preview, allowance, move', () {
    final plans = listOf('plans', WeeklyPlan.fromJson);
    expect(plans.first.pattern.first.label, isNotEmpty);
    final pv = PlanPreview.fromJson(fixture('plan_preview') as Map<String, dynamic>);
    expect(pv.dates, isNotEmpty);
    expect(['ok', 'no_slot', 'full', 'over_budget'], contains(pv.dates.first.status));
    final a = Allowance.fromJson(fixture('allowance') as Map<String, dynamic>);
    expect(a.limit, 3);
    final move = fixture('move_result') as Map<String, dynamic>;
    final req = ChangeRequest.fromJson(move['request'] as Map<String, dynamic>);
    expect(req.kind, 'move');
    expect(Allowance.fromJson(move['allowance'] as Map<String, dynamic>).left, 2);
    expect(listOf('requests', ChangeRequest.fromJson).first.label, 'Reschedule');
  });

  test('notifications, tasks, materials, invoices, applications', () {
    expect(listOf('notifications', Notice.fromJson), isNotEmpty);
    expect(listOf('tasks', Task.fromJson).first.dueDate, isNotEmpty);
    expect(listOf('materials', StudyMaterial.fromJson).first.kind, 'score');
    final inv = listOf('invoices', Invoice.fromJson).first;
    expect(inv.rupees, '₹4000');
    expect(inv.paidAt, isNull);
    expect(listOf('applications', Application.fromJson).first.kind, 'enrollment');
  });

  test('teacher views', () {
    final today = fixture('teacher_today') as Map<String, dynamic>;
    expect(today['next_class'], isNotNull);
    Booking.fromJson(today['next_class'] as Map<String, dynamic>);
    (today['timeline'] as List).map((e) => Slot.fromJson(e as Map<String, dynamic>)).toList();
    final inbox = fixture('teacher_inbox') as Map<String, dynamic>;
    (inbox['requests'] as List).map((e) => ChangeRequest.fromJson(e as Map<String, dynamic>)).toList();
    (inbox['plans'] as List).map((e) => WeeklyPlan.fromJson(e as Map<String, dynamic>)).toList();
    final students = listOf('teacher_students', StudentSummary.fromJson);
    expect(students.first.user.name, 'Aarav Shah');
    final detail = StudentSummary.fromJson(fixture('student_detail') as Map<String, dynamic>);
    expect(detail.upcoming, isNotEmpty);
    expect(detail.plans, isNotEmpty);
    final slots = listOf('teacher_slots', Slot.fromJson);
    expect(slots.any((s) => s.bookings.isNotEmpty), isTrue);
    final dry = fixture('slot_edit_dry') as Map<String, dynamic>;
    expect(dry['applied'], isFalse);
    Allowance.fromJson(dry['allowance'] as Map<String, dynamic>);
    final pv = fixture('slots_preview') as Map<String, dynamic>;
    (pv['slots'] as List).map((e) => Slot.fromJson(e as Map<String, dynamic>)).toList();
    expect((fixture('teacher_month') as Map)['allowance'], isNotNull);
  });

  test('admin views', () {
    expect((fixture('admin_overview') as Map)['students'], 1);
    final q = fixture('admin_approvals') as Map<String, dynamic>;
    expect(q['applications'], isA<List>());
    expect(listOf('admin_students', StudentSummary.fromJson), isNotEmpty);
    final teachers = listOf('admin_teachers', TeacherCard.fromJson);
    expect(teachers.first.status, 'active');
    final s = Settings.fromJson(fixture('settings') as Map<String, dynamic>);
    expect(s.seatsPerSlot, 2);
    expect(Settings.fromJson(s.toJson()).changeLimit, s.changeLimit);
  });

  test('errors carry a code and message', () {
    final e = fixture('error_not_found') as Map<String, dynamic>;
    expect(e['error'], 'not_found');
    expect(e['message'], isA<String>());
  });

  test('weekday mapping matches Go (0 = Sunday)', () {
    expect(goWeekday(DateTime(2026, 12, 6)), 0); // Sunday
    expect(goWeekday(DateTime(2026, 12, 7)), 1); // Monday
    expect(const PlanSlot(1, '16:00').label, 'Mon 16:00');
  });
}
