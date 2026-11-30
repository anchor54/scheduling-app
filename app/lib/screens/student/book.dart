import 'package:flutter/material.dart';

import '../../api/client.dart';
import '../../api/models.dart';
import '../../state/session.dart';
import '../../theme.dart';
import '../../widgets/common.dart';
import '../onboarding/enrollment.dart';

/// F3-S-Book: one screen, three kinds of booking, each with its own approval rule.
class BookScreen extends StatelessWidget {
  const BookScreen({super.key});

  @override
  Widget build(BuildContext context) => Scaffold(
        appBar: AppBar(title: const Text('Book')),
        body: Loader<StudentHome>(
          load: () async => StudentHome.fromJson(await context.api.get('/student/home') as Map<String, dynamic>),
          builder: (context, h, _) => PageList(bottomPadding: 40, children: [
            BudgetMeter(used: h.budget.used, total: h.budget.total),
            const Gap(20),
            _Kind(
              color: Studio.lavender,
              title: 'Weekly classes',
              lines: const ['Spends a class each week', 'Teachers you took a demo with', 'Your teacher approves'],
              onTap: () => Navigator.push(context, MaterialPageRoute(builder: (_) => const WeeklyTeacherScreen())),
            ),
            const Gap(),
            _Kind(
              color: Studio.coral,
              title: 'Make-up',
              lines: const ['Spends a class', 'Any teacher with a free slot', 'That teacher agrees'],
              onTap: () => Navigator.push(context, MaterialPageRoute(builder: (_) => const MakeupMissedScreen())),
            ),
            const Gap(),
            _Kind(
              color: Studio.mint,
              title: 'Demo',
              lines: const ['Free', 'Any teacher, one demo each', 'Booked instantly'],
              onTap: () => Navigator.push(context, MaterialPageRoute(builder: (_) => const DemoTeacherScreen())),
            ),
          ]),
        ),
      );
}

class _Kind extends StatelessWidget {
  const _Kind({required this.color, required this.title, required this.lines, required this.onTap});
  final Color color;
  final String title;
  final List<String> lines;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) => Panel(
        color: color,
        padding: const EdgeInsets.all(20),
        onTap: onTap,
        child: Row(children: [
          Expanded(
            child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
              Text(title, style: Studio.display(22, color: Studio.ink)),
              const Gap(6),
              for (final l in lines) Text(l, style: const TextStyle(color: Studio.ink)),
            ]),
          ),
          const Icon(Icons.arrow_forward, color: Studio.ink),
        ]),
      );
}

Future<List<TeacherCard>> _teachers(Api api, String path) async =>
    ((await api.get(path)) as List).map((e) => TeacherCard.fromJson(e as Map<String, dynamic>)).toList();

Future<List<Slot>> _openSlots(Api api, int teacherId) async =>
    ((await api.get('/teachers/$teacherId/slots')) as List).map((e) => Slot.fromJson(e as Map<String, dynamic>)).toList();

class _TeacherList extends StatelessWidget {
  const _TeacherList({required this.teachers, required this.onPick, this.disabled = const {}, this.disabledLabel = ''});
  final List<TeacherCard> teachers;
  final ValueChanged<TeacherCard> onPick;
  final Set<int> disabled;
  final String disabledLabel;

  @override
  Widget build(BuildContext context) => Column(children: [
        for (final t in teachers) ...[
          Opacity(
            opacity: disabled.contains(t.id) ? 0.45 : 1,
            child: Panel(
              onTap: disabled.contains(t.id) ? null : () => onPick(t),
              child: Row(children: [
                CircleAvatar(backgroundColor: Studio.lavender, child: Text(t.name[0], style: const TextStyle(color: Studio.ink))),
                const Gap(),
                Expanded(
                  child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
                    Text(t.name, style: const TextStyle(fontWeight: FontWeight.w700)),
                    Text(t.profile.instruments.join(' · '), style: const TextStyle(color: Studio.muted)),
                  ]),
                ),
                Text(
                  disabled.contains(t.id) ? disabledLabel : (t.nextFree == null ? 'Full' : relativeDay(t.nextFree!)),
                  style: const TextStyle(color: Studio.mint, fontSize: 12),
                ),
              ]),
            ),
          ),
          const Gap(10),
        ],
      ]);
}

// ---------------- Weekly (F3-S-WTeacher → WPick → WReview → WSent) ----------------

