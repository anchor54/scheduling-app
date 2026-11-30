import 'package:flutter/material.dart';

import '../../api/models.dart';
import '../../state/session.dart';
import '../../theme.dart';
import '../../widgets/common.dart';
import '../teacher/calendar.dart';
import '../teacher/students.dart';

/// Ad-Students and Ad-Teachers.
class PeopleScreen extends StatefulWidget {
  const PeopleScreen({super.key});
  @override
  State<PeopleScreen> createState() => _PeopleScreenState();
}

class _PeopleScreenState extends State<PeopleScreen> {
  bool _teachers = false;
  String _status = 'active,paused';

  @override
  Widget build(BuildContext context) => Scaffold(
        body: SafeArea(
          bottom: false,
          child: Column(children: [
            Padding(
              padding: const EdgeInsets.fromLTRB(20, 8, 20, 0),
              child: Row(children: [
                Expanded(child: Text('People', style: Studio.display(30))),
                SegmentedButton<bool>(
                  segments: const [ButtonSegment(value: false, label: Text('Students')), ButtonSegment(value: true, label: Text('Teachers'))],
                  selected: {_teachers},
                  showSelectedIcon: false,
                  onSelectionChanged: (s) => setState(() => _teachers = s.first),
                ),
              ]),
            ),
            if (!_teachers)
              SizedBox(
                height: 52,
                child: ListView(scrollDirection: Axis.horizontal, padding: const EdgeInsets.fromLTRB(20, 8, 20, 0), children: [
                  for (final (label, value) in const [
                    ('Enrolled', 'active,paused'),
                    ('Paused', 'paused'),
                    ('New', 'prospect,pending'),
                    ('Left', 'withdrawn'),
                  ])
                    Padding(
                      padding: const EdgeInsets.only(right: 8),
                      child: ChoiceChip(
                        label: Text(label, style: TextStyle(color: _status == value ? Studio.ink : Studio.cream)),
                        selected: _status == value,
                        onSelected: (_) => setState(() => _status = value),
                      ),
                    ),
                ]),
              ),
            Expanded(child: _teachers ? const _TeacherList() : _StudentList(key: ValueKey(_status), status: _status)),
          ]),
        ),
      );
}

class _StudentList extends StatelessWidget {
  const _StudentList({super.key, required this.status});
  final String status;

  @override
  Widget build(BuildContext context) => Loader<List<StudentSummary>>(
        load: () async => ((await context.api.get('/admin/students', {'status': status})) as List)
            .map((e) => StudentSummary.fromJson(e as Map<String, dynamic>))
            .toList(),
        builder: (context, list, reload) => PageList(children: [
          if (list.isEmpty) const Empty('No one here.'),
          for (final s in list) ...[
            StudentRow(
              summary: s,
              onTap: () async {
                await Navigator.push(context, MaterialPageRoute(builder: (_) => AdminStudentScreen(studentId: s.user.id)));
                await reload();
              },
            ),
            const Gap(8),
          ],
        ]),
      );
}

class _TeacherList extends StatelessWidget {
  const _TeacherList();

  @override
  Widget build(BuildContext context) => Loader<List<TeacherCard>>(
        load: () async => ((await context.api.get('/admin/teachers')) as List).map((e) => TeacherCard.fromJson(e as Map<String, dynamic>)).toList(),
        builder: (context, list, reload) => PageList(children: [
          for (final t in list) ...[
            Panel(
              onTap: () async {
                await Navigator.push(context, MaterialPageRoute(builder: (_) => AdminTeacherScreen(teacher: t)));
                await reload();
              },
              child: Row(children: [
                CircleAvatar(backgroundColor: Studio.mint, child: Text(t.name[0], style: const TextStyle(color: Studio.ink))),
                const Gap(),
                Expanded(
                  child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
                    Text(t.name, style: const TextStyle(fontWeight: FontWeight.w700)),
                    Text('${t.profile.instruments.join(' · ')} · ${t.students} students', style: const TextStyle(color: Studio.muted)),
                  ]),
                ),
                if (t.status != 'active') Tag.status(t.status == 'pending' ? 'pending' : t.status),
              ]),
            ),
            const Gap(8),
          ],
        ]),
      );
}

/// Ad-Student: plan, usage, teacher, status. Ad-Limit, pause (Ad-Paused), revoke (Ad-Revoke), fees, edit (Ad-EditProfile).
class AdminStudentScreen extends StatelessWidget {
  const AdminStudentScreen({super.key, required this.studentId});
  final int studentId;

