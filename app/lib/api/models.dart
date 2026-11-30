// Typed views of the API's JSON. Field names follow backend/internal/domain.

DateTime _dt(dynamic v) => DateTime.parse(v as String).toLocal();
DateTime? _dtOrNull(dynamic v) => v == null ? null : _dt(v);
int? _intOrNull(dynamic v) => v == null ? null : (v as num).toInt();
List<T> _list<T>(dynamic v, T Function(Map<String, dynamic>) f) =>
    v == null ? <T>[] : (v as List).map((e) => f(e as Map<String, dynamic>)).toList();
List<String> _strings(dynamic v) => v == null ? <String>[] : (v as List).map((e) => e.toString()).toList();

/// Go weekdays are 0 = Sunday … 6 = Saturday; Dart's are 1 = Monday … 7 = Sunday.
int goWeekday(DateTime d) => d.weekday % 7;
const weekdayNames = ['Sun', 'Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat'];

class User {
  User.fromJson(Map<String, dynamic> j)
      : id = j['id'] as int,
        role = j['role'] as String,
        name = j['name'] as String,
        email = (j['email'] ?? '') as String,
        phone = (j['phone'] ?? '') as String,
        status = j['status'] as String;
  final int id;
  final String role, name, email, phone, status;

  String get firstName => name.split(' ').first;
}

class StudentProfile {
  StudentProfile.fromJson(Map<String, dynamic> j)
      : instrument = (j['instrument'] ?? '') as String,
        experience = (j['experience'] ?? '') as String,
        address = (j['address'] ?? '') as String,
        guardianName = (j['guardian_name'] ?? '') as String,
        guardianPhone = (j['guardian_phone'] ?? '') as String,
        guardianEmail = (j['guardian_email'] ?? '') as String,
        monthlyBudget = (j['monthly_budget'] ?? 0) as int,
        teacherId = _intOrNull(j['teacher_id']);
  final String instrument, experience, address, guardianName, guardianPhone, guardianEmail;
  final int monthlyBudget;
  final int? teacherId;
}

class TeacherProfile {
  TeacherProfile.fromJson(Map<String, dynamic> j)
      : instruments = _strings(j['instruments']),
        styles = _strings(j['styles']),
        bio = (j['bio'] ?? '') as String,
        yearsTeaching = (j['years_teaching'] ?? 0) as int,
        lessonMinutes = (j['lesson_minutes'] ?? 45) as int,
        qualifications = (j['qualifications'] ?? '') as String;
  final List<String> instruments, styles;
  final String bio, qualifications;
  final int yearsTeaching, lessonMinutes;
}

class Me {
  Me.fromJson(Map<String, dynamic> j)
      : user = User.fromJson(j['user'] as Map<String, dynamic>),
        student = j['student'] == null ? null : StudentProfile.fromJson(j['student'] as Map<String, dynamic>),
        teacher = j['teacher'] == null ? null : TeacherProfile.fromJson(j['teacher'] as Map<String, dynamic>);
  final User user;
  final StudentProfile? student;
  final TeacherProfile? teacher;
}

class Booking {
  Booking.fromJson(Map<String, dynamic> j)
      : id = j['id'] as int,
        slotId = j['slot_id'] as int,
        studentId = j['student_id'] as int,
        teacherId = j['teacher_id'] as int,
        startsAt = _dt(j['starts_at']),
        endsAt = _dt(j['ends_at']),
        kind = j['kind'] as String,
        status = j['status'] as String,
        countsToBudget = (j['counts_to_budget'] ?? false) as bool,
        paidExtra = (j['paid_extra'] ?? false) as bool,
        makeupFor = _intOrNull(j['makeup_for']),
        note = (j['note'] ?? '') as String,
        studentName = (j['student_name'] ?? '') as String,
        teacherName = (j['teacher_name'] ?? '') as String;
  final int id, slotId, studentId, teacherId;
  final DateTime startsAt, endsAt;
  final String kind, status, note, studentName, teacherName;
  final bool countsToBudget, paidExtra;
  final int? makeupFor;

  int get minutes => endsAt.difference(startsAt).inMinutes;
  bool get upcoming => startsAt.isAfter(DateTime.now());
}

class Slot {
  Slot.fromJson(Map<String, dynamic> j)
      : id = j['id'] as int,
        teacherId = j['teacher_id'] as int,
        startsAt = _dt(j['starts_at']),
        endsAt = _dt(j['ends_at']),
        seats = (j['seats'] ?? 0) as int,
        seriesId = (j['series_id'] ?? '') as String,
        status = (j['status'] ?? 'open') as String,
        seatsLeft = (j['seats_left'] ?? 0) as int,
        bookings = _list(j['bookings'], Booking.fromJson);
  final int id, teacherId, seats, seatsLeft;
  final DateTime startsAt, endsAt;
  final String seriesId, status;
  final List<Booking> bookings;
}