class WeeklyTeacherScreen extends StatelessWidget {
  const WeeklyTeacherScreen({super.key});

  @override
  Widget build(BuildContext context) => Scaffold(
        appBar: AppBar(title: const Text('Weekly classes')),
        body: Loader<List<TeacherCard>>(
          load: () => _teachers(context.api, '/student/demo-teachers'),
          builder: (context, list, _) => PageList(children: [
            Text('Choose your teacher', style: Studio.display(26)),
            const Gap(6),
            const Text('Weekly classes are offered only with teachers you took a demo with.', style: TextStyle(color: Studio.muted)),
            const Gap(16),
            if (list.isEmpty) const Empty('Book a demo first, then come back here.'),
            _TeacherList(
              teachers: list,
              onPick: (t) => Navigator.push(context, MaterialPageRoute(builder: (_) => WeeklyPickScreen(teacher: t))),
            ),
          ]),
        ),
      );
}

class WeeklyPickScreen extends StatefulWidget {
  const WeeklyPickScreen({super.key, required this.teacher});
  final TeacherCard teacher;
  @override
  State<WeeklyPickScreen> createState() => _WeeklyPickScreenState();
}

class _WeeklyPickScreenState extends State<WeeklyPickScreen> {
  Set<PlanSlot> _picked = {};

  @override
  Widget build(BuildContext context) => Scaffold(
        appBar: AppBar(title: Text(widget.teacher.name)),
        body: Loader<List<Slot>>(
          load: () => _openSlots(context.api, widget.teacher.id),
          builder: (context, slots, _) => PageList(children: [
            Text('Pick your weekly times', style: Studio.display(26)),
            const Gap(6),
            const Text('Most students pick two a week. Full times are hidden.', style: TextStyle(color: Studio.muted)),
            const Gap(20),
            WeeklyGrid(options: weeklyTimes(slots), selected: _picked, onChanged: (s) => setState(() => _picked = s)),
          ]),
        ),
        bottomNavigationBar: SafeArea(
          child: Padding(
            padding: const EdgeInsets.all(20),
            child: FilledButton(
              onPressed: _picked.isEmpty
                  ? null
                  : () => Navigator.push(
                      context, MaterialPageRoute(builder: (_) => WeeklyReviewScreen(teacher: widget.teacher, pattern: _picked.toList()))),
              child: const Text('Review'),
            ),
          ),
        ),
      );
}

class WeeklyReviewScreen extends StatefulWidget {
  const WeeklyReviewScreen({super.key, required this.teacher, required this.pattern});
  final TeacherCard teacher;
  final List<PlanSlot> pattern;
  @override
  State<WeeklyReviewScreen> createState() => _WeeklyReviewScreenState();
}

class _WeeklyReviewScreenState extends State<WeeklyReviewScreen> {
  bool _busy = false;

  Map<String, dynamic> get _body => {'teacher_id': widget.teacher.id, 'pattern': widget.pattern.map((p) => p.toJson()).toList()};

  Future<void> _send() async {
    setState(() => _busy = true);
    final ok = await runAction(context, () => context.api.post('/student/plans', _body));
    if (!mounted) return;
    setState(() => _busy = false);
    if (ok) {
      Navigator.pushAndRemoveUntil(
        context,
        MaterialPageRoute(
          builder: (_) => const _Done(
            title: 'Request sent',
            body: 'Your teacher will accept or suggest another time. Your current classes stay until they reply.',
          ),
        ),
        (r) => r.isFirst,
      );
    }
  }

  @override
  Widget build(BuildContext context) => Scaffold(
        appBar: AppBar(title: const Text('Review')),
        body: Loader<PlanPreview>(
          load: () async => PlanPreview.fromJson(await context.api.post('/student/plans/preview', _body) as Map<String, dynamic>),
          builder: (context, pv, _) => PageList(children: [
            Text(widget.pattern.map((p) => p.label).join(' · '), style: Studio.display(24)),
            Text('with ${widget.teacher.name}', style: const TextStyle(color: Studio.muted)),
            const Gap(16),
            BudgetMeter(used: pv.budgetUsed - pv.scheduled, total: pv.budgetTotal, adding: pv.scheduled),
            const SectionTitle('This month'),
            for (final d in pv.dates)
              Padding(
                padding: const EdgeInsets.only(bottom: 8),
                child: Panel(
                  color: d.status == 'ok' ? Studio.lavender : Studio.card,
                  child: Row(children: [
                    Expanded(
                      child: Text(fmtDayTime(d.startsAt),
                          style: TextStyle(color: d.status == 'ok' ? Studio.ink : Studio.muted, fontWeight: FontWeight.w600)),
                    ),
                    Text(
                      const {'ok': 'Booked', 'over_budget': 'Skipped — over budget', 'full': 'Full', 'no_slot': 'Not offered'}[d.status] ?? d.status,
                      style: TextStyle(color: d.status == 'ok' ? Studio.ink : Studio.coralText, fontSize: 12),
                    ),
                  ]),
                ),
              ),
          ]),
        ),
        bottomNavigationBar: SafeArea(
          child: Padding(
            padding: const EdgeInsets.all(20),
            child: FilledButton(onPressed: _busy ? null : _send, child: Text(_busy ? 'Sending…' : 'Send to teacher')),
          ),
        ),
      );
}

