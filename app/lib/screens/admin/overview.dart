import 'package:flutter/material.dart';

import '../../api/models.dart';
import '../../state/session.dart';
import '../../theme.dart';
import '../../widgets/common.dart';

/// Ad-Overview: studio at a glance, plus the week's classes across teachers (F1-A-Schedules / Ad-Classes).
class OverviewScreen extends StatelessWidget {
  const OverviewScreen({super.key});

  @override
  Widget build(BuildContext context) => Scaffold(
        body: SafeArea(
          bottom: false,
          child: Loader<(Map<String, dynamic>, List<Booking>)>(
            load: () async {
              final api = context.api;
              final o = await api.get('/admin/overview') as Map<String, dynamic>;
              final now = DateTime.now();
              final classes = ((await api.get('/admin/classes', {
                'from': fmtYmd(now),
                'to': fmtYmd(now.add(const Duration(days: 7))),
              })) as List)
                  .map((e) => Booking.fromJson(e as Map<String, dynamic>))
                  .where((b) => b.status == 'confirmed' || b.status == 'pending')
                  .toList();
              return (o, classes);
            },
            builder: (context, data, reload) {
              final (o, classes) = data;
              return PageList(children: [
                Row(children: [
                  Expanded(child: Text('Studio', style: Studio.display(30))),
                  FilledButton.icon(
                    style: FilledButton.styleFrom(minimumSize: const Size(0, 44)),
                    onPressed: () async {
                      await Navigator.push(context, MaterialPageRoute(builder: (_) => const CreateClassScreen()));
                      await reload();
                    },
                    icon: const Icon(Icons.add),
                    label: const Text('Class'),
                  ),
                ]),
                const Gap(16),
                Row(children: [
                  Expanded(child: _Stat('${o['pending_approvals']}', 'pending approvals', Studio.coral)),
                  const Gap(),
                  Expanded(child: _Stat('${o['classes_today']}', 'classes today', Studio.lavender)),
                ]),
                const Gap(),
                Row(children: [
                  Expanded(child: _Stat('${o['students']}', 'students', Studio.mint)),
                  const Gap(),
                  Expanded(child: _Stat('${o['teachers']}', 'teachers', Studio.raised)),
                  const Gap(),
                  Expanded(child: _Stat('${o['paused']}', 'paused', Studio.coralTint, fg: Studio.coralText)),
                ]),
                const SectionTitle('Next 7 days'),
                if (classes.isEmpty) const Empty('No classes booked.'),
                for (final b in classes.take(40)) ...[
                  Panel(
                    child: Row(children: [
                      Container(width: 6, height: 36, decoration: BoxDecoration(color: kindColor(b.kind), borderRadius: BorderRadius.circular(3))),
                      const Gap(),
                      Expanded(
                        child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
                          Text('${b.studentName} with ${b.teacherName}', style: const TextStyle(fontWeight: FontWeight.w600)),
                          Text('${relativeDay(b.startsAt)} · ${fmtTime(b.startsAt)} · ${kindLabel(b.kind)}', style: const TextStyle(color: Studio.muted)),
                        ]),
                      ),
                      IconButton(
                        tooltip: 'Cancel class',
                        icon: const Icon(Icons.close, color: Studio.muted),
                        onPressed: () async {
                          if (!await confirm(context, 'Cancel this class?', "It won't count against anyone's limit.", ok: 'Cancel class')) return;
                          if (!context.mounted) return;
                          await runAction(context, () => context.api.post('/admin/classes/${b.id}/cancel'), success: 'Cancelled');
                          await reload();
                        },
                      ),
                    ]),
                  ),
                  const Gap(8),
                ],
              ]);
            },
          ),
        ),
      );
}

class _Stat extends StatelessWidget {
  const _Stat(this.value, this.label, this.color, {this.fg});
  final String value, label;
  final Color color;
  final Color? fg;

