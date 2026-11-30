import 'package:flutter/material.dart';

import '../../api/models.dart';
import '../../state/session.dart';
import '../../theme.dart';
import '../../widgets/common.dart';
import 'book.dart';

/// S-Session: one class, with Prepone / Postpone (move) and Cancel.
class SessionScreen extends StatelessWidget {
  const SessionScreen({super.key, required this.bookingId});
  final int bookingId;

  @override
  Widget build(BuildContext context) => Scaffold(
        appBar: AppBar(),
        body: Loader<Booking>(
          load: () async => Booking.fromJson(await context.api.get('/bookings/$bookingId') as Map<String, dynamic>),
          builder: (context, b, reload) {
            final changeable = b.upcoming && (b.status == 'confirmed' || b.status == 'pending');
            final hoursAway = b.startsAt.difference(DateTime.now()).inHours;
            return PageList(bottomPadding: 40, children: [
              ClassCard(booking: b, big: true),
              const Gap(20),
              Panel(
                child: Column(children: [
                  _Row('Teacher', b.teacherName),
                  _Row('Length', '${b.minutes} min'),
                  _Row('Status', b.status[0].toUpperCase() + b.status.substring(1)),
                  _Row('Counts toward your month', b.countsToBudget ? 'Yes' : (b.paidExtra ? 'No — paid extra' : 'No')),
                ]),
              ),
              if (b.note.isNotEmpty) ...[
                const SectionTitle('Lesson note'),
                Text(b.note, style: const TextStyle(color: Studio.text2)),
              ],
              if (b.status == 'missed') ...[
                const Gap(20),
                FilledButton(
                  onPressed: () => Navigator.push(context, MaterialPageRoute(builder: (_) => MakeupPickScreen(missed: b))),
                  child: const Text('Book make-up'),
                ),
              ],
              if (changeable) ...[
                const Gap(24),
                if (b.status == 'confirmed') ...[
                  if (hoursAway < 24 && b.countsToBudget)
                    const Padding(
                      padding: EdgeInsets.only(bottom: 12),
                      child: Callout('Less than 24 hours to go — cancelling now still counts as a class.'),
                    ),
                  Row(children: [
                    Expanded(
                      child: OutlinedButton(
                        onPressed: () => _move(context, b, reload),
                        child: const Text('Prepone'),
                      ),
                    ),
                    const Gap(),
                    Expanded(
                      child: OutlinedButton(
                        onPressed: () => _move(context, b, reload),
                        child: const Text('Postpone'),
                      ),
                    ),
                  ]),
                  const Gap(),
                ],
                TextButton(
                  onPressed: () => _cancel(context, b, reload),
                  child: Text(b.status == 'pending' ? 'Withdraw request' : 'Cancel class',
                      style: const TextStyle(color: Studio.coralText)),
                ),
              ],
            ]);
          },
        ),
      );

  Future<void> _move(BuildContext context, Booking b, Future<void> Function() reload) async {
    await Navigator.push(context, MaterialPageRoute(builder: (_) => RescheduleScreen(booking: b)));
    await reload();
  }

  Future<void> _cancel(BuildContext context, Booking b, Future<void> Function() reload) async {
    final api = context.api;
    String body;
    if (b.status == 'pending') {
      body = "Your teacher hasn't answered yet, so this doesn't use a change.";
    } else {
      final a = Allowance.fromJson(await api.get('/me/allowance') as Map<String, dynamic>);
      if (!context.mounted) return;
      body = a.left > 0
          ? 'You have ${a.left} of ${a.limit} changes left this month. This uses one.'
          : "You've used all ${a.limit} changes this month, so the studio has to approve this.";
      if (b.startsAt.difference(DateTime.now()).inHours < 24) body += ' It still counts as a class.';
    }
    final ok = await confirm(context, 'Cancel this class?', body, ok: 'Cancel class');
    if (!ok || !context.mounted) return;
    await runAction(context, () async {
      final res = await api.post('/student/bookings/${b.id}/cancel') as Map<String, dynamic>;
      if (res['request'] != null) throw _Info('Sent to the studio for approval');
    }, success: 'Class cancelled');
    await reload();
  }
}

class _Info implements Exception {
  _Info(this.message);
  final String message;
  @override
  String toString() => message;
}

class _Row extends StatelessWidget {
  const _Row(this.label, this.value);
  final String label, value;
  @override
  Widget build(BuildContext context) => Padding(
        padding: const EdgeInsets.symmetric(vertical: 8),
        child: Row(children: [
          Expanded(child: Text(label, style: const TextStyle(color: Studio.muted))),
          Text(value, style: const TextStyle(fontWeight: FontWeight.w600)),
        ]),
      );
}

/// S-Reschedule: pick a day and a free slot with the same teacher. The original stays booked until
/// the teacher approves; the change count shows only now.
class RescheduleScreen extends StatefulWidget {
  const RescheduleScreen({super.key, required this.booking});
  final Booking booking;
  @override
  State<RescheduleScreen> createState() => _RescheduleScreenState();
}

class _RescheduleScreenState extends State<RescheduleScreen> {
  Slot? _slot;
  bool _busy = false;

  Future<(Allowance, List<Slot>)> _load() async {
    final api = context.api;
    final a = Allowance.fromJson(await api.get('/me/allowance') as Map<String, dynamic>);
    final slots = ((await api.get('/teachers/${widget.booking.teacherId}/slots')) as List)
        .map((e) => Slot.fromJson(e as Map<String, dynamic>))
        .where((s) => s.id != widget.booking.slotId)
        .toList();
    return (a, slots);
  }

  Future<void> _send() async {
    setState(() => _busy = true);
    String msg = 'Sent to your teacher';
    final ok = await runAction(context, () async {
      final res = await context.api.post('/student/bookings/${widget.booking.id}/move', {'slot_id': _slot!.id}) as Map<String, dynamic>;
      final req = res['request'] as Map<String, dynamic>?;
      if (req != null && req['approver_role'] == 'admin') msg = 'Sent to the studio for approval';
    });
    if (!mounted) return;
    setState(() => _busy = false);
    if (ok) {
      ScaffoldMessenger.of(context).showSnackBar(SnackBar(content: Text(msg)));
      Navigator.pop(context);
    }
  }

  @override
  Widget build(BuildContext context) => Scaffold(
        appBar: AppBar(title: const Text('Move class')),
        body: Loader<(Allowance, List<Slot>)>(
          load: _load,
          builder: (context, data, _) {
            final (a, slots) = data;
            return PageList(children: [
              Text('From ${fmtDayTime(widget.booking.startsAt)}', style: const TextStyle(color: Studio.muted)),
              const Gap(16),
              Callout(
                a.left > 0
                    ? '${a.left} of ${a.limit} changes left this month. This uses one.'
                    : "You've used all ${a.limit} changes this month — the studio will decide.",
                positive: a.left > 0,
              ),
              const Gap(20),
              SlotPicker(slots: slots, selected: _slot, onChanged: (s) => setState(() => _slot = s)),
              const Gap(20),
              const Text('Your current class stays booked until your teacher approves.', style: TextStyle(color: Studio.muted)),
            ]);
          },
        ),
        bottomNavigationBar: SafeArea(
          child: Padding(
            padding: const EdgeInsets.all(20),
            child: FilledButton(onPressed: _slot == null || _busy ? null : _send, child: const Text('Send request')),
          ),
        ),
      );
}