// ---------------- Make-up (F3-S-MMissed → MPick → MSent) ----------------

class MakeupMissedScreen extends StatelessWidget {
  const MakeupMissedScreen({super.key});

  @override
  Widget build(BuildContext context) => Scaffold(
        appBar: AppBar(title: const Text('Make up a class')),
        body: Loader<List<Booking>>(
          load: () async {
            final h = await context.api.get('/student/history') as Map<String, dynamic>;
            final ids = (h['makeupable'] as List).map((e) => (e as num).toInt()).toSet();
            return (h['sessions'] as List)
                .map((e) => Booking.fromJson(e as Map<String, dynamic>))
                .where((b) => ids.contains(b.id))
                .toList();
          },
          builder: (context, list, _) => PageList(children: [
            Text('Which class?', style: Studio.display(26)),
            const Gap(6),
            const Text('Missed classes, and classes your teacher cancelled.', style: TextStyle(color: Studio.muted)),
            const Gap(16),
            if (list.isEmpty) const Empty('Nothing to make up — nice.'),
            for (final b in list) ...[
              ClassCard(
                booking: b,
                onTap: () => Navigator.push(context, MaterialPageRoute(builder: (_) => MakeupPickScreen(missed: b))),
              ),
              const Gap(10),
            ],
          ]),
        ),
      );
}

class MakeupPickScreen extends StatefulWidget {
  const MakeupPickScreen({super.key, required this.missed});
  final Booking missed;
  @override
  State<MakeupPickScreen> createState() => _MakeupPickScreenState();
}

class _MakeupPickScreenState extends State<MakeupPickScreen> {
  TeacherCard? _teacher;
  List<Slot> _slots = [];
  Slot? _slot;
  bool _busy = false;

  Future<void> _pick(TeacherCard t) async {
    setState(() {
      _teacher = t;
      _slot = null;
      _slots = [];
    });
    final s = await _openSlots(context.api, t.id);
    if (mounted) setState(() => _slots = s);
  }