  @override
  Widget build(BuildContext context) => Scaffold(
        appBar: AppBar(),
        body: Loader<StudentSummary>(
          load: () async => StudentSummary.fromJson(await context.api.get('/students/$studentId') as Map<String, dynamic>),
          builder: (context, s, reload) {
            final api = context.api;
            final active = s.user.status == 'active' || s.user.status == 'paused';
            return PageList(bottomPadding: 40, children: [
              Row(children: [
                Expanded(child: Text(s.user.name, style: Studio.display(28))),
                Tag(s.user.status, color: s.user.status == 'paused' ? Studio.coralTint : Studio.raised,
                    textColor: s.user.status == 'paused' ? Studio.coralText : Studio.cream),
              ]),
              Text([s.user.email, s.user.phone].where((x) => x.isNotEmpty).join(' · '), style: const TextStyle(color: Studio.muted)),
              if (s.profile.guardianName.isNotEmpty)
                Text('Guardian: ${s.profile.guardianName} ${s.profile.guardianPhone}', style: const TextStyle(color: Studio.muted)),
              const Gap(16),
              BudgetMeter(used: s.budget.used, total: s.budget.total),
              const Gap(),
              if (active) ...[
                Row(children: [
                  Expanded(
                    child: OutlinedButton(
                      onPressed: () async {
                        final n = await _askNumber(context, 'Classes per month', s.profile.monthlyBudget);
                        if (n == null || !context.mounted) return;
                        await runAction(context, () => api.put('/admin/students/$studentId/budget', {'classes_per_month': n}), success: 'Limit updated');
                        await reload();
                      },
                      child: const Text('Set limit'),
                    ),
                  ),
                  const Gap(8),
                  Expanded(
                    child: OutlinedButton(
                      onPressed: () async {
                        final pause = s.user.status != 'paused';
                        await runAction(context, () => api.post('/admin/students/$studentId/pause', {'paused': pause}),
                            success: pause ? 'Paused' : 'Unpaused');
                        await reload();
                      },
                      child: Text(s.user.status == 'paused' ? 'Unpause' : 'Pause'),
                    ),
                  ),
                ]),
                const Gap(8),
                OutlinedButton(
                  onPressed: () async {
                    await Navigator.push(context, MaterialPageRoute(builder: (_) => _NewInvoiceScreen(student: s.user)));
                    await reload();
                  },
                  child: const Text('Add a fee'),
                ),
              ],
              const SectionTitle('Weekly plan'),
              if (s.plans.where((p) => p.status == 'accepted').isEmpty) const Empty('No weekly plan.'),
              for (final p in s.plans.where((p) => p.status == 'accepted'))
                Text(p.pattern.map((x) => x.label).join(' · '), style: const TextStyle(fontWeight: FontWeight.w600)),
              const SectionTitle('Upcoming'),
              if (s.upcoming.isEmpty) const Empty('Nothing booked.'),
              for (final b in s.upcoming.take(8)) ...[ClassCard(booking: b), const Gap(8)],
              const SectionTitle('Fees'),
              if (s.invoices.isEmpty) const Empty('No fees.'),
              for (final i in s.invoices.reversed)
                Padding(
                  padding: const EdgeInsets.only(bottom: 8),
                  child: Panel(
                    child: Row(children: [
                      Expanded(child: Text('${i.description} · due ${i.dueDate}')),
                      Text(i.rupees, style: const TextStyle(fontWeight: FontWeight.w700)),
                      const Gap(8),
                      if (i.paidAt == null)
                        TextButton(
                          onPressed: () async {
                            await runAction(context, () => api.post('/invoices/${i.id}/pay'), success: 'Marked paid');
                            await reload();
                          },
                          child: const Text('Mark paid'),
                        )
                      else
                        const Tag('Paid', color: Studio.mintTint, textColor: Studio.mint),
                    ]),
                  ),
                ),
              if (active) ...[
                const Gap(24),
                TextButton(
                  onPressed: () async {
                    if (!await confirm(context, 'Remove ${s.user.firstName}?', 'Their future classes are cancelled and they lose access.',
                        ok: 'Revoke access')) {
                      return;
                    }
                    if (!context.mounted) return;
                    final ok = await runAction(context, () => api.post('/admin/users/$studentId/revoke'), success: 'Access removed');
                    if (ok && context.mounted) Navigator.pop(context);
                  },
                  child: const Text('Revoke access', style: TextStyle(color: Studio.coralText)),
                ),
              ],
            ]);
          },
        ),
      );
}

