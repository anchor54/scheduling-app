import 'package:flutter/material.dart';

import '../../api/models.dart';
import '../../state/session.dart';
import '../../theme.dart';
import '../../widgets/common.dart';
import '../student/tasks.dart';
import 'class_screen.dart';

/// T-Students: everyone with next class, classes used this month and missed count.
class StudentsScreen extends StatelessWidget {
  const StudentsScreen({super.key});

  @override
  Widget build(BuildContext context) => Scaffold(
        body: SafeArea(
          bottom: false,
          child: Loader<List<StudentSummary>>(
            load: () async =>
                ((await context.api.get('/teacher/students')) as List).map((e) => StudentSummary.fromJson(e as Map<String, dynamic>)).toList(),
            builder: (context, list, reload) => PageList(children: [
              Text('Students', style: Studio.display(30)),
              const Gap(16),
              if (list.isEmpty) const Empty('No students yet. Publish slots so they can book a trial.'),
              for (final s in list) ...[
                StudentRow(
                  summary: s,
                  onTap: () async {
                    await Navigator.push(context, MaterialPageRoute(builder: (_) => StudentDetailScreen(studentId: s.user.id)));
                    await reload();
                  },
                ),
                const Gap(8),
              ],
            ]),
          ),
        ),
      );
}

class StudentRow extends StatelessWidget {
  const StudentRow({super.key, required this.summary, this.onTap, this.trailing});
  final StudentSummary summary;
  final VoidCallback? onTap;
  final Widget? trailing;

  @override
  Widget build(BuildContext context) {
    final s = summary;
    return Panel(
      onTap: onTap,
      child: Row(children: [
        CircleAvatar(
          backgroundColor: s.user.status == 'paused' ? Studio.coral : Studio.lavender,
          child: Text(s.user.name[0], style: const TextStyle(color: Studio.ink, fontWeight: FontWeight.w700)),
        ),
        const Gap(),
        Expanded(
          child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
            Text(s.user.name, style: const TextStyle(fontWeight: FontWeight.w700)),
            Text(s.nextClass == null ? 'No upcoming class' : 'Next: ${fmtDayTime(s.nextClass!)}', style: const TextStyle(color: Studio.muted)),
          ]),
        ),
        trailing ??
            Column(crossAxisAlignment: CrossAxisAlignment.end, children: [
              Text('${s.budget.used}/${s.budget.total}', style: Studio.display(18)),
              if (s.missed > 0) Text('${s.missed} missed', style: const TextStyle(color: Studio.coralText, fontSize: 12)),
            ]),
      ]),
    );
  }
}

/// T-Student: usage, upcoming classes, this week's tasks; share material or assign a task.
class StudentDetailScreen extends StatelessWidget {
  const StudentDetailScreen({super.key, required this.studentId});
  final int studentId;

  @override
  Widget build(BuildContext context) => Scaffold(
        appBar: AppBar(),
        body: Loader<StudentSummary>(
          load: () async => StudentSummary.fromJson(await context.api.get('/students/$studentId') as Map<String, dynamic>),
          builder: (context, s, reload) => PageList(bottomPadding: 40, children: [
            Text(s.user.name, style: Studio.display(30)),
            Text([s.user.phone, s.profile.instrument, s.profile.experience].where((x) => x.isNotEmpty).join(' · '),
                style: const TextStyle(color: Studio.muted)),
            if (s.profile.guardianName.isNotEmpty)
              Text('Guardian: ${s.profile.guardianName} ${s.profile.guardianPhone}', style: const TextStyle(color: Studio.muted)),
            const Gap(16),
            BudgetMeter(used: s.budget.used, total: s.budget.total),
            const SectionTitle('Upcoming'),
            if (s.upcoming.isEmpty) const Empty('Nothing booked.'),
            for (final b in s.upcoming.take(6)) ...[
              ClassCard(
                booking: b,
                showStudent: true,
                onTap: () async {
                  await Navigator.push(context, MaterialPageRoute(builder: (_) => ClassScreen(bookingId: b.id)));
                  await reload();
                },
              ),
              const Gap(8),
            ],
            SectionTitle('Practice tasks',
                trailing: TextButton(
                  onPressed: () async {
                    await Navigator.push(context, MaterialPageRoute(builder: (_) => AssignTaskScreen(student: s.user)));
                    await reload();
                  },
                  child: const Text('Assign'),
                )),
            if (s.tasks.isEmpty) const Empty('No tasks.'),
            for (final t in s.tasks.reversed.take(8)) ...[TaskTile(task: t), const Gap(8)],
          ]),
        ),
      );
}