  Future<void> _send({bool paid = false}) async {
    final api = context.api;
    setState(() => _busy = true);
    try {
      await api.post('/student/bookings/makeup', {'missed_booking_id': widget.missed.id, 'slot_id': _slot!.id, 'paid_extra': paid});
      if (!mounted) return;
      Navigator.pushAndRemoveUntil(
        context,
        MaterialPageRoute(
          builder: (_) => _Done(
            title: 'Seat held',
            body: '${fmtDayTime(_slot!.startsAt)} with ${_teacher!.name}. ${paid ? 'This is a paid extra class. ' : ''}'
                "We'll tell you when the teacher agrees.",
          ),
        ),
        (r) => r.isFirst,
      );
    } on ApiException catch (e) {
      if (!mounted) return;
      if (e.code == 'over_budget' && !paid) {
        final yes = await confirm(context, 'Over your monthly classes',
            'This month is used up. You can still book this make-up as a paid extra class.', ok: 'Book as paid extra');
        if (yes && mounted) return _send(paid: true);
      } else {
        ScaffoldMessenger.of(context).showSnackBar(SnackBar(content: Text(e.message)));
      }
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  @override
  Widget build(BuildContext context) => Scaffold(
        appBar: AppBar(title: const Text('Pick a make-up')),
        body: Loader<List<TeacherCard>>(
          load: () => _teachers(context.api, '/teachers'),
          builder: (context, teachers, _) => PageList(children: [
            Text('For ${fmtDayTime(widget.missed.startsAt)}', style: const TextStyle(color: Studio.muted)),
            const Gap(8),
            Text('Any teacher with a free slot', style: Studio.display(24)),
            const Gap(16),
            Wrap(spacing: 8, children: [
              for (final t in teachers)
                ChoiceChip(
                  label: Text(t.name, style: TextStyle(color: _teacher?.id == t.id ? Studio.ink : Studio.cream)),
                  selected: _teacher?.id == t.id,
                  onSelected: (_) => _pick(t),
                ),
            ]),
            const Gap(20),
            if (_teacher != null) SlotPicker(slots: _slots, selected: _slot, onChanged: (s) => setState(() => _slot = s)),
          ]),
        ),
        bottomNavigationBar: SafeArea(
          child: Padding(
            padding: const EdgeInsets.all(20),
            child: FilledButton(onPressed: _slot == null || _busy ? null : () => _send(), child: const Text('Request make-up')),
          ),
        ),
      );
}

// ---------------- Demo (F3-S-DTeacher → DPick → DBooked) ----------------

class DemoTeacherScreen extends StatelessWidget {
  const DemoTeacherScreen({super.key});

  @override
  Widget build(BuildContext context) => Scaffold(
        appBar: AppBar(title: const Text('Try a teacher')),
        body: Loader<(List<TeacherCard>, Set<int>)>(
          load: () async {
            final api = context.api;
            final all = await _teachers(api, '/teachers');
            final had = (await _teachers(api, '/student/demo-teachers')).map((t) => t.id).toSet();
            return (all, had);
          },
          builder: (context, data, _) => PageList(children: [
            Text('Book a free demo', style: Studio.display(26)),
            const Gap(6),
            const Text('One demo per teacher, booked instantly.', style: TextStyle(color: Studio.muted)),
            const Gap(16),
            _TeacherList(
              teachers: data.$1,
              disabled: data.$2,
              disabledLabel: 'Demo taken',
              onPick: (t) => Navigator.push(context, MaterialPageRoute(builder: (_) => DemoPickScreen(teacher: t))),
            ),
          ]),
        ),
      );
}

class DemoPickScreen extends StatefulWidget {
  const DemoPickScreen({super.key, required this.teacher});
  final TeacherCard teacher;
  @override
  State<DemoPickScreen> createState() => _DemoPickScreenState();
}

class _DemoPickScreenState extends State<DemoPickScreen> {
  Slot? _slot;
  bool _busy = false;

  Future<void> _book() async {
    setState(() => _busy = true);
    final ok = await runAction(context, () => context.api.post('/student/bookings/demo', {'slot_id': _slot!.id}));
    if (!mounted) return;
    setState(() => _busy = false);
    if (ok) {
      Navigator.pushAndRemoveUntil(
        context,
        MaterialPageRoute(
          builder: (_) => _Done(title: 'Demo booked', body: '${fmtDayTime(_slot!.startsAt)} with ${widget.teacher.name}. It\'s free.'),
        ),
        (r) => r.isFirst,
      );
    }
  }

  @override
  Widget build(BuildContext context) => Scaffold(
        appBar: AppBar(title: Text(widget.teacher.name)),
        body: Loader<List<Slot>>(
          load: () => _openSlots(context.api, widget.teacher.id),
          builder: (context, slots, _) => PageList(children: [
            SlotPicker(slots: slots, selected: _slot, onChanged: (s) => setState(() => _slot = s)),
          ]),
        ),
        bottomNavigationBar: SafeArea(
          child: Padding(
            padding: const EdgeInsets.all(20),
            child: FilledButton(onPressed: _slot == null || _busy ? null : _book, child: const Text('Book demo')),
          ),
        ),
      );
}

class _Done extends StatelessWidget {
  const _Done({required this.title, required this.body});
  final String title, body;

  @override
  Widget build(BuildContext context) => Scaffold(
        body: SafeArea(
          child: Padding(
            padding: const EdgeInsets.all(24),
            child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
              const Spacer(),
              const Icon(Icons.check_circle_rounded, size: 52, color: Studio.mint),
              const Gap(16),
              Text(title, style: Studio.display(32)),
              const Gap(8),
              Text(body, style: const TextStyle(color: Studio.text2, height: 1.5)),
              const Spacer(),
              FilledButton(onPressed: () => Navigator.of(context).popUntil((r) => r.isFirst), child: const Text('Done')),
            ]),
          ),
        ),
      );
}