Future<int?> _askNumber(BuildContext context, String title, int initial) {
  var n = initial;
  return showModalBottomSheet<int>(
    context: context,
    builder: (c) => StatefulBuilder(
      builder: (c, set) => SafeArea(
        child: Padding(
          padding: const EdgeInsets.all(24),
          child: Column(mainAxisSize: MainAxisSize.min, children: [
            Text(title, style: Studio.display(20)),
            const Gap(16),
            Row(children: [
              IconButton.filledTonal(onPressed: n > 0 ? () => set(() => n--) : null, icon: const Icon(Icons.remove)),
              Expanded(child: Center(child: Text('$n', style: Studio.display(44, weight: FontWeight.w800)))),
              IconButton.filledTonal(onPressed: n < 31 ? () => set(() => n++) : null, icon: const Icon(Icons.add)),
            ]),
            const Gap(20),
            FilledButton(onPressed: () => Navigator.pop(c, n), child: const Text('Save')),
          ]),
        ),
      ),
    ),
  );
}

class _NewInvoiceScreen extends StatefulWidget {
  const _NewInvoiceScreen({required this.student});
  final User student;
  @override
  State<_NewInvoiceScreen> createState() => _NewInvoiceScreenState();
}

class _NewInvoiceScreenState extends State<_NewInvoiceScreen> {
  final _amount = TextEditingController();
  final _desc = TextEditingController(text: 'Monthly fee');
  DateTime _due = DateTime.now().add(const Duration(days: 7));

  @override
  Widget build(BuildContext context) => Scaffold(
        appBar: AppBar(title: Text('Fee for ${widget.student.firstName}')),
        body: ListView(padding: const EdgeInsets.all(20), children: [
          TextField(controller: _desc, decoration: const InputDecoration(labelText: 'Description')),
          const Gap(),
          TextField(controller: _amount, keyboardType: TextInputType.number, decoration: const InputDecoration(labelText: 'Amount (₹)')),
          const Gap(),
          Panel(
            color: Studio.raised,
            onTap: () async {
              final d = await showDatePicker(
                  context: context, firstDate: DateTime.now().subtract(const Duration(days: 30)), lastDate: DateTime.now().add(const Duration(days: 365)), initialDate: _due);
              if (d != null) setState(() => _due = d);
            },
            child: Row(children: [
              const Expanded(child: Text('Due', style: TextStyle(color: Studio.muted))),
              Text(fmtDay(_due), style: const TextStyle(fontWeight: FontWeight.w600)),
            ]),
          ),
          const Gap(8),
          const Text('If it stays unpaid after the due date, the account is paused automatically.', style: TextStyle(color: Studio.muted)),
          const Gap(24),
          FilledButton(
            onPressed: () async {
              final rupees = double.tryParse(_amount.text.trim());
              if (rupees == null || rupees <= 0) return;
              final ok = await runAction(
                  context,
                  () => context.api.post('/admin/invoices', {
                        'student_id': widget.student.id,
                        'amount': (rupees * 100).round(),
                        'description': _desc.text,
                        'due_date': fmtYmd(_due),
                      }),
                  success: 'Fee added');
              if (ok && context.mounted) Navigator.pop(context);
            },
            child: const Text('Add fee'),
          ),
        ]),
      );
}

/// Ad-Teacher: profile, this week's slots, revoke.
class AdminTeacherScreen extends StatelessWidget {
  const AdminTeacherScreen({super.key, required this.teacher});
  final TeacherCard teacher;

  @override
  Widget build(BuildContext context) => Scaffold(
        appBar: AppBar(),
        body: Loader<List<Slot>>(
          load: () async => ((await context.api.get('/admin/teachers/${teacher.id}/slots')) as List)
              .map((e) => Slot.fromJson(e as Map<String, dynamic>))
              .toList(),
          builder: (context, slots, _) => PageList(bottomPadding: 40, children: [
            Text(teacher.name, style: Studio.display(28)),
            Text('${teacher.profile.instruments.join(' · ')} · ${teacher.profile.yearsTeaching} yrs', style: const TextStyle(color: Studio.muted)),
            const Gap(8),
            Text(teacher.profile.bio, style: const TextStyle(color: Studio.text2)),
            const SectionTitle('Next 7 days'),
            if (slots.isEmpty) const Empty('No slots.'),
            for (final s in slots) ...[
              Text(relativeDay(s.startsAt), style: const TextStyle(color: Studio.muted, fontSize: 12)),
              const Gap(4),
              SlotTile(slot: s),
              const Gap(8),
            ],
            if (teacher.status == 'active') ...[
              const Gap(24),
              TextButton(
                onPressed: () async {
                  if (!await confirm(context, 'Remove ${teacher.name}?', 'All their future slots are cancelled and booked students are told.',
                      ok: 'Revoke access')) {
                    return;
                  }
                  if (!context.mounted) return;
                  final ok = await runAction(context, () => context.api.post('/admin/users/${teacher.id}/revoke'), success: 'Access removed');
                  if (ok && context.mounted) Navigator.pop(context);
                },
                child: const Text('Revoke access', style: TextStyle(color: Studio.coralText)),
              ),
            ],
          ]),
        ),
      );
}
