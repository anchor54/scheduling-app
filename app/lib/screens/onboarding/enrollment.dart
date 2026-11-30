import 'package:flutter/material.dart';

import '../../api/models.dart';
import '../../state/session.dart';
import '../../theme.dart';
import '../../widgets/common.dart';
import '../auth/welcome.dart';

/// Weekly (weekday, time) pairs a teacher offers, derived from their open slots.
List<PlanSlot> weeklyTimes(List<Slot> slots) {
  final set = <PlanSlot>{};
  for (final s in slots) {
    final t = s.startsAt;
    set.add(PlanSlot(goWeekday(t), '${t.hour.toString().padLeft(2, '0')}:${t.minute.toString().padLeft(2, '0')}'));
  }
  final list = set.toList()
    ..sort((a, b) {
      // Monday first.
      final wa = (a.weekday + 6) % 7, wb = (b.weekday + 6) % 7;
      return wa != wb ? wa.compareTo(wb) : a.time.compareTo(b.time);
    });
  return list;
}

/// Grid of weekly times to tick (F1-S-Pick, F3-S-WPick, N-Enroll).
class WeeklyGrid extends StatelessWidget {
  const WeeklyGrid({super.key, required this.options, required this.selected, required this.onChanged, this.max});
  final List<PlanSlot> options;
  final Set<PlanSlot> selected;
  final ValueChanged<Set<PlanSlot>> onChanged;
  final int? max;

  @override
  Widget build(BuildContext context) {
    if (options.isEmpty) return const Empty('This teacher has no weekly times open.');
    final byDay = <int, List<PlanSlot>>{};
    for (final o in options) {
      byDay.putIfAbsent(o.weekday, () => []).add(o);
    }
    return Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
      for (final e in byDay.entries) ...[
        Text(weekdayNames[e.key], style: const TextStyle(color: Studio.muted, fontWeight: FontWeight.w600)),
        const Gap(8),
        Wrap(spacing: 8, runSpacing: 8, children: [
          for (final p in e.value)
            FilterChip(
              label: Text(p.time, style: TextStyle(color: selected.contains(p) ? Studio.ink : Studio.cream)),
              selected: selected.contains(p),
              onSelected: (on) {
                final next = {...selected};
                if (on) {
                  if (max != null && next.length >= max!) return;
                  next.add(p);
                } else {
                  next.remove(p);
                }
                onChanged(next);
              },
            ),
        ]),
        const Gap(16),
      ],
    ]);
  }
}

/// N-Enroll: teacher from your trials, regular days and time, classes per month, fee & policy.
class EnrollScreen extends StatefulWidget {
  const EnrollScreen({super.key});
  @override
  State<EnrollScreen> createState() => _EnrollScreenState();
}

class _EnrollScreenState extends State<EnrollScreen> {
  TeacherCard? _teacher;
  List<Slot> _slots = [];
  Set<PlanSlot> _pattern = {};
  int _perMonth = 8;
  bool _fee = false, _policy = false, _busy = false;

  Future<void> _pickTeacher(TeacherCard t) async {
    setState(() {
      _teacher = t;
      _pattern = {};
      _slots = [];
    });
    final res = await context.api.get('/teachers/${t.id}/slots');
    if (!mounted) return;
    setState(() => _slots = (res as List).map((e) => Slot.fromJson(e as Map<String, dynamic>)).toList());
  }

  Future<void> _submit() async {
    setState(() => _busy = true);
    final session = AppScope.read(context);
    final ok = await runAction(context, () async {
      await session.api.post('/student/enrollment', {
        'teacher_id': _teacher!.id,
        'pattern': _pattern.map((p) => p.toJson()).toList(),
        'classes_per_month': _perMonth,
        'agree_fee': _fee,
        'agree_policy': _policy,
      });
      await session.refresh();
    });
    if (!mounted) return;
    setState(() => _busy = false);
    if (ok) Navigator.of(context).popUntil((r) => r.isFirst);
  }