class PlanSlot {
  const PlanSlot(this.weekday, this.time);
  PlanSlot.fromJson(Map<String, dynamic> j)
      : weekday = j['weekday'] as int,
        time = j['time'] as String;
  final int weekday;
  final String time;

  Map<String, dynamic> toJson() => {'weekday': weekday, 'time': time};
  String get label => '${weekdayNames[weekday]} $time';

  @override
  bool operator ==(Object other) => other is PlanSlot && other.weekday == weekday && other.time == time;
  @override
  int get hashCode => Object.hash(weekday, time);
}

class WeeklyPlan {
  WeeklyPlan.fromJson(Map<String, dynamic> j)
      : id = j['id'] as int,
        studentId = j['student_id'] as int,
        teacherId = j['teacher_id'] as int,
        pattern = _list(j['pattern'], PlanSlot.fromJson),
        suggested = _list(j['suggested'], PlanSlot.fromJson),
        startDate = j['start_date'] as String,
        status = j['status'] as String;
  final int id, studentId, teacherId;
  final List<PlanSlot> pattern, suggested;
  final String startDate, status;
}

class PlanDate {
  PlanDate.fromJson(Map<String, dynamic> j)
      : startsAt = _dt(j['starts_at']),
        slotId = _intOrNull(j['slot_id']),
        status = j['status'] as String;
  final DateTime startsAt;
  final int? slotId;
  final String status; // ok | no_slot | full | over_budget
}

class PlanPreview {
  PlanPreview.fromJson(Map<String, dynamic> j)
      : dates = _list(j['dates'], PlanDate.fromJson),
        budgetUsed = j['budget_used'] as int,
        budgetTotal = j['budget_total'] as int,
        scheduled = j['scheduled'] as int;
  final List<PlanDate> dates;
  final int budgetUsed, budgetTotal, scheduled;
}

class ChangeRequest {
  ChangeRequest.fromJson(Map<String, dynamic> j)
      : id = j['id'] as int,
        kind = j['kind'] as String,
        status = j['status'] as String,
        requesterId = j['requester_id'] as int,
        approverRole = j['approver_role'] as String,
        bookingId = _intOrNull(j['booking_id']),
        slotId = _intOrNull(j['slot_id']),
        targetSlotId = _intOrNull(j['target_slot_id']),
        payload = (j['payload'] as Map<String, dynamic>?) ?? {},
        createdAt = _dt(j['created_at']);
  final int id, requesterId;
  final String kind, status, approverRole;
  final int? bookingId, slotId, targetSlotId;
  final Map<String, dynamic> payload;
  final DateTime createdAt;

  String get label => const {
        'move': 'Reschedule',
        'cancel': 'Cancellation',
        'slot_edit': 'Slot change',
        'slot_cancel': 'Slot cancellation',
      }[kind] ??
      kind;
}

class Application {
  Application.fromJson(Map<String, dynamic> j)
      : id = j['id'] as int,
        kind = j['kind'] as String,
        userId = j['user_id'] as int,
        status = j['status'] as String,
        payload = (j['payload'] as Map<String, dynamic>?) ?? {},
        infoRequest = (j['info_request'] ?? '') as String,
        response = (j['response'] ?? '') as String,
        createdAt = _dt(j['created_at']),
        user = j['user'] == null ? null : User.fromJson(j['user'] as Map<String, dynamic>);
  final int id, userId;
  final String kind, status, infoRequest, response;
  final Map<String, dynamic> payload;
  final DateTime createdAt;
  final User? user;

  String get label => const {
        'enrollment': 'Enrolment',
        'teacher': 'Teacher application',
        'withdrawal': 'Leaving the studio',
        'waitlist': 'Waitlist',
      }[kind] ??
      kind;
}

class Task {
  Task.fromJson(Map<String, dynamic> j)
      : id = j['id'] as int,
        teacherId = j['teacher_id'] as int,
        studentId = j['student_id'] as int,
        title = j['title'] as String,
        details = (j['details'] ?? '') as String,
        dueDate = (j['due_date'] ?? '') as String,
        materialId = _intOrNull(j['material_id']),
        done = (j['done'] ?? false) as bool;
  final int id, teacherId, studentId;
  final String title, details, dueDate;
  final int? materialId;
  final bool done;
}

class StudyMaterial {
  StudyMaterial.fromJson(Map<String, dynamic> j)
      : id = j['id'] as int,
        title = j['title'] as String,
        kind = j['kind'] as String,
        url = j['url'] as String,
        sharedWith = (j['shared_with'] as List? ?? const []).map((e) => (e as num).toInt()).toList();
  final int id;
  final String title, kind, url;
  final List<int> sharedWith;
}