  @override
  Widget build(BuildContext context) {
    final c = fg ?? (color == Studio.raised ? Studio.cream : Studio.ink);
    return Panel(
      color: color,
      padding: const EdgeInsets.all(16),
      child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
        Text(value, style: Studio.display(32, weight: FontWeight.w800, color: c)),
        Text(label, style: TextStyle(color: c, fontSize: 13)),
      ]),
    );
  }
}

/// Ad-CreateClass: book a student into any teacher's slot directly.
class CreateClassScreen extends StatefulWidget {
  const CreateClassScreen({super.key});
  @override
  State<CreateClassScreen> createState() => _CreateClassScreenState();
}

class _CreateClassScreenState extends State<CreateClassScreen> {
  StudentSummary? _student;
  TeacherCard? _teacher;
  List<Slot> _slots = [];
  Slot? _slot;
  String _kind = 'weekly';

  Future<void> _pickTeacher(TeacherCard t) async {
    setState(() {
      _teacher = t;
      _slot = null;
      _slots = [];
    });
    final res = await context.api.get('/teachers/${t.id}/slots');
    if (!mounted) return;
    setState(() => _slots = (res as List).map((e) => Slot.fromJson(e as Map<String, dynamic>)).toList());
  }

  @override
  Widget build(BuildContext context) => Scaffold(
        appBar: AppBar(title: const Text('New class')),
        body: Loader<(List<StudentSummary>, List<TeacherCard>)>(
          load: () async {
            final api = context.api;
            final s = ((await api.get('/admin/students', {'status': 'active'})) as List)
                .map((e) => StudentSummary.fromJson(e as Map<String, dynamic>))
                .toList();
            final t = ((await api.get('/teachers')) as List).map((e) => TeacherCard.fromJson(e as Map<String, dynamic>)).toList();
            return (s, t);
          },
          builder: (context, data, _) {
            final (students, teachers) = data;
            return PageList(children: [
              const Text('Student', style: TextStyle(color: Studio.muted)),
              const Gap(8),
              Wrap(spacing: 8, runSpacing: 8, children: [
                for (final s in students)
                  ChoiceChip(
                    label: Text(s.user.name, style: TextStyle(color: _student?.user.id == s.user.id ? Studio.ink : Studio.cream)),
                    selected: _student?.user.id == s.user.id,
                    onSelected: (_) => setState(() => _student = s),
                  ),
              ]),
              const Gap(16),
              const Text('Kind', style: TextStyle(color: Studio.muted)),
              const Gap(8),
              Wrap(spacing: 8, children: [
                for (final k in ['weekly', 'makeup', 'demo', 'extra'])
                  ChoiceChip(
                    label: Text(kindLabel(k), style: TextStyle(color: _kind == k ? Studio.ink : Studio.cream)),
                    selected: _kind == k,
                    onSelected: (_) => setState(() => _kind = k),
                  ),
              ]),
              const Gap(16),
              const Text('Teacher', style: TextStyle(color: Studio.muted)),
              const Gap(8),
              Wrap(spacing: 8, runSpacing: 8, children: [
                for (final t in teachers)
                  ChoiceChip(
                    label: Text(t.name, style: TextStyle(color: _teacher?.id == t.id ? Studio.ink : Studio.cream)),
                    selected: _teacher?.id == t.id,
                    onSelected: (_) => _pickTeacher(t),
                  ),
              ]),
              const Gap(16),
              if (_teacher != null) SlotPicker(slots: _slots, selected: _slot, onChanged: (s) => setState(() => _slot = s)),
            ]);
          },
        ),
        bottomNavigationBar: SafeArea(
          child: Padding(
            padding: const EdgeInsets.all(20),
            child: FilledButton(
              onPressed: _student == null || _slot == null
                  ? null
                  : () async {
                      final ok = await runAction(
                          context, () => context.api.post('/admin/classes', {'student_id': _student!.user.id, 'slot_id': _slot!.id, 'kind': _kind}),
                          success: 'Class created');
                      if (ok && context.mounted) Navigator.pop(context);
                    },
              child: const Text('Create class'),
            ),
          ),
        ),
      );
}