/// T-AssignTask: weekly practice plan for a student — tasks, attached material, due date.
class AssignTaskScreen extends StatefulWidget {
  const AssignTaskScreen({super.key, required this.student});
  final User student;
  @override
  State<AssignTaskScreen> createState() => _AssignTaskScreenState();
}

class _AssignTaskScreenState extends State<AssignTaskScreen> {
  final _rows = <(TextEditingController, TextEditingController)>[(TextEditingController(), TextEditingController())];
  DateTime _due = DateTime.now().add(const Duration(days: 7));
  int? _materialId;
  bool _busy = false;

  Future<void> _send() async {
    final tasks = [
      for (final (title, details) in _rows)
        if (title.text.trim().isNotEmpty)
          {
            'student_id': widget.student.id,
            'title': title.text.trim(),
            'details': details.text.trim(),
            'due_date': fmtYmd(_due),
            if (_materialId != null) 'material_id': _materialId,
          }
    ];
    if (tasks.isEmpty) return;
    setState(() => _busy = true);
    final ok = await runAction(context, () => context.api.post('/teacher/tasks', tasks), success: 'Tasks sent to ${widget.student.firstName}');
    if (!mounted) return;
    setState(() => _busy = false);
    if (ok) Navigator.pop(context);
  }

  @override
  Widget build(BuildContext context) => Scaffold(
        appBar: AppBar(title: Text('Tasks for ${widget.student.firstName}')),
        body: Loader<List<StudyMaterial>>(
          load: () async => ((await context.api.get('/materials')) as List).map((e) => StudyMaterial.fromJson(e as Map<String, dynamic>)).toList(),
          builder: (context, mats, _) => PageList(bottomPadding: 40, children: [
            for (var i = 0; i < _rows.length; i++) ...[
              TextField(controller: _rows[i].$1, decoration: InputDecoration(labelText: 'Task ${i + 1}')),
              const Gap(6),
              TextField(controller: _rows[i].$2, decoration: const InputDecoration(hintText: 'Details (tempo, bars, minutes a day)')),
              const Gap(16),
            ],
            TextButton.icon(
              onPressed: () => setState(() => _rows.add((TextEditingController(), TextEditingController()))),
              icon: const Icon(Icons.add),
              label: const Text('Add another task'),
            ),
            const Gap(8),
            Panel(
              onTap: () async {
                final d = await showDatePicker(
                    context: context, firstDate: DateTime.now(), lastDate: DateTime.now().add(const Duration(days: 90)), initialDate: _due);
                if (d != null) setState(() => _due = d);
              },
              child: Row(children: [
                const Expanded(child: Text('Due', style: TextStyle(color: Studio.muted))),
                Text(fmtDay(_due), style: const TextStyle(fontWeight: FontWeight.w600)),
              ]),
            ),
            const SectionTitle('Attach material'),
            Wrap(spacing: 8, runSpacing: 8, children: [
              ChoiceChip(
                label: Text('None', style: TextStyle(color: _materialId == null ? Studio.ink : Studio.cream)),
                selected: _materialId == null,
                onSelected: (_) => setState(() => _materialId = null),
              ),
              for (final m in mats)
                ChoiceChip(
                  label: Text(m.title, style: TextStyle(color: _materialId == m.id ? Studio.ink : Studio.cream)),
                  selected: _materialId == m.id,
                  onSelected: (_) => setState(() => _materialId = m.id),
                ),
            ]),
            const Gap(24),
            FilledButton(onPressed: _busy ? null : _send, child: const Text('Send to student')),
          ]),
        ),
      );
}
