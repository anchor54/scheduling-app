// The shapes the server sends. Days are 'YYYY-MM-DD' and times are minutes after
// midnight, both in the school's time zone, so the app never converts time zones.
export type Role = 'student' | 'teacher' | 'admin';
export type Person = { id: number; name: string };

export type School = {
  id: number; name: string; timezone: string; currency: string;
  monthlyFee: number; extraFee: number; classMin: number; studentCode?: string; teacherCode?: string;
};
export type User = {
  id: number; role: Role; name: string; email: string; phone: string; instrument: string; room: string; capacity: number;
};
export type Me = User & { school: School; today: string };
export type Session = { token: string; me: Me };
export type Invite = { school: string; role: 'student' | 'teacher'; instruments: string[] };

export type Status = 'booked' | 'attended' | 'missed' | 'cancelled' | 'unmarked';
export type Kind = 'weekly' | 'makeup' | 'extra' | 'demo';
export type Attendee = { bookingId: number; studentId: number; name: string; kind: Kind; status: Status };
export type ClassView = {
  id: number; bookingId?: number; day: string; start: number; length: number; teacher: Person; instrument: string;
  room: string; kind?: Kind; status: Status; started: boolean; attendees: Attendee[];
};

export type Credit = { id: number; reason: 'missed' | 'student_cancelled' | 'teacher_cancelled'; classDay: string; useBy: string };
export type WeekTime = { weekday: number; start: number };
export type Weekly = WeekTime & { from: string; teacher: Person; instrument: string };
export type Notice = { id: number; title: string; body: string };
export type Count = { total: number; left: number; attended: number; marked: number };
export type Invoice = { id: number; month: string; description: string; amount: number; dueDay: string; paidDay: string };

export type Home = { next: ClassView | null; credits: Credit[]; notices: Notice[]; weekly: Weekly | null; canDemo: boolean };
export type Month = { month: string; classes: ClassView[]; count: Count; credits: Credit[]; extraFee: number; invoices: Invoice[] };
export type TeacherCard = Person & { instrument: string; weekdays: number[]; weeklyTimes: WeekTime[]; current: boolean };
export type DayTimes = { day: string; teachers: { teacher: Person; own: boolean; starts: number[] }[] };

export type TeacherDay = { day: string; classes: ClassView[]; notices: Notice[] };
export type FreeDay = { day: string; starts: number[] };
export type Range = { weekday: number; start: number; end: number };
export type TimeOff = { id: number; day: string; start: number; end: number };
export type Availability = { hours: Range[]; repeatWeeks: number; until: string; timeOff: TimeOff[] };
export type Affected = {
  key: string; weekly?: WeekTime; day?: string; start: number; students: string[]; credits: number; weekOptions?: WeekTime[]; dayOptions?: FreeDay[];
};
export type SavedHours = { saved: boolean; affected: Affected[]; credits: number; moved: number };
export type DayTaught = { day: string; classes: number; minutes: number; start: number; end: number };
export type Hours = { month: string; classes: number; minutes: number; weeks: { from: string; to: string; classes: number; minutes: number; current: boolean }[] };

export type SchoolDay = { day: string; teachers: { teacher: Person; classes: ClassView[] }[] };
export type StudentRow = Person & {
  instrument: string; weekly: Weekly | null; next: string; count: Count; credits: number;
  payment: 'paid' | 'unpaid' | 'overdue' | 'none'; dueDay: string;
};
export type StudentDetail = StudentRow & {
  email: string; phone: string; creditList: Credit[]; extraFee: number; extras: number; upcoming: ClassView[]; past: ClassView[]; invoices: Invoice[];
};
export type TeacherRow = User & { students: number };
export type TeacherDetail = TeacherRow & { availability: Availability; hours: Hours; taken: ClassView[] };