  @override
  Widget build(BuildContext context) => Scaffold(
        appBar: AppBar(title: const Text('Enrol')),
        body: Loader<List<TeacherCard>>(
          load: () async => ((await context.api.get('/student/demo-teachers')) as List)
              .map((e) => TeacherCard.fromJson(e as Map<String, dynamic>))
              .toList(),
          builder: (context, teachers, _) => PageList(bottomPadding: 40, children: [
            Text('Your teacher', style: Studio.display(24)),
            const Gap(8),
            const Text('Only teachers you had a trial with.', style: TextStyle(color: Studio.muted)),
            const Gap(12),
            if (teachers.isEmpty) const Empty('Take a trial first — then you can enrol with that teacher.'),
            Wrap(spacing: 8, children: [
              for (final t in teachers)
                ChoiceChip(
                  label: Text(t.name, style: TextStyle(color: _teacher?.id == t.id ? Studio.ink : Studio.cream)),
                  selected: _teacher?.id == t.id,
                  onSelected: (_) => _pickTeacher(t),
                ),
            ]),
            if (_teacher != null) ...[
              const SectionTitle('Regular weekly times'),
              WeeklyGrid(options: weeklyTimes(_slots), selected: _pattern, onChanged: (s) => setState(() => _pattern = s)),
            ],
            const SectionTitle('Classes per month'),
            Row(children: [
              IconButton.filledTonal(onPressed: _perMonth > 1 ? () => setState(() => _perMonth--) : null, icon: const Icon(Icons.remove)),
              Expanded(child: Center(child: Text('$_perMonth', style: Studio.display(40, weight: FontWeight.w800)))),
              IconButton.filledTonal(onPressed: _perMonth < 31 ? () => setState(() => _perMonth++) : null, icon: const Icon(Icons.add)),
            ]),
            const Gap(16),
            CheckboxListTile(
              contentPadding: EdgeInsets.zero,
              value: _fee,
              onChanged: (v) => setState(() => _fee = v ?? false),
              title: const Text('I agree to the monthly fee'),
            ),
            CheckboxListTile(
              contentPadding: EdgeInsets.zero,
              value: _policy,
              onChanged: (v) => setState(() => _policy = v ?? false),
              title: const Text('Cancel 24 hours ahead or the class still counts'),
            ),
            const Gap(16),
            FilledButton(
              onPressed: _busy || _teacher == null || _pattern.isEmpty || !_fee || !_policy ? null : _submit,
              child: Text(_busy ? 'Sending…' : 'Submit for approval'),
            ),
          ]),
        ),
      );
}

/// N-Pending: "Enrolment in review" with a step tracker, plus N-ActionNeeded.
class EnrollmentPendingScreen extends StatelessWidget {
  const EnrollmentPendingScreen({super.key});

  @override
  Widget build(BuildContext context) {
    final session = AppScope.of(context);
    return Scaffold(
      appBar: AppBar(actions: [TextButton(onPressed: session.logout, child: const Text('Sign out'))]),
      body: Loader<Application?>(
        load: () async {
          final apps = ((await context.api.get('/me/applications')) as List)
              .map((e) => Application.fromJson(e as Map<String, dynamic>))
              .where((a) => a.kind == 'enrollment')
              .toList();
          return apps.isEmpty ? null : apps.last;
        },
        builder: (context, app, reload) {
          final needsAction = app?.status == 'action_needed';
          return PageList(children: [
            Text('Enrolment in review', style: Studio.display(30)),
            const Gap(24),
            _Track('Trial taken', state: 2),
            _Track('Submitted', state: 2),
            _Track('Action needed', state: needsAction ? 1 : 0),
            _Track('Welcome & first class', state: 0),
            if (needsAction) ...[
              const Gap(16),
              Callout('The studio needs: ${app!.infoRequest}'),
              const Gap(12),
              RespondToStudio(appId: app!.id, onSent: reload),
            ] else ...[
              const Gap(16),
              const Text("We'll let you know as soon as the studio approves. Your first classes will appear on your schedule.",
                  style: TextStyle(color: Studio.text2)),
            ],
            const Gap(24),
            OutlinedButton(
              onPressed: () async {
                await session.refresh();
                await reload();
              },
              child: const Text('Check again'),
            ),
          ]);
        },
      ),
    );
  }
}

class _Track extends StatelessWidget {
  const _Track(this.label, {required this.state});
  final String label;
  final int state; // 0 todo, 1 current, 2 done

  @override
  Widget build(BuildContext context) => Padding(
        padding: const EdgeInsets.only(bottom: 14),
        child: Row(children: [
          Container(
            width: 28,
            height: 28,
            decoration: BoxDecoration(
              shape: BoxShape.circle,
              color: state == 2 ? Studio.mint : (state == 1 ? Studio.coral : Studio.raised),
            ),
            child: state == 2 ? const Icon(Icons.check, size: 16, color: Studio.ink) : null,
          ),
          const Gap(),
          Text(label, style: TextStyle(fontSize: 16, color: state == 0 ? Studio.muted : Studio.cream)),
        ]),
      );
}