class Notice {
  Notice.fromJson(Map<String, dynamic> j)
      : id = j['id'] as int,
        kind = j['kind'] as String,
        title = j['title'] as String,
        body = (j['body'] ?? '') as String,
        read = j['read_at'] != null,
        createdAt = _dt(j['created_at']);
  final int id;
  final String kind, title, body;
  final bool read;
  final DateTime createdAt;
}

class Invoice {
  Invoice.fromJson(Map<String, dynamic> j)
      : id = j['id'] as int,
        studentId = j['student_id'] as int,
        amount = j['amount'] as int,
        description = (j['description'] ?? '') as String,
        dueDate = j['due_date'] as String,
        paidAt = _dtOrNull(j['paid_at']);
  final int id, studentId, amount;
  final String description, dueDate;
  final DateTime? paidAt;

  String get rupees => '₹${(amount / 100).toStringAsFixed(amount % 100 == 0 ? 0 : 2)}';
}

class Budget {
  Budget.fromJson(Map<String, dynamic> j)
      : used = j['used'] as int,
        total = j['total'] as int;
  final int used, total;
  int get left => (total - used).clamp(0, total);
}

class Allowance {
  Allowance.fromJson(Map<String, dynamic> j)
      : limit = j['limit'] as int,
        used = j['used'] as int,
        left = j['left'] as int;
  final int limit, used, left;
}

class TeacherCard {
  TeacherCard.fromJson(Map<String, dynamic> j)
      : id = j['id'] as int,
        name = j['name'] as String,
        profile = TeacherProfile.fromJson(j['profile'] as Map<String, dynamic>),
        nextFree = _dtOrNull(j['next_free']),
        status = (j['status'] ?? 'active') as String,
        students = (j['students'] ?? 0) as int;
  final int id, students;
  final String name, status;
  final TeacherProfile profile;
  final DateTime? nextFree;
}

class StudentHome {
  StudentHome.fromJson(Map<String, dynamic> j)
      : name = j['name'] as String,
        paused = j['paused'] as bool,
        budget = Budget.fromJson(j['budget'] as Map<String, dynamic>),
        nextClass = j['next_class'] == null ? null : Booking.fromJson(j['next_class'] as Map<String, dynamic>),
        upcoming = _list(j['upcoming'], Booking.fromJson),
        tasks = _list(j['tasks'], Task.fromJson),
        unpaid = _list(j['unpaid_invoices'], Invoice.fromJson),
        unread = (j['unread_notifications'] ?? 0) as int;
  final String name;
  final bool paused;
  final Budget budget;
  final Booking? nextClass;
  final List<Booking> upcoming;
  final List<Task> tasks;
  final List<Invoice> unpaid;
  final int unread;
}

class StudentSummary {
  StudentSummary.fromJson(Map<String, dynamic> j)
      : user = User.fromJson(j['user'] as Map<String, dynamic>),
        profile = StudentProfile.fromJson(j['profile'] as Map<String, dynamic>),
        nextClass = _dtOrNull(j['next_class']),
        budget = Budget.fromJson(j['budget'] as Map<String, dynamic>),
        missed = (j['missed'] ?? 0) as int,
        upcoming = _list(j['upcoming'], Booking.fromJson),
        tasks = _list(j['tasks'], Task.fromJson),
        plans = _list(j['plans'], WeeklyPlan.fromJson),
        invoices = _list(j['invoices'], Invoice.fromJson);
  final User user;
  final StudentProfile profile;
  final DateTime? nextClass;
  final Budget budget;
  final int missed;
  // Only filled on the detail endpoint.
  final List<Booking> upcoming;
  final List<Task> tasks;
  final List<WeeklyPlan> plans;
  final List<Invoice> invoices;
}

class Settings {
  Settings.fromJson(Map<String, dynamic> j)
      : seatsPerSlot = j['seats_per_slot'] as int,
        changeLimit = j['change_limit'] as int,
        defaultBudget = j['default_budget'] as int,
        cancelNoticeHours = j['cancel_notice_hours'] as int,
        trialMinutes = j['trial_minutes'] as int,
        trialFee = j['trial_fee'] as int,
        extraClassFee = j['extra_class_fee'] as int;
  int seatsPerSlot, changeLimit, defaultBudget, cancelNoticeHours, trialMinutes, trialFee, extraClassFee;

  Map<String, dynamic> toJson() => {
        'seats_per_slot': seatsPerSlot,
        'change_limit': changeLimit,
        'default_budget': defaultBudget,
        'cancel_notice_hours': cancelNoticeHours,
        'trial_minutes': trialMinutes,
        'trial_fee': trialFee,
        'extra_class_fee': extraClassFee,
      };
}
