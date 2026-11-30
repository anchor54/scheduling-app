import 'package:flutter/material.dart';

import '../../api/models.dart';
import '../../state/session.dart';
import '../../theme.dart';
import '../../widgets/common.dart';
import 'calendar.dart';
import 'students.dart';

/// T-Class: student, length, monthly usage; mark Attended or Missed with a lesson note; reschedule or cancel.
class ClassScreen extends StatefulWidget {
  const ClassScreen({super.key, required this.bookingId});
  final int bookingId;
  @override
  State<ClassScreen> createState() => _ClassScreenState();
}

class _ClassScreenState extends State<ClassScreen> {
  final _note = TextEditingController();
  bool _noteLoaded = false;

  Future<(Booking, StudentSummary)> _load() async {
    final api = context.api;
    final b = Booking.fromJson(await api.get('/bookings/${widget.bookingId}') as Map<String, dynamic>);
    final s = StudentSummary.fromJson(await api.get('/students/${b.studentId}') as Map<String, dynamic>);
    if (!_noteLoaded) {
      _note.text = b.note;
      _noteLoaded = true;
    }
    return (b, s);
  }

  @override
  Widget build(BuildContext context) => Scaffold(
        appBar: AppBar(),
        body: Loader<(Booking, StudentSummary)>(
          load: _load,
          builder: (context, data, reload) {
            final (b, s) = data;
            final started = !b.startsAt.isAfter(DateTime.now());
            Future<void> mark(String status) async {
              await runAction(context, () => context.api.post('/teacher/bookings/${b.id}/attendance', {'status': status, 'note': _note.text}),
                  success: status == 'attended' ? 'Marked attended' : 'Marked missed — the student can book a make-up');
              await reload();
            }

            return PageList(bottomPadding: 40, children: [
              ClassCard(booking: b, showStudent: true, big: true),
              const Gap(16),
              Panel(
                onTap: () => Navigator.push(context, MaterialPageRoute(builder: (_) => StudentDetailScreen(studentId: s.user.id))),
                child: Row(children: [
                  Expanded(
                    child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
                      Text(s.user.name, style: const TextStyle(fontWeight: FontWeight.w700)),
                      Text('${s.budget.used} / ${s.budget.total} classes used this month · ${s.missed} missed',
                          style: const TextStyle(color: Studio.muted)),
                    ]),
                  ),
                  const Icon(Icons.chevron_right, color: Studio.muted),
                ]),
              ),
              if (b.status == 'pending') ...[
                const Gap(20),
                Text(b.kind == 'demo' ? 'Trial request' : '${kindLabel(b.kind)} request', style: Studio.display(20)),
                const Gap(12),
                Row(children: [
                  Expanded(
                    child: FilledButton(
                      onPressed: () async {
                        await runAction(context, () => context.api.post('/teacher/bookings/${b.id}/decide', {'accept': true}), success: 'Confirmed');
                        await reload();
                      },
                      child: const Text('Confirm'),
                    ),
                  ),
                  const Gap(),
                  Expanded(
                    child: OutlinedButton(
                      onPressed: () async {
                        await runAction(context, () => context.api.post('/teacher/bookings/${b.id}/decide', {'accept': false}), success: 'Declined');
                        await reload();
                      },
                      child: const Text('Decline'),
                    ),
                  ),
                ]),
              ],
              const SectionTitle('Lesson note'),
              TextField(controller: _note, maxLines: 4, decoration: const InputDecoration(hintText: 'What you covered, what to practise')),
              const Gap(),
              if (started && (b.status == 'confirmed' || b.status == 'attended' || b.status == 'missed')) ...[
                Row(children: [
                  Expanded(
                    child: FilledButton(
                      style: FilledButton.styleFrom(backgroundColor: Studio.mint),
                      onPressed: () => mark('attended'),
                      child: const Text('Attended'),
                    ),
                  ),
                  const Gap(),
                  Expanded(
                    child: FilledButton(
                      style: FilledButton.styleFrom(backgroundColor: Studio.coral),
                      onPressed: () => mark('missed'),
                      child: const Text('Missed'),
                    ),
                  ),
                ]),
              ] else
                OutlinedButton(
                  onPressed: () => runAction(context, () => context.api.post('/teacher/bookings/${b.id}/note', {'note': _note.text}), success: 'Note saved'),
                  child: const Text('Save note'),
                ),
              if (!started && b.status == 'confirmed') ...[
                const Gap(20),
                TextButton(
                  onPressed: () async {
                    final slot = Slot.fromJson({
                      'id': b.slotId,
                      'teacher_id': b.teacherId,
                      'starts_at': b.startsAt.toUtc().toIso8601String(),
                      'ends_at': b.endsAt.toUtc().toIso8601String(),
                    });
                    await Navigator.push(context, MaterialPageRoute(builder: (_) => EditSlotScreen(slot: slot)));
                    await reload();
                  },
                  child: const Text('Reschedule or cancel this slot'),
                ),
              ],
            ]);
          },
        ),
      );
}
